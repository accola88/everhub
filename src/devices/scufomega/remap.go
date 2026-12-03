package scufomega

// Key assignment (remap) of the buttons, per onboard profile

import (
	"errors"
	"fmt"
)

const (
	cmdGetKeyMapFirst = uint16(25)
	cmdSetKeyMapFirst = uint16(26)
	cmdGetKeyMapNext  = uint16(69)
	cmdSetKeyMapNext  = uint16(70)

	firstChunkSize = 496 // bytes of remap data in the first write
	nextChunkSize  = 499 // bytes of remap data in each following write
)

// assignment types
const (
	AssignDefault  = 0
	AssignGamepad  = 1
	AssignKeyboard = 2
	AssignMacro    = 3
)

// macro event types
const (
	MacroKeyPress      = 0 // Value = HID usage id
	MacroKeyRelease    = 1 // Value = HID usage id
	MacroButtonPress   = 2 // Value = gamepad button (see GamepadTargets)
	MacroButtonRelease = 3 // Value = gamepad button
	MacroDelay         = 4 // Value = milliseconds
	MacroRandomDelay   = 5 // Value = shortest, Value2 = longest milliseconds
)

// MacroEvent is one step of a macro
type MacroEvent struct {
	Type   int
	Value  int
	Value2 int
}

// KeyAssignment is what one button does
type KeyAssignment struct {
	Type      int          // AssignDefault ... AssignMacro
	Target    int          // AssignGamepad: one of GamepadTargets
	Key       int          // AssignKeyboard: HID usage id of the key
	Modifiers []int        // AssignKeyboard: up to 3 modifier HID usage ids (0 = none)
	Macro     []MacroEvent // AssignMacro
}

// ButtonNames are the controller's buttons, by button id
var ButtonNames = map[int]string{
	0: "PS", 1: "D-pad left", 2: "D-pad up", 3: "D-pad right", 4: "D-pad down", 5: "Square", 6: "Triangle", 7: "Circle",
	8: "Cross", 9: "L1", 10: "L2", 11: "L3", 12: "R1", 13: "R2", 14: "R3", 15: "Create", 16: "Options", 17: "Profile",
	18: "S1", 19: "S2", 20: "P1", 21: "P2", 22: "P3", 23: "P4", 24: "G1", 25: "G2", 26: "G3", 27: "G4", 28: "G5", 29: "Touchpad",
}

// GamepadTargets are the gamepad functions a button can be assigned to (the audio ones act on the PC through the
// receiver's USB audio device)
var GamepadTargets = map[int]string{
	1: "D-pad left", 2: "D-pad up", 3: "D-pad right", 4: "D-pad down", 5: "Square", 6: "Triangle", 7: "Circle", 8: "Cross",
	9: "L1", 10: "L2", 11: "L3", 12: "R1", 13: "R2", 14: "R3", 15: "Create", 16: "Options",
	129: "Microphone mute", 130: "Volume up", 131: "Volume down", 132: "Sidetone up", 133: "Sidetone down", 134: "Sidetone on/off",
}

// SCUF allows PlayStation remaps on the side buttons, paddles, G1 and G5.
func playStationRemappable(button int) bool {
	return (button >= 18 && button <= 24) || button == 28
}

func playStationAssignmentAllowed(button int, a KeyAssignment) bool {
	// Targets 1–14 are the D-pad, action buttons and L1–L3/R1–R3.
	return playStationRemappable(button) &&
		(a.Type == AssignDefault || (a.Type == AssignGamepad && a.Target >= 1 && a.Target <= 14))
}

// RemapRestriction reports whether a mapping is unavailable in the current platform mode.
func (d *Device) RemapRestriction(button int, a KeyAssignment) error {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if d.PlayStationMode && !playStationAssignmentAllowed(button, a) {
		return ErrPlayStationMode
	}
	return nil
}

