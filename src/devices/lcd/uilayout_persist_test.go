package lcd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func readLayoutFile(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(uiLayoutsPath)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]json.RawMessage)
	if err = json.Unmarshal(data, &out); err != nil {
		t.Fatalf("the layout file is not valid JSON: %v: %s", err, data)
	}
	return out
}

func backupsOf(t *testing.T) []string {
	t.Helper()
	matches, err := filepath.Glob(uiLayoutsPath + ".*.bak")
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

// A layout file that cannot be parsed is the only copy of the layouts: it is moved aside, not overwritten
func TestDamagedLayoutFileIsSetAsideNotOverwritten(t *testing.T) {
	setupUiTest(t)
	damaged := []byte(`{"SERIAL9:0": {"image": "testphoto", "zoom": 1.5, `) // cut off, as after a crash or a bad edit
	if err := os.WriteFile(uiLayoutsPath, damaged, 0644); err != nil {
		t.Fatal(err)
	}

	// Reading works, there is just nothing to read, and reading does not touch the file
	if _, ok := GetUiLayout("SERIAL1", 0); ok {
		t.Fatal("a layout out of nowhere")
	}
	if got, _ := os.ReadFile(uiLayoutsPath); string(got) != string(damaged) {
		t.Fatal("reading must not change the file")
	}
	// Deleting something that is not there does not write either
	if err := DeleteUiLayout("SERIAL1", 0); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(uiLayoutsPath); string(got) != string(damaged) {
		t.Fatal("a delete of nothing must not change the file")
	}

	// The user keeps working: the save succeeds and the old file is kept
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatalf("saving must work: %v", err)
	}
	backups := backupsOf(t)
	if len(backups) != 1 {
		t.Fatalf("expected one backup, got %v", backups)
	}
	if got, _ := os.ReadFile(backups[0]); string(got) != string(damaged) {
		t.Fatal("the backup must hold the damaged file as it was")
	}
	if file := readLayoutFile(t); len(file) != 1 || file["SERIAL1:0"] == nil {
		t.Fatalf("the new file must hold the new layout: %v", file)
	}

	// Only the first save moves the file, later ones write as usual
	if _, err := SetUiLayout("SERIAL1", 1, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	if len(backupsOf(t)) != 1 || len(readLayoutFile(t)) != 2 {
		t.Fatal("only the first save may move the file")
	}
}

func TestEmptyLayoutFileIsNotDamaged(t *testing.T) {
	setupUiTest(t)
	if err := os.WriteFile(uiLayoutsPath, []byte("  \n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	if len(backupsOf(t)) != 0 {
		t.Fatal("an empty file holds nothing worth a backup")
	}
}

// Entries this version does not understand (a hand edit, a layout of a newer version) stay in the file
func TestUnusableLayoutEntriesStayInTheFile(t *testing.T) {
	setupUiTest(t)
	good := `{"image":"testphoto","zoom":1.25,"offsetX":0,"offsetY":0,"background":"#112233","overlays":[]}`
	wrongType := `{"image":"testphoto","zoom":"a lot"}`
	unknownSensor := `{"image":"testphoto","zoom":1,"overlays":[{"type":"value","sensor":"fanspeed","x":0.5,"y":0.5,"size":40,"color":"#ffffff"}]}`
	content := `{"GOOD:0":` + good + `,"WRONG:0":` + wrongType + `,"NEWER:0":` + unknownSensor + `}`
	if err := os.WriteFile(uiLayoutsPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	if layout, ok := GetUiLayout("GOOD", 0); !ok || layout.Zoom != 1.25 {
		t.Fatalf("the usable layout must load: %+v %v", layout, ok)
	}
	for _, key := range []string{"WRONG", "NEWER"} {
		if _, ok := GetUiLayout(key, 0); ok {
			t.Fatalf("%s must not be used", key)
		}
	}

	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	file := readLayoutFile(t)
	if len(file) != 4 {
		t.Fatalf("expected the three old entries and the new one, got %d: %v", len(file), file)
	}
	compact := func(raw json.RawMessage) string {
		var out interface{}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(out)
		return string(data)
	}
	for key, want := range map[string]string{"WRONG:0": wrongType, "NEWER:0": unknownSensor} {
		if compact(file[key]) != compact(json.RawMessage(want)) {
			t.Fatalf("%s must be written back as it was:\n%s\n%s", key, file[key], want)
		}
	}
	if len(backupsOf(t)) != 0 {
		t.Fatal("a file that parses is not moved aside")
	}

	// The user can still replace and remove such an entry on purpose
	if _, err := SetUiLayout("WRONG", 0, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	if err := DeleteUiLayout("NEWER", 0); err != nil {
		t.Fatal(err)
	}
	file = readLayoutFile(t)
	if _, kept := file["NEWER:0"]; kept || len(file) != 3 {
		t.Fatalf("NEWER must be gone: %v", file)
	}
	if compact(file["WRONG:0"]) == compact(json.RawMessage(wrongType)) {
		t.Fatal("WRONG must be replaced")
	}
	if compact(file["GOOD:0"]) == "" {
		t.Fatal("the good entry vanished")
	}
}

// When the damaged file cannot be moved aside nothing is written: the layouts are not worth less than a save
func TestDamagedFileThatCannotBeMovedBlocksTheSave(t *testing.T) {
	setupUiTest(t)
	if os.Geteuid() == 0 {
		t.Skip("permissions do not apply to root")
	}
	damaged := []byte("not json at all")
	if err := os.WriteFile(uiLayoutsPath, damaged, 0644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(uiLayoutsPath)
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0755) })

	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err == nil {
		t.Fatal("the save must fail when the old file cannot be kept")
	}
	if got, _ := os.ReadFile(uiLayoutsPath); string(got) != string(damaged) {
		t.Fatal("the damaged file must stay as it was")
	}
	if _, ok := GetUiLayout("SERIAL1", 0); ok {
		t.Fatal("a layout that was not saved must not be in use")
	}

	// once the file can be moved the next save works
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(backupsOf(t)) != 1 {
		t.Fatal("the retry must keep the damaged file")
	}
}

func TestLayoutFileIsWrittenAtomically(t *testing.T) {
	setupUiTest(t)
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(uiLayoutsPath + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("the temporary file must be renamed away")
	}
	_ = readLayoutFile(t)
}
