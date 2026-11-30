package server

import (
	"OpenLinkHub/src/devices/gc553g2"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// fakeCapture records the calls the endpoints make into the driver
type fakeCapture struct {
	calls  []string
	answer uint8
}

func (f *fakeCapture) rec(format string, args ...interface{}) uint8 {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
	return f.answer
}
func (f *fakeCapture) ReadStatus(i bool) uint8 { return f.rec("ReadStatus %v", i) }
func (f *fakeCapture) ReadEdidTable(i bool, p int) uint8 {
	return f.rec("ReadEdidTable %v %d", i, p)
}
func (f *fakeCapture) ReadEdidLive(i bool) uint8          { return f.rec("ReadEdidLive %v", i) }
func (f *fakeCapture) SetEdidMode(i bool, m string) uint8 { return f.rec("SetEdidMode %v %s", i, m) }
func (f *fakeCapture) SetHdmiPreset(i, r bool, p string) uint8 {
	return f.rec("SetHdmiPreset %v %v %s", i, r, p)
}
func (f *fakeCapture) SetHdrToSdr(i, on bool) uint8 { return f.rec("SetHdrToSdr %v %v", i, on) }
func (f *fakeCapture) SetAudioGain(i bool, c string, g int) uint8 {
	return f.rec("SetAudioGain %v %s %d", i, c, g)
}
func (f *fakeCapture) SetAudioBitstream(i, on bool) uint8 {
	return f.rec("SetAudioBitstream %v %v", i, on)
}
func (f *fakeCapture) SetHdcpDetection(i, on bool) uint8 {
	return f.rec("SetHdcpDetection %v %v", i, on)
}
func (f *fakeCapture) SetUsbMode(i, r bool, m string) uint8 {
	return f.rec("SetUsbMode %v %v %s", i, r, m)
}
func (f *fakeCapture) SetAutoVrr(i, on bool) uint8 { return f.rec("SetAutoVrr %v %v", i, on) }
func (f *fakeCapture) SetRgbEffect(e string) uint8 { return f.rec("SetRgbEffect %s", e) }
func (f *fakeCapture) SetRgbAnimation(e string, r, g, b, brightness, speed int) uint8 {
	return f.rec("SetRgbAnimation %s %d %d %d %d %d", e, r, g, b, brightness, speed)
}
func (f *fakeCapture) ReadRgb() uint8 { return f.rec("ReadRgb") }
func (f *fakeCapture) SetRgbStatic(r, g, b, br int) uint8 {
	return f.rec("SetRgbStatic %d %d %d %d", r, g, b, br)
}
func (f *fakeCapture) SetRgbAutonomous() uint8 { return f.rec("SetRgbAutonomous") }
func (f *fakeCapture) Snapshot() interface{}   { return map[string]interface{}{"Serial": "CAP-1"} }

func withFakeCapture(t *testing.T, answer uint8) *fakeCapture {
	t.Helper()
	f := &fakeCapture{answer: answer}
	old := captureFind
	captureFind = func(id string) (captureBackend, bool) { return f, id == "CAP-1" }
	t.Cleanup(func() { captureFind = old })
	return f
}

func capturePost(handler http.HandlerFunc, body string) map[string]interface{} {
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, "/api/ui/capture/x", strings.NewReader(body)))
	out := map[string]interface{}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func TestUiCaptureReadRefuses(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	dev := `"deviceId":"CAP-1","interruptOk":true,`
	for _, body := range []string{
		`not json`, ``, `[]`, `null`, `{}`,
		`{"deviceId":"CAP-1","interruptOk":true}`, // no what
		`{"deviceId":"CAP-1","interruptOk":true,"what":""}`,
		`{"deviceId":"CAP-1","interruptOk":true,"what":"firmware"}`,
		`{"deviceId":"CAP-1","interruptOk":true,"what":"edidBackup"}`,
		`{"deviceId":"CAP-1","interruptOk":true,"What":"status"}`,
		`{"deviceId":"CAP-1","interruptOk":true,"what":"status","extra":1}`,
		`{"deviceId":"CAP-1","interruptOk":true,"what":"status"} {"x":1}`,
		`{"DeviceId":"CAP-1","interruptOk":true,"what":"status"}`,
		// the flag has to be a boolean, and true
		`{"deviceId":"CAP-1","what":"status"}`,
		`{"deviceId":"CAP-1","interruptOk":false,"what":"status"}`,
		`{"deviceId":"CAP-1","interruptOk":null,"what":"status"}`,
		`{"deviceId":"CAP-1","interruptOk":1,"what":"status"}`,
		`{"deviceId":"CAP-1","interruptOk":"true","what":"status"}`,
		// presets
		`{` + dev + `"what":"status","preset":1}`,
		`{` + dev + `"what":"edidLive","preset":0}`,
		`{` + dev + `"what":"edidTable","preset":7}`,
		`{` + dev + `"what":"edidTable","preset":-1}`,
		`{` + dev + `"what":"edidTable","preset":1.5}`,
		`{` + dev + `"what":"edidTable","preset":"1"}`,
		`{` + dev + `"what":"edidTable","preset":[1]}`,
		// device
		`{"deviceId":"","interruptOk":true,"what":"status"}`, `{"deviceId":"../etc","interruptOk":true,"what":"status"}`,
		`{"deviceId":"NOSUCH","interruptOk":true,"what":"status"}`, `{"interruptOk":true,"what":"status"}`,
		// body size
		`{` + dev + `"what":"status","pad":"` + strings.Repeat("a", uiCaptureMaxBytes) + `"}`,
	} {
		out := capturePost(setUiCaptureRead, body)
		if out["status"] != float64(0) || out["message"] == "" {
			t.Errorf("%.90q accepted or without a message: %v", body, out)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("a refused request reached the driver: %v", f.calls)
	}
}

func TestUiCaptureReadDispatches(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	for body, want := range map[string]string{
		`{"deviceId":"CAP-1","interruptOk":true,"what":"status"}`:               "ReadStatus true",
		`{"deviceId":"CAP-1","interruptOk":true,"what":"edidTable"}`:            "ReadEdidTable true -1",
		`{"deviceId":"CAP-1","interruptOk":true,"what":"edidTable","preset":0}`: "ReadEdidTable true 0",
		`{"deviceId":"CAP-1","interruptOk":true,"what":"edidTable","preset":6}`: "ReadEdidTable true 6",
		`{"deviceId":"CAP-1","interruptOk":true,"what":"edidLive"}`:             "ReadEdidLive true",
		`{ "deviceId" : "CAP-1" , "interruptOk" : true , "what" : "edidLive" }`: "ReadEdidLive true",
		`{"deviceId":"CAP-1","what":"status","interruptOk":true,"preset":null}`: "ReadStatus true",
	} {
		f.calls = nil
		out := capturePost(setUiCaptureRead, body)
		if out["status"] != float64(1) || out["message"] == "" || out["code"] != float64(200) {
			t.Errorf("%s refused: %v", body, out)
			continue
		}
		if !reflect.DeepEqual(f.calls, []string{want}) {
			t.Errorf("%s: calls %v, want %s", body, f.calls, want)
		}
		if data, _ := out["data"].(map[string]interface{}); data["Serial"] != "CAP-1" {
			t.Errorf("%s: no device data in the answer: %v", body, out)
		}
	}
}

func TestUiCaptureSettingRefuses(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	dev := `"deviceId":"CAP-1","interruptOk":true,`
	for _, body := range []string{
		`not json`, ``, `[]`, `{}`,
		`{` + dev + `"key":"hdrToSdr"}`, `{` + dev + `"key":"hdrToSdr","value":null}`, `{` + dev + `"key":"","value":true}`,
		`{` + dev + `"key":"firmwareUpdate","value":true}`, `{` + dev + `"key":"factoryReset","value":true}`,
		`{` + dev + `"key":"edidWrite","value":"00ff"}`, `{` + dev + `"key":"restart","value":true}`,
		`{` + dev + `"key":"hdrToSdr","value":true,"extra":1}`, `{` + dev + `"Key":"hdrToSdr","value":true}`,
		// the flag
		`{"deviceId":"CAP-1","key":"hdrToSdr","value":true}`, `{"deviceId":"CAP-1","interruptOk":false,"key":"hdrToSdr","value":true}`,
		`{"deviceId":"CAP-1","interruptOk":"yes","key":"hdrToSdr","value":true}`, `{"deviceId":"CAP-1","interruptOk":1,"key":"hdrToSdr","value":true}`,
		// switches are booleans
		`{` + dev + `"key":"hdrToSdr","value":1}`, `{` + dev + `"key":"hdrToSdr","value":"true"}`, `{` + dev + `"key":"audioBitstream","value":0}`,
		`{` + dev + `"key":"hdcpDetection","value":"off"}`, `{` + dev + `"key":"hdcpDetection","value":[true]}`,
		`{` + dev + `"key":"autoVrr"}`, `{` + dev + `"key":"autoVrr","value":null}`, `{` + dev + `"key":"autoVrr","value":1}`,
		`{` + dev + `"key":"autoVrr","value":"on"}`, `{` + dev + `"key":"autoVrr","value":{"enabled":true}}`,
		`{"deviceId":"CAP-1","key":"autoVrr","value":true}`, `{"deviceId":"CAP-1","interruptOk":false,"key":"autoVrr","value":true}`,
		`{"deviceId":"CAP-1","interruptOk":1,"key":"autoVrr","value":true}`, `{` + dev + `"key":"AutoVrr","value":true}`,
		`{"deviceId":"NOSUCH","interruptOk":true,"key":"autoVrr","value":true}`,
		// edid mode
		`{` + dev + `"key":"edidMode","value":"both"}`, `{` + dev + `"key":"edidMode","value":"Merge"}`, `{` + dev + `"key":"edidMode","value":4}`,
		`{` + dev + `"key":"edidMode","value":""}`, `{` + dev + `"key":"edidMode","value":true}`,
		// audio gain
		`{` + dev + `"key":"audioGain","value":3}`, `{` + dev + `"key":"audioGain","value":{"channel":"hdmi"}}`, `{` + dev + `"key":"audioGain","value":{"gain":3}}`,
		`{` + dev + `"key":"audioGain","value":{"channel":"speakers","gain":3}}`, `{` + dev + `"key":"audioGain","value":{"channel":"hdmi","gain":31}}`,
		`{` + dev + `"key":"audioGain","value":{"channel":"hdmi","gain":-73}}`, `{` + dev + `"key":"audioGain","value":{"channel":"headphones","gain":13}}`,
		`{` + dev + `"key":"audioGain","value":{"channel":"headphones","gain":-51}}`, `{` + dev + `"key":"audioGain","value":{"channel":"microphone","gain":53}}`,
		`{` + dev + `"key":"audioGain","value":{"channel":"microphone","gain":-19}}`, `{` + dev + `"key":"audioGain","value":{"channel":"controller","gain":10001}}`,
		`{` + dev + `"key":"audioGain","value":{"channel":"controller","gain":-10001}}`, `{` + dev + `"key":"audioGain","value":{"channel":"hdmi","gain":1.5}}`,
		`{` + dev + `"key":"audioGain","value":{"channel":"hdmi","gain":"1"}}`, `{` + dev + `"key":"audioGain","value":{"channel":"hdmi","gain":1,"x":1}}`,
		`{` + dev + `"key":"audioGain","value":{"channel":1,"gain":1}}`, `{` + dev + `"key":"audioGain","value":{"channel":"hdmi","gain":null}}`,
		// the restarting settings do not belong here
		`{` + dev + `"key":"usbMode","value":"4k60"}`, `{` + dev + `"key":"hdmiPreset","value":"2.0"}`,
		// device
		`{"deviceId":"","interruptOk":true,"key":"hdrToSdr","value":true}`, `{"deviceId":"a b","interruptOk":true,"key":"hdrToSdr","value":true}`,
		`{"deviceId":"NOSUCH","interruptOk":true,"key":"hdrToSdr","value":true}`,
		`{` + dev + `"key":"hdrToSdr","value":true,"pad":"` + strings.Repeat("a", uiCaptureMaxBytes) + `"}`,
	} {
		out := capturePost(setUiCaptureSetting, body)
		if out["status"] != float64(0) || out["message"] == "" {
			t.Errorf("%.90q accepted or without a message: %v", body, out)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("a refused request reached the driver: %v", f.calls)
	}
}

func TestUiCaptureSettingDispatches(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	dev := `{"deviceId":"CAP-1","interruptOk":true,`
	for body, want := range map[string]string{
		dev + `"key":"hdrToSdr","value":true}`:                                    "SetHdrToSdr true true",
		dev + `"key":"hdrToSdr","value":false}`:                                   "SetHdrToSdr true false",
		dev + `"key":"audioBitstream","value":true}`:                              "SetAudioBitstream true true",
		dev + `"key":"hdcpDetection","value":false}`:                              "SetHdcpDetection true false",
		dev + `"key":"autoVrr","value":true}`:                                     "SetAutoVrr true true",
		dev + `"key":"autoVrr","value":false}`:                                    "SetAutoVrr true false",
		dev + `"key":"edidMode","value":"merge"}`:                                 "SetEdidMode true merge",
		dev + `"key":"edidMode","value":"copy"}`:                                  "SetEdidMode true copy",
		dev + `"key":"edidMode","value":"internal"}`:                              "SetEdidMode true internal",
		dev + `"key":"audioGain","value":{"channel":"hdmi","gain":-72}}`:          "SetAudioGain true hdmi -72",
		dev + `"key":"audioGain","value":{"channel":"hdmi","gain":30}}`:           "SetAudioGain true hdmi 30",
		dev + `"key":"audioGain","value":{"channel":"headphones","gain":-50}}`:    "SetAudioGain true headphones -50",
		dev + `"key":"audioGain","value":{"channel":"microphone","gain":52}}`:     "SetAudioGain true microphone 52",
		dev + `"key":"audioGain","value":{"channel":"controller","gain":-10000}}`: "SetAudioGain true controller -10000",
		dev + `"key":"audioGain","value":{"gain":0,"channel":"controller"}}`:      "SetAudioGain true controller 0",
	} {
		f.calls = nil
		out := capturePost(setUiCaptureSetting, body)
		if out["status"] != float64(1) || out["message"] == "" {
			t.Errorf("%s refused: %v", body, out)
			continue
		}
		if !reflect.DeepEqual(f.calls, []string{want}) {
			t.Errorf("%s: calls %v, want %s", body, f.calls, want)
		}
	}
}

func TestUiCaptureModeRefusesAndDispatches(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	dev := `"deviceId":"CAP-1",`
	for _, body := range []string{
		`not json`, `{}`, `{` + dev + `"interruptOk":true,"restartOk":true}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"usbMode"}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"usbMode","value":"8k"}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"usbMode","value":1}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"usbMode","value":"4K144"}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"hdmiPreset","value":"1.4"}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"hdmiPreset","value":0}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"hdmiPreset","value":"2.1-144 "}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"hdrToSdr","value":true}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"reboot","value":true}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"firmware","value":"1.0.10.3"}`,
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"usbMode","value":"4k60","extra":true}`,
		// both flags are needed, as booleans
		`{` + dev + `"key":"usbMode","value":"4k60"}`,
		`{` + dev + `"interruptOk":true,"key":"usbMode","value":"4k60"}`,
		`{` + dev + `"restartOk":true,"key":"usbMode","value":"4k60"}`,
		`{` + dev + `"interruptOk":false,"restartOk":true,"key":"usbMode","value":"4k60"}`,
		`{` + dev + `"interruptOk":true,"restartOk":false,"key":"hdmiPreset","value":"2.0"}`,
		`{` + dev + `"interruptOk":true,"restartOk":1,"key":"hdmiPreset","value":"2.0"}`,
		`{` + dev + `"interruptOk":"true","restartOk":true,"key":"hdmiPreset","value":"2.0"}`,
		`{"deviceId":"NOSUCH","interruptOk":true,"restartOk":true,"key":"usbMode","value":"4k60"}`,
	} {
		out := capturePost(setUiCaptureMode, body)
		if out["status"] != float64(0) || out["message"] == "" {
			t.Errorf("%.100q accepted or without a message: %v", body, out)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("a refused request reached the driver: %v", f.calls)
	}
	// the refusals tell which flag is missing
	out := capturePost(setUiCaptureMode, `{`+dev+`"interruptOk":true,"key":"usbMode","value":"4k60"}`)
	if out["message"] != "Confirm first that the card may restart: video and audio are gone for several seconds" {
		t.Errorf("restart refusal: %v", out["message"])
	}
	out = capturePost(setUiCaptureMode, `{`+dev+`"restartOk":true,"key":"usbMode","value":"4k60"}`)
	if out["message"] != "Confirm first that the video capture may be interrupted for a moment" {
		t.Errorf("interrupt refusal: %v", out["message"])
	}

	for body, want := range map[string]string{
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"usbMode","value":"4k60"}`:       "SetUsbMode true true 4k60",
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"usbMode","value":"4k144"}`:      "SetUsbMode true true 4k144",
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"hdmiPreset","value":"2.1-144"}`: "SetHdmiPreset true true 2.1-144",
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"hdmiPreset","value":"2.1-120"}`: "SetHdmiPreset true true 2.1-120",
		`{` + dev + `"interruptOk":true,"restartOk":true,"key":"hdmiPreset","value":"2.0"}`:     "SetHdmiPreset true true 2.0",
	} {
		f.calls = nil
		out := capturePost(setUiCaptureMode, body)
		if out["status"] != float64(1) {
			t.Errorf("%s refused: %v", body, out)
			continue
		}
		if !reflect.DeepEqual(f.calls, []string{want}) {
			t.Errorf("%s: calls %v, want %s", body, f.calls, want)
		}
	}
}

func TestUiCaptureRgb(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	dev := `{"deviceId":"CAP-1",`
	for _, body := range []string{
		`not json`, `{}`, `{"deviceId":"CAP-1"}`, dev + `"mode":""}`, dev + `"mode":"effect"}`, dev + `"mode":"static"}`,
		dev + `"mode":"static","color":"00a0ff"}`, dev + `"mode":"static","color":"#00a0f"}`, dev + `"mode":"static","color":"#00a0fff"}`,
		dev + `"mode":"static","color":"#00a0fg"}`, dev + `"mode":"static","color":"red"}`, dev + `"mode":"static","color":" #00a0ff"}`,
		dev + `"mode":"static","color":"#00a0ff","brightness":101}`, dev + `"mode":"static","color":"#00a0ff","brightness":-1}`,
		dev + `"mode":"static","color":"#00a0ff","brightness":50.5}`, dev + `"mode":"static","color":"#00a0ff","brightness":"50"}`,
		dev + `"mode":"static","color":"#00a0ff","extra":1}`,
		dev + `"mode":"autonomous","color":"#00a0ff"}`, dev + `"mode":"autonomous","brightness":10}`,
		dev + `"mode":"status","color":"#000000"}`, dev + `"mode":"status","brightness":0}`,
		// presets: a known name, nothing else
		dev + `"mode":"effect"}`, dev + `"mode":"effect","effect":""}`, dev + `"mode":"effect","effect":"Rainbow-Wave"}`,
		dev + `"mode":"effect","effect":"rainbow wave"}`, dev + `"mode":"effect","effect":"off"}`, dev + `"mode":"effect","effect":"0x0e"}`,
		dev + `"mode":"effect","effect":1}`, dev + `"mode":"effect","effect":null}`, dev + `"mode":"effect","effect":["wave"]}`,
		dev + `"mode":"effect","effect":"wave","color":"#00a0ff"}`, dev + `"mode":"effect","effect":"wave","brightness":50}`,
		dev + `"mode":"effect","effect":"wave","extra":1}`, dev + `"mode":"effect","effect":"wave","brightness":0}`,
		dev + `"mode":"static","color":"#00a0ff","effect":"wave"}`, dev + `"mode":"autonomous","effect":"wave"}`,
		dev + `"mode":"status","effect":"wave"}`, `{"deviceId":"NOSUCH","mode":"effect","effect":"wave"}`,
		`{"deviceId":"NOSUCH","mode":"autonomous"}`, `{"deviceId":"","mode":"autonomous"}`,
	} {
		out := capturePost(setUiCaptureRgb, body)
		if out["status"] != float64(0) || out["message"] == "" {
			t.Errorf("%.90q accepted or without a message: %v", body, out)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("a refused request reached the driver: %v", f.calls)
	}
	for body, want := range map[string]string{
		dev + `"mode":"static","color":"#00a0ff","brightness":30}`:                                   "SetRgbStatic 0 160 255 30",
		dev + `"mode":"static","color":"#FF8000"}`:                                                   "SetRgbStatic 255 128 0 100",
		dev + `"mode":"static","color":"#000000","brightness":0}`:                                    "SetRgbStatic 0 0 0 0",
		dev + `"mode":"autonomous"}`:                                                                 "SetRgbAutonomous",
		dev + `"mode":"effect","effect":"rainbow-wave"}`:                                             "SetRgbEffect rainbow-wave",
		dev + `"mode":"effect","effect":"static"}`:                                                   "SetRgbEffect static",
		dev + `"mode":"effect","effect":"glowing-yoyo"}`:                                             "SetRgbEffect glowing-yoyo",
		dev + `"mode":"animated","effect":"breathing","color":"#102030","brightness":72,"speed":25}`: "SetRgbAnimation breathing 16 32 48 72 25",
		dev + `"mode":"status"}`:                                                                     "ReadRgb",
	} {
		f.calls = nil
		out := capturePost(setUiCaptureRgb, body)
		if out["status"] != float64(1) {
			t.Errorf("%s refused: %v", body, out)
			continue
		}
		if !reflect.DeepEqual(f.calls, []string{want}) {
			t.Errorf("%s: calls %v, want %s", body, f.calls, want)
		}
	}
}

// the lighting needs no interruption flag
func TestUiCaptureRgbNeedsNoFlag(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	out := capturePost(setUiCaptureRgb, `{"deviceId":"CAP-1","mode":"autonomous"}`)
	if out["status"] != float64(1) || len(f.calls) != 1 {
		t.Fatalf("%v %v", out, f.calls)
	}
}

func TestUiCaptureResultCodes(t *testing.T) {
	read := `{"deviceId":"CAP-1","interruptOk":true,"what":"status"}`
	for code, want := range map[uint8]struct {
		status  float64
		message string
	}{
		gc553g2.ResultOK:                {1, "Card status read"},
		gc553g2.ResultPartial:           {1, "The card was read, but some values could not be read"},
		gc553g2.ResultFailed:            {0, "Unable to read the card"},
		gc553g2.ResultInterruptRequired: {0, "Confirm first that the video capture may be interrupted for a moment"},
		gc553g2.ResultRestartRequired:   {0, "Confirm first that the card may restart: video and audio are gone for several seconds"},
		gc553g2.ResultInvalid:           {0, "Unable to validate request"},
		gc553g2.ResultFirmware:          {0, "Settings are only changed on firmware 1.0.10.2"},
		gc553g2.ResultBusy:              {0, "Another command to the card is still running"},
		gc553g2.ResultUnavailable:       {0, "The capture card is not reachable"},
		gc553g2.ResultStopped:           {0, "The device is stopped"},
	} {
		withFakeCapture(t, code)
		out := capturePost(setUiCaptureRead, read)
		if out["status"] != want.status || out["message"] != want.message {
			t.Errorf("code %d: %v, want %v %q", code, out, want.status, want.message)
		}
		// the page always gets the device state back, also after a failure (Last tells why)
		if data, _ := out["data"].(map[string]interface{}); data["Serial"] != "CAP-1" {
			t.Errorf("code %d: no device data: %v", code, out)
		}
	}
	// the other endpoints say what failed in their own words
	withFakeCapture(t, gc553g2.ResultFailed)
	for _, tc := range []struct {
		handler http.HandlerFunc
		body    string
		message string
	}{
		{setUiCaptureSetting, `{"deviceId":"CAP-1","interruptOk":true,"key":"hdrToSdr","value":true}`, "Unable to change the setting"},
		{setUiCaptureMode, `{"deviceId":"CAP-1","interruptOk":true,"restartOk":true,"key":"usbMode","value":"4k60"}`, "Unable to change the mode"},
		{setUiCaptureRgb, `{"deviceId":"CAP-1","mode":"autonomous"}`, "Unable to change the lighting"},
	} {
		if out := capturePost(tc.handler, tc.body); out["status"] != float64(0) || out["message"] != tc.message {
			t.Errorf("%s: %v", tc.body, out)
		}
	}
	withFakeCapture(t, gc553g2.ResultUnavailable)
	if out := capturePost(setUiCaptureRgb, `{"deviceId":"CAP-1","mode":"autonomous"}`); out["message"] != "The lighting of the card is not available" {
		t.Errorf("lighting unavailable: %v", out)
	}
	if out := capturePost(setUiCaptureRgb, `{"deviceId":"CAP-1","mode":"effect","effect":"wave"}`); out["status"] != float64(0) || out["message"] != "The lighting presets of the card are not available" {
		t.Errorf("presets unavailable: %v", out)
	}
}

func TestUiCaptureRoutes(t *testing.T) {
	f := withFakeCapture(t, gc553g2.ResultOK)
	mux := http.NewServeMux()
	setModernUiCaptureRoutes(mux)
	for _, path := range []string{"/api/ui/capture/read", "/api/ui/capture/setting", "/api/ui/capture/mode", "/api/ui/capture/rgb"} {
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(`{"deviceId":"CAP-1","mode":"autonomous"}`)))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: %d", method, path, rec.Code)
			}
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ui/capture/rgb", strings.NewReader(`{"deviceId":"CAP-1","mode":"autonomous"}`)))
	if rec.Code != http.StatusOK || len(f.calls) != 1 {
		t.Fatalf("%d %v", rec.Code, f.calls)
	}
	// the routes are part of the modern UI API
	api := http.NewServeMux()
	setModernUiApiRoutes(api)
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ui/capture/read", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("setModernUiApiRoutes does not register the capture routes: %d", rec.Code)
	}
}

func TestCaptureFindDefault(t *testing.T) {
	for _, id := range []string{"", "../x", "a b", "NOSUCHCARD", "cluster"} {
		if _, ok := captureFind(id); ok {
			t.Errorf("%q found", id)
		}
	}
}

// the modern UI picks its page by category: the card is "capture", with the methods the page needs
func TestCaptureDeviceCategory(t *testing.T) {
	d := &gc553g2.Device{}
	methods := exportedMethods(d)
	if got := deviceCategory(d, "gc553g2.html", methods, nil); got != "capture" {
		t.Fatalf("category %q", got)
	}
	for _, m := range []string{"ReadStatus", "ReadEdidTable", "ReadEdidLive", "SetEdidMode", "SetHdmiPreset", "SetHdrToSdr", "SetAudioGain",
		"SetAudioBitstream", "SetHdcpDetection", "SetAutoVrr", "SetUsbMode", "ReadRgb", "SetRgbStatic", "SetRgbAutonomous", "SetRgbEffect",
		"Stop", "StopDirty", "GetDeviceTemplate"} {
		found := false
		for _, have := range methods {
			found = found || have == m
		}
		if !found {
			t.Errorf("method %s missing", m)
		}
	}
	// the card satisfies what the endpoints need
	var _ captureBackend = d
	// no other device is taken for a capture card
	if got := deviceCategory(&struct{ X int }{}, "", nil, nil); got == "capture" {
		t.Fatal("any device is a capture card")
	}
}
