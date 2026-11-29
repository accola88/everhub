package server

// Package: server
// SABRE v3 PRO helper API (additive): the device settings and the button assignments the generic mouse requests cannot
// carry (text, macro "execute while held", the answer why the left click may not go away).
//
//	POST /api/ui/sabre/setting    {deviceId, key, value}
//	POST /api/ui/sabre/assignment {deviceId, keyIndex, assignment}
//
// Both answer {code, status, message}; status 1 = done. Values are checked strictly here (integers must be JSON
// integers, switches JSON booleans, objects must not have unknown fields) and again by the driver.
//
// Setting keys and values:
//
//	liftHeight          2 low, 3 medium, 4 high
//	angleSnapping       true / false
//	angleSnappingAngle  0 to 90 (degrees)
//	surfacePreset       0 to 5
//	motionSync          true / false
//	rippleControl       true / false
//	sleep               {"enabled": bool, "minutes": 1 to 999}  (minutes may be left out when enabled is false); wireless only
//	brightness          0 to 100 (steps of 10)
//	dpiStageEnabled     {"stage": 0 to 5, "enabled": bool}      (5 = sniper; one regular stage always stays enabled)
//	dpiColor            {"stage": 0 to 5, "red": 0-255, "green": 0-255, "blue": 0-255}
//	dpiReset            no value: the default DPI stages
//
// Assignment: {"default": bool, "actionType": n, "actionCommand": n, "actionHold": bool, "text": "..."}
//
//	default       true = the button's native function (all other fields must be left out)
//	actionType    1 media, 2 DPI +, 3 keyboard, 4 DPI -, 8 sniper, 9 mouse button, 10 macro, 24 DPI cycle, 25 text
//	actionCommand the key / media key / mouse button / macro id (types 1, 3, 9, 10); 0 for the others
//	actionHold    type 10 only: true = "execute while held", false = play to the end
//	text          type 25 only: 1 to 900 printable ASCII characters and line breaks
//
// Factory reset and firmware updates are not offered (see Device.FactoryResetExternal).
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/devices/sabrev3pro"
	"OpenLinkHub/src/inputmanager"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
)

const uiSabreMaxBytes = 16384

type uiSabreSettingRequest struct {
	DeviceId string          `json:"deviceId"`
	Key      string          `json:"key"`
	Value    json.RawMessage `json:"value"`
}

type uiSabreAssignmentRequest struct {
	DeviceId   string `json:"deviceId"`
	KeyIndex   int    `json:"keyIndex"`
	Assignment struct {
		Default       bool   `json:"default"`
		ActionType    uint8  `json:"actionType"`
		ActionCommand uint16 `json:"actionCommand"`
		ActionHold    bool   `json:"actionHold"`
		Text          string `json:"text"`
	} `json:"assignment"`
}

// replaceable in tests: whether a SABRE v3 PRO mouse has this id, and the call into it
var (
	sabreFind = func(id string) bool {
		if len(id) == 0 || !common.AlphanumericDashRegex.MatchString(id) {
			return false
		}
		_, ok := devices.LookupDevice(id).(*sabrev3pro.Device)
		return ok
	}
	sabreCall = func(id, method string, args ...interface{}) (uint8, bool) {
		results := devices.CallDeviceMethod(id, method, args...)
		if len(results) == 0 {
			return 0, false
		}
		return uint8(results[0].Uint()), true
	}
)

// sabreMessage is the text of a message key in the current language (fork_messages.go); only German and English have
// the texts so far, the others get the English
func sabreMessage(key, english string) string {
	return forkMessage(key, english)
}

// sabreResult is the answer for a result code of the driver
func sabreResult(code uint8, savedKey, savedText, failedKey, failedText string) *Response {
	var key, text string
	switch code {
	case sabrev3pro.ResultOK:
		return &Response{Code: http.StatusOK, Status: 1, Message: sabreMessage(savedKey, savedText)}
	case sabrev3pro.ResultNoLeftClick:
		key, text = "txtSabreLeftClickRequired", "At least one button must keep the left click"
	case sabrev3pro.ResultNoRegularStage:
		key, text = "txtSabreStageRequired", "At least one DPI stage must stay enabled"
	case sabrev3pro.ResultUnsupported:
		key, text = "txtSabreSettingUnsupported", "This mouse does not support this setting"
	case sabrev3pro.ResultInvalid:
		key, text = "txtSabreSettingInvalid", "The value is not valid for this setting"
	case sabrev3pro.ResultInvalidText:
		key, text = "txtSabreTextInvalid", "The text must have 1 to 900 characters: printable ASCII characters and line breaks only"
	default:
		key, text = failedKey, failedText
	}
	return &Response{Code: http.StatusOK, Status: 0, Message: sabreMessage(key, text)}
}

