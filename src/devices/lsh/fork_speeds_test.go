package lsh

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/cooling"
	"testing"
)

// setSpeed reports the duties it really sent: the profile's values, and 100 % for every fan and pump while the coolant
// protection overrides them (src/cooling, read by /api/ui/speeds)
func TestSetSpeedReportsWhatWasSent(t *testing.T) {
	rec := &speedRecorder{}
	d := newCoolingDevice(rec)
	d.Serial = "HUB-SPEEDS"
	t.Cleanup(func() { cooling.Forget(d.Serial) })

	d.setSpeed(profileSpeeds, 0)
	got := cooling.Snapshot(d.Serial)
	for id, want := range profileSpeeds {
		if c := got[id]; c.Duty == nil || *c.Duty != int(want) {
			t.Fatalf("channel %d: %+v, want duty %d", id, c, want)
		}
	}
	if _, ok := got[3]; ok {
		t.Fatal("the RGB-only channel got a duty")
	}

	d.IsCritical = true // the protection writes 100 % instead of the profile
	d.setSpeed(profileSpeeds, 0)
	if last := rec.last(t); last.speeds[2] != 100 {
		t.Fatalf("the protection did not write full speed: %+v", last)
	}
	for id := range fullSpeeds {
		if c := cooling.Snapshot(d.Serial)[id]; c.Duty == nil || *c.Duty != 100 {
			t.Fatalf("channel %d during the protection: %+v, want 100", id, c)
		}
	}
}

// a write that is not a duty (another mode) is not reported as one
func TestSetSpeedOtherModeIsNoDuty(t *testing.T) {
	rec := &speedRecorder{}
	d := newCoolingDevice(rec)
	d.Serial = "HUB-SPEEDS-MODE"
	t.Cleanup(func() { cooling.Forget(d.Serial) })
	d.setSpeed(map[int]byte{2: 12}, 1)
	if c, ok := cooling.Snapshot(d.Serial)[2]; ok && c.Duty != nil {
		t.Fatalf("mode 1 reported as duty: %+v", c)
	}
}
