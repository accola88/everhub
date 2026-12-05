package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type autostartAnswer struct {
	Code    int    `json:"code"`
	Status  int    `json:"status"`
	Message string `json:"message"`
	Data    *struct {
		Enabled *bool   `json:"enabled"`
		Helper  *string `json:"helper"`
		User    *bool   `json:"user"`
	} `json:"data"`
}

// autostartSetup runs the handlers in a temporary working directory (the flag file is relative to it) with a fake
// answer of systemd, and gives the helper state the test wants
func autostartSetup(t *testing.T, helper string) (*http.ServeMux, string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	old := uiAutostartHelperState
	uiAutostartHelperState = func(unit string) string {
		if unit != "everhub-autostart.service" {
			t.Errorf("asked for %q, want everhub-autostart.service", unit)
		}
		return helper
	}
	oldUser := uiAutostartUserMode
	uiAutostartUserMode = func() bool { return false }
	t.Cleanup(func() { uiAutostartHelperState = old; uiAutostartUserMode = oldUser })
	mux := http.NewServeMux()
	setModernUiAutostartRoutes(mux)
	return mux, filepath.Join(dir, "autostart-off")
}

func autostartCall(t *testing.T, mux *http.ServeMux, method, body string) (*httptest.ResponseRecorder, autostartAnswer) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/ui/autostart", strings.NewReader(body)))
	var a autostartAnswer
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatalf("not JSON: %v: %s", err, rec.Body.String())
		}
	}
	return rec, a
}

func requireState(t *testing.T, a autostartAnswer, enabled bool, helper string) {
	t.Helper()
	if a.Status != 1 || a.Data == nil || a.Data.Enabled == nil || a.Data.Helper == nil {
		t.Fatalf("incomplete answer: %+v", a)
	}
	if *a.Data.Enabled != enabled || *a.Data.Helper != helper {
		t.Fatalf("enabled=%v helper=%q, want enabled=%v helper=%q", *a.Data.Enabled, *a.Data.Helper, enabled, helper)
	}
}

func TestUiAutostartGetFollowsTheFlagFile(t *testing.T) {
	mux, flag := autostartSetup(t, "enabled")
	_, a := autostartCall(t, mux, http.MethodGet, "")
	requireState(t, a, true, "enabled")

	if err := os.WriteFile(flag, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, a = autostartCall(t, mux, http.MethodGet, "")
	requireState(t, a, false, "enabled")
}

func TestUiAutostartHelperStateIsPassedOn(t *testing.T) {
	for _, helper := range []string{"disabled", "not-found", "unknown"} {
		mux, _ := autostartSetup(t, helper)
		_, a := autostartCall(t, mux, http.MethodGet, "")
		requireState(t, a, true, helper)
	}
}

func TestUiAutostartPostCreatesAndRemovesTheFlag(t *testing.T) {
	mux, flag := autostartSetup(t, "enabled")

	// off: the file appears, the answer already says so
	_, a := autostartCall(t, mux, http.MethodPost, `{"enabled":false}`)
	requireState(t, a, false, "enabled")
	if _, err := os.Stat(flag); err != nil {
		t.Fatalf("flag file not created: %v", err)
	}
	// off again: nothing breaks
	_, a = autostartCall(t, mux, http.MethodPost, `{"enabled":false}`)
	requireState(t, a, false, "enabled")
	_, a = autostartCall(t, mux, http.MethodGet, "")
	requireState(t, a, false, "enabled")

	// on: the file is gone
	_, a = autostartCall(t, mux, http.MethodPost, `{"enabled":true}`)
	requireState(t, a, true, "enabled")
	if _, err := os.Stat(flag); !os.IsNotExist(err) {
		t.Fatalf("flag file still there: %v", err)
	}
	// on again, without a file: not an error
	_, a = autostartCall(t, mux, http.MethodPost, `{"enabled":true}`)
	requireState(t, a, true, "enabled")
}

func TestUiAutostartPostOnlyTouchesTheFlagFile(t *testing.T) {
	mux, flag := autostartSetup(t, "enabled")
	autostartCall(t, mux, http.MethodPost, `{"enabled":false}`)
	entries, err := os.ReadDir(filepath.Dir(flag))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "autostart-off" {
		t.Fatalf("the working directory holds %v, want only autostart-off", entries)
	}
	raw, _ := os.ReadFile(flag)
	if !strings.Contains(string(raw), "EverHub") {
		t.Fatalf("the flag file does not say what it is: %q", raw)
	}
}

func TestUiAutostartPostRejectsWhatIsNotAnAnswer(t *testing.T) {
	for _, body := range []string{"", "not json", `{}`, `{"enabled":null}`, `{"enabled":"yes"}`, `{"enabled":1}`, `[true]`,
		`{"enabled":false,"x":"` + strings.Repeat("a", uiAutostartMaxBytes) + `"}`} {
		mux, flag := autostartSetup(t, "enabled")
		_, a := autostartCall(t, mux, http.MethodPost, body)
		if a.Status != 0 || a.Message == "" {
			t.Errorf("body %.40q: status %d message %q, want status 0 with a message", body, a.Status, a.Message)
		}
		if _, err := os.Stat(flag); !os.IsNotExist(err) {
			t.Errorf("body %.40q created the flag file", body)
		}
	}
}

func TestUiAutostartOtherMethodsAreRefused(t *testing.T) {
	mux, flag := autostartSetup(t, "enabled")
	for _, m := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch} {
		rec, _ := autostartCall(t, mux, m, `{"enabled":false}`)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status %d, want 405", m, rec.Code)
		}
	}
	if _, err := os.Stat(flag); !os.IsNotExist(err) {
		t.Errorf("a refused method created the flag file")
	}
}

