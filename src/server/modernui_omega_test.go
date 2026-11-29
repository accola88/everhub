package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// requests the endpoint must refuse without touching any device
func TestUiOmegaLightingRefuses(t *testing.T) {
	cases := []string{
		`not json`,
		`{"deviceId":"","profile":0,"effect":{"Type":1}}`,
		`{"deviceId":"../etc","profile":0,"effect":{"Type":1}}`,
		`{"deviceId":"NOSUCHDEVICE","profile":0,"effect":{"Type":1,"Color":{"Red":255},"Leds":[0,1]}}`,
		`{"deviceId":"X","profile":0,"effect":` + strings.Repeat(" ", 5000) + `{}}`,
	}
	for _, body := range cases {
		rec := httptest.NewRecorder()
		setUiOmegaLighting(rec, httptest.NewRequest(http.MethodPost, "/api/ui/omega/lighting", strings.NewReader(body)))
		out := map[string]interface{}{}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%q: no JSON answer: %v", body[:min(len(body), 40)], err)
		}
		if out["status"] != float64(0) {
			t.Fatalf("%q: accepted: %v", body[:min(len(body), 40)], out)
		}
	}
	for _, body := range []string{`x`, `{"deviceId":"NOSUCHDEVICE","profile":1,"button":24,"assignment":{"Type":1,"Target":8}}`, `{"deviceId":"a b"}`} {
		rec := httptest.NewRecorder()
		setUiOmegaRemap(rec, httptest.NewRequest(http.MethodPost, "/api/ui/omega/remap", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("%q: accepted: %s", body, rec.Body.String())
		}
	}
	for _, body := range []string{`x`, `{"deviceId":"NOSUCHDEVICE","action":"start","step":0}`, `{"deviceId":"a/b","action":"history"}`} {
		rec := httptest.NewRecorder()
		setUiOmegaCalibration(rec, httptest.NewRequest(http.MethodPost, "/api/ui/omega/calibration", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("%q: accepted: %s", body, rec.Body.String())
		}
	}
	for _, body := range []string{`x`, `{"deviceId":"NOSUCHDEVICE","setting":"socd","value":1}`, `{"deviceId":"NOSUCHDEVICE","setting":"socd"}`, `{"deviceId":"a/b","setting":"socd","value":1}`} {
		rec := httptest.NewRecorder()
		setUiOmegaSetting(rec, httptest.NewRequest(http.MethodPost, "/api/ui/omega/setting", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("%q: accepted: %s", body, rec.Body.String())
		}
	}
	for _, body := range []string{`x`, `{"deviceId":"NOSUCHDEVICE"}`, `{"deviceId":"a/b"}`, `{"deviceId":""}`} {
		rec := httptest.NewRecorder()
		setUiOmegaLive(rec, httptest.NewRequest(http.MethodPost, "/api/ui/omega/live", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("%q: accepted: %s", body, rec.Body.String())
		}
	}
	for _, body := range []string{`x`, `{"deviceId":"NOSUCHDEVICE","profile":1}`, `{"deviceId":"a/b","profile":1}`} {
		rec := httptest.NewRecorder()
		setUiOmegaProfile(rec, httptest.NewRequest(http.MethodPost, "/api/ui/omega/profile", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("%q: accepted: %s", body, rec.Body.String())
		}
	}
}
