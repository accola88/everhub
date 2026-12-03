package server

// Package: server
// Capture card helper API (additive), for the AVerMedia Live Gamer Ultra 2.1 (GC553G2):
//
//	POST /api/ui/capture/read    {deviceId, interruptOk, what, preset?}
//	POST /api/ui/capture/setting {deviceId, interruptOk, key, value}
//	POST /api/ui/capture/mode    {deviceId, interruptOk, restartOk, key, value}
//	POST /api/ui/capture/rgb     {deviceId, mode, color?, brightness?, effect?, speed?}
//	GET  /api/ui/capture/video?deviceId=<serial>
//	POST /api/ui/capture/control {deviceId, control, value}
//	POST /api/ui/capture/format  {deviceId, width, height, fourcc, fps}
//
// The first four answer {code, status, message, data}; status 1 = done, data = the device JSON after the call (Capture,
// Edid, Rgb, Last, Busy ...). Requests are checked strictly (integers must be JSON integers, switches JSON booleans,
// no unknown fields) and again by the driver.
//
// Reading or changing the card takes it away from the video driver for a moment: the picture in a capture program
// (OBS) drops out. So the driver talks to the card only on explicit actions, and every request that does so has to
// carry "interruptOk": true or it is refused (status 0, nothing is sent). The two requests that make the card restart
// (key usbMode and hdmiPreset of /mode) also need "restartOk": true: the card leaves the USB bus for several seconds,
// video and audio are gone, and the call returns after the card is back (up to about 20 seconds).
//
// read.what:
//
//	status     everything the page shows: firmware, HDMI input, EDID mode and preset, HDR-to-SDR, audio, HDCP, USB mode
//	edidTable  the EDID table stored in the card; preset 0 to 6, or left out for the active preset
//	edidLive   the EDID the card offers its HDMI source right now
//
// setting.key and value:
//
//	hdrToSdr        true / false
//	audioGain       {"channel": hdmi | headphones | microphone | controller, "gain": integer in the range of the channel}
//	                (hdmi -72 to 30, headphones -50 to 12, microphone -18 to 52, controller -10000 to 10000)
//	audioBitstream  true / false      non-PCM audio on the USB side
//	hdcpDetection   true / false
//	autoVrr         true / false      Automatic VRR. The card cannot be asked for it: only its acknowledgement is checked, and
//	                                  Capture.AutoVrr {Value, Source: "set"} is what OpenLinkHub last set (null until then)
//	edidMode        "merge" | "copy" | "internal"
//
// mode.key and value:
//
//	usbMode         "4k60" | "4k144"                     the USB descriptor (4K120/144 modes); the card re-enumerates
//	hdmiPreset      "2.1-144" | "2.1-120" | "2.0"        the HDMI compatibility preset; the card restarts
//
// rgb (no flag: the lighting does not interrupt the video):
//
//	mode status       read the attributes of the lighting
//	mode static       color "#rrggbb", brightness 0 to 100 (default 100): every LED one colour
//	mode autonomous   give the lighting back to the card's own effect
//	mode effect       effect "<preset>": one of the card's own presets (Rgb.NativeEffects: static, breathing, blinking, cycle,
//	                  rainbow, rainbow-breath, comet, rainbow-comet, dancing-flash, rainbow-flash, wave, glowing-yoyo,
//	                  starry-night, flashing, rainbow-wave); no colour or brightness. Rgb.Mode then is "native:<preset>".
//
// video and control (V4L2, no flag: they talk to the video node /dev/videoN with the ordinary V4L2 ioctls and never take the card
// away from the video driver, so the picture in a capture program is not interrupted and nothing is streamed or reformatted):
//
//	video     status 1, data {node, card, formats, controls}:
//	            formats   [{fourcc, description, compressed, sizes: [{width, height, fps: [..]}]}], the largest picture first
//	                      (a range of sizes or frame rates is one entry with sizeRange {minWidth, minHeight, maxWidth, maxHeight,
//	                      stepWidth, stepHeight} / fpsRange {min, max})
//	            controls  [{key, id, type, name, min, max, step, default, value, inactive, readOnly, menu?: [{value, name}]}]: only
//	                      the image controls the video driver has (type integer | boolean | menu)
//	          status 0 when the node cannot be used: message plus data {reason, node?} with reason noCard (not on the USB bus),
//	          noNode (no video node at the moment: a command to the card is running or the card restarts), permission (EverHub
//	          may not open /dev/videoN, group video), gone, busy, stopped, unavailable or failed
//	control   control = one of brightness, contrast, saturation, hue, white_balance_automatic, gamma, power_line_frequency,
//	          white_balance_temperature, sharpness, backlight_compensation; value = a JSON integer (an integer control is clamped to
//	          its range and moved to the nearest step, a switch takes 0 or 1, a menu one of its entries). status 1, data
//	          {control, value} with the value read back from the driver; status 0 with data {reason, node?} otherwise (also
//	          reason invalid, unsupported, readOnly). Changing white_balance_automatic changes which controls are inactive: read
//	          /video again.
//
// Settings are only written on firmware 1.0.10.2 (status 0 with txtCaptureFirmware otherwise). Firmware updates,
// factory resets and writing EDID tables are not offered.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/devices/gc553g2"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
)

