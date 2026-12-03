package server

// SCUF OMEGA helper API (additive): the controller's lighting model (one effect per onboard profile with type,
// speed, direction, colours and LED selection) does not fit the RGB profile endpoints of the other devices.

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/devices/scufomega"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/logger"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const uiOmegaMaxBytes = 4096

type uiOmegaLightingRequest struct {
	DeviceId string                   `json:"deviceId"`
	Profile  int                      `json:"profile"`
	Effect   scufomega.LightingEffect `json:"effect"`
}

type uiOmegaRemapRequest struct {
	DeviceId   string                  `json:"deviceId"`
	Profile    int                     `json:"profile"`
	Button     int                     `json:"button"`
	Assignment scufomega.KeyAssignment `json:"assignment"`
}

type uiOmegaSettingRequest struct {
	DeviceId string          `json:"deviceId"`
	Setting  string          `json:"setting"` // pollingRate, sleep, socd, stickSensitivity, triggerSensitivity, stickSettings, triggerSettings, stickCurve, triggerCurve, touchpad
	Profile  int             `json:"profile"`
	Side     int             `json:"side"` // 0 left, 1 right
	Value    json.RawMessage `json:"value"`
}

type uiOmegaCalibrationRequest struct {
	DeviceId string `json:"deviceId"`
	Action   string `json:"action"` // start, abort, apply, history
	Step     int    `json:"step"`
	Inputs   []int  `json:"inputs"`
}

type uiOmegaReceiverPollingRequest struct {
	DeviceId string `json:"deviceId"` // the controller or its receiver
	Rate     *int   `json:"rate"`     // value of scufomega.ReceiverPollingRates (required)
}

type uiOmegaPairingRequest struct {
	DeviceId string `json:"deviceId"` // the controller or its receiver
	Action   string `json:"action"`   // start (needs confirm), abort, state (reads, changes nothing)
	Confirm  bool   `json:"confirm"`
}

type uiOmegaProfileRequest struct {
	DeviceId string `json:"deviceId"`
	Profile  int    `json:"profile"`
}

// omegaDevice returns the SCUF OMEGA controller with this id, or nil
func omegaDevice(id string) *scufomega.Device {
	if len(id) == 0 || !common.AlphanumericDashRegex.MatchString(id) {
		return nil
	}
	d, _ := devices.LookupDevice(id).(*scufomega.Device)
	return d
}

// omegaReceiver returns the SCUF OMEGA receiver with this id, or nil
func omegaReceiver(id string) *scufomega.Receiver {
	if len(id) == 0 || !common.AlphanumericDashRegex.MatchString(id) {
		return nil
	}
	r, _ := devices.LookupDevice(id).(*scufomega.Receiver)
	return r
}

// omegaPairingController returns the controller a pairing request is meant for: the controller with this id, or the
// controller that is connected through the receiver with this id
func omegaPairingController(id string) *scufomega.Device {
	if d := omegaDevice(id); d != nil {
		return d
	}
	if r := omegaReceiver(id); r != nil {
		return r.ControllerDevice()
	}
	return nil
}

// omegaMessage is the text of a message key in the current language (fork_messages.go); the English text is the
// fallback while the key is in no table
func omegaMessage(key, fallback string) string {
	return forkMessage(key, fallback)
}

// omegaErrorMessage is what the UI shows when the driver refused a change: the PlayStation lock, the pairing and
// receiver reasons. Texts of the language files come first (the keys are listed here), the English text of the error
// is the fallback; any other error stays generic.
func omegaErrorMessage(err error) string {
	key := ""
	switch {
	case errors.Is(err, scufomega.ErrPlayStationMode):
		key = "txtOmegaPlayStationLocked"
	case errors.Is(err, scufomega.ErrPairingNotConfirmed):
		key = "txtOmegaPairNotConfirmed"
	case errors.Is(err, scufomega.ErrPairingUnsupported):
		key = "txtOmegaPairUnsupported"
	case errors.Is(err, scufomega.ErrPairingRefused):
		key = "txtOmegaPairRefused"
	case errors.Is(err, scufomega.ErrPairingNoAnswer):
		key = "txtOmegaPairNoAnswer"
	case errors.Is(err, scufomega.ErrNotConnected):
		key = "txtOmegaNotConnected"
	case errors.Is(err, scufomega.ErrNoReceiver):
		key = "txtOmegaNoReceiver"
	case errors.Is(err, scufomega.ErrReceiverWrite):
		key = "txtOmegaReceiverWrite"
	default:
		return language.GetValue("txtUnableToValidateRequest")
	}
	return omegaMessage(key, err.Error())
}

