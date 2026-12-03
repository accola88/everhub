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

func TestLampArrayCometKeepsItsHue(t *testing.T) {
	fake := newFakeLamp(5)
	for i, x := range []uint32{300, 100, 400, 200, 500} {
		fake.lamps[i].x = x
	}
	fake.minUpdate = 1_000_000
	fake.trust(t)
	lamp, err := OpenLampArray(fake)
	if err != nil {
		t.Fatal(err)
	}
	d := newDevice("Comet-test", nil)
	d.setLamp(lamp, fake)
	t.Cleanup(d.Stop)
	if result := d.SetRgbAnimation("comet", 255, 0, 0, 100, 25); result != ResultOK {
		t.Fatalf("comet refused: %d", result)
	}
	a := d.animation
	if !d.writeAnimationFrame(a, a.period*2/5) {
		t.Fatal("unable to write the comet frame")
	}
	last := fake.sets[len(fake.sets)-1]
	const firstColor = 3 + 2*multiUpdateLamps
	seenOn, seenOff := false, false
	for i := range fake.lamps {
		offset := firstColor + 4*i
		r, g, b := last[offset], last[offset+1], last[offset+2]
		if g != 0 || b != 0 {
			t.Fatalf("lamp %d changed the selected hue: %d %d %d", i, r, g, b)
		}
		seenOn, seenOff = seenOn || r > 0, seenOff || r == 0
	}
	if !seenOn || !seenOff {
		t.Fatal("the frame did not light a subset of the LEDs")
	}
	if last[firstColor] <= last[firstColor+3*4] || last[firstColor+3*4] == 0 {
		t.Fatal("the head and tail did not follow the reported lamp positions")
	}
	if a.period != 4650*time.Millisecond {
		t.Fatalf("unexpected period for speed 25: %v", a.period)
	}
}
