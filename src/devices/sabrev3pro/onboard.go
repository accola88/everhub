package sabrev3pro

// License: GPL-3.0 or later
//
// Onboard button assignments beyond single remaps: macros, text, reading back what the mouse holds, and a generic
// writer with explicit trigger options. Formats: see docs/devices/sabrev3pro/onboard-formats.md.
// Driver.SetButton (remap.go) stays as it is; this file only adds.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	macroMagic        = 12460
	textMagic         = 940
	macroHeaderSize   = 16
	macroBlockSize    = 8
	remapHeaderSize   = 8 // magic, type, duration, 3 reserved
	maxMacroBlocks    = (maxButtonFile - macroHeaderSize) / macroBlockSize
	textHeaderSize    = 16
	nativeMappingFlag = 1 // bit in the key mappings file: the button keeps its native function

	// Left is button 0 (left click). Its action file is not assignmentFile + 0 (that is the assignment list itself):
	// it is 28006. The other buttons keep their file at 28000 + button.
	Left           Button = 0
	leftActionFile        = 28006

	maxTextLength = 900 // characters of a text action
)

// errNoLeftClick: the change would leave no button with a left click
var errNoLeftClick = errors.New("at least one button must keep the left click")

// actionFileOf is the action file that holds a button's assignment
func actionFileOf(button Button) uint16 {
	if button == Left {
		return leftActionFile
	}
	return assignmentFile + uint16(button)
}

// Options of an assignment record (u16 bit set); only the bits the driver writes or reads are named
const (
	OptPress            uint16 = 0x0001 // the action starts when the button is pressed
	OptEndOnOtherAction uint16 = 0x0010 // the action ends when another action starts
	OptEndOnProfile     uint16 = 0x0020 // the action ends on a profile change
	OptEndOnRelease     uint16 = 0x0040 // the action ends when the button is released

	// OptionsSingle is the record of a single action, which lasts while the button is held (0x61)
	OptionsSingle = OptPress | OptEndOnProfile | OptEndOnRelease

	// OptionsRunToEnd plays a macro (or types a text) to its end; another action or a profile change ends it (0x31)
	OptionsRunToEnd = OptPress | OptEndOnOtherAction | OptEndOnProfile
	// OptionsWhileHeld is OptionsRunToEnd that also ends when the button is released (0x71): "execute while held".
	// Records written by older versions use 0x41, which has the release bit too.
	OptionsWhileHeld = OptionsRunToEnd | OptEndOnRelease
)

// validateText checks a text action: 1 to 900 printable ASCII characters (32 to 126) and line feeds
func validateText(text string) error {
	if text == "" {
		return errors.New("empty text")
	}
	if len(text) > maxTextLength {
		return fmt.Errorf("text too long for the mouse: %d characters, at most %d", len(text), maxTextLength)
	}
	for i := 0; i < len(text); i++ {
		if c := text[i]; (c < 32 || c > 126) && c != '\n' {
			return fmt.Errorf("character %d of the text cannot be typed by the mouse (only printable ASCII and line breaks)", i+1)
		}
	}
	return nil
}

// ValidateText is the check a text assignment must pass (for callers outside the package): 1 to 900 printable ASCII
// characters and line feeds
func ValidateText(text string) error { return validateText(text) }

// buildText is the text action file for a validated text: the count is the number of characters, no delay between
// them and no second action
func buildText(text string) ([]byte, error) {
	if err := validateText(text); err != nil {
		return nil, err
	}
	return encodeText(TextAction{Count: uint16(len(text)), Text: text})
}

// leftClick reports whether an action file is a remap to mouse button 1
func leftClick(data []byte) bool {
	a, err := parseRemap(data)
	return err == nil && a.Kind == MouseButton && len(a.Codes) == 1 && a.Codes[0] == 1
}

// MacroEventType is one onboard macro event
type MacroEventType byte

const (
	MacroKeyPress MacroEventType = iota + 1
	MacroKeyRelease
	MacroMousePress
	MacroMouseRelease
	MacroMove
	MacroMoveAbsolute
	MacroDelay
	MacroRandomDelay
	MacroScrollVertical
	MacroScrollHorizontal
	MacroShortMove
	MacroShortDelay
	MacroShortRandomDelay
	MacroLongDelay
)

// MacroEvent is one event of an onboard macro. A and B carry the event's values (key, button, ms, x/y, min/max)
type MacroEvent struct {
	Type MacroEventType
	A, B int
}

