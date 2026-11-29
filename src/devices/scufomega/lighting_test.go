package scufomega

import (
	"bytes"
	"reflect"
	"testing"
)

var allLeds = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}

// sample effect of a controller, profile 1: horizon, medium, right, all 11 LEDs
func TestParseEffectSample(t *testing.T) {
	d := hx(t, "00 07 01 01 0b 00 01 02 03 04 05 06 07 08 09 0a")
	e, err := parseEffect(d)
	if err != nil {
		t.Fatal(err)
	}
	want := &LightingEffect{Type: EffectHorizon, Speed: 1, Direction: 1, Leds: allLeds}
	if !reflect.DeepEqual(e, want) {
		t.Fatalf("got %+v", e)
	}
	back, err := encodeEffect(e)
	if err != nil || !bytes.Equal(back, d) {
		t.Fatalf("round trip % x", back)
	}
}

// reference definitions of a few effects
func TestEncodeEffectReferences(t *testing.T) {
	cases := []struct {
		e    LightingEffect
		want string
	}{
		{LightingEffect{Type: EffectStatic, Color: RGB{0xff, 0, 0}, Leds: allLeds}, "00 01 ff 00 00 0b 00 01 02 03 04 05 06 07 08 09 0a"},
		{LightingEffect{Type: EffectStatic, Color: RGB{0, 0xff, 0}, Leds: []int{0, 1, 2, 3, 4}}, "00 01 00 ff 00 05 00 01 02 03 04"},
		{LightingEffect{Type: EffectColorPulse, Speed: 1, ColorMode: ColorModeTwo, Color1: RGB{0xff, 0, 0}, Color2: RGB{0, 0, 0xff}, Leds: allLeds},
			"00 03 01 02 ff 00 00 00 00 ff 0b 00 01 02 03 04 05 06 07 08 09 0a"},
	}
	for _, c := range cases {
		got, err := encodeEffect(&c.e)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, hx(t, c.want)) {
			t.Fatalf("%+v: got % x", c.e, got)
		}
		back, err := parseEffect(got)
		if err != nil || !reflect.DeepEqual(*back, c.e) {
			t.Fatalf("round trip %+v", back)
		}
	}
}

func TestEffectValidation(t *testing.T) {
	bad := []LightingEffect{{Type: 9}, {Type: EffectRainbow, Speed: 3}, {Type: EffectHorizon, Direction: 2}, {Type: EffectColorShift, ColorMode: 1}}
	for _, e := range bad {
		if _, err := encodeEffect(&e); err == nil {
			t.Fatalf("accepted %+v", e)
		}
	}
	if _, err := parseEffect(hx(t, "00 01 ff 00")); err == nil {
		t.Fatal("truncated effect accepted")
	}
}

// manifestEntry builds one manifest entry: tag u16, length u16, value
func manifestEntry(tag int, value ...byte) []byte {
	return append([]byte{byte(tag), byte(tag >> 8), byte(len(value)), byte(len(value) >> 8)}, value...)
}

// a sample manifest of a controller: entry count u16, then the entries; tags the driver does not use are skipped
func TestParseManifestSample(t *testing.T) {
	leds, buttons := []byte{11}, []byte{30}
	for i := byte(0); i < 30; i++ {
		if i < 11 {
			leds = append(leds, i)
		}
		buttons = append(buttons, i)
	}
	supported := []byte{5}
	for _, cmd := range []uint16{cmdGetEffect, cmdSetEffect, cmdGetBrightness, cmdSetBrightness, cmdGetBattery} {
		supported = append(supported, byte(cmd), byte(cmd>>8))
	}
	entries := [][]byte{
		manifestEntry(1, 0x00, 0x18, 0x00, 0x00),
		manifestEntry(2, 0xff, 0x01), // not used by the driver
		manifestEntry(6, 0xe8, 0x03),
		manifestEntry(7, supported...),
		manifestEntry(16, 3),
		manifestEntry(17, 1),
		manifestEntry(18, 0xff, 0x00, 0x00, 0x00),
		manifestEntry(29, 100, 0),
		manifestEntry(48, leds...),
		manifestEntry(49, buttons...),
	}
	d := []byte{byte(len(entries)), 0}
	for _, e := range entries {
		d = append(d, e...)
	}
	m, err := parseManifest(d)
	if err != nil {
		t.Fatal(err)
	}
	if m.ProfileCount != 3 || m.EffectCount != 1 || m.ReplyTimeout != 1000 || m.MacroEvents != 100 {
		t.Fatalf("unexpected manifest %+v", m)
	}
	if !reflect.DeepEqual(m.EffectTypes, []int{0, 1, 2, 3, 4, 5, 6, 7}) || !reflect.DeepEqual(m.Leds, allLeds) || len(m.Buttons) != 30 {
		t.Fatalf("unexpected lists %v %v %v", m.EffectTypes, m.Leds, m.Buttons)
	}
	if len(m.Commands) != 5 || !m.Commands[cmdSetEffect] || !m.Commands[cmdSetBrightness] || m.Commands[cmdCalibrationStore] {
		t.Fatalf("unexpected commands (%d)", len(m.Commands))
	}
	if _, err := parseManifest(d[:len(d)-1]); err == nil {
		t.Fatal("truncated manifest accepted")
	}
}
