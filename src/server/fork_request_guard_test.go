package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// guarded sends one request through refuseForeignRequests and reports whether it reached the routes behind it
func guarded(t *testing.T, method, target, host string, headers map[string]string, body string) int {
	t.Helper()
	reached := false
	h := refuseForeignRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusTeapot)
	}))
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if reached != (rec.Code == http.StatusTeapot) {
		t.Fatalf("%s %s: reached=%v but code %d", method, target, reached, rec.Code)
	}
	return rec.Code
}

// what a foreign page can send without a CORS preflight is refused (the requests of the phase-1 test)
func TestForeignPageRequestsAreRefused(t *testing.T) {
	t.Setenv(allowedHostsEnv, "")
	foreign := map[string]string{
		"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "no-cors",
		"Content-Type": "text/plain;charset=UTF-8",
	}
	for _, c := range []struct{ method, target string }{
		{http.MethodPost, "/api/temperatures/new"},
		{http.MethodDelete, "/api/temperatures/delete"},
		{http.MethodPost, "/api/speed"},
		{http.MethodPost, "/api/restore"},
		{http.MethodPut, "/api/ui/layout/update"},
		{http.MethodGet, "/api/media/volumeUp"}, // an <img> pointing at a GET route with an effect
		{http.MethodGet, "/api/devices/"},
	} {
		if code := guarded(t, c.method, c.target, "127.0.0.1:27003", foreign, `{"profile":"EvilCurve"}`); code != http.StatusForbidden {
			t.Errorf("%s %s from a foreign page: %d, want 403", c.method, c.target, code)
		}
	}
	// a foreign page that sends the whole window to an API address (a navigation, not a link to a page)
	nav := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"}
	for _, target := range []string{"/api/media/play", "/api"} {
		if code := guarded(t, http.MethodGet, target, "127.0.0.1:27003", nav, ""); code != http.StatusForbidden {
			t.Errorf("foreign navigation to %s: %d, want 403", target, code)
		}
	}
	// a browser without Sec-Fetch-Site: the Origin alone decides for a change
	if code := guarded(t, http.MethodPost, "/api/speed", "127.0.0.1:27003", map[string]string{"Origin": "http://evil.example"}, "{}"); code != http.StatusForbidden {
		t.Errorf("foreign Origin without Sec-Fetch-Site: %d, want 403", code)
	}
	// a sandboxed frame or a local file sends Origin: null
	if code := guarded(t, http.MethodPost, "/api/speed", "127.0.0.1:27003", map[string]string{"Origin": "null"}, "{}"); code != http.StatusForbidden {
		t.Errorf("Origin null: %d, want 403", code)
	}
	// another program on another port of the same computer is another origin
	if code := guarded(t, http.MethodPost, "/api/speed", "127.0.0.1:27003", map[string]string{"Origin": "http://127.0.0.1:8080", "Sec-Fetch-Site": "same-site"}, "{}"); code != http.StatusForbidden {
		t.Errorf("other port on the same computer: %d, want 403", code)
	}
}

// DNS rebinding: a foreign name that points at 127.0.0.1 is not answered, also for reading
func TestForeignHostNamesAreRefused(t *testing.T) {
	t.Setenv(allowedHostsEnv, "")
	for _, host := range []string{"evil.example:27003", "evil.example", "127.0.0.1.nip.io:27003", "localhost.evil.example"} {
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			if code := guarded(t, m, "/api/devices/", host, map[string]string{"Sec-Fetch-Site": "same-origin"}, ""); code != http.StatusForbidden {
				t.Errorf("%s with Host %q: %d, want 403", m, host, code)
			}
		}
	}
}