// TextAction is the onboard text format (typed by the mouse itself)
type TextAction struct {
	CharacterDelay uint32
	Count          uint16
	SecondAction   uint16
	Text           string
}

// OnboardAssignment is what one button holds in the mouse
type OnboardAssignment struct {
	Native  bool // native function (no assignment)
	Options uint16
	Remap   *Action
	Macro   []MacroEvent
	Text    *TextAction
	Raw     []byte // action file as read, for comparisons
}

func (e MacroEvent) size() int {
	switch e.Type {
	case MacroKeyPress, MacroKeyRelease, MacroMousePress, MacroMouseRelease, MacroScrollVertical, MacroScrollHorizontal, MacroShortDelay:
		return 2
	case MacroMove, MacroMoveAbsolute, MacroRandomDelay:
		return 5
	case MacroDelay:
		return 3
	case MacroShortMove, MacroShortRandomDelay, MacroLongDelay:
		return 4
	}
	return 0
}

func twelveBits(a, b int) []byte {
	if a < 0 {
		a += 4096
	}
	if b < 0 {
		b += 4096
	}
	return []byte{byte(a >> 4), byte((a&15)<<4 | (b>>8)&15), byte(b)}
}

func fromTwelveBits(p []byte, signed bool) (int, int) {
	a := int(p[0])<<4 | int(p[1])>>4
	b := int(p[1]&15)<<8 | int(p[2])
	if signed {
		if a >= 2048 {
			a -= 4096
		}
		if b >= 2048 {
			b -= 4096
		}
	}
	return a, b
}

func (e MacroEvent) validate() error {
	in := func(v, lo, hi int) bool { return v >= lo && v <= hi }
	ok := true
	switch e.Type {
	case MacroKeyPress, MacroKeyRelease, MacroMousePress, MacroMouseRelease, MacroShortDelay:
		ok = in(e.A, 0, 255) && (e.Type == MacroShortDelay || e.A > 0)
	case MacroScrollVertical, MacroScrollHorizontal:
		ok = in(e.A, -128, 127)
	case MacroMove, MacroMoveAbsolute:
		ok = in(e.A, -32768, 65535) && in(e.B, -32768, 65535)
	case MacroDelay:
		ok = in(e.A, 0, 65535)
	case MacroRandomDelay:
		ok = in(e.A, 0, 65535) && in(e.B, e.A, 65535)
	case MacroShortMove:
		ok = in(e.A, -2048, 2047) && in(e.B, -2048, 2047)
	case MacroShortRandomDelay:
		ok = in(e.A, 0, 4095) && in(e.B, e.A, 4095)
	case MacroLongDelay:
		ok = in(e.A, 0, 1<<24-1)
	default:
		return fmt.Errorf("unknown macro event type %d", e.Type)
	}
	if !ok {
		return fmt.Errorf("macro event %d out of range (%d, %d)", e.Type, e.A, e.B)
	}
	return nil
}

func (e MacroEvent) encode() []byte {
	out := []byte{byte(e.Type)}
	switch e.Type {
	case MacroKeyPress, MacroKeyRelease, MacroMousePress, MacroMouseRelease, MacroScrollVertical, MacroScrollHorizontal, MacroShortDelay:
		out = append(out, byte(e.A))
	case MacroMove, MacroMoveAbsolute, MacroRandomDelay:
		out = binary.LittleEndian.AppendUint16(out, uint16(e.A))
		out = binary.LittleEndian.AppendUint16(out, uint16(e.B))
	case MacroDelay:
		out = binary.LittleEndian.AppendUint16(out, uint16(e.A))
	case MacroShortMove:
		out = append(out, twelveBits(e.A, e.B)...)
	case MacroShortRandomDelay:
		out = append(out, twelveBits(e.A, e.B)...)
	case MacroLongDelay:
		out = append(out, byte(e.A), byte(e.A>>8), byte(e.A>>16))
	}
	return out
}

// encodeMacro packs events into 8-byte blocks behind the 16-byte header; an event never crosses a block
func encodeMacro(events []MacroEvent) ([]byte, error) {
	if len(events) == 0 {
		return nil, errors.New("empty macro")
	}
	out := make([]byte, macroHeaderSize)
	binary.LittleEndian.PutUint16(out, macroMagic)
	used := 0
	for _, e := range events {
		if err := e.validate(); err != nil {
			return nil, err
		}
		data := e.encode()
		if used+len(data) > macroBlockSize {
			out = append(out, make([]byte, macroBlockSize-used)...)
			used = 0
		}
		out = append(out, data...)
		used = (used + len(data)) % macroBlockSize
	}
	if used > 0 {
		out = append(out, make([]byte, macroBlockSize-used)...)
	}
	blocks := (len(out) - macroHeaderSize) / macroBlockSize
	if blocks > maxMacroBlocks {
		return nil, fmt.Errorf("macro too long for the mouse: %d blocks, at most %d", blocks, maxMacroBlocks)
	}
	binary.LittleEndian.PutUint16(out[2:], uint16(blocks))
	return out, nil
}

