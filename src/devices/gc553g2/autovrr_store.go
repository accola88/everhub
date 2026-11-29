package gc553g2

// Memory of the Automatic VRR setting. The card has no command to read it, so the only thing OpenLinkHub knows is what it
// last set. That value (and when) is kept per card in database/profiles/gc553g2-<serial>.json and loaded when the device
// starts, so the page still shows it after OpenLinkHub was restarted. It is shown as what OpenLinkHub last set (Source
// "set"), never as a value read from the card, and nothing is sent to the card when it is loaded.

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/logger"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// autoVrrDir is the folder of the memory files; replaceable in tests. Empty when there is no configuration folder.
var autoVrrDir = func() string {
	base := config.GetConfig().ConfigPath
	if base == "" {
		return ""
	}
	return filepath.Join(base, "database", "profiles")
}

// storedAutoVrr is the content of the file
type storedAutoVrr struct {
	Value bool   `json:"value"`
	At    string `json:"at"` // RFC 3339, UTC
}

// autoVrrPath is the memory file of this card. The serial is the USB serial or the product id; the name is kept to
// letters, digits and dashes, so no serial can ever leave the folder. Empty when there is no folder.
func (d *Device) autoVrrPath() string {
	dir := autoVrrDir()
	if dir == "" {
		return ""
	}
	name := []rune(d.Serial)
	for i, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			name[i] = '_'
		}
	}
	return filepath.Join(dir, "gc553g2-"+string(name)+".json")
}

// loadAutoVrr reads the memory file; nil when there is none or it is not valid (a bad file is ignored, not repaired)
func (d *Device) loadAutoVrr() *AutoVrrState {
	path := d.autoVrrPath()
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var s storedAutoVrr
	if err := json.Unmarshal(data, &s); err != nil {
		logEvent("warn", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: ignoring the Automatic VRR memory file")
		return nil
	}
	if _, err := time.Parse(time.RFC3339, s.At); err != nil {
		logEvent("warn", logger.Fields{"serial": d.Serial, "at": s.At}, "GC553G2: ignoring the Automatic VRR memory file (time)")
		return nil
	}
	return &AutoVrrState{Value: s.Value, Source: "set", At: s.At}
}

// saveAutoVrr writes the memory file. A failure is logged only: the card has been set, the page keeps showing it.
func (d *Device) saveAutoVrr(s AutoVrrState) {
	path := d.autoVrrPath()
	if path == "" {
		return
	}
	data, err := json.MarshalIndent(storedAutoVrr{Value: s.Value, At: s.At}, "", "    ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0755)
	}
	if err == nil {
		err = os.WriteFile(path, data, 0644)
	}
	if err != nil {
		logEvent("warn", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: unable to save the Automatic VRR memory")
	}
}

// restoreAutoVrr puts the remembered value into the state when the device starts. Nothing was read from the card, so
// Capture only carries AutoVrr (ReadAt stays empty): the pages treat a Capture without ReadAt as not read yet.
func (d *Device) restoreAutoVrr() {
	s := d.loadAutoVrr()
	if s == nil {
		return
	}
	d.mutex.Lock()
	if d.Capture == nil {
		d.Capture = &Status{Errors: map[string]string{}, AutoVrr: s}
	}
	d.mutex.Unlock()
}