const uiCaptureMaxBytes = 4096

var captureColorRegex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type uiCaptureReadRequest struct {
	DeviceId    string `json:"deviceId"`
	InterruptOk bool   `json:"interruptOk"`
	What        string `json:"what"`
	Preset      *int   `json:"preset"`
}

type uiCaptureSettingRequest struct {
	DeviceId    string          `json:"deviceId"`
	InterruptOk bool            `json:"interruptOk"`
	Key         string          `json:"key"`
	Value       json.RawMessage `json:"value"`
}

type uiCaptureModeRequest struct {
	DeviceId    string          `json:"deviceId"`
	InterruptOk bool            `json:"interruptOk"`
	RestartOk   bool            `json:"restartOk"`
	Key         string          `json:"key"`
	Value       json.RawMessage `json:"value"`
}

type uiCaptureRgbRequest struct {
	DeviceId   string `json:"deviceId"`
	Mode       string `json:"mode"`
	Color      string `json:"color"`
	Brightness *int   `json:"brightness"`
	Effect     string `json:"effect"`
	Speed      *int   `json:"speed"`
}

// captureBackend is what the endpoints need from the capture card driver (*gc553g2.Device)
type captureBackend interface {
	ReadStatus(interruptOk bool) uint8
	ReadEdidTable(interruptOk bool, preset int) uint8
	ReadEdidLive(interruptOk bool) uint8
	SetEdidMode(interruptOk bool, mode string) uint8
	SetHdmiPreset(interruptOk, restartOk bool, preset string) uint8
	SetHdrToSdr(interruptOk, on bool) uint8
	SetAudioGain(interruptOk bool, channel string, gain int) uint8
	SetAudioBitstream(interruptOk, on bool) uint8
	SetHdcpDetection(interruptOk, on bool) uint8
	SetAutoVrr(interruptOk, on bool) uint8
	SetUsbMode(interruptOk, restartOk bool, mode string) uint8
	ReadRgb() uint8
	SetRgbStatic(red, green, blue, brightness int) uint8
	SetRgbAutonomous() uint8
	SetRgbEffect(effect string) uint8
	SetRgbAnimation(effect string, red, green, blue, brightness, speed int) uint8
	Snapshot() interface{}
}

// captureVideoBackend is what the video endpoints need from the driver (*gc553g2.Device): the video node of the card. It is
// a separate interface: the node is the kernel's, the calls are not commands to the card.
type captureVideoBackend interface {
	VideoInfo() (*gc553g2.VideoInfo, error)
	SetVideoControl(key string, value int) (*gc553g2.VideoControlResult, error)
}

type uiCaptureControlRequest struct {
	DeviceId string          `json:"deviceId"`
	Control  string          `json:"control"`
	Value    json.RawMessage `json:"value"`
}

// captureFind is replaceable in tests: the capture card with this id. The driver is called directly (not through
// devices.CallDeviceMethod): a command can take many seconds and must not hold the lock of the devices package.
var captureFind = func(id string) (captureBackend, bool) {
	if len(id) == 0 || !common.AlphanumericDashRegex.MatchString(id) {
		return nil, false
	}
	d, ok := devices.LookupDevice(id).(*gc553g2.Device)
	if !ok || d == nil {
		return nil, false
	}
	return d, true
}

// captureMessage is the text of a message key in the current language (fork_messages.go); only German and English have
// the texts so far, the others get the English
func captureMessage(key, english string) string {
	return forkMessage(key, english)
}