// the own interface, programs without a browser and links to EverHub keep working
func TestOwnRequestsPass(t *testing.T) {
	t.Setenv(allowedHostsEnv, "")
	name, _ := os.Hostname()
	same := func(host string) map[string]string {
		return map[string]string{"Origin": "http://" + host, "Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "cors"}
	}
	cases := []struct {
		name, method, host string
		headers            map[string]string
	}{
		{"UI on 127.0.0.1", http.MethodPost, "127.0.0.1:27003", same("127.0.0.1:27003")},
		{"UI on localhost", http.MethodDelete, "localhost:27003", same("localhost:27003")},
		{"UI on [::1]", http.MethodPut, "[::1]:27003", same("[::1]:27003")},
		{"UI from the local network by address", http.MethodPost, "192.168.178.20:27003", same("192.168.178.20:27003")},
		{"UI by computer name", http.MethodPost, strings.ToLower(name) + ":27003", same(strings.ToLower(name) + ":27003")},
		{"UI by computer name .local", http.MethodPost, strings.ToLower(name) + ".local:27003", same(strings.ToLower(name) + ".local:27003")},
		{"curl / script / tray", http.MethodPost, "127.0.0.1:27003", nil},
		{"HTTP/1.0 without Host", http.MethodPost, "", nil},
		{"page load", http.MethodGet, "127.0.0.1:27003", map[string]string{"Sec-Fetch-Site": "none", "Sec-Fetch-Mode": "navigate"}},
		{"link from another site", http.MethodGet, "127.0.0.1:27003", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"}},
		{"old browser, same origin, no Origin", http.MethodPost, "127.0.0.1:27003", map[string]string{"Content-Type": "application/json"}},
	}
	for _, c := range cases {
		target := "/api/speed"
		if c.headers["Sec-Fetch-Mode"] == "navigate" {
			target = "/ui/" // a page; links to API addresses are refused (TestForeignPageRequestsAreRefused)
		}
		if code := guarded(t, c.method, target, c.host, c.headers, "{}"); code != http.StatusTeapot {
			t.Errorf("%s: %d, want it to pass", c.name, code)
		}
	}
}

// the backup upload of the settings page (multipart from the own page) passes
func TestOwnBackupUploadPasses(t *testing.T) {
	t.Setenv(allowedHostsEnv, "")
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("backupFile", "backup.zip")
	_, _ = fw.Write([]byte("PK"))
	_ = mw.Close()
	headers := map[string]string{"Origin": "http://127.0.0.1:27003", "Sec-Fetch-Site": "same-origin", "Content-Type": mw.FormDataContentType()}
	if code := guarded(t, http.MethodPost, "/api/restore", "127.0.0.1:27003", headers, buf.String()); code != http.StatusTeapot {
		t.Errorf("own backup upload: %d, want it to pass", code)
	}
}

// EVERHUB_ALLOWED_HOSTS: own names (reverse proxy, local DNS) pass; "*" only opens the name check, never a foreign Origin
func TestAllowedHostsSetting(t *testing.T) {
	t.Setenv(allowedHostsEnv, " Hub.Example.lan , proxy.example ")
	if code := guarded(t, http.MethodGet, "/api/devices/", "hub.example.lan:27003", nil, ""); code != http.StatusTeapot {
		t.Errorf("listed name: %d, want it to pass", code)
	}
	// a reverse proxy that sends Host 127.0.0.1 and the browser's Origin of its own name
	proxied := map[string]string{"Origin": "https://proxy.example", "Sec-Fetch-Site": "same-origin"}
	if code := guarded(t, http.MethodPost, "/api/speed", "127.0.0.1:27003", proxied, "{}"); code != http.StatusTeapot {
		t.Errorf("proxy Origin of a listed name: %d, want it to pass", code)
	}
	if code := guarded(t, http.MethodGet, "/api/devices/", "other.example:27003", nil, ""); code != http.StatusForbidden {
		t.Errorf("unlisted name: %d, want 403", code)
	}
	t.Setenv(allowedHostsEnv, "*")
	if code := guarded(t, http.MethodGet, "/api/devices/", "anything.example:27003", nil, ""); code != http.StatusTeapot {
		t.Errorf("* and any name: %d, want it to pass", code)
	}
	if code := guarded(t, http.MethodPost, "/api/speed", "127.0.0.1:27003", map[string]string{"Origin": "https://evil.example"}, "{}"); code != http.StatusForbidden {
		t.Errorf("* must not let a foreign Origin change something: %d, want 403", code)
	}
}

// the router hook: refuseForeignRequests is the outermost layer, with and without the frontend
func TestGuardIsOutermostLayer(t *testing.T) {
	t.Setenv(allowedHostsEnv, "")
	h := modernUiPagesOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	req := httptest.NewRequest(http.MethodPost, "/api/speed", strings.NewReader("{}"))
	req.Host = "127.0.0.1:27003"
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"status":0`) {
		t.Errorf("router hook: %d %q, want 403 with a JSON answer", rec.Code, rec.Body.String())
	}
}