// sendOmegaRefused answers a refused request with the reason
func sendOmegaRefused(w http.ResponseWriter, err error) {
	resp := &Response{Code: http.StatusOK, Status: 0, Message: omegaErrorMessage(err)}
	resp.Send(w)
}

// setUiOmegaLighting writes the lighting effect of one onboard profile
func setUiOmegaLighting(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes))
	req := &uiOmegaLightingRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil {
		logger.Log(logger.Fields{"error": err}).Error("Unable to parse JSON")
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	d := omegaDevice(req.DeviceId)
	if d == nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	if err := d.Locked("lighting"); err != nil {
		sendOmegaRefused(w, err)
		return
	}
	if d.SetLightingEffect(req.Profile, req.Effect) != 1 {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1}
	resp.Send(w)
}

// setUiOmegaProfile switches the active onboard profile
func setUiOmegaProfile(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes))
	req := &uiOmegaProfileRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	d := omegaDevice(req.DeviceId)
	if d == nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	if d.SetActiveProfile(req.Profile) != 1 {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1}
	resp.Send(w)
}

// setUiOmegaRemap writes what one button does on an onboard profile
func setUiOmegaRemap(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes*4))
	req := &uiOmegaRemapRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	d := omegaDevice(req.DeviceId)
	if d == nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	if err := d.RemapRestriction(req.Button, req.Assignment); err != nil {
		sendOmegaRefused(w, err)
		return
	}
	if d.SetKeyAssignment(req.Profile, req.Button, req.Assignment) != 1 {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1}
	resp.Send(w)
}

// setUiOmegaSetting changes one stick / trigger / system setting of the controller
func setUiOmegaSetting(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes))
	req := &uiOmegaSettingRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil || len(req.Value) == 0 {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	d := omegaDevice(req.DeviceId)
	if d == nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	if err := d.Locked(req.Setting); err != nil {
		sendOmegaRefused(w, err)
		return
	}
	if d.SetSetting(req.Setting, req.Profile, req.Side, req.Value) != 1 {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1}
	resp.Send(w)
}

// omegaCalibrationMessage is what the UI shows when an apply was refused. The texts of the language files come first
// (txtOmegaCalNotMeasured, txtOmegaCalBusy); the English text of the error is the fallback.
func omegaCalibrationMessage(err error) string {
	key := ""
	switch {
	case errors.Is(err, scufomega.ErrCalibrationNotMeasured):
		key = "txtOmegaCalNotMeasured"
	case errors.Is(err, scufomega.ErrCalibrationBusy):
		key = "txtOmegaCalBusy"
	default:
		return language.GetValue("txtUnableToValidateRequest")
	}
	if text := language.GetValue(key); text != "" {
		return text
	}
	return err.Error()
}

// setUiOmegaCalibration drives the guided calibration: start / abort a step, apply inputs, read the history
func setUiOmegaCalibration(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes))
	req := &uiOmegaCalibrationRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	d := omegaDevice(req.DeviceId)
	if d == nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	var result uint8
	var data interface{}
	switch req.Action {
	case "start":
		result = d.CalibrationControl(false, req.Step)
	case "abort":
		result = d.CalibrationControl(true, req.Step)
	case "apply":
		// refused (nothing sent) unless both measuring steps of every input ran in this session; say why
		if err := d.ApplyCalibration(req.Inputs); err != nil {
			resp := &Response{Code: http.StatusOK, Status: 0, Message: omegaCalibrationMessage(err)}
			resp.Send(w)
			return
		}
		result = 1
	case "history":
		if h := d.ReadCalibrationHistory(); h != nil {
			result, data = 1, fmt.Sprintf("% x", h)
		}
	}
	if result != 1 {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1, Data: data}
	resp.Send(w)
}