func captureFail(w http.ResponseWriter, key, english string) {
	(&Response{Code: http.StatusOK, Status: 0, Message: captureMessage(key, english)}).Send(w)
}

// captureTexts are the language keys (with the English fallback) of the answers of one endpoint
type captureTexts struct {
	okKey, okText     string
	failKey, failText string
}

// captureAnswer turns a result code of the driver into the answer; data is the device JSON after the call
func captureAnswer(code uint8, texts captureTexts, data interface{}) *Response {
	var key, text string
	status := 0
	switch code {
	case gc553g2.ResultOK:
		key, text, status = texts.okKey, texts.okText, 1
	case gc553g2.ResultPartial:
		key, text, status = "txtCapturePartial", "The card was read, but some values could not be read", 1
	case gc553g2.ResultInterruptRequired:
		key, text = "txtCaptureInterruptRequired", "Confirm first that the video capture may be interrupted for a moment"
	case gc553g2.ResultRestartRequired:
		key, text = "txtCaptureRestartRequired", "Confirm first that the card may restart: video and audio are gone for several seconds"
	case gc553g2.ResultInvalid:
		key, text = "txtUnableToValidateRequest", "Unable to validate request"
	case gc553g2.ResultFirmware:
		key, text = "txtCaptureFirmware", "Settings are only changed on firmware 1.0.10.2"
	case gc553g2.ResultBusy:
		key, text = "txtCaptureBusy", "Another command to the card is still running"
	case gc553g2.ResultUnavailable:
		key, text = "txtCaptureUnavailable", "The capture card is not reachable"
	case gc553g2.ResultStopped:
		key, text = "txtCaptureStopped", "The device is stopped"
	default:
		key, text = texts.failKey, texts.failText
	}
	return &Response{Code: http.StatusOK, Status: status, Message: captureMessage(key, text), Data: data}
}

// captureReadBody reads a request body strictly: size limit, one JSON value, no unknown fields
func captureReadBody(w http.ResponseWriter, r *http.Request, out interface{}) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiCaptureMaxBytes))
	if err == nil {
		err = strictJSON(body, out)
	}
	if err != nil {
		captureFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return false
	}
	return true
}

// captureCall is one validated action: the call into the driver
type captureCall func(b captureBackend, interruptOk, restartOk bool) uint8

// captureTarget looks the card up. The answer for a missing one is written here.
func captureTarget(w http.ResponseWriter, id string) (captureBackend, bool) {
	b, ok := captureFind(id)
	if !ok {
		captureFail(w, "txtNonExistingDevice", "Device does not exist")
		return nil, false
	}
	return b, true
}

// captureRun checks the flags, calls the driver and answers
func captureRun(w http.ResponseWriter, id string, interruptOk, restartOk, restarts bool, call captureCall, texts captureTexts) {
	if !interruptOk {
		captureFail(w, "txtCaptureInterruptRequired", "Confirm first that the video capture may be interrupted for a moment")
		return
	}
	if restarts && !restartOk {
		captureFail(w, "txtCaptureRestartRequired", "Confirm first that the card may restart: video and audio are gone for several seconds")
		return
	}
	b, ok := captureTarget(w, id)
	if !ok {
		return
	}
	code := call(b, interruptOk, restartOk)
	captureAnswer(code, texts, b.Snapshot()).Send(w)
}

// parseCaptureRead turns a read request into the call into the driver; ok = false when it is not strictly valid
func parseCaptureRead(req *uiCaptureReadRequest) (call captureCall, texts captureTexts, ok bool) {
	switch req.What {
	case "status":
		if req.Preset != nil {
			return nil, captureTexts{}, false
		}
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.ReadStatus(interruptOk) },
			captureTexts{"txtCaptureStatusRead", "Card status read", "txtCaptureReadFailed", "Unable to read the card"}, true
	case "edidTable":
		preset := -1
		if req.Preset != nil {
			if *req.Preset < 0 || *req.Preset > 6 {
				return nil, captureTexts{}, false
			}
			preset = *req.Preset
		}
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.ReadEdidTable(interruptOk, preset) },
			captureTexts{"txtCaptureEdidRead", "EDID read", "txtCaptureReadFailed", "Unable to read the card"}, true
	case "edidLive":
		if req.Preset != nil {
			return nil, captureTexts{}, false
		}
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.ReadEdidLive(interruptOk) },
			captureTexts{"txtCaptureEdidRead", "EDID read", "txtCaptureReadFailed", "Unable to read the card"}, true
	}
	return nil, captureTexts{}, false
}