// encodeAssignment builds the remap data of one button: button, type, body
func encodeAssignment(button int, a *KeyAssignment, maxMacroEvents int) ([]byte, error) {
	if button < 0 || button > 255 {
		return nil, fmt.Errorf("invalid button %d", button)
	}
	out := []byte{byte(button), byte(a.Type)}
	switch a.Type {
	case AssignDefault:
		return out, nil
	case AssignGamepad:
		if _, ok := GamepadTargets[a.Target]; !ok {
			return nil, fmt.Errorf("unknown gamepad target %d", a.Target)
		}
		return append(out, byte(a.Target)), nil
	case AssignKeyboard:
		if a.Key <= 0 || a.Key > 255 || len(a.Modifiers) > 3 {
			return nil, errors.New("invalid key or too many modifiers")
		}
		mods := []byte{0, 0, 0}
		for i, m := range a.Modifiers {
			if m < 0 || m > 255 {
				return nil, fmt.Errorf("invalid modifier %d", m)
			}
			mods[i] = byte(m)
		}
		return append(append(out, byte(a.Key)), mods...), nil
	case AssignMacro:
		n := len(a.Macro)
		if n == 0 || (maxMacroEvents > 0 && n > maxMacroEvents) || n > 0xffff {
			return nil, fmt.Errorf("macro needs 1-%d events", maxMacroEvents)
		}
		out = append(out, byte(n), byte(n>>8))
		for _, e := range a.Macro {
			switch e.Type {
			case MacroKeyPress, MacroKeyRelease, MacroButtonPress, MacroButtonRelease:
				if e.Value < 0 || e.Value > 255 {
					return nil, fmt.Errorf("invalid macro value %d", e.Value)
				}
				out = append(out, byte(e.Type), byte(e.Value))
			case MacroDelay:
				if e.Value < 0 || e.Value > 0xffff {
					return nil, fmt.Errorf("invalid delay %d", e.Value)
				}
				out = append(out, byte(e.Type), byte(e.Value), byte(e.Value>>8))
			case MacroRandomDelay:
				if e.Value < 0 || e.Value2 < e.Value || e.Value2 > 0xffff {
					return nil, errors.New("invalid random delay")
				}
				out = append(out, byte(e.Type), byte(e.Value), byte(e.Value>>8), byte(e.Value2), byte(e.Value2>>8))
			default:
				return nil, fmt.Errorf("unknown macro event %d", e.Type)
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown assignment type %d", a.Type)
}

// parseAssignments reads joined remap data as the controller sends it: count, then button, type, body per
// entry (a macro body starts with its length, unlike in encodeAssignment)
func parseAssignments(d []byte) (map[int]*KeyAssignment, error) {
	if len(d) < 1 {
		return nil, errors.New("remap data empty")
	}
	out := map[int]*KeyAssignment{}
	count, p := int(d[0]), d[1:]
	need := func(n int) error {
		if len(p) < n {
			return errors.New("remap data truncated")
		}
		return nil
	}
	for i := 0; i < count; i++ {
		if err := need(2); err != nil {
			return nil, err
		}
		button, a := int(p[0]), &KeyAssignment{Type: int(p[1])}
		p = p[2:]
		switch a.Type {
		case AssignDefault:
		case AssignGamepad:
			if err := need(1); err != nil {
				return nil, err
			}
			a.Target, p = int(p[0]), p[1:]
		case AssignKeyboard:
			if err := need(4); err != nil {
				return nil, err
			}
			a.Key = int(p[0])
			for _, m := range p[1:4] {
				if m != 0 {
					a.Modifiers = append(a.Modifiers, int(m))
				}
			}
			p = p[4:]
		case AssignMacro:
			// read format: u16 length of the macro data, u16 event count, events
			// (the write format has only the event count)
			if err := need(4); err != nil {
				return nil, err
			}
			n := int(p[2]) | int(p[3])<<8
			p = p[4:]
			for k := 0; k < n; k++ {
				if err := need(1); err != nil {
					return nil, err
				}
				e := MacroEvent{Type: int(p[0])}
				p = p[1:]
				switch e.Type {
				case MacroKeyPress, MacroKeyRelease, MacroButtonPress, MacroButtonRelease:
					if err := need(1); err != nil {
						return nil, err
					}
					e.Value, p = int(p[0]), p[1:]
				case MacroDelay:
					if err := need(2); err != nil {
						return nil, err
					}
					e.Value, p = int(p[0])|int(p[1])<<8, p[2:]
				case MacroRandomDelay:
					if err := need(4); err != nil {
						return nil, err
					}
					e.Value, e.Value2, p = int(p[0])|int(p[1])<<8, int(p[2])|int(p[3])<<8, p[4:]
				default:
					return nil, fmt.Errorf("unknown macro event %d", e.Type)
				}
				a.Macro = append(a.Macro, e)
			}
		default:
			return nil, fmt.Errorf("unknown assignment type %d", a.Type)
		}
		out[button] = a
	}
	return out, nil
}

// readChunked reads a first reply (totalSize u16, isLast, size u16, data) and the following replies
// (isLast, size u16, data) and returns the joined data
func (t *transport) readChunked(target byte, firstCmd, nextCmd uint16, args ...byte) ([]byte, error) {
	first, err := t.command(target, firstCmd, args...)
	if err != nil {
		return nil, err
	}
	if len(first) < 5 {
		return nil, errors.New("first reply too short")
	}
	total, last := int(first[0])|int(first[1])<<8, first[2]
	size := int(first[3]) | int(first[4])<<8
	if len(first) < 5+size {
		return nil, errors.New("first reply truncated")
	}
	data := append([]byte{}, first[5:5+size]...)
	for i := 0; last == 0 && i < 64 && len(data) < total; i++ {
		next, err := t.command(target, nextCmd)
		if err != nil {
			return nil, err
		}
		if len(next) < 3 {
			return nil, errors.New("following reply too short")
		}
		last = next[0]
		size = int(next[1]) | int(next[2])<<8
		if len(next) < 3+size {
			return nil, errors.New("following reply truncated")
		}
		data = append(data, next[3:3+size]...)
	}
	if len(data) != total {
		return nil, fmt.Errorf("incomplete (%d of %d bytes)", len(data), total)
	}
	return data, nil
}

// writeChunks splits remap data into the args of the first write (after the profile) and of the following writes
func writeChunks(profile byte, data []byte) (first []byte, next [][]byte) {
	n := len(data)
	head := data
	if len(head) > firstChunkSize {
		head = head[:firstChunkSize]
	}
	last := byte(0)
	if len(head) == n {
		last = 1
	}
	first = append([]byte{profile, byte(n), byte(n >> 8), last, byte(len(head)), byte(len(head) >> 8)}, head...)
	for rest := data[len(head):]; len(rest) > 0; {
		chunk := rest
		if len(chunk) > nextChunkSize {
			chunk = chunk[:nextChunkSize]
		}
		rest = rest[len(chunk):]
		isLast := byte(0)
		if len(rest) == 0 {
			isLast = 1
		}
		next = append(next, append([]byte{isLast, byte(len(chunk)), byte(len(chunk) >> 8)}, chunk...))
	}
	return first, next
}

// readAssignments reads the assignments of all remappable buttons of one profile
func (t *transport) readAssignments(target byte, profile int) (map[int]*KeyAssignment, error) {
	data, err := t.readChunked(target, cmdGetKeyMapFirst, cmdGetKeyMapNext, byte(profile), 0)
	if err != nil {
		return nil, err
	}
	return parseAssignments(data)
}

// writeAssignment writes the assignment of one button (first write + following writes, each wrapped in keep-alives)
func (t *transport) writeAssignment(target byte, profile, button int, a *KeyAssignment, maxMacroEvents int) error {
	data, err := encodeAssignment(button, a, maxMacroEvents)
	if err != nil {
		return err
	}
	first, next := writeChunks(byte(profile), data)
	if _, err := t.write(target, cmdSetKeyMapFirst, first...); err != nil {
		return err
	}
	for _, b := range next {
		if _, err := t.write(target, cmdSetKeyMapNext, b...); err != nil {
			return err
		}
	}
	return nil
}