// parseMacro reads a macro file; zero bytes pad the end of a block
func parseMacro(data []byte) ([]MacroEvent, error) {
	if len(data) < macroHeaderSize || binary.LittleEndian.Uint16(data) != macroMagic {
		return nil, errors.New("not a SABRE macro file")
	}
	blocks := int(binary.LittleEndian.Uint16(data[2:]))
	end := macroHeaderSize + blocks*macroBlockSize
	if end > len(data) {
		return nil, errors.New("truncated SABRE macro file")
	}
	var events []MacroEvent
	for block := macroHeaderSize; block < end; block += macroBlockSize {
		for i := block; i < block+macroBlockSize; {
			e := MacroEvent{Type: MacroEventType(data[i])}
			if data[i] == 0 {
				break // rest of the block is padding
			}
			n := e.size()
			if n == 0 || i+n > block+macroBlockSize {
				return nil, fmt.Errorf("invalid SABRE macro event %d", data[i])
			}
			p := data[i+1 : i+n]
			switch e.Type {
			case MacroKeyPress, MacroKeyRelease, MacroMousePress, MacroMouseRelease, MacroShortDelay:
				e.A = int(p[0])
			case MacroScrollVertical, MacroScrollHorizontal:
				e.A = int(int8(p[0]))
			case MacroMove, MacroMoveAbsolute:
				e.A, e.B = int(int16(binary.LittleEndian.Uint16(p))), int(int16(binary.LittleEndian.Uint16(p[2:])))
				if e.Type == MacroMoveAbsolute {
					e.A, e.B = int(binary.LittleEndian.Uint16(p)), int(binary.LittleEndian.Uint16(p[2:]))
				}
			case MacroRandomDelay:
				e.A, e.B = int(binary.LittleEndian.Uint16(p)), int(binary.LittleEndian.Uint16(p[2:]))
			case MacroDelay:
				e.A = int(binary.LittleEndian.Uint16(p))
			case MacroShortMove:
				e.A, e.B = fromTwelveBits(p, true)
			case MacroShortRandomDelay:
				e.A, e.B = fromTwelveBits(p, false)
			case MacroLongDelay:
				e.A = int(p[0]) | int(p[1])<<8 | int(p[2])<<16
			}
			events = append(events, e)
			i += n
		}
	}
	return events, nil
}

func encodeText(t TextAction) ([]byte, error) {
	if t.Text == "" {
		return nil, errors.New("empty text")
	}
	out := binary.LittleEndian.AppendUint16(nil, textMagic)
	out = binary.LittleEndian.AppendUint32(out, t.CharacterDelay)
	out = binary.LittleEndian.AppendUint16(out, t.Count)
	out = binary.LittleEndian.AppendUint16(out, t.SecondAction)
	out = append(out, make([]byte, 6)...)
	out = append(out, t.Text...)
	if len(out) > maxButtonFile {
		return nil, errors.New("text too long for the mouse")
	}
	return out, nil
}

func parseText(data []byte) (*TextAction, error) {
	if len(data) < textHeaderSize || binary.LittleEndian.Uint16(data) != textMagic {
		return nil, errors.New("not a SABRE text file")
	}
	text := bytes.TrimRight(data[textHeaderSize:], "\x00")
	return &TextAction{
		CharacterDelay: binary.LittleEndian.Uint32(data[2:]),
		Count:          binary.LittleEndian.Uint16(data[6:]),
		SecondAction:   binary.LittleEndian.Uint16(data[8:]),
		Text:           string(text),
	}, nil
}

