package lsh

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/cooling"
	"OpenLinkHub/src/temperatures"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// the duty the loop must send for a curve value (lsh.go updateDeviceSpeed, graph mode): rounded, fans at least 20 %,
// an AIO pump below 50 % at 70 %, at most 100 %
func expectedDuty(value float32, pump, aio bool) int {
	v := int(math.Round(float64(value)))
	if pump {
		if aio && v < 50 {
			v = 70
		} else if !aio && v < 20 {
			v = 30
		}
	} else if v < 20 {
		v = 20
	}
	if v > 100 {
		v = 100
	}
	return v
}

// The real speed loop of a LINK hub with an AIO and fans on every preset, for two ticks (about 7 s): for every channel it
// reports the temperature its curve read and the duty it sent, and the duty is the curve's value at that temperature
// (the same rule the UI's estimate uses), the one really written to the device. Nothing but the fake writer is touched;
// the CPU and GPU readings are the machine's own (read only).
func TestSpeedLoopReportsWhatItSends(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the speed loop for two ticks")
	}
	if err := os.MkdirAll(filepath.Join(config.GetConfig().ConfigPath, "database", "temperatures"), 0o755); err != nil {
		t.Fatal(err)
	}
	temperatures.Init()
	rec := &speedRecorder{}
	d := &Device{
		Serial:           "HUB-LOOP",
		speedWriter:      rec.write,
		speedRefreshChan: make(chan struct{}),
		Devices: map[int]*Devices{
			1: {ChannelId: 1, AIO: true, ContainsPump: true, HasSpeed: true, Temperature: 38.5, Profile: temperatures.PresetBalancedAio},
			2: {ChannelId: 2, HasSpeed: true, Profile: temperatures.PresetBalancedAio},
			3: {ChannelId: 3, HasSpeed: true, Profile: temperatures.PresetBalancedFans},
			4: {ChannelId: 4, HasSpeed: true, Profile: "Normal"},
			5: {ChannelId: 5, HasSpeed: true, Profile: "Quiet"},
			6: {ChannelId: 6, HasSpeed: true, Profile: "Performance"},
		},
	}
	t.Cleanup(func() { cooling.Forget(d.Serial) })
	d.setDefaults() // as the driver does before its loop starts
	d.updateDeviceSpeed()
	defer close(d.speedRefreshChan)

	deadline := time.Now().Add(9 * time.Second)
	for {
		snap := cooling.Snapshot(d.Serial)
		done := len(snap) == len(d.Devices)
		for _, c := range snap {
			done = done && c.Temp != nil && c.Duty != nil
		}
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the loop reported only %+v", snap)
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond) // the write of the same tick
	snap := cooling.Snapshot(d.Serial)
	last := rec.last(t)
	for id, ch := range d.Devices {
		c := snap[id]
		if c.Profile != ch.Profile {
			t.Fatalf("channel %d: profile %q, want %q", id, c.Profile, ch.Profile)
		}
		p := temperatures.GetTemperatureProfile(ch.Profile)
		if *c.Sensor != p.Sensor {
			t.Fatalf("channel %d: sensor %d, want %d", id, *c.Sensor, p.Sensor)
		}
		temp := *c.Temp
		if c.Failed {
			temp = 50 // the driver's fallback
		}
		kind := uint8(1)
		if ch.ContainsPump {
			kind = 0
		}
		want := expectedDuty(temperatures.Interpolate(append([]temperatures.Point(nil), p.Points[kind]...), temp), ch.ContainsPump, ch.AIO)
		if *c.Duty != want {
			t.Errorf("channel %d (%s at %.1f °C, failed %v): reported %d %%, the curve gives %d %%", id, ch.Profile, *c.Temp, c.Failed, *c.Duty, want)
		}
		if int(last.speeds[id]) != *c.Duty {
			t.Errorf("channel %d: reported %d %%, written %d %%", id, *c.Duty, last.speeds[id])
		}
		t.Logf("channel %d %-13s sensor %d: %5.1f °C -> %3d %%", id, ch.Profile, *c.Sensor, *c.Temp, *c.Duty)
	}
	// the AIO preset at 38.5 °C coolant: pump 71 %, radiator fan 53 %
	if *snap[1].Duty != 71 || *snap[2].Duty != 53 || *snap[1].Temp != 38.5 {
		t.Fatalf("AIO balanced at 38.5 °C: pump %d %%, fan %d %%, coolant %.1f", *snap[1].Duty, *snap[2].Duty, *snap[1].Temp)
	}
}
