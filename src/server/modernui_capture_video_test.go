package server

import (
	"OpenLinkHub/src/devices/gc553g2"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

// the real device is what the video endpoints talk to
var _ captureVideoBackend = (*gc553g2.Device)(nil)

// fakeCaptureVideo is a capture card with a video node: the calls into the driver are recorded
type fakeCaptureVideo struct {
	fakeCapture
	info      *gc553g2.VideoInfo
	infoErr   error
	infoCalls int
	setErr    error
	setKeys   []string
	setValues []int
	readBack  func(key string, value int) int
	formats   []gc553g2.CaptureFormat
}

func (f *fakeCaptureVideo) VideoInfo() (*gc553g2.VideoInfo, error) {
	f.infoCalls++
	return f.info, f.infoErr
}

func (f *fakeCaptureVideo) SetVideoControl(key string, value int) (*gc553g2.VideoControlResult, error) {
	f.setKeys, f.setValues = append(f.setKeys, key), append(f.setValues, value)
	if f.setErr != nil {
		return nil, f.setErr
	}
	got := value
	if f.readBack != nil {
		got = f.readBack(key, value)
	}
	return &gc553g2.VideoControlResult{Control: key, Value: got}, nil
}

func (f *fakeCaptureVideo) SetCaptureFormat(format gc553g2.CaptureFormat) (*gc553g2.CaptureFormat, error) {
	f.formats = append(f.formats, format)
	return &format, nil
}

func TestUiCaptureFormatAcceptsAdvertisedSelection(t *testing.T) {
	f := withFakeVideo(t)
	want := gc553g2.CaptureFormat{Width: 3840, Height: 2160, FourCC: "MJPG", Fps: 120}
	body := `{"deviceId":"CAP-1","width":3840,"height":2160,"fourcc":"MJPG","fps":120`
	out := capturePost(setUiCaptureFormat, body+`}`)
	if out["status"] != float64(1) || !reflect.DeepEqual(f.formats, []gc553g2.CaptureFormat{want}) {
		t.Fatalf("the selected format did not reach the driver: %v, %v", out, f.formats)
	}
	out = capturePost(setUiCaptureFormat, body+`,"extra":true}`)
	if out["status"] != float64(0) || len(f.formats) != 1 {
		t.Fatalf("an unknown field reached the driver: %v, %v", out, f.formats)
	}
}

func withFakeVideo(t *testing.T) *fakeCaptureVideo {
	t.Helper()
	f := &fakeCaptureVideo{fakeCapture: fakeCapture{answer: gc553g2.ResultOK}, info: &gc553g2.VideoInfo{
		Node: "/dev/video0", Card: "Live Gamer Ultra 2.1",
		Formats: []gc553g2.VideoFormat{{FourCC: "NV12", Description: "Y/UV 4:2:0", Sizes: []gc553g2.VideoSize{{Width: 3840, Height: 2160, Fps: []float64{60, 59.94, 30}}}}},
		Controls: []gc553g2.VideoControl{
			{Key: "brightness", ID: 0x00980900, Type: "integer", Name: "Brightness", Min: -64, Max: 64, Step: 1, Default: 0, Value: 3},
			{Key: "power_line_frequency", ID: 0x00980918, Type: "menu", Name: "Power Line Frequency", Min: 0, Max: 2, Step: 1, Default: 2, Value: 2,
				Menu: []gc553g2.VideoMenuItem{{Value: 0, Name: "Disabled"}, {Value: 1, Name: "50 Hz"}, {Value: 2, Name: "60 Hz"}}},
		},
	}}
	old := captureFind
	captureFind = func(id string) (captureBackend, bool) { return f, id == "CAP-1" }
	t.Cleanup(func() { captureFind = old })
	return f
}

func captureGet(handler http.HandlerFunc, target string) (map[string]interface{}, int) {
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, target, nil))
	out := map[string]interface{}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out, rec.Code
}

