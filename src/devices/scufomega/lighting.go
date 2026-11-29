package scufomega

// Lighting and brightness, manifest (the device's own description)

import (
	"errors"
	"fmt"
)

// lighting commands and manifest
const (
	cmdGetActiveProfile = uint16(13)
	cmdSetActiveProfile = uint16(14)
	cmdGetEffect        = uint16(15)
	cmdSetEffect        = uint16(16)
	cmdGetManifestFirst = uint16(73)
	cmdGetManifestNext  = uint16(74)
	cmdGetBrightness    = uint16(77)
	cmdSetBrightness    = uint16(78)
)

// effect types
const (
	EffectNone        = 0
	EffectStatic      = 1
	EffectWatercolor  = 2
	EffectColorPulse  = 3
	EffectColorShift  = 4
	EffectRainbow     = 5
	EffectRainbowWave = 6
	EffectHorizon     = 7
)

// colour modes of colour pulse / colour shift
const (
	ColorModeRandom = 0
	ColorModeTwo    = 2
)

// RGB is one colour
type RGB struct {
	Red   uint8
	Green uint8
	Blue  uint8
}

// LightingEffect is the one lighting effect of a profile. Leds lists the LEDs the effect runs on (0-4 = G1-G5,
// 5-10 = light bar segments 1-6); LEDs that are not listed are switched off by the controller.
type LightingEffect struct {
	Type      int   // EffectNone ... EffectHorizon
	Speed     int   // 0 slow, 1 medium, 2 fast
	Direction int   // 0 left, 1 right (rainbow wave, horizon)
	Color     RGB   // static colour
	ColorMode int   // colour pulse / shift: ColorModeRandom or ColorModeTwo
	Color1    RGB   // colour pulse / shift, ColorModeTwo
	Color2    RGB   // colour pulse / shift, ColorModeTwo
	Leds      []int // LED ids
}

// EffectNames are the effect names, by type
var EffectNames = map[int]string{
	EffectNone: "Off", EffectStatic: "Static", EffectWatercolor: "Watercolor", EffectColorPulse: "Color Pulse",
	EffectColorShift: "Color Shift", EffectRainbow: "Rainbow", EffectRainbowWave: "Rainbow Wave", EffectHorizon: "Horizon",
}

// LedNames are the names of the LED ids
var LedNames = map[int]string{
	0: "G1", 1: "G2", 2: "G3", 3: "G4", 4: "G5",
	5: "Light bar 1", 6: "Light bar 2", 7: "Light bar 3", 8: "Light bar 4", 9: "Light bar 5", 10: "Light bar 6",
}

// encodeEffect builds the effect definition (effect index 0) as sent after the profile index
func encodeEffect(e *LightingEffect) ([]byte, error) {
	if e.Type < EffectNone || e.Type > EffectHorizon {
		return nil, fmt.Errorf("unknown effect type %d", e.Type)
	}
	if e.Speed < 0 || e.Speed > 2 || e.Direction < 0 || e.Direction > 1 {
		return nil, errors.New("invalid speed or direction")
	}
	leds := make([]byte, 0, len(e.Leds))
	for _, l := range e.Leds {
		if l < 0 || l > 255 {
			return nil, fmt.Errorf("invalid led id %d", l)
		}
		leds = append(leds, byte(l))
	}
	ledPart := append([]byte{byte(len(leds))}, leds...)
	out := []byte{0, byte(e.Type)}
	switch e.Type {
	case EffectNone:
		return out, nil
	case EffectStatic:
		out = append(out, e.Color.Red, e.Color.Green, e.Color.Blue)
	case EffectWatercolor, EffectRainbow:
		out = append(out, byte(e.Speed))
	case EffectColorPulse, EffectColorShift:
		out = append(out, byte(e.Speed))
		switch e.ColorMode {
		case ColorModeRandom:
			out = append(out, ColorModeRandom)
		case ColorModeTwo:
			out = append(out, ColorModeTwo, e.Color1.Red, e.Color1.Green, e.Color1.Blue, e.Color2.Red, e.Color2.Green, e.Color2.Blue)
		default:
			return nil, fmt.Errorf("unknown colour mode %d", e.ColorMode)
		}
	case EffectRainbowWave, EffectHorizon:
		out = append(out, byte(e.Speed), byte(e.Direction))
	}
	return append(out, ledPart...), nil
}

