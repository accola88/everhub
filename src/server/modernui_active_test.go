package server

import (
	"OpenLinkHub/src/common"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A request under /api/ui/ marks the UI as active, anything else does not. The 30 s rule itself is tested with a clock
// in src/common; here a short window and real time show the same thing.
func TestUiRequestsMarkTheUiActive(t *testing.T) {
	served := 0
	h := trackUiActivity(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		served++
		w.WriteHeader(http.StatusNoContent)
	}))
	get := func(target string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s: %d, the request did not reach the route", target, rec.Code)
		}
	}
	const window = 100 * time.Millisecond
	quiet := func() {
		t.Helper()
		time.Sleep(2 * window) // whatever marked before is out of the window
		if common.UiActive(window) {
			t.Fatal("active without a request of the UI")
		}
	}

	quiet()
	for _, target := range []string{
		"/api/cpuTemp", "/api/devices/", "/api/ui", "/api/uix/devices", "/ui/", "/static/ui/app.js", "/api/mouse/dpi", "/api/",
	} {
		get(target)
		if common.UiActive(window) {
			t.Fatalf("%s marked the UI as active", target)
		}
	}
	for _, target := range []string{"/api/ui/devices", "/api/ui/devices?x=1", "/api/ui/sabre/setting", "/api/ui/layout"} {
		quiet()
		get(target)
		if !common.UiActive(window) {
			t.Fatalf("%s did not mark the UI as active", target)
		}
	}
	// POST too: writes of the UI count
	quiet()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ui/sabre/setting", nil))
	if !common.UiActive(window) || served != 13 {
		t.Fatalf("POST marked %v, %d requests reached the route", common.UiActive(window), served)
	}
	// and it ends: nothing for longer than the window
	time.Sleep(2 * window)
	if common.UiActive(window) {
		t.Fatal("still active long after the last request")
	}
}
