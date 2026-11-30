package gc553g2

import (
	"bytes"
	"testing"
	"time"
)

func TestLampArrayAnimationUsesColorAndSpeed(t *testing.T) {
	fake := newFakeLamp(1)
	fake.minUpdate = 1_000_000
	fake.trust(t)
	lamp, err := OpenLampArray(fake)
	if err != nil {
		t.Fatal(err)
	}
	d := newDevice("LED-test", nil)
	d.setLamp(lamp, fake)
	t.Cleanup(d.Stop)
	if got := d.SetRgbAnimation("breathing", 32, 64, 128, 100, 0); got != ResultInvalid {
		t.Fatalf("invalid speed accepted: %d", got)
	}
	if got := d.SetRgbAnimation("breathing", 32, 64, 128, 100, 100); got != ResultOK {
		t.Fatalf("animation refused: %d", got)
	}
	a := d.animation
	last := fake.sets[len(fake.sets)-1]
	want := colorReports(fake.lamps, [3]uint8{32, 64, 128}, 100)[0]
	if a.period != 600*time.Millisecond || d.Rgb.Speed != 100 || d.Rgb.Color != "#204080" || !bytes.Equal(last, want) {
		t.Fatal("the configured color and speed were not applied")
	}
	if !d.writeAnimationFrame(a, a.period/2) {
		t.Fatal("unable to change the animation frame")
	}
	last = fake.sets[len(fake.sets)-1]
	if !bytes.Equal(last, colorReports(fake.lamps, a.color, 0)[0]) {
		t.Fatal("the breathing effect did not dim the selected colour")
	}
	if got := d.SetRgbAutonomous(); got != ResultOK || d.writeAnimationFrame(a, a.period) {
		t.Fatal("the previous animation still owns the lighting")
	}
}