// parseEffect reads an effect definition (starting with the effect index)
func parseEffect(d []byte) (*LightingEffect, error) {
	if len(d) < 2 {
		return nil, errors.New("effect too short")
	}
	e := &LightingEffect{Type: int(d[1])}
	p := d[2:]
	need := func(n int) error {
		if len(p) < n {
			return errors.New("effect truncated")
		}
		return nil
	}
	switch e.Type {
	case EffectNone:
		return e, nil
	case EffectStatic:
		if err := need(3); err != nil {
			return nil, err
		}
		e.Color = RGB{p[0], p[1], p[2]}
		p = p[3:]
	case EffectWatercolor, EffectRainbow:
		if err := need(1); err != nil {
			return nil, err
		}
		e.Speed, p = int(p[0]), p[1:]
	case EffectColorPulse, EffectColorShift:
		if err := need(2); err != nil {
			return nil, err
		}
		e.Speed, e.ColorMode, p = int(p[0]), int(p[1]), p[2:]
		if e.ColorMode == ColorModeTwo {
			if err := need(6); err != nil {
				return nil, err
			}
			e.Color1, e.Color2, p = RGB{p[0], p[1], p[2]}, RGB{p[3], p[4], p[5]}, p[6:]
		}
	case EffectRainbowWave, EffectHorizon:
		if err := need(2); err != nil {
			return nil, err
		}
		e.Speed, e.Direction, p = int(p[0]), int(p[1]), p[2:]
	default:
		return nil, fmt.Errorf("unknown effect type %d", e.Type)
	}
	if err := need(1); err != nil {
		return nil, err
	}
	n := int(p[0])
	if err := need(1 + n); err != nil {
		return nil, err
	}
	for _, l := range p[1 : 1+n] {
		e.Leds = append(e.Leds, int(l))
	}
	return e, nil
}

// manifest is the part of the device's own description the driver uses
type manifest struct {
	Commands      map[uint16]bool
	ProfileCount  int
	EffectCount   int
	EffectTypes   []int
	Leds          []int
	Buttons       []int
	MacroEvents   int
	ReplyTimeout  int
	ProtocolBytes []byte
}

// parseManifest reads the joined manifest data: count u16, entries (tag u16, len u16, value)
func parseManifest(d []byte) (*manifest, error) {
	if len(d) < 2 {
		return nil, errors.New("manifest too short")
	}
	m := &manifest{Commands: map[uint16]bool{}}
	count := int(d[0]) | int(d[1])<<8
	p := d[2:]
	for i := 0; i < count; i++ {
		if len(p) < 4 {
			return nil, errors.New("manifest truncated")
		}
		tag, n := int(p[0])|int(p[1])<<8, int(p[2])|int(p[3])<<8
		if len(p) < 4+n {
			return nil, errors.New("manifest entry truncated")
		}
		v := p[4 : 4+n]
		p = p[4+n:]
		num := 0
		for k := len(v) - 1; k >= 0 && k < 4; k-- {
			num = num<<8 | int(v[k])
		}
		switch tag {
		case 1:
			m.ProtocolBytes = append([]byte{}, v...)
		case 6:
			m.ReplyTimeout = num
		case 7: // supported commands: count u8 + u16 list
			if len(v) > 0 {
				for k := 0; k < int(v[0]) && 2+2*k < len(v); k++ {
					m.Commands[uint16(v[1+2*k])|uint16(v[2+2*k])<<8] = true
				}
			}
		case 16:
			m.ProfileCount = num
		case 29: // remap: max macro events
			m.MacroEvents = num
		case 17:
			m.EffectCount = num
		case 18: // effect types bitmask
			for t := 0; t < 32; t++ {
				if num&(1<<t) != 0 {
					m.EffectTypes = append(m.EffectTypes, t)
				}
			}
		case 48, 49: // LEDs / buttons: count u8 + ids
			var ids []int
			if len(v) > 0 {
				for k := 0; k < int(v[0]) && 1+k < len(v); k++ {
					ids = append(ids, int(v[1+k]))
				}
			}
			if tag == 48 {
				m.Leds = ids
			} else {
				m.Buttons = ids
			}
		}
	}
	return m, nil
}

// readManifest reads the manifest of the controller
func (t *transport) readManifest(target byte) (*manifest, error) {
	data, err := t.readChunked(target, cmdGetManifestFirst, cmdGetManifestNext)
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	return parseManifest(data)
}
