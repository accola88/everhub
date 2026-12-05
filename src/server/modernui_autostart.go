package server

// Package: server
// "Start with the system" of the modern UI (settings, data section).
// GET  /api/ui/autostart            -> {enabled, helper}
// POST /api/ui/autostart {enabled}  -> the same, after the change
//
// EverHub runs as the unprivileged user everhub and has no right to enable or disable systemd units. The package
// therefore enables a small unit, everhub-autostart.service (packaging/arch), which starts everhub.service at boot
// unless the file ./autostart-off exists in the working directory of the service (/var/lib/everhub, owned by everhub).
// The switch only creates or removes that file. "helper" is what `systemctl is-enabled everhub-autostart.service`
// says (enabled, disabled, not-found ... or unknown), so the UI can tell the person that the switch has no effect
// while the helper is not enabled. Nothing here changes a unit.
// The installation for other distributions (packaging/linux/install.sh) runs EverHub as a systemd user service of the
// person (uid 1000 or above) from ~/.local/share/everhub, with the same helper as a user unit: then "user" is true and
// systemd is asked with --user.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/logger"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	// uiAutostartFlag is the file that switches the start with the system off; relative to the working directory of the
	// service like the other files of the program. The unit everhub-autostart.service names the same file
	// (ConditionPathExists=!/var/lib/everhub/autostart-off).
	uiAutostartFlag = "./autostart-off"

	// uiAutostartUnit is the unit whose state is reported as "helper"
	uiAutostartUnit = "everhub-autostart.service"

	uiAutostartMaxBytes = 4096
	uiAutostartUnknown  = "unknown"

	uiAutostartFlagText = "EverHub does not start with the system while this file exists.\n" +
		"It is created and removed by the switch \"Start with the system\" in the EverHub settings.\n"
)

// uiAutostartKnownStates are the words `systemctl is-enabled` prints (systemctl(1)); anything else is "unknown"
var uiAutostartKnownStates = map[string]bool{
	"enabled": true, "enabled-runtime": true, "linked": true, "linked-runtime": true, "alias": true, "masked": true,
	"masked-runtime": true, "static": true, "indirect": true, "disabled": true, "generated": true, "transient": true,
	"bad": true, "not-found": true,
}

var (
	// uiAutostartTimeout is how long the question to systemd may take (shorter in tests)
	uiAutostartTimeout = 2 * time.Second
	uiAutostartMutex   sync.Mutex
	// uiAutostartUserMode is true for the user service of the person (a login user), false for the system user everhub
	// of the package; replaced in tests
	uiAutostartUserMode = func() bool { return os.Getuid() >= 1000 }
	// uiAutostartHelperState is replaced by a fake in tests
	uiAutostartHelperState = func(unit string) string { return systemctlIsEnabled(unit, uiAutostartUserMode()) }
)

type uiAutostartData struct {
	Enabled bool   `json:"enabled"` // the flag file is absent
	Helper  string `json:"helper"`  // is-enabled of everhub-autostart.service, "unknown" when it cannot be asked
	User    bool   `json:"user"`    // a systemd user service (systemctl --user), not the system service of the package
}

// systemctlIsEnabled asks systemd (read only, 2 seconds at most) for the state of a unit. The command prints the state
// and exits non-zero for everything but enabled, so the output counts even when the exit code is not 0; a command that
// cannot run, times out or prints something unexpected gives "unknown".
func systemctlIsEnabled(unit string, user bool) string {
	ctx, cancel := context.WithTimeout(context.Background(), uiAutostartTimeout)
	defer cancel()
	args := []string{"is-enabled", unit}
	if user {
		args = append([]string{"--user"}, args...)
	}
	cmd := exec.CommandContext(ctx, "systemctl", args...)
	cmd.WaitDelay = 200 * time.Millisecond // a child that keeps the output open must not hold the answer up
	out, err := cmd.Output()
	var exit *exec.ExitError
	if ctx.Err() != nil || (err != nil && !errors.As(err, &exit)) {
		return uiAutostartUnknown
	}
	state, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if !uiAutostartKnownStates[state] {
		return uiAutostartUnknown
	}
	return state
}

// uiAutostartFlagExists is true when the start with the system is switched off
func uiAutostartFlagExists() bool {
	_, err := os.Stat(uiAutostartFlag)
	return err == nil
}

func uiAutostartState() uiAutostartData {
	uiAutostartMutex.Lock()
	enabled := !uiAutostartFlagExists()
	uiAutostartMutex.Unlock()
	// asked outside the lock: it may take up to the timeout
	return uiAutostartData{Enabled: enabled, Helper: uiAutostartHelperState(uiAutostartUnit), User: uiAutostartUserMode()}
}

// uiAutostartSet creates (off) or removes (on) the flag file
func uiAutostartSet(enabled bool) error {
	uiAutostartMutex.Lock()
	defer uiAutostartMutex.Unlock()
	if enabled {
		if err := os.Remove(uiAutostartFlag); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(uiAutostartFlag, []byte(uiAutostartFlagText), 0o644)
}

func getUiAutostart(w http.ResponseWriter, _ *http.Request) {
	resp := &Response{Code: http.StatusOK, Status: 1, Data: uiAutostartState()}
	resp.Send(w)
}

func setUiAutostart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiAutostartMaxBytes))
	if err == nil {
		err = json.Unmarshal(body, &req)
	}
	if err != nil || req.Enabled == nil {
		message := language.GetValue("txtUnableToValidateRequest")
		if message == "" {
			message = "Unable to validate request"
		}
		resp := &Response{Code: http.StatusOK, Status: 0, Message: message}
		resp.Send(w)
		return
	}
	if err = uiAutostartSet(*req.Enabled); err != nil {
		logger.Log(logger.Fields{"error": err, "enabled": *req.Enabled}).Error("Unable to change the start with the system")
		resp := &Response{Code: http.StatusOK, Status: 0, Message: fmt.Sprintf("Unable to change the start with the system: %v", err)}
		resp.Send(w)
		return
	}
	logger.Log(logger.Fields{"enabled": *req.Enabled}).Info("Start with the system changed")
	getUiAutostart(w, r)
}

// setModernUiAutostartRoutes registers GET and POST on the same path (handleFunc takes one method per path)
func setModernUiAutostartRoutes(r *http.ServeMux) {
	r.HandleFunc("/api/ui/autostart", func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getUiAutostart(w, req)
		case http.MethodPost:
			setUiAutostart(w, req)
		default:
			http.Error(w, language.GetValue("txtMethodNotAllowed"), http.StatusMethodNotAllowed)
		}
	})
}