// setUiCaptureRead reads the card (everything, or one EDID table)
func setUiCaptureRead(w http.ResponseWriter, r *http.Request) {
	req := &uiCaptureReadRequest{}
	if !captureReadBody(w, r, req) {
		return
	}
	call, texts, ok := parseCaptureRead(req)
	if !ok {
		captureFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return
	}
	captureRun(w, req.DeviceId, req.InterruptOk, false, false, call, texts)
}

// captureString reads a JSON string that is one of the allowed values
func captureString(raw json.RawMessage, allowed []string) (string, bool) {
	var s string
	if isJSONNull(raw) || json.Unmarshal(raw, &s) != nil || !slices.Contains(allowed, s) {
		return "", false
	}
	return s, true
}

// parseCaptureSetting turns a setting request into the call into the driver; ok = false for an unknown key or a value
// that is not strictly valid
func parseCaptureSetting(key string, value json.RawMessage) (call captureCall, ok bool) {
	switch key {
	case "hdrToSdr":
		on, ok := strictBool(value)
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.SetHdrToSdr(interruptOk, on) }, ok
	case "audioBitstream":
		on, ok := strictBool(value)
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.SetAudioBitstream(interruptOk, on) }, ok
	case "hdcpDetection":
		on, ok := strictBool(value)
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.SetHdcpDetection(interruptOk, on) }, ok
	case "autoVrr":
		on, ok := strictBool(value)
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.SetAutoVrr(interruptOk, on) }, ok
	case "edidMode":
		mode, ok := captureString(value, gc553g2.EdidModeNames())
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.SetEdidMode(interruptOk, mode) }, ok
	case "audioGain":
		var v struct {
			Channel *string `json:"channel"`
			Gain    *int    `json:"gain"`
		}
		if isJSONNull(value) || strictJSON(value, &v) != nil || v.Channel == nil || v.Gain == nil {
			return nil, false
		}
		limits, known := gc553g2.AudioGainRanges()[*v.Channel]
		if !known || *v.Gain < limits.Min || *v.Gain > limits.Max {
			return nil, false
		}
		channel, gain := *v.Channel, *v.Gain
		return func(b captureBackend, interruptOk, _ bool) uint8 { return b.SetAudioGain(interruptOk, channel, gain) }, true
	}
	return nil, false
}

// setUiCaptureSetting changes one setting of the card
func setUiCaptureSetting(w http.ResponseWriter, r *http.Request) {
	req := &uiCaptureSettingRequest{}
	if !captureReadBody(w, r, req) {
		return
	}
	call, ok := parseCaptureSetting(req.Key, req.Value)
	if !ok {
		captureFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return
	}
	captureRun(w, req.DeviceId, req.InterruptOk, false, false, call,
		captureTexts{"txtCaptureSettingSaved", "Setting saved", "txtCaptureSettingFailed", "Unable to change the setting"})
}

// parseCaptureMode turns a mode request into the call into the driver; ok = false when it is not strictly valid
func parseCaptureMode(key string, value json.RawMessage) (call captureCall, ok bool) {
	switch key {
	case "usbMode":
		mode, ok := captureString(value, gc553g2.UsbModeNames())
		return func(b captureBackend, interruptOk, restartOk bool) uint8 {
			return b.SetUsbMode(interruptOk, restartOk, mode)
		}, ok
	case "hdmiPreset":
		preset, ok := captureString(value, gc553g2.HdmiPresetNames())
		return func(b captureBackend, interruptOk, restartOk bool) uint8 {
			return b.SetHdmiPreset(interruptOk, restartOk, preset)
		}, ok
	}
	return nil, false
}

// setUiCaptureMode switches the USB mode or the HDMI preset; the card restarts or re-enumerates
func setUiCaptureMode(w http.ResponseWriter, r *http.Request) {
	req := &uiCaptureModeRequest{}
	if !captureReadBody(w, r, req) {
		return
	}
	call, ok := parseCaptureMode(req.Key, req.Value)
	if !ok {
		captureFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return
	}
	captureRun(w, req.DeviceId, req.InterruptOk, req.RestartOk, true, call,
		captureTexts{"txtCaptureModeChanged", "Mode changed, the card is back", "txtCaptureModeFailed", "Unable to change the mode"})
}