func TestUiCaptureVideoAnswersWithFormatsAndControls(t *testing.T) {
	f := withFakeVideo(t)
	out, code := captureGet(getUiCaptureVideo, "/api/ui/capture/video?deviceId=CAP-1")
	if code != http.StatusOK || out["status"] != float64(1) || out["code"] != float64(200) {
		t.Fatalf("%d %v", code, out)
	}
	data, _ := out["data"].(map[string]interface{})
	if data["node"] != "/dev/video0" || data["card"] != "Live Gamer Ultra 2.1" {
		t.Fatalf("data %v", data)
	}
	// the shape the page relies on
	formats, _ := data["formats"].([]interface{})
	format, _ := formats[0].(map[string]interface{})
	if format["fourcc"] != "NV12" || format["description"] != "Y/UV 4:2:0" || format["compressed"] != false {
		t.Errorf("format %v", format)
	}
	size, _ := format["sizes"].([]interface{})[0].(map[string]interface{})
	if size["width"] != float64(3840) || size["height"] != float64(2160) || !reflect.DeepEqual(size["fps"], []interface{}{float64(60), 59.94, float64(30)}) {
		t.Errorf("size %v", size)
	}
	if _, ok := size["sizeRange"]; ok {
		t.Error("sizeRange without a range")
	}
	controls, _ := data["controls"].([]interface{})
	if len(controls) != 2 {
		t.Fatalf("controls %v", controls)
	}
	menu, _ := controls[1].(map[string]interface{})
	if menu["key"] != "power_line_frequency" || menu["type"] != "menu" || menu["value"] != float64(2) {
		t.Errorf("menu control %v", menu)
	}
	if !reflect.DeepEqual(menu["menu"], []interface{}{
		map[string]interface{}{"value": float64(0), "name": "Disabled"},
		map[string]interface{}{"value": float64(1), "name": "50 Hz"},
		map[string]interface{}{"value": float64(2), "name": "60 Hz"},
	}) {
		t.Errorf("menu %v", menu["menu"])
	}
	// no flag is needed, and no command to the card is sent
	if len(f.calls) != 0 || f.infoCalls != 1 {
		t.Errorf("card calls %v, node reads %d", f.calls, f.infoCalls)
	}
}

func TestUiCaptureVideoRefusesUnknownDevices(t *testing.T) {
	f := withFakeVideo(t)
	for _, target := range []string{
		"/api/ui/capture/video", "/api/ui/capture/video?deviceId=", "/api/ui/capture/video?deviceId=NOSUCH",
		"/api/ui/capture/video?deviceId=../etc", "/api/ui/capture/video?deviceId=CAP-1%00", "/api/ui/capture/video?DeviceId=CAP-1",
		"/api/ui/capture/video?id=CAP-1", "/api/ui/capture/video?deviceId=CAP%201",
	} {
		out, code := captureGet(getUiCaptureVideo, target)
		if code != http.StatusOK || out["status"] != float64(0) || out["message"] == "" || out["data"] != nil {
			t.Errorf("%s: %d %v", target, code, out)
		}
	}
	if f.infoCalls != 0 {
		t.Fatal("a refused request reached the video node")
	}
}

// the driver of a card that has no video side (an older build, a fake) is answered, not crashed on
func TestUiCaptureVideoWithoutVideoSide(t *testing.T) {
	withFakeCapture(t, gc553g2.ResultOK) // the plain fake has no video methods
	out, _ := captureGet(getUiCaptureVideo, "/api/ui/capture/video?deviceId=CAP-1")
	if out["status"] != float64(0) || out["message"] == "" {
		t.Fatalf("%v", out)
	}
	out = capturePost(setUiCaptureControl, `{"deviceId":"CAP-1","control":"brightness","value":1}`)
	if out["status"] != float64(0) || out["message"] == "" {
		t.Fatalf("%v", out)
	}
}

