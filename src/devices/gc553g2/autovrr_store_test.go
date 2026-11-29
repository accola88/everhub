package gc553g2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useAutoVrrDir points the memory files at a temporary folder for one test
func useAutoVrrDir(t *testing.T, dir string) {
	t.Helper()
	old := autoVrrDir
	autoVrrDir = func() string { return dir }
	t.Cleanup(func() { autoVrrDir = old })
}

// storeCard is a card that acknowledges Automatic VRR like the real one (vrrCard of olh_native_test.go)
func storeCard(t *testing.T) *emuCard {
	e, _ := vrrCard(t)
	return e
}

func TestAutoVrrIsRememberedAcrossARestart(t *testing.T) {
	dir := t.TempDir()
	useAutoVrrDir(t, dir)
	for _, on := range []bool{true, false} {
		e := storeCard(t)
		d, _, _, _ := testDevice(t, e)
		if code := d.SetAutoVrr(true, on); code != ResultOK {
			t.Fatalf("set %v: code %d", on, code)
		}
		set := d.Capture.AutoVrr
		if set == nil || set.Value != on || set.Source != "set" || set.At == "" {
			t.Fatalf("after the set: %+v", set)
		}
		path := filepath.Join(dir, "gc553g2-SN123.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"at": "`+set.At+`"`) {
			t.Fatalf("the file does not hold the time of the set: %s", data)
		}

		// OpenLinkHub restarts: a new device for the same card
		e2 := storeCard(t)
		c2, _, _ := testCard(t, e2)
		d2 := newDevice("SN123", c2)
		d2.restoreAutoVrr()
		got := d2.Capture
		if got == nil || got.AutoVrr == nil || *got.AutoVrr != *set {
			t.Fatalf("after the restart: %+v", got)
		}
		// nothing was read: only the remembered value is there
		if got.ReadAt != "" || got.Firmware != "" || got.Hdmi != nil || got.Audio != nil || d2.Firmware != "" {
			t.Fatalf("the restore shows more than the remembered value: %+v", got)
		}
		j := jsonOf(t, d2)["Capture"].(map[string]interface{})
		vrr := j["AutoVrr"].(map[string]interface{})
		if vrr["Value"] != on || vrr["Source"] != "set" || vrr["At"] != set.At || j["ReadAt"] != "" {
			t.Fatalf("JSON %v", j)
		}
		// restoring never talks to the card
		if e2.opens != 0 || len(e2.log) != 0 || len(e2.sent) != 0 {
			t.Fatalf("the restore talked to the card: %v", e2.log)
		}

		// the first read after the restart keeps the remembered value (the card cannot tell it)
		if code := d2.ReadStatus(true); code != ResultOK {
			t.Fatalf("read: code %d", code)
		}
		if d2.Capture.ReadAt == "" || d2.Capture.AutoVrr == nil || *d2.Capture.AutoVrr != *set {
			t.Fatalf("after the read: %+v", d2.Capture.AutoVrr)
		}
	}
}

// a new value replaces the remembered one, in the state and in the file
func TestAutoVrrMemoryFollowsTheLastSet(t *testing.T) {
	dir := t.TempDir()
	useAutoVrrDir(t, dir)
	d, _, _, _ := testDevice(t, storeCard(t))
	if d.SetAutoVrr(true, true) != ResultOK || d.SetAutoVrr(true, false) != ResultOK {
		t.Fatal("set")
	}
	c2, _, _ := testCard(t, storeCard(t))
	d2 := newDevice("SN123", c2)
	d2.restoreAutoVrr()
	if d2.Capture == nil || d2.Capture.AutoVrr == nil || d2.Capture.AutoVrr.Value {
		t.Fatalf("%+v", d2.Capture)
	}
}

// nothing is saved when the card was not set: a refused or failed command leaves no file
func TestAutoVrrMemoryIsOnlyWrittenAfterASet(t *testing.T) {
	dir := t.TempDir()
	useAutoVrrDir(t, dir)
	d, _, _, _ := testDevice(t, storeCard(t))
	if code := d.SetAutoVrr(false, true); code != ResultInterruptRequired {
		t.Fatalf("code %d", code)
	}
	e := storeCard(t)
	e.setLong(cmdFirmware, append([]byte("1.0.9.0"), 0))
	d, _, _, _ = testDevice(t, e)
	if code := d.SetAutoVrr(true, true); code != ResultFirmware {
		t.Fatalf("code %d", code)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("files %v", files)
	}
	// a read of the card does not write it either
	d, _, _, _ = testDevice(t, storeCard(t))
	if d.ReadStatus(true) != ResultOK {
		t.Fatal("read")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("files %v", files)
	}
}