// a flag path that cannot be written or removed gives status 0 with a message, never a success
func TestUiAutostartWriteFailureIsReported(t *testing.T) {
	mux, flag := autostartSetup(t, "enabled")
	if err := os.MkdirAll(filepath.Join(flag, "inside"), 0o755); err != nil { // a directory with content in the place of the file
		t.Fatal(err)
	}
	for _, body := range []string{`{"enabled":false}`, `{"enabled":true}`} {
		_, a := autostartCall(t, mux, http.MethodPost, body)
		if a.Status != 0 || a.Message == "" || a.Data != nil {
			t.Errorf("%s: %+v, want status 0 with a message and no data", body, a)
		}
	}
}

// the question to systemd: the output counts whatever the exit code is, anything odd is "unknown"
func TestSystemctlIsEnabled(t *testing.T) {
	fake := func(t *testing.T, script string) {
		t.Helper()
		dir := t.TempDir()
		if script != "" {
			if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	oldTimeout := uiAutostartTimeout
	uiAutostartTimeout = 300 * time.Millisecond
	t.Cleanup(func() { uiAutostartTimeout = oldTimeout })

	cases := []struct{ name, script, want string }{
		{"enabled", `echo enabled`, "enabled"},
		{"disabled (exit 1)", `echo disabled; exit 1`, "disabled"},
		{"not-found (exit 4)", `echo not-found; exit 4`, "not-found"},
		{"first line only", `printf 'enabled\nsomething\n'`, "enabled"},
		{"arguments", `[ "$1 $2" = "is-enabled everhub-autostart.service" ] && echo enabled || echo bad`, "enabled"},
		{"unexpected word", `echo "Failed to connect to bus"; exit 1`, "unknown"},
		{"empty answer", `exit 1`, "unknown"},
		{"never answers", `exec sleep 5`, "unknown"},
		{"keeps the output open after the kill", `sleep 5 & wait`, "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake(t, c.script)
			start := time.Now()
			if got := systemctlIsEnabled("everhub-autostart.service", false); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if time.Since(start) > 2*time.Second {
				t.Errorf("took %v, the timeout does not hold", time.Since(start))
			}
		})
	}
	// the user service of packaging/linux asks its own systemd instance
	t.Run("user service", func(t *testing.T) {
		fake(t, `[ "$1 $2 $3" = "--user is-enabled everhub-autostart.service" ] && echo enabled || echo bad`)
		if got := systemctlIsEnabled("everhub-autostart.service", true); got != "enabled" {
			t.Errorf("got %q, want enabled", got)
		}
	})
	t.Run("no systemctl", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if got := systemctlIsEnabled("everhub-autostart.service", false); got != "unknown" {
			t.Errorf("got %q, want unknown", got)
		}
	})
}

// registered with the other endpoints of the modern UI
func TestUiAutostartIsRegisteredWithTheApiRoutes(t *testing.T) {
	mux := http.NewServeMux()
	setModernUiApiRoutes(mux)
	_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/api/ui/autostart", nil))
	if pattern != "/api/ui/autostart" {
		t.Fatalf("/api/ui/autostart is served by %q", pattern)
	}
}

// "user" tells the UI which commands to name: systemctl --user for the user service, sudo systemctl for the package
func TestUiAutostartTellsTheKindOfService(t *testing.T) {
	for _, user := range []bool{false, true} {
		mux, _ := autostartSetup(t, "enabled")
		uiAutostartUserMode = func() bool { return user }
		_, a := autostartCall(t, mux, http.MethodGet, "")
		requireState(t, a, true, "enabled")
		if a.Data.User == nil || *a.Data.User != user {
			t.Errorf("user = %v, want %v", a.Data.User, user)
		}
	}
}