func TestUiCaptureVideoFailures(t *testing.T) {
	f := withFakeVideo(t)
	for _, c := range []struct {
		err     error
		reason  string
		node    string
		message string // exact, or a part when it ends with "*"
	}{
		{&gc553g2.VideoError{Reason: gc553g2.VideoPermission, Node: "/dev/video0", Err: syscall.EACCES}, "permission", "/dev/video0", "EverHub may not open /dev/video0 (group video)"},
		{&gc553g2.VideoError{Reason: gc553g2.VideoNoNode}, "noNode", "", "The card has no video node right now*"},
		{&gc553g2.VideoError{Reason: gc553g2.VideoNoCard}, "noCard", "", "The capture card is not on the USB bus"},
		{&gc553g2.VideoError{Reason: gc553g2.VideoGone, Node: "/dev/video0"}, "gone", "/dev/video0", "*disappeared*"},
		{&gc553g2.VideoError{Reason: gc553g2.VideoBusy, Node: "/dev/video0"}, "busy", "/dev/video0", "*busy*"},
		{&gc553g2.VideoError{Reason: gc553g2.VideoStopped}, "stopped", "", "The device is stopped"},
		{&gc553g2.VideoError{Reason: gc553g2.VideoUnavailable}, "unavailable", "", "Video access is not set up for this device"},
		{&gc553g2.VideoError{Reason: gc553g2.VideoFailed, Msg: "open", Err: syscall.EMFILE, Node: "/dev/video0"}, "failed", "/dev/video0", "Video request failed (open)*"},
		// an error that is not a *VideoError at all
		{errors.New("something else"), "failed", "", "Video request failed*something else*"},
		// wrapped errors are found
		{errors.Join(errors.New("context"), &gc553g2.VideoError{Reason: gc553g2.VideoBusy}), "busy", "", "*busy*"},
	} {
		f.infoErr, f.setErr = c.err, c.err
		for name, out := range map[string]map[string]interface{}{
			"video":   mustGet(captureGet(getUiCaptureVideo, "/api/ui/capture/video?deviceId=CAP-1")),
			"control": capturePost(setUiCaptureControl, `{"deviceId":"CAP-1","control":"brightness","value":1}`),
		} {
			if out["status"] != float64(0) || out["code"] != float64(200) {
				t.Errorf("%s %v: %v", name, c.err, out)
				continue
			}
			message, _ := out["message"].(string)
			if strings.HasSuffix(c.message, "*") || strings.HasPrefix(c.message, "*") {
				for _, part := range strings.Split(c.message, "*") {
					if !strings.Contains(message, part) {
						t.Errorf("%s: message %q, want it to contain %q", name, message, part)
					}
				}
			} else if message != c.message {
				t.Errorf("%s: message %q, want %q", name, message, c.message)
			}
			data, _ := out["data"].(map[string]interface{})
			if data["reason"] != c.reason {
				t.Errorf("%s: reason %v, want %s", name, data["reason"], c.reason)
			}
			if c.node != "" && data["node"] != c.node {
				t.Errorf("%s: node %v, want %s", name, data["node"], c.node)
			}
			if c.node == "" {
				if _, ok := data["node"]; ok {
					t.Errorf("%s: node in the data without one: %v", name, data)
				}
			}
		}
	}
	// a value or control the driver does not take is the same as an invalid request
	f.setErr = &gc553g2.VideoError{Reason: gc553g2.VideoInvalid, Msg: "3 is not one of the entries of this menu"}
	out := capturePost(setUiCaptureControl, `{"deviceId":"CAP-1","control":"power_line_frequency","value":3}`)
	if out["status"] != float64(0) || out["message"] != "Unable to validate request" || out["data"].(map[string]interface{})["reason"] != "invalid" {
		t.Errorf("%v", out)
	}
}

func mustGet(out map[string]interface{}, _ int) map[string]interface{} { return out }