// parseCaptureRgb turns a lighting request into the call into the driver; ok = false when it is not strictly valid
func parseCaptureRgb(req *uiCaptureRgbRequest) (call func(b captureBackend) uint8, ok bool) {
	if req.Mode != "effect" && req.Mode != "animated" && req.Effect != "" || req.Mode != "animated" && req.Speed != nil {
		return nil, false
	}
	switch req.Mode {
	case "effect":
		if req.Color != "" || req.Brightness != nil || !slices.Contains(gc553g2.NativeEffectNames(), req.Effect) {
			return nil, false
		}
		effect := req.Effect
		return func(b captureBackend) uint8 { return b.SetRgbEffect(effect) }, true
	case "status", "autonomous":
		if req.Color != "" || req.Brightness != nil {
			return nil, false
		}
		if req.Mode == "status" {
			return func(b captureBackend) uint8 { return b.ReadRgb() }, true
		}
		return func(b captureBackend) uint8 { return b.SetRgbAutonomous() }, true
	case "static", "animated":
		if !captureColorRegex.MatchString(req.Color) {
			return nil, false
		}
		brightness := 100
		if req.Brightness != nil {
			if *req.Brightness < 0 || *req.Brightness > 100 {
				return nil, false
			}
			brightness = *req.Brightness
		}
		rgb := make([]int, 3)
		for i := range rgb {
			v, err := strconv.ParseUint(req.Color[1+2*i:3+2*i], 16, 8)
			if err != nil {
				return nil, false
			}
			rgb[i] = int(v)
		}
		if req.Mode == "animated" {
			if !gc553g2.IsAnimatedEffect(req.Effect) || req.Speed == nil || *req.Speed < 1 || *req.Speed > 100 {
				return nil, false
			}
			effect, speed := req.Effect, *req.Speed
			return func(b captureBackend) uint8 {
				return b.SetRgbAnimation(effect, rgb[0], rgb[1], rgb[2], brightness, speed)
			}, true
		}
		return func(b captureBackend) uint8 { return b.SetRgbStatic(rgb[0], rgb[1], rgb[2], brightness) }, true
	}
	return nil, false
}

// setUiCaptureRgb sets the lighting of the card
func setUiCaptureRgb(w http.ResponseWriter, r *http.Request) {
	req := &uiCaptureRgbRequest{}
	if !captureReadBody(w, r, req) {
		return
	}
	call, ok := parseCaptureRgb(req)
	if !ok {
		captureFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return
	}
	b, found := captureTarget(w, req.DeviceId)
	if !found {
		return
	}
	code := call(b)
	if code == gc553g2.ResultUnavailable {
		key, text := "txtCaptureRgbUnavailable", "The lighting of the card is not available"
		if req.Mode == "effect" {
			key, text = "txtCaptureRgbEffectUnavailable", "The lighting presets of the card are not available"
		}
		(&Response{Code: http.StatusOK, Status: 0, Data: b.Snapshot(), Message: captureMessage(key, text)}).Send(w)
		return
	}
	texts := captureTexts{"txtCaptureRgbSaved", "Lighting changed", "txtCaptureRgbFailed", "Unable to change the lighting"}
	if req.Mode == "status" {
		texts.okKey, texts.okText = "txtCaptureRgbRead", "Lighting read"
	}
	captureAnswer(code, texts, b.Snapshot()).Send(w)
}

// captureVideoTarget looks the card up and takes its video side. The answer for a missing one is written here.
func captureVideoTarget(w http.ResponseWriter, id string) (captureVideoBackend, bool) {
	b, ok := captureTarget(w, id)
	if !ok {
		return nil, false
	}
	v, ok := b.(captureVideoBackend)
	if !ok {
		captureFail(w, "txtCaptureUnavailable", "The capture card is not reachable")
		return nil, false
	}
	return v, true
}

