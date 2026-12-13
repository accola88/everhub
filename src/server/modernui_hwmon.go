package server

// Package: server
// "Fans and temperatures in the system monitor" of the modern UI (settings, general section, next to the battery).
// GET  /api/ui/hwmon            -> {enabled, present, available}
// POST /api/ui/hwmon {enabled}  -> the same, after the change
//
// The integration itself is upstream's src/uhwmon: the temperatures and fan / pump speeds of the devices go through
// /dev/uhwmon to the kernel module uhwmon, which shows them as hwmon sensors (lm-sensors, KDE System Monitor). The module
// is not part of EverHub (it is installed separately, see the README); the setting stays off by default as upstream has
// it. The switch saves the setting and starts or stops the integration at once (stopping removes the sensors).
// "present": /dev/uhwmon exists (the module is loaded); "available": the service may open it for reading and writing
// (the udev rules of the package give it the node).
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/uhwmon"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"sync"
	"syscall"
)

const (
	uiHwmonDevice   = "/dev/uhwmon"
	uiHwmonMaxBytes = 1024
)

type uiHwmonData struct {
	Enabled   bool `json:"enabled"`
	Present   bool `json:"present"`
	Available bool `json:"available"`
}

// what the handlers use; the tests replace it (no config.json, no /dev/uhwmon)
var (
	uiHwmonMutex     sync.Mutex
	uiHwmonEnabled   = func() bool { return config.GetConfig().EnableHwmon }
	uiHwmonSave      = config.SetHwmon
	uiHwmonStart     = uhwmon.Init
	uiHwmonStop      = uhwmon.Stop
	uiHwmonPresent   = func() bool { _, err := os.Stat(uiHwmonDevice); return err == nil }
	uiHwmonAvailable = func() bool { return syscall.Access(uiHwmonDevice, 6) == nil } // R_OK | W_OK
)

func uiHwmonState() uiHwmonData {
	uiHwmonMutex.Lock()
	defer uiHwmonMutex.Unlock()
	present := uiHwmonPresent()
	return uiHwmonData{Enabled: uiHwmonEnabled(), Present: present, Available: present && uiHwmonAvailable()}
}

func getUiHwmon(w http.ResponseWriter, _ *http.Request) {
	resp := &Response{Code: http.StatusOK, Status: 1, Data: uiHwmonState()}
	resp.Send(w)
}

func setUiHwmon(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiHwmonMaxBytes))
	if err == nil {
		err = json.Unmarshal(body, &req)
	}
	if err != nil || req.Enabled == nil {
		message := language.GetValue("txtUnableToValidateRequest")
		if message == "" {
			message = "Unable to validate request"
		}
		resp := &Response{Code: http.StatusOK, Status: 0, Message: message}
		resp.Send(w)
		return
	}
	uiHwmonMutex.Lock()
	uiHwmonSave(*req.Enabled)
	if *req.Enabled {
		uiHwmonStart()
	} else {
		uiHwmonStop()
	}
	uiHwmonMutex.Unlock()
	logger.Log(logger.Fields{"enabled": *req.Enabled}).Info("Sensors in the system monitor (uhwmon) changed")
	getUiHwmon(w, r)
}

// setModernUiHwmonRoutes registers GET and POST on the same path (handleFunc takes one method per path)
func setModernUiHwmonRoutes(r *http.ServeMux) {
	r.HandleFunc("/api/ui/hwmon", func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getUiHwmon(w, req)
		case http.MethodPost:
			setUiHwmon(w, req)
		default:
			http.Error(w, language.GetValue("txtMethodNotAllowed"), http.StatusMethodNotAllowed)
		}
	})
}
