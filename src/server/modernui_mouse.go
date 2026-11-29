package server

// Package: server
// Mouse settings that the classic requests do not cover yet, for the modern and the classic page alike:
//   POST /api/mouse/activeDpi {deviceId, stage} - selects the active DPI stage (drivers with UpdateActiveDPI)
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/language"
	"encoding/json"
	"io"
	"net/http"
)

type uiMouseActiveDpiRequest struct {
	DeviceId string `json:"deviceId"`
	Stage    int    `json:"stage"`
}

// setMouseActiveDpi selects the active DPI stage of a mouse whose driver offers it
func setMouseActiveDpi(w http.ResponseWriter, r *http.Request) {
	fail := func(key string) { (&Response{Code: http.StatusOK, Status: 0, Message: language.GetValue(key)}).Send(w) }
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	req := &uiMouseActiveDpiRequest{}
	if err != nil || json.Unmarshal(body, req) != nil {
		fail("txtUnableToValidateRequest")
		return
	}
	if len(req.DeviceId) == 0 || !common.AlphanumericDashRegex.MatchString(req.DeviceId) || devices.LookupDevice(req.DeviceId) == nil {
		fail("txtNonExistingDevice")
		return
	}
	if req.Stage < 0 || req.Stage > 15 {
		fail("txtUnableToSaveDPI")
		return
	}
	results := devices.CallDeviceMethod(req.DeviceId, "UpdateActiveDPI", req.Stage)
	if len(results) == 0 || results[0].Uint() != 1 {
		fail("txtUnableToSaveDPI")
		return
	}
	(&Response{Code: http.StatusOK, Status: 1, Message: language.GetValue("txtMouseDPIUpdated")}).Send(w)
}

func setModernUiMouseRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/mouse/activeDpi", http.MethodPost, setMouseActiveDpi)
}
