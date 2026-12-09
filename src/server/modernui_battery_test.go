package server

// License: GPL-3.0 or later

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type batteryAnswer struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Data    *struct {
		Enabled   *bool `json:"enabled"`
		Available *bool `json:"available"`
	} `json:"data"`
}

// batterySetup replaces config.json, src/battery and /dev/uhid by a record of the calls
func batterySetup(t *testing.T, enabled, available bool) (*http.ServeMux, *[]string) {
	t.Helper()
	calls := &[]string{}
	state := enabled
	oldEnabled, oldSave, oldStart, oldStop, oldAvailable := uiBatteryEnabled, uiBatterySave, uiBatteryStart, uiBatteryStop, uiBatteryAvailable
	uiBatteryEnabled = func() bool { return state }
	uiBatterySave = func(on bool) {
		state = on
		if on {
			*calls = append(*calls, "save on")
		} else {
			*calls = append(*calls, "save off")
		}
	}
	uiBatteryStart = func() { *calls = append(*calls, "start") }
	uiBatteryStop = func() { *calls = append(*calls, "stop") }
	uiBatteryAvailable = func() bool { return available }
	t.Cleanup(func() {
		uiBatteryEnabled, uiBatterySave, uiBatteryStart, uiBatteryStop, uiBatteryAvailable = oldEnabled, oldSave, oldStart, oldStop, oldAvailable
	})
	mux := http.NewServeMux()
	setModernUiBatteryRoutes(mux)
	return mux, calls
}

func batteryCall(t *testing.T, mux *http.ServeMux, method, body string) (int, batteryAnswer) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/ui/battery", strings.NewReader(body)))
	var a batteryAnswer
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatalf("not JSON: %v: %s", err, rec.Body.String())
		}
	}
	return rec.Code, a
}

func requireBattery(t *testing.T, a batteryAnswer, enabled, available bool) {
	t.Helper()
	if a.Status != 1 || a.Data == nil || a.Data.Enabled == nil || a.Data.Available == nil {
		t.Fatalf("answer %+v", a)
	}
	if *a.Data.Enabled != enabled || *a.Data.Available != available {
		t.Fatalf("enabled %v available %v, want %v %v", *a.Data.Enabled, *a.Data.Available, enabled, available)
	}
}

func TestUiBatteryState(t *testing.T) {
	for _, tc := range []struct{ enabled, available bool }{{true, true}, {true, false}, {false, true}, {false, false}} {
		mux, calls := batterySetup(t, tc.enabled, tc.available)
		code, a := batteryCall(t, mux, http.MethodGet, "")
		if code != http.StatusOK {
			t.Fatalf("GET: HTTP %d", code)
		}
		requireBattery(t, a, tc.enabled, tc.available)
		if len(*calls) != 0 {
			t.Fatalf("GET changed something: %v", *calls)
		}
	}
}

// off saves and removes the virtual devices at once, on saves and starts the list
func TestUiBatterySwitch(t *testing.T) {
	mux, calls := batterySetup(t, true, true)
	_, a := batteryCall(t, mux, http.MethodPost, `{"enabled": false}`)
	requireBattery(t, a, false, true)
	_, a = batteryCall(t, mux, http.MethodPost, `{"enabled": true}`)
	requireBattery(t, a, true, true)
	if got := strings.Join(*calls, ", "); got != "save off, stop, save on, start" {
		t.Fatalf("calls: %s", got)
	}
}

// a request without a clear value changes nothing
func TestUiBatteryRefusesUnclearRequests(t *testing.T) {
	mux, calls := batterySetup(t, true, true)
	for _, body := range []string{"", "{}", `{"enabled": "no"}`, `{"enabled": null}`, "not json", `{"enabled": false` + strings.Repeat(" ", 2000) + `}`} {
		_, a := batteryCall(t, mux, http.MethodPost, body)
		if a.Status != 0 {
			t.Fatalf("body %.30q: status %d, want 0", body, a.Status)
		}
	}
	if code, _ := batteryCall(t, mux, http.MethodDelete, ""); code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE: HTTP %d", code)
	}
	if len(*calls) != 0 {
		t.Fatalf("refused requests changed something: %v", *calls)
	}
}

// the route is part of the modern UI API
func TestUiBatteryRouteIsRegistered(t *testing.T) {
	mux := http.NewServeMux()
	setModernUiApiRoutes(mux)
	if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/api/ui/battery", nil)); pattern != "/api/ui/battery" {
		t.Fatalf("pattern %q", pattern)
	}
}
