package temperatures

// License: GPL-3.0 or later

import (
	"slices"
	"testing"
)

// the source changes, the curve (points and steps) stays, also one edited after the caller read the profile
func TestSetTemperatureSourceKeepsCurve(t *testing.T) {
	initIn(t, nil)
	if !AddTemperatureProfile(&NewTemperatureProfile{Profile: "srcTest", Sensor: SensorTypeCPU}) {
		t.Fatal("profile not added")
	}
	read := GetTemperatureProfile("srcTest")
	edited := []Point{{X: 20, Y: 33}, {X: 90, Y: 100}}
	if UpdateTemperatureProfileGraph("srcTest", 1, edited) != 1 {
		t.Fatal("curve not saved")
	}
	src := *read
	src.Sensor, src.GPUIndex = SensorTypeGPU, 1
	if SetTemperatureSource("srcTest", src) != 1 {
		t.Fatal("source not saved")
	}
	p := GetTemperatureProfile("srcTest")
	if p.Sensor != SensorTypeGPU || p.GPUIndex != 1 {
		t.Fatalf("source not changed: sensor %d gpu %d", p.Sensor, p.GPUIndex)
	}
	if !slices.Equal(p.Points[1], edited) {
		t.Fatalf("edited curve lost: %v", p.Points[1])
	}
	if !slices.Equal(p.Profiles, read.Profiles) {
		t.Fatal("steps changed")
	}
	if SetTemperatureSource("missing", src) != 0 || GetTemperatureProfile("missing") != nil {
		t.Fatal("unknown profile saved")
	}
}