// parseRemap reads a remap action file (the inverse of Action.encode)
func parseRemap(data []byte) (*Action, error) {
	if len(data) < remapHeaderSize+1 || binary.LittleEndian.Uint16(data) != remapMagic {
		return nil, errors.New("not a SABRE remap file")
	}
	a := &Action{Kind: ActionKind(data[2]), DurationMS: binary.LittleEndian.Uint16(data[3:])}
	p := data[remapHeaderSize:]
	switch a.Kind {
	case Keyboard:
		n := int(p[0])
		if n == 0 || len(p) < 1+n {
			return nil, errors.New("truncated SABRE keyboard remap")
		}
		for _, c := range p[1 : 1+n] {
			a.Codes = append(a.Codes, uint16(c))
		}
	case MouseButton:
		a.Codes = []uint16{uint16(p[0])}
	case Consumer, Internal, gamepadButton:
		if len(p) < 2 {
			return nil, errors.New("truncated SABRE remap")
		}
		a.Codes = []uint16{binary.LittleEndian.Uint16(p)}
	default:
		return nil, fmt.Errorf("unknown SABRE remap kind %d", a.Kind)
	}
	return a, nil
}

const gamepadButton ActionKind = 5 // parsed only, not written for this mouse

// parseAction recognises the action file by its magic
func parseAction(data []byte, out *OnboardAssignment) error {
	if len(data) < 2 {
		return errors.New("empty SABRE action file")
	}
	var err error
	switch binary.LittleEndian.Uint16(data) {
	case remapMagic:
		out.Remap, err = parseRemap(data)
	case macroMagic:
		out.Macro, err = parseMacro(data)
	case textMagic:
		out.Text, err = parseText(data)
	default:
		err = fmt.Errorf("unknown SABRE action file magic %d", binary.LittleEndian.Uint16(data))
	}
	return err
}

// buttonRecord finds a button's first assignment (file and options) in the assignment list
func buttonRecord(data []byte, button Button) (file uint16, options uint16, found bool, err error) {
	if len(data) < 4 || binary.LittleEndian.Uint16(data) != assignmentMagic {
		return 0, 0, false, errors.New("unknown SABRE button assignment format")
	}
	for offset := 4; offset < len(data); {
		entry := data[offset:]
		if len(entry) < 4 {
			return 0, 0, false, errors.New("truncated SABRE button assignment header")
		}
		size := 4 + 4*int(entry[1])
		if size > len(entry) {
			return 0, 0, false, errors.New("truncated SABRE button action list")
		}
		if entry[0] == byte(button) && entry[1] > 0 {
			return binary.LittleEndian.Uint16(entry[4:]), binary.LittleEndian.Uint16(entry[6:]), true, nil
		}
		offset += size
	}
	return 0, 0, false, nil
}

// replaceButtonRecord is replaceButtonAssignment with explicit trigger options
func replaceButtonRecord(data []byte, button Button, file, options uint16, assigned bool) ([]byte, error) {
	next, err := replaceButtonAssignment(data, button, file, assigned)
	if err != nil || !assigned {
		return next, err
	}
	// replaceButtonAssignment writes the single-action options (0x61); set the requested ones in that record
	for offset := 4; offset < len(next); {
		size := 4 + 4*int(next[offset+1])
		if next[offset] == byte(button) {
			binary.LittleEndian.PutUint16(next[offset+6:], options)
			break
		}
		offset += size
	}
	return next, nil
}

// OnboardFiles are the onboard files ReadButtonFiles returns: key mappings, assignment list and the action files
var OnboardFiles = []uint16{keyMappingsFile, assignmentFile, assignmentFile + 1, assignmentFile + 2, assignmentFile + 3,
	assignmentFile + 4, assignmentFile + 6}

// ReadButtonFiles returns the raw bytes of the onboard button files (diagnostics, read only: the same open / describe /
// read / close commands as ReadButtons). A file that cannot be read has an error entry instead of data.
func (d *Driver) ReadButtonFiles() (map[uint16][]byte, map[uint16]error, error) {
	data, failed := map[uint16][]byte{}, map[uint16]error{}
	err := d.configure(true, func(address, session byte) error {
		for _, file := range OnboardFiles {
			raw, err := d.readButtonFile(address, session, file)
			if err != nil {
				failed[file] = err
				continue
			}
			data[file] = raw
		}
		return nil
	})
	return data, failed, err
}

