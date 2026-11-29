package server

import (
	"OpenLinkHub/src/devices/sabrev3pro"
	"OpenLinkHub/src/inputmanager"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type sabreCallRecord struct {
	id     string
	method string
	args   []interface{}
}

// fakeSabre replaces the lookup and the call into the driver: the handler's validation runs for real, nothing else does
func fakeSabre(t *testing.T, answer uint8) *[]sabreCallRecord {
	t.Helper()
	var calls []sabreCallRecord
	oldFind, oldCall := sabreFind, sabreCall
	sabreFind = func(id string) bool { return id == "SABRE-1" }
	sabreCall = func(id, method string, args ...interface{}) (uint8, bool) {
		calls = append(calls, sabreCallRecord{id, method, args})
		return answer, true
	}
	t.Cleanup(func() { sabreFind, sabreCall = oldFind, oldCall })
	return &calls
}

func sabrePost(handler http.HandlerFunc, body string) map[string]interface{} {
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, "/api/ui/sabre/x", strings.NewReader(body)))
	out := map[string]interface{}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

// requests that must be refused before any device is looked up or called
func TestUiSabreSettingRefuses(t *testing.T) {
	calls := fakeSabre(t, sabrev3pro.ResultOK)
	dev := `"deviceId":"SABRE-1",`
	for _, body := range []string{
		`not json`, ``, `[]`, `{"deviceId":"SABRE-1"}`, `{"deviceId":"SABRE-1","key":""}`, `{"deviceId":"SABRE-1","key":"factoryReset","value":0}`,
		`{"deviceId":"SABRE-1","key":"firmwareUpdate","value":true}`, `{"deviceId":"SABRE-1","key":"liftHeight"}`, `{"deviceId":"SABRE-1","key":"liftHeight","value":null}`,
		`{"deviceId":"SABRE-1","key":"liftHeight","value":3,"extra":1}`, `{"deviceId":"SABRE-1","Key":"liftHeight","value":3}`, `{"DeviceId":"SABRE-1","key":"liftHeight","value":3}`, `{"deviceId":"SABRE-1","key":"liftHeight","value":3} {"x":1}`,
		// device
		`{"deviceId":"","key":"liftHeight","value":3}`, `{"deviceId":"../etc","key":"liftHeight","value":3}`, `{"deviceId":"a b","key":"liftHeight","value":3}`,
		`{"deviceId":"NOSUCHDEVICE","key":"liftHeight","value":3}`,
		// body size
		`{` + dev + `"key":"liftHeight","value":3,"pad":"` + strings.Repeat("a", uiSabreMaxBytes) + `"}`,
		// lift height 2..4, integers only
		`{` + dev + `"key":"liftHeight","value":1}`, `{` + dev + `"key":"liftHeight","value":5}`, `{` + dev + `"key":"liftHeight","value":3.5}`,
		`{` + dev + `"key":"liftHeight","value":"3"}`, `{` + dev + `"key":"liftHeight","value":true}`, `{` + dev + `"key":"liftHeight","value":[3]}`,
		`{` + dev + `"key":"liftHeight","value":3.0}`, `{` + dev + `"key":"liftHeight","value":3e0}`,
		// switches are booleans
		`{` + dev + `"key":"angleSnapping","value":1}`, `{` + dev + `"key":"motionSync","value":"true"}`, `{` + dev + `"key":"rippleControl","value":null}`,
		// ranges
		`{` + dev + `"key":"angleSnappingAngle","value":-1}`, `{` + dev + `"key":"angleSnappingAngle","value":91}`,
		`{` + dev + `"key":"surfacePreset","value":6}`, `{` + dev + `"key":"surfacePreset","value":-1}`,
		`{` + dev + `"key":"brightness","value":101}`, `{` + dev + `"key":"brightness","value":-10}`,
		// sleep
		`{` + dev + `"key":"sleep","value":true}`, `{` + dev + `"key":"sleep","value":{"enabled":true}}`, `{` + dev + `"key":"sleep","value":{"enabled":true,"minutes":0}}`,
		`{` + dev + `"key":"sleep","value":{"enabled":true,"minutes":1000}}`, `{` + dev + `"key":"sleep","value":{"minutes":10}}`,
		`{` + dev + `"key":"sleep","value":{"enabled":1,"minutes":10}}`, `{` + dev + `"key":"sleep","value":{"enabled":true,"minutes":10,"x":1}}`, `{` + dev + `"key":"sleep","value":{"Enabled":true,"minutes":10}}`,
		`{` + dev + `"key":"sleep","value":{"enabled":false,"minutes":1000}}`, `{` + dev + `"key":"sleep","value":{"enabled":true,"minutes":"10"}}`,
		// DPI stages
		`{` + dev + `"key":"dpiStageEnabled","value":{"stage":6,"enabled":true}}`, `{` + dev + `"key":"dpiStageEnabled","value":{"stage":-1,"enabled":true}}`,
		`{` + dev + `"key":"dpiStageEnabled","value":{"stage":1}}`, `{` + dev + `"key":"dpiStageEnabled","value":{"enabled":true}}`, `{` + dev + `"key":"dpiStageEnabled","value":1}`,
		`{` + dev + `"key":"dpiColor","value":{"stage":0,"red":256,"green":0,"blue":0}}`, `{` + dev + `"key":"dpiColor","value":{"stage":0,"red":0,"green":-1,"blue":0}}`,
		`{` + dev + `"key":"dpiColor","value":{"stage":6,"red":0,"green":0,"blue":0}}`, `{` + dev + `"key":"dpiColor","value":{"stage":0,"red":0,"green":0}}`,
		`{` + dev + `"key":"dpiColor","value":"#ff0000"}`, `{` + dev + `"key":"dpiColor","value":{"stage":0,"red":0,"green":0,"blue":0,"alpha":1}}`,
		`{` + dev + `"key":"dpiReset","value":1}`, `{` + dev + `"key":"dpiReset","value":false}`,
	} {
		out := sabrePost(setUiSabreSetting, body)
		if out["status"] != float64(0) || out["message"] == "" {
			t.Errorf("%.90q accepted or without a message: %v", body, out)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("a refused request reached the driver: %v", *calls)
	}
}

// requests that are valid reach the driver method with exactly the argument types it takes
func TestUiSabreSettingAcceptsAndDispatches(t *testing.T) {
	calls := fakeSabre(t, sabrev3pro.ResultOK)
	dev := `{"deviceId":"SABRE-1",`
	for body, want := range map[string]sabreCallRecord{
		dev + `"key":"liftHeight","value":4}`:                                        {"SABRE-1", "SetLiftHeight", []interface{}{4}},
		dev + `"key":"liftHeight","value": 2 }`:                                      {"SABRE-1", "SetLiftHeight", []interface{}{2}},
		dev + `"key":"angleSnapping","value":true}`:                                  {"SABRE-1", "SetAngleSnapping", []interface{}{true}},
		dev + `"key":"angleSnapping","value":false}`:                                 {"SABRE-1", "SetAngleSnapping", []interface{}{false}},
		dev + `"key":"angleSnappingAngle","value":0}`:                                {"SABRE-1", "SetAngleSnappingAngle", []interface{}{0}},
		dev + `"key":"angleSnappingAngle","value":90}`:                               {"SABRE-1", "SetAngleSnappingAngle", []interface{}{90}},
		dev + `"key":"surfacePreset","value":5}`:                                     {"SABRE-1", "SetSurfacePreset", []interface{}{5}},
		dev + `"key":"motionSync","value":true}`:                                     {"SABRE-1", "SetMotionSync", []interface{}{true}},
		dev + `"key":"rippleControl","value":false}`:                                 {"SABRE-1", "SetRippleControl", []interface{}{false}},
		dev + `"key":"brightness","value":50}`:                                       {"SABRE-1", "SetBrightness", []interface{}{50}},
		dev + `"key":"sleep","value":{"enabled":true,"minutes":999}}`:                {"SABRE-1", "SetSleep", []interface{}{true, 999}},
		dev + `"key":"sleep","value":{"enabled":false}}`:                             {"SABRE-1", "SetSleep", []interface{}{false, 0}},
		dev + `"key":"sleep","value":{"enabled":false,"minutes":30}}`:                {"SABRE-1", "SetSleep", []interface{}{false, 0}},
		dev + `"key":"dpiStageEnabled","value":{"stage":5,"enabled":false}}`:         {"SABRE-1", "SetDPIStageEnabled", []interface{}{5, false}},
		dev + `"key":"dpiColor","value":{"stage":2,"red":255,"green":128,"blue":0}}`: {"SABRE-1", "SetDPIColor", []interface{}{2, 255, 128, 0}},
		dev + `"key":"dpiReset"}`:                                                    {"SABRE-1", "ResetDPIDefaults", nil},
		dev + `"key":"dpiReset","value":null}`:                                       {"SABRE-1", "ResetDPIDefaults", nil},
	} {
		*calls = nil
		out := sabrePost(setUiSabreSetting, body)
		if out["status"] != float64(1) || out["message"] == "" {
			t.Errorf("%s refused: %v", body, out)
			continue
		}
		if len(*calls) != 1 || (*calls)[0].method != want.method || !reflect.DeepEqual(append([]interface{}{}, (*calls)[0].args...), append([]interface{}{}, want.args...)) {
			t.Errorf("%s: calls %v, want %v", body, *calls, want)
		}
	}
}

// devices.CallDeviceMethod calls by reflection and panics on a wrong argument count or type: every setting the endpoint
// accepts must fit the driver's method
func TestUiSabreSettingsFitTheDriverMethods(t *testing.T) {
	device := reflect.TypeOf(&sabrev3pro.Device{})
	value := map[string]string{
		"liftHeight": `3`, "angleSnapping": `true`, "angleSnappingAngle": `10`, "surfacePreset": `1`, "motionSync": `true`, "rippleControl": `true`,
		"brightness": `50`, "sleep": `{"enabled":true,"minutes":5}`, "dpiStageEnabled": `{"stage":1,"enabled":true}`,
		"dpiColor": `{"stage":1,"red":1,"green":2,"blue":3}`, "dpiReset": `null`,
	}
	for key, raw := range value {
		method, args, ok := parseSabreSetting(key, json.RawMessage(raw))
		if !ok {
			t.Fatalf("%s: %s refused", key, raw)
		}
		m, found := device.MethodByName(method)
		if !found {
			t.Fatalf("%s: Device has no method %s", key, method)
		}
		if m.Type.NumIn() != len(args)+1 || m.Type.NumOut() != 1 || m.Type.Out(0).Kind() != reflect.Uint8 {
			t.Fatalf("%s: %s has the signature %v, called with %d arguments", key, method, m.Type, len(args))
		}
		for i, a := range args {
			if reflect.TypeOf(a) != m.Type.In(i+1) {
				t.Fatalf("%s: argument %d is %T, %s takes %v", key, i, a, method, m.Type.In(i+1))
			}
		}
	}
	m, found := device.MethodByName("AssignButton")
	if !found || m.Type.NumIn() != 3 || m.Type.In(1).Kind() != reflect.Int || m.Type.In(2) != reflect.TypeOf(inputmanager.KeyAssignment{}) || m.Type.Out(0).Kind() != reflect.Uint8 {
		t.Fatalf("AssignButton: %v", m.Type)
	}
	// the factory reset has no setting key and no method
	for _, name := range []string{"FactoryReset", "ResetToFactory", "SetFactoryReset", "UpdateFirmware"} {
		if _, found := device.MethodByName(name); found {
			t.Fatalf("Device has a %s method", name)
		}
	}
}

func TestUiSabreSettingAnswersByResultCode(t *testing.T) {
	body := `{"deviceId":"SABRE-1","key":"liftHeight","value":3}`
	for code, want := range map[uint8]struct {
		status float64
		text   string
	}{
		sabrev3pro.ResultOK:             {1, "Setting saved"},
		sabrev3pro.ResultFailed:         {0, "Unable to change the setting"},
		sabrev3pro.ResultUnsupported:    {0, "does not support"},
		sabrev3pro.ResultInvalid:        {0, "not valid"},
		sabrev3pro.ResultNoRegularStage: {0, "DPI stage must stay enabled"},
		sabrev3pro.ResultNoLeftClick:    {0, "left click"},
		99:                              {0, "Unable to change the setting"},
	} {
		fakeSabre(t, code)
		out := sabrePost(setUiSabreSetting, body)
		msg, _ := out["message"].(string)
		if out["status"] != want.status || !strings.Contains(msg, want.text) {
			t.Errorf("result %d: %v, want status %v and %q", code, out, want.status, want.text)
		}
	}
	// the driver method was not found (nothing called)
	old := sabreCall
	sabreCall = func(string, string, ...interface{}) (uint8, bool) { return 0, false }
	defer func() { sabreCall = old }()
	if out := sabrePost(setUiSabreSetting, body); out["status"] != float64(0) {
		t.Fatalf("no result accepted: %v", out)
	}
}

func TestUiSabreAssignmentRefuses(t *testing.T) {
	calls := fakeSabre(t, sabrev3pro.ResultOK)
	dev := `"deviceId":"SABRE-1","keyIndex":2,`
	long := strings.Repeat("a", 901)
	for _, body := range []string{
		`x`, `{}`, `{"deviceId":"SABRE-1"}`, `{"deviceId":"NOSUCHDEVICE","keyIndex":2,"assignment":{"actionType":2}}`, `{"deviceId":"../x","keyIndex":2,"assignment":{"actionType":2}}`,
		`{"deviceId":"","keyIndex":2,"assignment":{"actionType":2}}`,
		// the button
		`{"deviceId":"SABRE-1","keyIndex":3,"assignment":{"actionType":2}}`, `{"deviceId":"SABRE-1","keyIndex":0,"assignment":{"actionType":2}}`,
		`{"deviceId":"SABRE-1","keyIndex":32,"assignment":{"actionType":2}}`, `{"deviceId":"SABRE-1","keyIndex":-1,"assignment":{"actionType":2}}`,
		`{"deviceId":"SABRE-1","assignment":{"actionType":2}}`,
		// the type
		`{` + dev + `"assignment":{"actionType":0}}`, `{` + dev + `"assignment":{"actionType":5}}`, `{` + dev + `"assignment":{"actionType":23}}`,
		`{` + dev + `"assignment":{"actionType":26}}`, `{` + dev + `"assignment":{"actionType":256}}`, `{` + dev + `"assignment":{"actionType":-1}}`,
		`{` + dev + `"assignment":{"actionType":"2"}}`, `{` + dev + `"assignment":{}}`,
		// values
		`{` + dev + `"assignment":{"actionType":3}}`, `{` + dev + `"assignment":{"actionType":3,"actionCommand":70000}}`, `{` + dev + `"assignment":{"actionType":2,"actionCommand":1}}`,
		`{` + dev + `"assignment":{"actionType":24,"actionCommand":6}}`, `{` + dev + `"assignment":{"actionType":10}}`,
		// hold only for macros, text only for text
		`{` + dev + `"assignment":{"actionType":3,"actionCommand":4,"actionHold":true}}`, `{` + dev + `"assignment":{"actionType":2,"actionHold":true}}`,
		`{` + dev + `"assignment":{"actionType":3,"actionCommand":4,"text":"x"}}`, `{` + dev + `"assignment":{"actionType":25,"actionHold":true,"text":"x"}}`,
		`{` + dev + `"assignment":{"actionType":25,"actionCommand":4,"text":"x"}}`,
		// text limits
		`{` + dev + `"assignment":{"actionType":25}}`, `{` + dev + `"assignment":{"actionType":25,"text":""}}`, `{` + dev + `"assignment":{"actionType":25,"text":"` + long + `"}}`,
		`{` + dev + `"assignment":{"actionType":25,"text":"Grüße"}}`, `{` + dev + `"assignment":{"actionType":25,"text":"a\tb"}}`, `{` + dev + `"assignment":{"actionType":25,"text":"a\r\nb"}}`,
		`{` + dev + `"assignment":{"actionType":25,"text":"a\u0000b"}}`, `{` + dev + `"assignment":{"actionType":25,"text":"\u007f"}}`,
		// native function: nothing else
		`{` + dev + `"assignment":{"default":true,"actionType":2}}`, `{` + dev + `"assignment":{"default":true,"text":"x"}}`, `{` + dev + `"assignment":{"default":true,"actionHold":true}}`,
		// unknown fields
		`{` + dev + `"assignment":{"actionType":2,"onRelease":true}}`, `{` + dev + `"assignment":{"actionType":2},"profile":1}`,
		`{` + dev + `"assignment":{"actionType":25,"text":"x","pad":"` + strings.Repeat("a", uiSabreMaxBytes) + `"}}`,
	} {
		out := sabrePost(setUiSabreAssignment, body)
		if out["status"] != float64(0) || out["message"] == "" {
			t.Errorf("%.100q accepted or without a message: %v", body, out)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("a refused request reached the driver: %v", *calls)
	}
	// the text refusal has its own message
	fakeSabre(t, sabrev3pro.ResultOK)
	out := sabrePost(setUiSabreAssignment, `{`+dev+`"assignment":{"actionType":25,"text":"Grüße"}}`)
	if msg, _ := out["message"].(string); !strings.Contains(msg, "ASCII") {
		t.Fatalf("message %v", out)
	}
}

func TestUiSabreAssignmentAcceptsAndDispatches(t *testing.T) {
	calls := fakeSabre(t, sabrev3pro.ResultOK)
	longest := strings.Repeat("x", 900)
	for _, c := range []struct {
		body string
		key  int
		want inputmanager.KeyAssignment
	}{
		{`{"deviceId":"SABRE-1","keyIndex":1,"assignment":{"default":true}}`, 1, inputmanager.KeyAssignment{Default: true, ButtonIndex: 1}},
		{`{"deviceId":"SABRE-1","keyIndex":2,"assignment":{"actionType":9,"actionCommand":272}}`, 2, inputmanager.KeyAssignment{ActionType: 9, ActionCommand: 272, ButtonIndex: 2}},
		{`{"deviceId":"SABRE-1","keyIndex":4,"assignment":{"actionType":24}}`, 4, inputmanager.KeyAssignment{ActionType: 24, ButtonIndex: 4}},
		{`{"deviceId":"SABRE-1","keyIndex":8,"assignment":{"actionType":10,"actionCommand":7,"actionHold":true}}`, 8, inputmanager.KeyAssignment{ActionType: 10, ActionCommand: 7, ActionHold: true, IsMacro: true, ButtonIndex: 8}},
		{`{"deviceId":"SABRE-1","keyIndex":16,"assignment":{"actionType":10,"actionCommand":7}}`, 16, inputmanager.KeyAssignment{ActionType: 10, ActionCommand: 7, IsMacro: true, ButtonIndex: 16}},
		{`{"deviceId":"SABRE-1","keyIndex":16,"assignment":{"actionType":25,"text":"Hi!\nBye \"quoted\" \\ end"}}`, 16, inputmanager.KeyAssignment{ActionType: 25, DeviceId: "Hi!\nBye \"quoted\" \\ end", ButtonIndex: 16}},
		{`{"deviceId":"SABRE-1","keyIndex":16,"assignment":{"actionType":25,"text":"` + longest + `"}}`, 16, inputmanager.KeyAssignment{ActionType: 25, DeviceId: longest, ButtonIndex: 16}},
		{`{"deviceId":"SABRE-1","keyIndex":2,"assignment":{"actionType":8}}`, 2, inputmanager.KeyAssignment{ActionType: 8, ButtonIndex: 2}},
	} {
		*calls = nil
		out := sabrePost(setUiSabreAssignment, c.body)
		if out["status"] != float64(1) || out["message"] == "" {
			t.Errorf("%.100s refused: %v", c.body, out)
			continue
		}
		if len(*calls) != 1 || (*calls)[0].method != "AssignButton" || len((*calls)[0].args) != 2 || (*calls)[0].args[0] != c.key || !reflect.DeepEqual((*calls)[0].args[1], c.want) {
			t.Errorf("%.100s: calls %+v, want key %d and %+v", c.body, *calls, c.key, c.want)
		}
	}
}

func TestUiSabreAssignmentAnswersByResultCode(t *testing.T) {
	body := `{"deviceId":"SABRE-1","keyIndex":1,"assignment":{"actionType":2}}`
	for code, text := range map[uint8]string{
		sabrev3pro.ResultNoLeftClick: "left click",
		sabrev3pro.ResultInvalidText: "ASCII",
		sabrev3pro.ResultFailed:      "Unable to save the button assignment",
		sabrev3pro.ResultInvalid:     "not valid",
		sabrev3pro.ResultUnsupported: "does not support",
		sabrev3pro.ResultOK:          "saved",
	} {
		fakeSabre(t, code)
		out := sabrePost(setUiSabreAssignment, body)
		msg, _ := out["message"].(string)
		wantStatus := float64(0)
		if code == sabrev3pro.ResultOK {
			wantStatus = 1
		}
		if out["status"] != wantStatus || !strings.Contains(msg, text) {
			t.Errorf("result %d: %v, want status %v and %q", code, out, wantStatus, text)
		}
	}
}

// the real lookup refuses ids that are not a device of this driver and ids with other characters
func TestUiSabreRealLookupRefuses(t *testing.T) {
	for _, id := range []string{"", "../etc", "a b", "NOSUCHDEVICE", "x/y"} {
		if sabreFind(id) {
			t.Errorf("sabreFind(%q) = true", id)
		}
	}
	for _, body := range []string{`{"deviceId":"NOSUCHDEVICE","key":"liftHeight","value":3}`, `{"deviceId":"a/b","key":"dpiReset"}`} {
		if out := sabrePost(setUiSabreSetting, body); out["status"] != float64(0) {
			t.Errorf("%s accepted: %v", body, out)
		}
	}
	if out := sabrePost(setUiSabreAssignment, `{"deviceId":"NOSUCHDEVICE","keyIndex":2,"assignment":{"actionType":2}}`); out["status"] != float64(0) {
		t.Errorf("assignment for no device accepted: %v", out)
	}
}