// captureVideoFailure answers a video request that did not work: status 0, a message and data {reason, node?} so that
// the page can tell why (the reasons are the gc553g2.Video* constants). The text of the driver's error is English; only
// the request-level answers (invalid, stopped) are in the language of the dashboard.
func captureVideoFailure(w http.ResponseWriter, err error) {
	var ve *gc553g2.VideoError
	if !errors.As(err, &ve) {
		ve = &gc553g2.VideoError{Reason: gc553g2.VideoFailed, Msg: "video", Err: err}
	}
	message := ve.Error()
	switch ve.Reason {
	case gc553g2.VideoInvalid:
		message = captureMessage("txtUnableToValidateRequest", "Unable to validate request")
	case gc553g2.VideoStopped:
		message = captureMessage("txtCaptureStopped", "The device is stopped")
	}
	data := map[string]string{"reason": ve.Reason}
	if ve.Node != "" {
		data["node"] = ve.Node
	}
	(&Response{Code: http.StatusOK, Status: 0, Message: message, Data: data}).Send(w)
}

// getUiCaptureVideo lists the capture formats and image controls of the card's video node
func getUiCaptureVideo(w http.ResponseWriter, r *http.Request) {
	b, ok := captureVideoTarget(w, r.URL.Query().Get("deviceId"))
	if !ok {
		return
	}
	info, err := b.VideoInfo()
	if err != nil {
		captureVideoFailure(w, err)
		return
	}
	(&Response{Code: http.StatusOK, Status: 1, Data: info}).Send(w)
}

// parseCaptureControl checks a control request: the control has to be on the allow-list and the value a JSON integer
// (an integer control is clamped by the driver, a switch or a menu refuses a value it does not take)
func parseCaptureControl(req *uiCaptureControlRequest) (value int, ok bool) {
	if !slices.Contains(gc553g2.VideoControlKeys(), req.Control) {
		return 0, false
	}
	return strictInt(req.Value, math.MinInt32, math.MaxInt32)
}

// setUiCaptureControl changes one image control of the card's video node and answers with the value read back
func setUiCaptureControl(w http.ResponseWriter, r *http.Request) {
	req := &uiCaptureControlRequest{}
	if !captureReadBody(w, r, req) {
		return
	}
	value, ok := parseCaptureControl(req)
	if !ok {
		captureFail(w, "txtUnableToValidateRequest", "Unable to validate request")
		return
	}
	b, found := captureVideoTarget(w, req.DeviceId)
	if !found {
		return
	}
	result, err := b.SetVideoControl(req.Control, value)
	if err != nil {
		captureVideoFailure(w, err)
		return
	}
	(&Response{Code: http.StatusOK, Status: 1, Message: captureMessage("txtCaptureSettingSaved", "Setting saved"), Data: result}).Send(w)
}

func setUiCaptureFormat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceId string  `json:"deviceId"`
		Width    int     `json:"width"`
		Height   int     `json:"height"`
		FourCC   string  `json:"fourcc"`
		Fps      float64 `json:"fps"`
	}
	if !captureReadBody(w, r, &req) {
		return
	}
	b, found := captureVideoTarget(w, req.DeviceId)
	if !found {
		return
	}
	video, ok := b.(interface {
		SetCaptureFormat(gc553g2.CaptureFormat) (*gc553g2.CaptureFormat, error)
	})
	if !ok {
		captureVideoFailure(w, &gc553g2.VideoError{Reason: gc553g2.VideoUnavailable})
		return
	}
	result, err := video.SetCaptureFormat(gc553g2.CaptureFormat{
		Width: req.Width, Height: req.Height, FourCC: req.FourCC, Fps: req.Fps,
	})
	if err != nil {
		captureVideoFailure(w, err)
		return
	}
	(&Response{Code: http.StatusOK, Status: 1, Message: captureMessage("txtCaptureSettingSaved", "Setting saved"), Data: result}).Send(w)
}

func setModernUiCaptureRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/ui/capture/read", http.MethodPost, setUiCaptureRead)
	handleFunc(r, "/api/ui/capture/setting", http.MethodPost, setUiCaptureSetting)
	handleFunc(r, "/api/ui/capture/mode", http.MethodPost, setUiCaptureMode)
	handleFunc(r, "/api/ui/capture/rgb", http.MethodPost, setUiCaptureRgb)
	handleFunc(r, "/api/ui/capture/video", http.MethodGet, getUiCaptureVideo)
	handleFunc(r, "/api/ui/capture/control", http.MethodPost, setUiCaptureControl)
	handleFunc(r, "/api/ui/capture/format", http.MethodPost, setUiCaptureFormat)
}