func TestAutoVrrMemoryIgnoresBadFiles(t *testing.T) {
	dir := t.TempDir()
	useAutoVrrDir(t, dir)
	path := filepath.Join(dir, "gc553g2-SN123.json")
	for name, content := range map[string]string{
		"garbage":    "not json",
		"empty":      "",
		"no time":    `{"value": true}`,
		"bad time":   `{"value": true, "at": "yesterday"}`,
		"wrong type": `{"value": "yes", "at": "2026-01-02T10:00:00Z"}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		c, _, _ := testCard(t, healthyCard(t))
		d := newDevice("SN123", c)
		d.restoreAutoVrr()
		if d.Capture != nil {
			t.Errorf("%s: a bad file was taken: %+v", name, d.Capture)
		}
	}
	// no file at all
	_ = os.Remove(path)
	c, _, _ := testCard(t, healthyCard(t))
	d := newDevice("SN123", c)
	d.restoreAutoVrr()
	if d.Capture != nil {
		t.Fatalf("%+v", d.Capture)
	}
	// a valid file
	if err := os.WriteFile(path, []byte(`{"value": true, "at": "2026-01-02T10:00:00Z"}`), 0644); err != nil {
		t.Fatal(err)
	}
	d.restoreAutoVrr()
	if d.Capture == nil || d.Capture.AutoVrr == nil || !d.Capture.AutoVrr.Value || d.Capture.AutoVrr.At != "2026-01-02T10:00:00Z" {
		t.Fatalf("%+v", d.Capture)
	}
}

// every card has its own file, and no serial can leave the folder
func TestAutoVrrMemoryPathIsPerCardAndSafe(t *testing.T) {
	dir := t.TempDir()
	useAutoVrrDir(t, dir)
	a, b := newDevice("AAA-1", nil), newDevice("BBB-2", nil)
	if a.autoVrrPath() == b.autoVrrPath() || filepath.Base(a.autoVrrPath()) != "gc553g2-AAA-1.json" {
		t.Fatalf("%s %s", a.autoVrrPath(), b.autoVrrPath())
	}
	for _, serial := range []string{"../../etc/x", "a/b", `a\b`, "..", "x y\n", "ü"} {
		p := newDevice(serial, nil).autoVrrPath()
		if filepath.Dir(p) != dir || !strings.HasPrefix(filepath.Base(p), "gc553g2-") || !strings.HasSuffix(p, ".json") || strings.ContainsAny(filepath.Base(p), `/\`) {
			t.Errorf("serial %q: %s", serial, p)
		}
	}
}

// without a configuration folder nothing is saved or loaded; a folder that cannot be written does not fail the command
func TestAutoVrrMemoryFailuresDoNotFailTheCommand(t *testing.T) {
	useAutoVrrDir(t, "")
	d, _, _, _ := testDevice(t, storeCard(t))
	if d.autoVrrPath() != "" || d.SetAutoVrr(true, true) != ResultOK || d.Capture.AutoVrr == nil {
		t.Fatal("without a folder")
	}
	d.restoreAutoVrr()

	// the "folder" is a regular file
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0644); err != nil {
		t.Fatal(err)
	}
	useAutoVrrDir(t, filepath.Join(file, "sub"))
	d, _, _, _ = testDevice(t, storeCard(t))
	if d.SetAutoVrr(true, true) != ResultOK || d.Capture.AutoVrr == nil || !d.Capture.AutoVrr.Value {
		t.Fatal("unwritable folder")
	}
}

// the folder is created when it does not exist yet
func TestAutoVrrMemoryCreatesTheFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "database", "profiles")
	useAutoVrrDir(t, dir)
	d, _, _, _ := testDevice(t, storeCard(t))
	if d.SetAutoVrr(true, true) != ResultOK {
		t.Fatal("set")
	}
	if _, err := os.Stat(filepath.Join(dir, "gc553g2-SN123.json")); err != nil {
		t.Fatal(err)
	}
}