func sabreFail(w http.ResponseWriter, key, english string) {
	(&Response{Code: http.StatusOK, Status: 0, Message: sabreMessage(key, english)}).Send(w)
}

// sabreRead reads a request body strictly: size limit, one JSON value, no unknown fields
func sabreRead(w http.ResponseWriter, r *http.Request, out interface{}) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiSabreMaxBytes))
	if err == nil {
		err = strictJSON(body, out)
	}
	if err != nil {
		sabreFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return false
	}
	return true
}

// strictJSON reads one JSON value into out; trailing data and fields the struct does not have (by its json tags, at
// any depth) are errors
func strictJSON(data []byte, out interface{}) error {
	if err := json.Unmarshal(data, out); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	return refuseUnknownFields(reflect.TypeOf(out).Elem(), fields)
}

func refuseUnknownFields(t reflect.Type, fields map[string]json.RawMessage) error {
	known := map[string]reflect.Type{}
	for i := 0; i < t.NumField(); i++ {
		known[strings.Split(t.Field(i).Tag.Get("json"), ",")[0]] = t.Field(i).Type
	}
	for name, raw := range fields {
		ft, ok := known[name]
		if !ok {
			return fmt.Errorf("unknown field %q", name)
		}
		for ft.Kind() == reflect.Ptr {
			ft = ft.Elem()
		}
		if ft.Kind() != reflect.Struct || isJSONNull(raw) {
			continue
		}
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(raw, &sub); err != nil {
			return err
		}
		if err := refuseUnknownFields(ft, sub); err != nil {
			return err
		}
	}
	return nil
}

func isJSONNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null"
}

// strictInt reads a JSON integer in lo..hi (not a float, a string or null)
func strictInt(raw json.RawMessage, lo, hi int) (int, bool) {
	var n int
	if isJSONNull(raw) || json.Unmarshal(raw, &n) != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}

// strictBool reads a JSON boolean (not 0 / 1, a string or null)
func strictBool(raw json.RawMessage) (bool, bool) {
	var b bool
	if isJSONNull(raw) || json.Unmarshal(raw, &b) != nil {
		return false, false
	}
	return b, true
}

// parseSabreSetting turns a setting request into the driver method and its arguments (int and bool exactly as the
// method takes them: devices.CallDeviceMethod calls by reflection). ok = false for an unknown key or a value that is not
// strictly valid.
func parseSabreSetting(key string, value json.RawMessage) (method string, args []interface{}, ok bool) {
	intArg := func(method string, lo, hi int) (string, []interface{}, bool) {
		n, ok := strictInt(value, lo, hi)
		return method, []interface{}{n}, ok
	}
	boolArg := func(method string) (string, []interface{}, bool) {
		b, ok := strictBool(value)
		return method, []interface{}{b}, ok
	}
	switch key {
	case "liftHeight":
		return intArg("SetLiftHeight", 2, 4)
	case "angleSnapping":
		return boolArg("SetAngleSnapping")
	case "angleSnappingAngle":
		return intArg("SetAngleSnappingAngle", 0, 90)
	case "surfacePreset":
		return intArg("SetSurfacePreset", 0, 5)
	case "motionSync":
		return boolArg("SetMotionSync")
	case "rippleControl":
		return boolArg("SetRippleControl")
	case "brightness":
		return intArg("SetBrightness", 0, 100)
	case "sleep":
		var v struct {
			Enabled *bool `json:"enabled"`
			Minutes *int  `json:"minutes"`
		}
		if isJSONNull(value) || strictJSON(value, &v) != nil || v.Enabled == nil {
			return "", nil, false
		}
		minutes := 0
		if *v.Enabled {
			if v.Minutes == nil || *v.Minutes < 1 || *v.Minutes > 999 {
				return "", nil, false
			}
			minutes = *v.Minutes
		} else if v.Minutes != nil && (*v.Minutes < 0 || *v.Minutes > 999) {
			return "", nil, false
		}
		return "SetSleep", []interface{}{*v.Enabled, minutes}, true
	case "dpiStageEnabled":
		var v struct {
			Stage   *int  `json:"stage"`
			Enabled *bool `json:"enabled"`
		}
		if isJSONNull(value) || strictJSON(value, &v) != nil || v.Stage == nil || v.Enabled == nil || *v.Stage < 0 || *v.Stage > 5 {
			return "", nil, false
		}
		return "SetDPIStageEnabled", []interface{}{*v.Stage, *v.Enabled}, true
	case "dpiColor":
		var v struct {
			Stage *int `json:"stage"`
			Red   *int `json:"red"`
			Green *int `json:"green"`
			Blue  *int `json:"blue"`
		}
		if isJSONNull(value) || strictJSON(value, &v) != nil || v.Stage == nil || v.Red == nil || v.Green == nil || v.Blue == nil || *v.Stage < 0 || *v.Stage > 5 {
			return "", nil, false
		}
		for _, c := range []int{*v.Red, *v.Green, *v.Blue} {
			if c < 0 || c > 255 {
				return "", nil, false
			}
		}
		return "SetDPIColor", []interface{}{*v.Stage, *v.Red, *v.Green, *v.Blue}, true
	case "dpiReset":
		return "ResetDPIDefaults", nil, isJSONNull(value)
	}
	return "", nil, false
}

