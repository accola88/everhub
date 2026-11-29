package server

import (
	"OpenLinkHub/src/config"
	"net/http"
	"net/http/httptest"
	"testing"
)

// the modern UI's files are revalidated on every load (an update reaches the browser at once); the rest of /static is
// served as upstream does
func TestModernUiFilesAreNotKeptStale(t *testing.T) {
	if !config.GetConfig().Frontend {
		t.Skip("web frontend is not enabled in the test configuration")
	}
	t.Chdir("../..")
	h := setRoutes()
	for target, want := range map[string]string{
		"/static/ui/app.css":                  "no-cache",
		"/static/ui/js/app.js":                "no-cache",
		"/static/ui/js/pages/omega-sticks.js": "no-cache",
		"/static/css/themes/default.css":      "",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", target, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Errorf("GET %s: Cache-Control %q, want %q", target, got, want)
		}
	}
	// a second request with the date the file has: 304 without a body
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/ui/app.css", nil))
	req := httptest.NewRequest(http.MethodGet, "/static/ui/app.css", nil)
	req.Header.Set("If-Modified-Since", rec.Header().Get("Last-Modified"))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusNotModified || rec2.Body.Len() != 0 {
		t.Errorf("revalidation: %d with %d bytes, want 304 without a body", rec2.Code, rec2.Body.Len())
	}
}
