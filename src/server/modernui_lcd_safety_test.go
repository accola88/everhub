package server

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/devices/lcd"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Fake device implementations shaped like the drivers: the image selection changes through
// UpdateDeviceLcdImage, the delete check asks GetLcdImagesInUse
type fakeLcdDriver struct {
	names []string
}

func (f *fakeLcdDriver) UpdateDeviceLcdImage(_ int, image string) uint8 {
	f.names = []string{image}
	return 1
}

func (f *fakeLcdDriver) GetLcdImagesInUse() []string {
	return append([]string(nil), f.names...)
}

type fakeBlindLcdDriver struct{}

func (f *fakeBlindLcdDriver) UpdateDeviceLcdImage(_ int, _ string) uint8 { return 1 }

type fakeWrongLcdDriver struct{}

func (f *fakeWrongLcdDriver) UpdateDeviceLcdImage(_ int, _ string) uint8 { return 1 }
func (f *fakeWrongLcdDriver) GetLcdImagesInUse() string                  { return "photo" }

type fakeKeyboardDriver struct{}

func (f *fakeKeyboardDriver) GetRgbProfiles() []string { return nil }

// registerFakeDevices adds devices to the list the server reads and removes them after the test
func registerFakeDevices(t *testing.T, fakes map[string]interface{}) {
	t.Helper()
	list := devices.GetDevices()
	for serial, instance := range fakes {
		list[serial] = &common.Device{Serial: serial, Product: "Product " + serial, Instance: instance}
	}
	t.Cleanup(func() {
		for serial := range fakes {
			delete(list, serial)
		}
	})
}

func TestUiLcdImageUsersAsksTheDrivers(t *testing.T) {
	registerFakeDevices(t, map[string]interface{}{
		"T1": &fakeLcdDriver{names: []string{"photo", "other"}},
		"T2": &fakeLcdDriver{names: []string{"anim"}},
		"T3": &fakeLcdDriver{},
		"T4": &fakeKeyboardDriver{},
	})

	users, err := uiLcdImageUsers("photo")
	if err != nil || len(users) != 1 || users[0] != "Product T1" {
		t.Fatalf("photo: %v %v", users, err)
	}
	if users, err = uiLcdImageUsers("anim"); err != nil || len(users) != 1 || users[0] != "Product T2" {
		t.Fatalf("anim: %v %v", users, err)
	}
	if users, err = uiLcdImageUsers("unused"); err != nil || len(users) != 0 {
		t.Fatalf("unused: %v %v", users, err)
	}
}

// A device that has an LCD image but cannot say which one blocks the delete, the image is not deleted blindly
func TestUiLcdImageUsersFailsWhenADeviceCannotBeChecked(t *testing.T) {
	for name, device := range map[string]interface{}{
		"no way to ask":     &fakeBlindLcdDriver{},
		"answer of any use": &fakeWrongLcdDriver{},
	} {
		registerFakeDevices(t, map[string]interface{}{"T1": &fakeLcdDriver{names: []string{"other"}}, "T9": device})
		if users, err := uiLcdImageUsers("photo"); err == nil {
			t.Errorf("%s: must fail, got %v", name, users)
		}
	}
}

// The drivers' answer is read through devices.CallDeviceMethod, the same lock the requests that change the image take
// (run with -race): the former marshalling of the whole device raced with them
func TestUiLcdImageUsersDoesNotRaceWithSelectionChanges(t *testing.T) {
	registerFakeDevices(t, map[string]interface{}{"T1": &fakeLcdDriver{}, "T2": &fakeLcdDriver{}})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			devices.CallDeviceMethod("T1", "UpdateDeviceLcdImage", 0, "photo")
			devices.CallDeviceMethod("T2", "UpdateDeviceLcdImage", 0, "anim")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			if _, err := uiLcdImageUsers("photo"); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	wg.Wait()
}

func TestUiLcdDeleteRefusalNamesUncheckedDevices(t *testing.T) {
	old := uiLcdDeviceImages
	t.Cleanup(func() { uiLcdDeviceImages = old })
	uiLcdDeviceImages = func() ([]uiLcdImageUse, error) {
		return []uiLcdImageUse{{product: "Hub", images: []string{"photo"}}, {product: "Pump", images: []string{"anim"}}}, nil
	}
	users, err := uiLcdImageUsers("photo")
	if err != nil || len(users) != 1 || users[0] != "Hub" {
		t.Fatalf("%v %v", users, err)
	}
}

func damagedSettings(t *testing.T) (string, []byte) {
	t.Helper()
	old := uiLayoutPath
	uiLayoutPath = filepath.Join(t.TempDir(), "ui-layout.json")
	t.Cleanup(func() { uiLayoutPath = old })
	damaged := []byte(`{"tiles": {"order": ["a", "b"`)
	if err := os.WriteFile(uiLayoutPath, damaged, 0644); err != nil {
		t.Fatal(err)
	}
	return uiLayoutPath, damaged
}

func postSetting(key, value string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	body := `{"key":"` + key + `","value":` + value + `}`
	setUiLayout(rec, httptest.NewRequest(http.MethodPost, "/api/ui/layout/update", strings.NewReader(body)))
	return rec
}

