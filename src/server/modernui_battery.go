package server

// Package: server
// "Battery in the taskbar" of the modern UI (settings, general section).
// GET  /api/ui/battery            -> {enabled, available}
// POST /api/ui/battery {enabled}  -> the same, after the change
//
// The battery list itself is upstream's src/battery: one virtual HID device per wireless device with a battery, made
// through /dev/uhid; the kernel shows its battery, UPower and the desktop (KDE Plasma, GNOME) list it. EverHub has it on
// by default (src/config/fork_battery.go). The switch saves the setting and starts or stops the list at once (stopping
// removes the virtual devices). "available": the service may open /dev/uhid for reading and writing; without the rules
// of the package or the download installation it may not, and the UI says so.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/battery"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/logger"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"syscall"
)

const (
	uiBatteryDevice   = "/dev/uhid"
	uiBatteryMaxBytes = 1024
)

type uiBatteryData struct {
	Enabled   bool `json:"enabled"`
	Available bool `json:"available"`
}

// what the handlers use; the tests replace it (no config.json, no /dev/uhid)
var (
	uiBatteryMutex     sync.Mutex
	uiBatteryEnabled   = func() bool { return config.GetConfig().EnableBatteryIntegration }
	uiBatterySave      = config.SetBatteryIntegration
	uiBatteryStart     = battery.Init
	uiBatteryStop      = battery.Stop
	uiBatteryAvailable = func() bool { return syscall.Access(uiBatteryDevice, 6) == nil } // R_OK | W_OK
)

func uiBatteryState() uiBatteryData {
	uiBatteryMutex.Lock()
	defer uiBatteryMutex.Unlock()
	return uiBatteryData{Enabled: uiBatteryEnabled(), Available: uiBatteryAvailable()}
}

func getUiBattery(w http.ResponseWriter, _ *http.Request) {
	resp := &Response{Code: http.StatusOK, Status: 1, Data: uiBatteryState()}
	resp.Send(w)
}

func setUiBattery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiBatteryMaxBytes))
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
	uiBatteryMutex.Lock()
	uiBatterySave(*req.Enabled)
	if *req.Enabled {
		uiBatteryStart()
	} else {
		uiBatteryStop()
	}
	uiBatteryMutex.Unlock()
	logger.Log(logger.Fields{"enabled": *req.Enabled}).Info("Battery in the desktop's battery list changed")
	getUiBattery(w, r)
}

// setModernUiBatteryRoutes registers GET and POST on the same path (handleFunc takes one method per path)
func setModernUiBatteryRoutes(r *http.ServeMux) {
	r.HandleFunc("/api/ui/battery", func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getUiBattery(w, req)
		case http.MethodPost:
			setUiBattery(w, req)
		default:
			http.Error(w, language.GetValue("txtMethodNotAllowed"), http.StatusMethodNotAllowed)
		}
	})
}
