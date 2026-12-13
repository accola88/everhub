package temperatures

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/logger"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// initIn runs config, logger and temperatures.Init in a temporary working directory; files: name -> content in
// database/temperatures (user profiles)
func initIn(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join(dir, "database", "temperatures"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, "database", "temperatures", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config.Init()
	logger.Init()
	profiles = map[string]TemperatureProfileData{}
	Init()
	return dir
}

// both presets are there after Init, read-only (Internal) and only in memory
func TestForkPresetsAfterInit(t *testing.T) {
	dir := initIn(t, nil)
	for name, sensor := range map[string]uint8{PresetBalancedAio: SensorTypeLiquidTemperature, PresetBalancedFans: SensorTypeCpuGpu} {
		p := GetTemperatureProfile(name)
		if p == nil {
			t.Fatalf("%s missing", name)
		}
		if !p.Internal || p.Sensor != sensor || len(p.Points[0]) == 0 || len(p.Points[1]) == 0 || len(p.Profiles) == 0 {
			t.Fatalf("%s: internal %v sensor %d points %v steps %d", name, p.Internal, p.Sensor, p.Points, len(p.Profiles))
		}
		if _, err := os.Stat(filepath.Join(dir, "database", "temperatures", name+".json")); err == nil {
			t.Fatalf("%s was written to disk", name)
		}
	}
	for _, name := range []string{"Quiet", "Normal", "Performance"} {
		if GetTemperatureProfile(name) == nil {
			t.Fatalf("upstream preset %s missing", name)
		}
	}
}

// a user profile that has the name of a preset is kept
func TestForkPresetsKeepUserProfile(t *testing.T) {
	user := `{"sensor":0,"zeroRpm":false,"profiles":[{"id":1,"min":0,"max":200,"mode":0,"fans":42,"pump":70}],` +
		`"points":{"0":[{"x":0,"y":70},{"x":200,"y":70}],"1":[{"x":0,"y":42},{"x":200,"y":42}]}}`
	initIn(t, map[string]string{PresetBalancedAio + ".json": user})
	p := GetTemperatureProfile(PresetBalancedAio)
	if p == nil || p.Internal || p.Sensor != SensorTypeCPU || p.Points[1][0].Y != 42 {
		t.Fatalf("user profile replaced: %+v", p)
	}
	if q := GetTemperatureProfile(PresetBalancedFans); q == nil || !q.Internal {
		t.Fatalf("the other preset missing: %+v", q)
	}
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 0.06 }

// the curves at the temperatures that matter
func TestForkPresetValues(t *testing.T) {
	p := forkPresets()
	aio, fans := p[PresetBalancedAio], p[PresetBalancedFans]
	for _, c := range []struct {
		pts        []Point
		temp, want float32
	}{
		{aio.Points[1], 25, 30}, {aio.Points[1], 32.5, 34.167}, {aio.Points[1], 38.5, 53}, {aio.Points[1], 42, 71},
		{aio.Points[1], 45, 90}, {aio.Points[1], 46, 100}, {aio.Points[1], 57, 100}, {aio.Points[0], 30, 70},
		{aio.Points[0], 38.5, 71}, {aio.Points[0], 42, 80}, {aio.Points[0], 45, 94}, {aio.Points[0], 50, 100},
		{fans.Points[1], 35, 30}, {fans.Points[1], 56.4, 39.68}, {fans.Points[1], 65, 52}, {fans.Points[1], 75, 74},
		{fans.Points[1], 84, 100}, {fans.Points[1], 95, 100}, {fans.Points[0], 60, 70}, {fans.Points[0], 80, 78},
		{fans.Points[0], 88, 95.2}, {fans.Points[0], 95, 100},
	} {
		if got := Interpolate(append([]Point(nil), c.pts...), c.temp); !near(got, c.want) {
			t.Errorf("%v at %.1f °C = %.2f, want %.2f", c.pts, c.temp, got, c.want)
		}
	}
}

// after its first point every curve rises with every point and gets steeper; fan curves have at least 8 points, pumps
// run steadily at 70 % (pump makers and guides: a steady 70–100 %) before they rise
func TestForkPresetShapes(t *testing.T) {
	for name, p := range forkPresets() {
		for kind, pts := range p.Points {
			if min := map[uint8]int{0: 5, 1: 8}[kind]; len(pts) < min {
				t.Errorf("%s kind %d: only %d points", name, kind, len(pts))
			}
			last := float32(-1)
			for i := 2; i < len(pts); i++ {
				a, b := pts[i-1], pts[i]
				slope := (b.Y - a.Y) / (b.X - a.X)
				if b.Y <= a.Y || slope < last-0.01 {
					t.Errorf("%s kind %d: %v -> %v rises less than before (%.2f after %.2f)", name, kind, a, b, slope, last)
				}
				last = slope
			}
			if kind == 0 && pts[0].Y != 70 {
				t.Errorf("%s: pump starts at %.0f %%, want a steady 70 %%", name, pts[0].Y)
			}
		}
	}
}

// step mode gives the same curve: each step carries the mean of the points over its range (within 2 %)
func TestForkPresetStepsMatchPoints(t *testing.T) {
	for name, p := range forkPresets() {
		for _, s := range p.Profiles {
			if s.Max >= 200 {
				continue
			}
			for kind, want := range map[uint8]uint16{0: s.Pump, 1: s.Fans} {
				var sum float32
				const n = 100
				for i := 0; i < n; i++ {
					sum += Interpolate(append([]Point(nil), p.Points[kind]...), s.Min+(s.Max-s.Min)*(float32(i)+0.5)/n)
				}
				if mean := sum / n; math.Abs(float64(mean)-float64(want)) > 2 {
					t.Errorf("%s %d..%d kind %d: step %d, mean of the points %.1f", name, int(s.Min), int(s.Max), kind, want, mean)
				}
			}
		}
		if last := p.Profiles[len(p.Profiles)-1]; last.Max != 200 || last.Fans != 100 || last.Pump != 100 {
			t.Errorf("%s: the last step must reach 200 °C at 100 %%: %+v", name, last)
		}
	}
}

// the dev server shows the presets before an installed build has them: docs/modern-ui/devtools/fork_presets.json
// must be the same data (UPDATE_FORK_PRESETS=1 rewrites it)
func TestForkPresetsMirror(t *testing.T) {
	type mirror struct {
		Sensor   uint8                `json:"sensor"`
		Points   map[uint8][]Point    `json:"points"`
		Profiles []TemperatureProfile `json:"profiles"`
	}
	data := map[string]mirror{}
	for name, p := range forkPresets() {
		data[name] = mirror{Sensor: p.Sensor, Points: p.Points, Profiles: p.Profiles}
	}
	want, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "docs", "modern-ui", "devtools", "fork_presets.json")
	if os.Getenv("UPDATE_FORK_PRESETS") == "1" {
		if err = os.WriteFile(path, append(want, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (UPDATE_FORK_PRESETS=1 writes it)", err)
	}
	if string(got) != string(want)+"\n" {
		t.Fatalf("%s differs from fork_presets.go (UPDATE_FORK_PRESETS=1 rewrites it)", path)
	}
}