// Settings that cannot be parsed are kept as a backup, the page keeps working and nothing is lost on a read
func TestUiSettingsFileThatCannotBeParsedIsKept(t *testing.T) {
	path, damaged := damagedSettings(t)

	rec := httptest.NewRecorder()
	getUiLayout(rec, httptest.NewRequest(http.MethodGet, "/api/ui/layout", nil))
	if lcdStatus(t, rec) != "1" {
		t.Fatalf("reading must still answer: %s", rec.Body.String())
	}
	if got, _ := os.ReadFile(path); string(got) != string(damaged) {
		t.Fatal("reading must not change the file")
	}

	if rec = postSetting("sidebar", `{"open":true}`); lcdStatus(t, rec) != "1" {
		t.Fatalf("saving must work: %s", rec.Body.String())
	}
	backups, _ := filepath.Glob(path + ".*.bak")
	if len(backups) != 1 {
		t.Fatalf("expected one backup, got %v", backups)
	}
	if got, _ := os.ReadFile(backups[0]); string(got) != string(damaged) {
		t.Fatal("the backup must hold the damaged file as it was")
	}
	stored := map[string]json.RawMessage{}
	data, _ := os.ReadFile(path)
	if err := json.Unmarshal(data, &stored); err != nil || len(stored) != 1 || stored["sidebar"] == nil {
		t.Fatalf("the new file must hold the setting: %v %s", err, data)
	}

	// later saves just write
	if rec = postSetting("other", `1`); lcdStatus(t, rec) != "1" {
		t.Fatalf("second save: %s", rec.Body.String())
	}
	if backups, _ = filepath.Glob(path + ".*.bak"); len(backups) != 1 {
		t.Fatalf("only the first save moves the file: %v", backups)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("the temporary file must be renamed away")
	}
}

func TestUiSettingsSaveIsRefusedWhenTheBackupFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions do not apply to root")
	}
	path, damaged := damagedSettings(t)
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0755) })

	if rec := postSetting("sidebar", `{"open":true}`); lcdStatus(t, rec) != "0" {
		t.Fatalf("the save must be refused: %s", rec.Body.String())
	}
	if got, _ := os.ReadFile(path); string(got) != string(damaged) {
		t.Fatal("the damaged file must stay as it was")
	}
}

// What the previews read from the host goes through the one second cache of the layout overlays
func TestUiLcdHostSensorsAreCachedAndFinite(t *testing.T) {
	calls := 0
	lcd.SetUiSensorReader(func(sensor string) float64 {
		calls++
		switch sensor {
		case lcd.UiSensorCpuLoad:
			return math.NaN()
		case lcd.UiSensorGpuLoad:
			return 250
		}
		return 40
	})
	t.Cleanup(func() { lcd.SetUiSensorReader(nil) })

	for i := 0; i < 40; i++ { // a preview is requested for every frame of an animation
		values := uiLcdValues(uiLcdHost, 31, 2000)
		if values[3] != 0 || values[4] != 100 || values[0] != 40 {
			t.Fatalf("readings: %v", values)
		}
	}
	if calls != 4 {
		t.Fatalf("%d sensor reads for 40 previews within a second, expected one per sensor", calls)
	}
}

func TestUiLcdValuesAreFinite(t *testing.T) {
	host := uiLcdHostSensors{
		cpuTemp: func() float32 { return float32(math.NaN()) },
		gpuTemp: func() float32 { return float32(math.Inf(1)) },
		cpuLoad: func() int { return 5 },
		gpuLoad: func() int { return 6 },
	}
	for i, value := range uiLcdValues(host, float32(math.NaN()), float32(math.Inf(-1))) {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			t.Errorf("value %d is %v", i, value)
		}
	}
	if uiLcdPercent(math.NaN()) != 0 || uiLcdPercent(-4) != 0 || uiLcdPercent(180) != 100 || uiLcdPercent(41.6) != 42 {
		t.Error("percent conversion")
	}
}

// Only the sensors an animation shows may tell two sets of its frames apart
func TestUiLcdAnimationValuesKeepOnlyWhatIsShown(t *testing.T) {
	profile := lcd.Animation{Sensors: map[int]lcd.Sensors{
		0: {Sensor: 0, Enabled: true},
		1: {Sensor: 2, Enabled: false},
		2: {Sensor: 4, Enabled: true},
	}}
	values := []float32{50, 60, 31, 18, 27, 2100}
	got := uiLcdAnimationValues(profile, values)
	want := []float32{50, 0, 0, 0, 27, 0}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	values[2], values[5], values[1] = 35, 3000, 70 // liquid, pump and GPU are not shown
	if again := uiLcdAnimationValues(profile, values); !equalFloats(again, got) {
		t.Fatalf("readings of sensors that are not shown changed the key: %v", again)
	}
	if values[0] = 51; equalFloats(uiLcdAnimationValues(profile, values), got) {
		t.Fatal("a reading that is shown must change it")
	}
}

func equalFloats(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