// setUiSabreSetting changes one device setting of the mouse
func setUiSabreSetting(w http.ResponseWriter, r *http.Request) {
	req := &uiSabreSettingRequest{}
	if !sabreRead(w, r, req) {
		return
	}
	method, args, ok := parseSabreSetting(req.Key, req.Value)
	if !ok {
		sabreFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return
	}
	if !sabreFind(req.DeviceId) {
		sabreFail(w, "txtNonExistingDevice", "Device does not exist")
		return
	}
	code, called := sabreCall(req.DeviceId, method, args...)
	if !called {
		sabreFail(w, "txtSabreSettingFailed", "Unable to change the setting")
		return
	}
	sabreResult(code, "txtSabreSettingSaved", "Setting saved", "txtSabreSettingFailed", "Unable to change the setting").Send(w)
}

// sabreAssignmentTypes are the assignment types the mouse stores (see olh_keys.go)
var sabreAssignmentTypes = []uint8{1, 2, 3, 4, 8, 9, 10, 24, 25}

// sabreButtonKeys are the key numbers of the buttons (bits: 1 left, 2 right, 4 middle, 8 back, 16 forward)
var sabreButtonKeys = []int{1, 2, 4, 8, 16}

// parseSabreAssignment checks an assignment request strictly and returns what the driver takes. When it is not valid the
// second result is the language key of the reason.
func parseSabreAssignment(req *uiSabreAssignmentRequest) (inputmanager.KeyAssignment, string) {
	const invalid, invalidText = "txtUnableToValidateRequest", "txtSabreTextInvalid"
	if !slices.Contains(sabreButtonKeys, req.KeyIndex) {
		return inputmanager.KeyAssignment{}, invalid
	}
	a := req.Assignment
	if a.Default {
		if a.ActionType != 0 || a.ActionCommand != 0 || a.ActionHold || a.Text != "" {
			return inputmanager.KeyAssignment{}, invalid
		}
		return inputmanager.KeyAssignment{Default: true, ButtonIndex: req.KeyIndex}, ""
	}
	if !slices.Contains(sabreAssignmentTypes, a.ActionType) {
		return inputmanager.KeyAssignment{}, invalid
	}
	hasValue := slices.Contains([]uint8{1, 3, 9, 10}, a.ActionType)
	switch {
	case hasValue && a.ActionCommand == 0, !hasValue && a.ActionCommand != 0:
		return inputmanager.KeyAssignment{}, invalid
	case a.ActionHold && a.ActionType != 10:
		return inputmanager.KeyAssignment{}, invalid
	case a.Text != "" && a.ActionType != 25:
		return inputmanager.KeyAssignment{}, invalid
	}
	ka := inputmanager.KeyAssignment{
		ActionType:    a.ActionType,
		ActionCommand: a.ActionCommand,
		ActionHold:    a.ActionHold,
		IsMacro:       a.ActionType == 10,
		ButtonIndex:   req.KeyIndex,
	}
	if a.ActionType == 25 {
		if sabrev3pro.ValidateText(a.Text) != nil {
			return ka, invalidText
		}
		ka.DeviceId = a.Text // the text travels in the string field of the assignment
	}
	return ka, ""
}

// setUiSabreAssignment stores a button assignment in the mouse
func setUiSabreAssignment(w http.ResponseWriter, r *http.Request) {
	req := &uiSabreAssignmentRequest{}
	if !sabreRead(w, r, req) {
		return
	}
	ka, reason := parseSabreAssignment(req)
	if reason != "" {
		english := "Unable to validate request"
		if reason == "txtSabreTextInvalid" {
			english = "The text must have 1 to 900 characters: printable ASCII characters and line breaks only"
		}
		sabreFail(w, reason, english)
		return
	}
	if !sabreFind(req.DeviceId) {
		sabreFail(w, "txtNonExistingDevice", "Device does not exist")
		return
	}
	code, called := sabreCall(req.DeviceId, "AssignButton", req.KeyIndex, ka)
	if !called {
		sabreFail(w, "txtSabreAssignmentFailed", "Unable to save the button assignment")
		return
	}
	sabreResult(code, "txtSabreAssignmentSaved", "Button assignment saved in the mouse", "txtSabreAssignmentFailed", "Unable to save the button assignment").Send(w)
}

func setModernUiSabreRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/ui/sabre/setting", http.MethodPost, setUiSabreSetting)
	handleFunc(r, "/api/ui/sabre/assignment", http.MethodPost, setUiSabreAssignment)
}
