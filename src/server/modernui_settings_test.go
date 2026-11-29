package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUiSettingsReadOnly(t *testing.T) {
	mux := http.NewServeMux()
	setModernUiSettingsRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ui/settings", nil))
	var r struct {
		Status int `json:"status"`
		Data   struct {
			Scheduler *struct {
				RGBControl bool   `json:"rgbControl"`
				RGBOff     string `json:"rgbOff"`
			} `json:"scheduler"`
			Displays   []any    `json:"displays"`
			Languages  []any    `json:"languages"`
			RGBModes   []string `json:"rgbModes"`
			AppMonitor *bool    `json:"appMonitor"`
			Audio      *struct {
				Available bool  `json:"available"`
				Sinks     []any `json:"sinks"`
			} `json:"audio"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("not JSON: %v: %s", err, rec.Body.String())
	}
	if r.Status != 1 || r.Data.Scheduler == nil || r.Data.Audio == nil || r.Data.Displays == nil || r.Data.Languages == nil || r.Data.Audio.Sinks == nil {
		t.Fatalf("incomplete answer: %s", rec.Body.String())
	}
	if r.Data.AppMonitor == nil {
		t.Fatalf("appMonitor missing: %s", rec.Body.String())
	}
	if len(r.Data.RGBModes) == 0 {
		t.Fatalf("no RGB modes: %s", rec.Body.String())
	}

	// read only: other methods are not served
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ui/settings", nil))
	if rec.Code == http.StatusOK && rec.Body.Len() > 0 {
		var p struct {
			Status int `json:"status"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &p) == nil && p.Status == 1 {
			t.Fatalf("POST must not be answered like GET: %s", rec.Body.String())
		}
	}
}
