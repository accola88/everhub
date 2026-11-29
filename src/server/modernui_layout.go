package server

// Package: server
// Persistent UI-only settings of the modern WebUI (tile order, fan groups, colour slots ...).
// These settings do not affect any device; they are stored in <config>/ui-layout.json so
// every browser shows the same arrangement.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/logger"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const uiLayoutMaxBytes = 256 * 1024

var (
	uiLayoutMutex sync.Mutex
	uiLayoutKey   = regexp.MustCompile(`^[a-zA-Z0-9:_-]{1,96}$`)
	// uiLayoutPath overrides the location of the settings file (tests)
	uiLayoutPath string
)

type uiLayoutRequest struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

func uiLayoutFile() string {
	if len(uiLayoutPath) > 0 {
		return uiLayoutPath
	}
	return filepath.Join(config.GetConfig().ConfigPath, "ui-layout.json")
}

// readUiLayout reads the stored settings. A file that exists but cannot be read or parsed gives an empty map and an
// error: the caller must not write that empty map back over it (see setAsideUiLayoutFile).
func readUiLayout() (map[string]json.RawMessage, error) {
	data := make(map[string]json.RawMessage)
	if !common.FileExists(uiLayoutFile()) {
		return data, nil
	}
	raw, err := os.ReadFile(uiLayoutFile())
	if err != nil {
		logger.Log(logger.Fields{"error": err}).Warn("Unable to read ui-layout.json")
		return data, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return data, nil
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		logger.Log(logger.Fields{"error": err}).Warn("Unable to parse ui-layout.json")
		return make(map[string]json.RawMessage), err
	}
	if data == nil {
		data = make(map[string]json.RawMessage)
	}
	return data, nil
}

// setAsideUiLayoutFile moves the settings file to ui-layout.json.<timestamp>.bak so that saving does not overwrite
// the only copy of settings that could not be read. The caller must not write when it fails.
func setAsideUiLayoutFile() error {
	location := uiLayoutFile()
	stamp := time.Now().Format("20060102-150405")
	target := location + "." + stamp + ".bak"
	for i := 1; ; i++ {
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			break
		}
		target = fmt.Sprintf("%s.%s-%d.bak", location, stamp, i)
	}
	if err := os.Rename(location, target); err != nil {
		return err
	}
	logger.Log(logger.Fields{"location": location, "backup": target}).Warn("Unreadable ui-layout.json moved aside")
	return nil
}

// saveUiLayout writes the settings next to the target and renames, a crash must not leave a truncated file behind
func saveUiLayout(data map[string]json.RawMessage) error {
	location := uiLayoutFile()
	temp := location + ".tmp"
	if err := common.SaveJsonData(temp, data); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, location); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

// getUiLayout returns all stored UI settings (GET /api/ui/layout). Settings that cannot be read are shown as empty,
// nothing is written.
func getUiLayout(w http.ResponseWriter, _ *http.Request) {
	uiLayoutMutex.Lock()
	data, _ := readUiLayout()
	uiLayoutMutex.Unlock()
	resp := &Response{Code: http.StatusOK, Status: 1, Data: data}
	resp.Send(w)
}

// setUiLayout stores one UI setting (POST /api/ui/layout {key, value}); value null removes it
func setUiLayout(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiLayoutMaxBytes))
	req := &uiLayoutRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil || !uiLayoutKey.MatchString(req.Key) || (len(req.Value) > 0 && !json.Valid(req.Value)) {
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToValidateRequest")}
		resp.Send(w)
		return
	}

	uiLayoutMutex.Lock()
	defer uiLayoutMutex.Unlock()
	data, err := readUiLayout()
	if err != nil {
		// A file that cannot be read must not be replaced by one that only holds this setting. Keep it as a backup
		// and carry on with empty settings, so the UI keeps working; when the backup cannot be made, refuse.
		if err = setAsideUiLayoutFile(); err != nil {
			logger.Log(logger.Fields{"error": err}).Error("Unable to keep the unreadable ui-layout.json")
			resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToSaveDashboardSettings")}
			resp.Send(w)
			return
		}
	}
	if len(req.Value) == 0 || string(req.Value) == "null" {
		delete(data, req.Key)
	} else {
		data[req.Key] = req.Value
	}
	if err = saveUiLayout(data); err != nil {
		logger.Log(logger.Fields{"error": err}).Error("Unable to save ui-layout.json")
		resp := &Response{Code: http.StatusOK, Status: 0, Message: language.GetValue("txtUnableToSaveDashboardSettings")}
		resp.Send(w)
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1}
	resp.Send(w)
}
