package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// the LCD module list carries serial, product and the AIO flag only (no HID handle)
func TestGetUiLcdDevices(t *testing.T) {
	old := uiLcdModules
	defer func() { uiLcdModules = old }()
	uiLcdModules = func() []uiLcdModule {
		return []uiLcdModule{{Serial: "XD5A", Product: "iCUE LINK XD5 LCD"}, {Serial: "AIO1", Product: "AIO LCD", AIO: true}}
	}
	rec := httptest.NewRecorder()
	getUiLcdDevices(rec, httptest.NewRequest(http.MethodGet, "/api/ui/lcd/devices", nil))
	var out struct {
		Status int                      `json:"status"`
		Data   []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Status != 1 || len(out.Data) != 2 {
		t.Fatalf("answer %s (%v)", rec.Body.String(), err)
	}
	if out.Data[0]["serial"] != "XD5A" || out.Data[0]["aio"] != false || out.Data[1]["aio"] != true || len(out.Data[0]) != 3 {
		t.Fatalf("fields %v", out.Data)
	}
}
