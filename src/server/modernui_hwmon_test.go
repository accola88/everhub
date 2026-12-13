package server

// License: GPL-3.0 or later

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type hwmonAnswer struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Data    *struct {
		Enabled   *bool `json:"enabled"`
		Present   *bool `json:"present"`
		Available *bool `json:"available"`
	} `json:"data"`
}

// hwmonSetup replaces config.json, src/uhwmon and /dev/uhwmon by a record of the calls
func hwmonSetup(t *testing.T, enabled, present, access bool) (*http.ServeMux, *[]string) {
	t.Helper()
	calls := &[]string{}
	state := enabled
	oldEnabled, oldSave, oldStart, oldStop, oldPresent, oldAvailable := uiHwmonEnabled, uiHwmonSave, uiHwmonStart, uiHwmonStop, uiHwmonPresent, uiHwmonAvailable
	uiHwmonEnabled = func() bool { return state }
	uiHwmonSave = func(on bool) {
		state = on
		if on {
			*calls = append(*calls, "save on")
		} else {
			*calls = append(*calls, "save off")
		}
	}
	uiHwmonStart = func() { *calls = append(*calls, "start") }
	uiHwmonStop = func() { *calls = append(*calls, "stop") }
	uiHwmonPresent = func() bool { return present }
	uiHwmonAvailable = func() bool { return access }
	t.Cleanup(func() {
		uiHwmonEnabled, uiHwmonSave, uiHwmonStart, uiHwmonStop, uiHwmonPresent, uiHwmonAvailable = oldEnabled, oldSave, oldStart, oldStop, oldPresent, oldAvailable
	})
	mux := http.NewServeMux()
	setModernUiHwmonRoutes(mux)
	return mux, calls
}

func hwmonCall(t *testing.T, mux *http.ServeMux, method, body string) (int, hwmonAnswer) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/ui/hwmon", strings.NewReader(body)))
	var a hwmonAnswer
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatalf("not JSON: %v: %s", err, rec.Body.String())
		}
	}
	return rec.Code, a
}

func requireHwmon(t *testing.T, a hwmonAnswer, enabled, present, available bool) {
	t.Helper()
	if a.Status != 1 || a.Data == nil || a.Data.Enabled == nil || a.Data.Present == nil || a.Data.Available == nil {
		t.Fatalf("answer %+v", a)
	}
	if *a.Data.Enabled != enabled || *a.Data.Present != present || *a.Data.Available != available {
		t.Fatalf("enabled %v present %v available %v, want %v %v %v", *a.Data.Enabled, *a.Data.Present, *a.Data.Available, enabled, present, available)
	}
}

// "available" needs the node: without the module there is nothing to open, whatever access() says
func TestUiHwmonState(t *testing.T) {
	for _, tc := range []struct{ enabled, present, access, available bool }{
		{false, false, false, false}, {false, false, true, false}, {true, false, true, false},
		{false, true, false, false}, {true, true, false, false}, {false, true, true, true}, {true, true, true, true},
	} {
		mux, calls := hwmonSetup(t, tc.enabled, tc.present, tc.access)
		code, a := hwmonCall(t, mux, http.MethodGet, "")
		if code != http.StatusOK {
			t.Fatalf("GET: HTTP %d", code)
		}
		requireHwmon(t, a, tc.enabled, tc.present, tc.available)
		if len(*calls) != 0 {
			t.Fatalf("GET changed something: %v", *calls)
		}
	}
}

// on saves and starts the integration (also without the module: it retries until the module is loaded), off saves and
// removes the sensors at once
func TestUiHwmonSwitch(t *testing.T) {
	mux, calls := hwmonSetup(t, false, false, false)
	_, a := hwmonCall(t, mux, http.MethodPost, `{"enabled": true}`)
	requireHwmon(t, a, true, false, false)
	_, a = hwmonCall(t, mux, http.MethodPost, `{"enabled": false}`)
	requireHwmon(t, a, false, false, false)
	if got := strings.Join(*calls, ", "); got != "save on, start, save off, stop" {
		t.Fatalf("calls: %s", got)
	}
}

// a request without a clear value changes nothing
func TestUiHwmonRefusesUnclearRequests(t *testing.T) {
	mux, calls := hwmonSetup(t, false, true, true)
	for _, body := range []string{"", "{}", `{"enabled": "yes"}`, `{"enabled": null}`, "not json", `{"enabled": true` + strings.Repeat(" ", 2000) + `}`} {
		_, a := hwmonCall(t, mux, http.MethodPost, body)
		if a.Status != 0 {
			t.Fatalf("body %.30q: status %d, want 0", body, a.Status)
		}
	}
	if code, _ := hwmonCall(t, mux, http.MethodDelete, ""); code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE: HTTP %d", code)
	}
	if len(*calls) != 0 {
		t.Fatalf("refused requests changed something: %v", *calls)
	}
}

// the route is part of the modern UI API
func TestUiHwmonRouteIsRegistered(t *testing.T) {
	mux := http.NewServeMux()
	setModernUiApiRoutes(mux)
	if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/api/ui/hwmon", nil)); pattern != "/api/ui/hwmon" {
		t.Fatalf("pattern %q", pattern)
	}
}