type uiOmegaLiveRequest struct {
	DeviceId string `json:"deviceId"`
	Analog   bool   `json:"analog"` // also the stick and trigger positions (sensor and output)
}

// setUiOmegaLive switches the controller's live reports on (short lease, renewed by every call) and returns the
// physically pressed buttons as a bit mask (bit = button id), independent of the key assignment, and with analog the
// stick and trigger positions as the controller measures and sends them
func setUiOmegaLive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes))
	req := &uiOmegaLiveRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	d := omegaDevice(req.DeviceId)
	if d == nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	snap, ok := d.LiveState(req.Analog)
	if !ok {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1, Data: snap}
	resp.Send(w)
}

// setUiOmegaReceiverPolling changes the polling rate of the receiver; deviceId is the controller or the receiver
func setUiOmegaReceiverPolling(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes))
	req := &uiOmegaReceiverPollingRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil || req.Rate == nil || scufomega.ReceiverPollingRates[*req.Rate] == "" {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	if d := omegaDevice(req.DeviceId); d != nil {
		err = d.SetReceiverPollingRate(*req.Rate)
	} else if rx := omegaReceiver(req.DeviceId); rx != nil {
		err = rx.SetPollingRate(*req.Rate)
	} else {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	if err != nil {
		sendOmegaRefused(w, err)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1}
	resp.Send(w)
}

// omegaPairer is what the pairing endpoint needs from the controller
type omegaPairer interface {
	StartPairing(confirm bool) error
	AbortPairing(confirm bool) error
	RefreshPairing() (scufomega.PairingState, error)
	PairingStatus() scufomega.PairingState
}

// runOmegaPairing carries out a validated pairing action; the answer holds the pairing state
func runOmegaPairing(d omegaPairer, action string, confirm bool) *Response {
	var err error
	switch action {
	case "start":
		err = d.StartPairing(confirm)
	case "abort":
		err = d.AbortPairing(confirm)
	case "state":
		_, err = d.RefreshPairing()
	}
	if err != nil {
		return &Response{Code: http.StatusOK, Status: 0, Message: omegaErrorMessage(err)}
	}
	return &Response{Code: http.StatusOK, Status: 1, Data: d.PairingStatus()}
}

// setUiOmegaPairing starts or aborts the RF pairing of the controller, or reads its state. Starting needs "confirm": true
// in the request (a pairing replaces the link to the receiver), otherwise nothing is sent; aborting needs none. Whether the
// controller takes the command over this connection is not verified; its refusal is reported with the reason.
func setUiOmegaPairing(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiOmegaMaxBytes))
	req := &uiOmegaPairingRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil || (req.Action != "start" && req.Action != "abort" && req.Action != "state") {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}
	if req.Action == "start" && !req.Confirm {
		sendOmegaRefused(w, scufomega.ErrPairingNotConfirmed)
		return
	}
	d := omegaPairingController(req.DeviceId)
	if d == nil {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtNonExistingDevice")}
		resp.Send(w)
		return
	}
	resp := runOmegaPairing(d, req.Action, req.Confirm)
	resp.Send(w)
}

func setModernUiOmegaRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/ui/omega/receiver/polling", http.MethodPost, setUiOmegaReceiverPolling)
	handleFunc(r, "/api/ui/omega/pairing", http.MethodPost, setUiOmegaPairing)
	handleFunc(r, "/api/ui/omega/live", http.MethodPost, setUiOmegaLive)
	handleFunc(r, "/api/ui/omega/live/stream", http.MethodGet, streamUiOmegaLive)
	handleFunc(r, "/api/ui/omega/calibration", http.MethodPost, setUiOmegaCalibration)
	handleFunc(r, "/api/ui/omega/setting", http.MethodPost, setUiOmegaSetting)
	handleFunc(r, "/api/ui/omega/remap", http.MethodPost, setUiOmegaRemap)
	handleFunc(r, "/api/ui/omega/lighting", http.MethodPost, setUiOmegaLighting)
	handleFunc(r, "/api/ui/omega/profile", http.MethodPost, setUiOmegaProfile)
}