// ReadButtons reads what the five buttons (left, right, middle, back, forward) hold in the mouse. Read only (the files
// are opened for reading; the operating mode is switched to host and back like every configuration access).
func (d *Driver) ReadButtons() (map[Button]OnboardAssignment, error) {
	out := map[Button]OnboardAssignment{}
	err := d.configure(true, func(address, session byte) error {
		mappings, err := d.readButtonFile(address, session, keyMappingsFile)
		if err != nil {
			return err
		}
		assignments, err := d.readButtonFile(address, session, assignmentFile)
		if err != nil {
			return err
		}
		for button := Left; button <= Forward; button++ {
			if len(mappings) <= int(button) {
				return errors.New("short SABRE button mappings file")
			}
			a := OnboardAssignment{Native: mappings[button]&nativeMappingFlag != 0}
			file, options, found, err := buttonRecord(assignments, button)
			if err != nil {
				return err
			}
			if !a.Native && found {
				a.Options = options
				raw, err := d.readButtonFile(address, session, file)
				if err != nil {
					return err
				}
				a.Raw = raw
				if err := parseAction(raw, &a); err != nil {
					return fmt.Errorf("button %d: %w", button, err)
				}
			}
			out[button] = a
		}
		return nil
	})
	return out, err
}

// WriteButton stores an action file for a button with the given trigger options. nil data restores the native
// function. Like SetButton it keeps the other buttons' records and restores every file if a write fails.
//
// The left button can be assigned too, as long as one of the five buttons still gives a left click afterwards (the
// left button itself natively, or any button remapped to mouse button 1): otherwise errNoLeftClick, nothing written.
// The record of button 5 (the mouse's own DPI button) and every other record stay as they are.
func (d *Driver) WriteButton(button Button, data []byte, options uint16) error {
	if button > Forward {
		return fmt.Errorf("unsupported remap button %d", button)
	}
	if len(data) > maxButtonFile {
		return errors.New("SABRE action file too large")
	}
	return d.configure(true, func(address, session byte) error {
		actionFile := actionFileOf(button)
		mappings, err := d.readButtonFile(address, session, keyMappingsFile)
		if err != nil {
			return err
		}
		if len(mappings) <= int(button) {
			return errors.New("short SABRE button mappings file")
		}
		assignments, err := d.readButtonFile(address, session, assignmentFile)
		if err != nil {
			return err
		}
		nextAssignments, err := replaceButtonRecord(assignments, button, actionFile, options, data != nil)
		if err != nil {
			return err
		}
		if remains, err := d.leftClickRemains(address, session, mappings, assignments, button, data); err != nil {
			return err
		} else if !remains {
			return errNoLeftClick
		}
		nextMappings := bytes.Clone(mappings)
		if data == nil {
			nextMappings[button] |= nativeMappingFlag
		} else {
			nextMappings[button] &^= nativeMappingFlag
		}

		type change struct {
			file       uint16
			before, to []byte
		}
		var changes []change
		if data != nil {
			previous, err := d.readButtonFile(address, session, actionFile)
			if err != nil {
				return err
			}
			changes = append(changes, change{actionFile, previous, data})
		}
		changes = append(changes, change{assignmentFile, assignments, nextAssignments},
			change{keyMappingsFile, mappings, nextMappings})

		for i, c := range changes {
			if bytes.Equal(c.before, c.to) {
				continue
			}
			if err := d.writeButtonFile(address, session, c.file, c.to); err != nil {
				for j := i; j >= 0; j-- {
					old := changes[j]
					if bytes.Equal(old.before, old.to) {
						continue
					}
					if restore := d.writeButtonFile(address, session, old.file, old.before); restore != nil {
						err = errors.Join(err, fmt.Errorf("restore file %d: %w", old.file, restore))
					}
				}
				return err
			}
		}
		return nil
	})
}

// leftClickRemains reports whether one of the five buttons gives a left click once button holds data (nil = native
// function): the left button while it is native, or a button remapped to mouse button 1. The files of the other buttons
// are read as they are now; the cheap checks come first.
func (d *Driver) leftClickRemains(address, session byte, mappings, assignments []byte, button Button, data []byte) (bool, error) {
	if len(mappings) <= int(Forward) {
		return false, errors.New("short SABRE button mappings file")
	}
	switch {
	case data != nil && leftClick(data): // the written button itself is a left click
		return true, nil
	case button == Left && data == nil: // the left button back to its native function
		return true, nil
	case button != Left && mappings[Left]&nativeMappingFlag != 0: // the left button is untouched and native
		return true, nil
	}
	for b := Left; b <= Forward; b++ {
		if b == button || mappings[b]&nativeMappingFlag != 0 {
			continue // native right, middle, back and forward are no left click
		}
		file, _, found, err := buttonRecord(assignments, b)
		if err != nil {
			return false, err
		}
		if !found {
			continue
		}
		raw, err := d.readButtonFile(address, session, file)
		if err != nil {
			return false, err
		}
		if leftClick(raw) {
			return true, nil
		}
	}
	return false, nil
}