func TestUiCaptureControlSetsAndReadsBack(t *testing.T) {
	f := withFakeVideo(t)
	f.readBack = func(key string, value int) int { return min(value, 64) } // the driver clamps
	out := capturePost(setUiCaptureControl, `{"deviceId":"CAP-1","control":"brightness","value":1000}`)
	if out["status"] != float64(1) || out["code"] != float64(200) || out["message"] != "Setting saved" {
		t.Fatalf("%v", out)
	}
	if want := map[string]interface{}{"control": "brightness", "value": float64(64)}; !reflect.DeepEqual(out["data"], want) {
		t.Fatalf("data %v, want %v", out["data"], want)
	}
	if !reflect.DeepEqual(f.setKeys, []string{"brightness"}) || !reflect.DeepEqual(f.setValues, []int{1000}) {
		t.Errorf("driver calls %v %v", f.setKeys, f.setValues)
	}
	// every key of the allow-list gets through, negative values too, and nothing needs a flag
	for _, key := range gc553g2.VideoControlKeys() {
		out = capturePost(setUiCaptureControl, `{"deviceId":"CAP-1","control":"`+key+`","value":-5}`)
		if out["status"] != float64(1) {
			t.Errorf("%s: %v", key, out)
		}
	}
	for _, v := range []string{"0", "-2147483648", "2147483647"} {
		if out = capturePost(setUiCaptureControl, `{"deviceId":"CAP-1","control":"hue","value":`+v+`}`); out["status"] != float64(1) {
			t.Errorf("value %s: %v", v, out)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("a command to the card was sent: %v", f.calls)
	}
}

func TestUiCaptureControlRefuses(t *testing.T) {
	f := withFakeVideo(t)
	pad := strings.Repeat("a", uiCaptureMaxBytes)
	for _, body := range []string{
		`not json`, ``, `[]`, `null`, `{}`, `"x"`,
		// the control: missing, unknown, not on the allow-list, not exactly written
		`{"deviceId":"CAP-1","value":1}`,
		`{"deviceId":"CAP-1","control":"","value":1}`,
		`{"deviceId":"CAP-1","control":"exposure","value":1}`,
		`{"deviceId":"CAP-1","control":"exposure_auto","value":1}`,
		`{"deviceId":"CAP-1","control":"horizontal_flip","value":1}`,
		`{"deviceId":"CAP-1","control":"Brightness","value":1}`,
		`{"deviceId":"CAP-1","control":"brightness ","value":1}`,
		`{"deviceId":"CAP-1","control":9963776,"value":1}`,
		`{"deviceId":"CAP-1","control":["brightness"],"value":1}`,
		`{"deviceId":"CAP-1","control":null,"value":1}`,
		`{"deviceId":"CAP-1","controls":"brightness","value":1}`,
		// the value: a JSON integer in the range of 32 bits
		`{"deviceId":"CAP-1","control":"brightness"}`,
		`{"deviceId":"CAP-1","control":"brightness","value":null}`,
		`{"deviceId":"CAP-1","control":"brightness","value":"5"}`,
		`{"deviceId":"CAP-1","control":"brightness","value":1.5}`,
		`{"deviceId":"CAP-1","control":"brightness","value":1.0}`,
		`{"deviceId":"CAP-1","control":"brightness","value":1e2}`,
		`{"deviceId":"CAP-1","control":"brightness","value":true}`,
		`{"deviceId":"CAP-1","control":"brightness","value":[1]}`,
		`{"deviceId":"CAP-1","control":"brightness","value":{"v":1}}`,
		`{"deviceId":"CAP-1","control":"brightness","value":2147483648}`,
		`{"deviceId":"CAP-1","control":"brightness","value":-2147483649}`,
		`{"deviceId":"CAP-1","control":"brightness","value":99999999999999999999}`,
		// the rest of the body
		`{"deviceId":"CAP-1","control":"brightness","value":1,"extra":1}`,
		`{"deviceId":"CAP-1","control":"brightness","value":1} {"x":1}`,
		`{"DeviceId":"CAP-1","control":"brightness","value":1}`,
		`{"deviceId":"CAP-1","interruptOk":true,"control":"brightness","value":1}`,
		`{"deviceId":"CAP-1","control":"brightness","value":1,"pad":"` + pad + `"}`,
		// the device
		`{"control":"brightness","value":1}`,
		`{"deviceId":"","control":"brightness","value":1}`,
		`{"deviceId":"NOSUCH","control":"brightness","value":1}`,
		`{"deviceId":"../etc","control":"brightness","value":1}`,
		`{"deviceId":7,"control":"brightness","value":1}`,
	} {
		out := capturePost(setUiCaptureControl, body)
		if out["status"] != float64(0) || out["message"] == "" {
			t.Errorf("%.100q accepted or without a message: %v", body, out)
		}
	}
	if len(f.setKeys) != 0 || len(f.calls) != 0 {
		t.Fatalf("a refused request reached the driver: %v %v", f.setKeys, f.calls)
	}
}

func TestParseCaptureControl(t *testing.T) {
	for _, key := range gc553g2.VideoControlKeys() {
		if v, ok := parseCaptureControl(&uiCaptureControlRequest{Control: key, Value: json.RawMessage(`-7`)}); !ok || v != -7 {
			t.Errorf("%s: %d %v", key, v, ok)
		}
	}
	if _, ok := parseCaptureControl(&uiCaptureControlRequest{Control: "exposure", Value: json.RawMessage(`1`)}); ok {
		t.Error("a control that is not on the allow-list")
	}
	if _, ok := parseCaptureControl(&uiCaptureControlRequest{Control: "brightness"}); ok {
		t.Error("no value")
	}
}

// the routes: methods, and that they are part of the modern UI API; neither needs a flag
func TestUiCaptureVideoRoutes(t *testing.T) {
	f := withFakeVideo(t)
	mux := http.NewServeMux()
	setModernUiCaptureRoutes(mux)
	for path, wrong := range map[string][]string{
		"/api/ui/capture/video":   {http.MethodPost, http.MethodPut, http.MethodDelete},
		"/api/ui/capture/control": {http.MethodGet, http.MethodPut, http.MethodDelete},
	} {
		for _, method := range wrong {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(method, path+"?deviceId=CAP-1", strings.NewReader(`{"deviceId":"CAP-1","control":"brightness","value":1}`)))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: %d", method, path, rec.Code)
			}
		}
	}
	if f.infoCalls != 0 || len(f.setKeys) != 0 {
		t.Fatal("a request with the wrong method reached the driver")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ui/capture/video?deviceId=CAP-1", nil))
	if rec.Code != http.StatusOK || f.infoCalls != 1 || !strings.Contains(rec.Body.String(), `"node":"/dev/video0"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ui/capture/control", strings.NewReader(`{"deviceId":"CAP-1","control":"contrast","value":9}`)))
	if rec.Code != http.StatusOK || !reflect.DeepEqual(f.setKeys, []string{"contrast"}) {
		t.Fatalf("%d %v", rec.Code, f.setKeys)
	}
	api := http.NewServeMux()
	setModernUiApiRoutes(api)
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ui/capture/video", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("setModernUiApiRoutes does not register /api/ui/capture/video: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ui/capture/control", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("setModernUiApiRoutes does not register /api/ui/capture/control: %d", rec.Code)
	}
}
