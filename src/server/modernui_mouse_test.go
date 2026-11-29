package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// requests the endpoint must refuse without touching any device
func TestMouseActiveDpiRefuses(t *testing.T) {
	for _, body := range []string{`x`, `{"deviceId":"","stage":1}`, `{"deviceId":"../etc","stage":1}`, `{"deviceId":"NOSUCHDEVICE","stage":1}`,
		`{"deviceId":"X","stage":1,"pad":"` + strings.Repeat("a", 5000) + `"}`} {
		rec := httptest.NewRecorder()
		setMouseActiveDpi(rec, httptest.NewRequest(http.MethodPost, "/api/mouse/activeDpi", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("%q: accepted: %s", body[:min(len(body), 40)], rec.Body.String())
		}
	}
}
