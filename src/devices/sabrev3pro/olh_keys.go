package sabrev3pro

// License: GPL-3.0 or later
//
// OpenLinkHub integration, stage 3: button assignments stored in the mouse. The mouse exposes the same shape as
// the other mice (KeyAssignment, KeyAssignmentTypes, UpdateDeviceKeyAssignment), so the existing pages and the
// existing request (POST /api/mouse/updateKeyAssignment) work. Only the types the mouse can store are offered:
// media keys, DPI +/-/cycle, keyboard, sniper, mouse buttons, macros from OpenLinkHub's macro editor, which are
// translated into the mouse's own macro format, and text. What the page shows is read back from the mouse.
//
// Types 24 and 25 are new for this mouse (no other driver uses these numbers):
//
//	24 DPI Cycle  the mouse steps to the next enabled DPI stage; no value
//	25 Text       the mouse types a text of up to 900 printable ASCII characters (and line breaks). Like the ids of other
//	              devices, the text travels in KeyAssignment.DeviceId (request field keyAssignmentValueString), in both
//	              directions: written by UpdateDeviceKeyAssignment / AssignButton, read back in KeyAssignment[key].DeviceId.
//
// A macro assignment keeps its "execute while held" choice in KeyAssignment.ActionHold: on = the macro stops when the
// button is released (options 0x71), off = it plays to the end (0x31, the default for a new macro).
//
// The left button (key 1) can be assigned like the others, as long as one button keeps a left click (AssignButton answers
// ResultNoLeftClick otherwise and writes nothing).

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/inputmanager"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/macro"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// buttons by the key numbers of the mouse pages (bit numbers, as the other SABRE drivers)
var keyButtons = map[int]Button{1: Left, 2: Right, 4: Middle, 8: Back, 16: Forward}

var keyNames = map[int]string{1: "Left Button", 2: "Right Button", 4: "Middle Button", 8: "Back", 16: "Forward"}

// assignment types the mouse can store (names as the other mice, so the pages translate them)
func keyAssignmentTypes() map[int]string {
	return map[int]string{1: "Media Keys", 2: "DPI +", 3: "Keyboard", 4: "DPI -", 8: "Sniper", 9: "Mouse", 10: "Macro",
		typeDPICycle: "DPI Cycle", typeText: "Text"}
}

// Foreign kinds: assignments in the mouse that OpenLinkHub cannot show as one of its types (set by other software)
const (
	foreignCombo   = "combo"
	foreignMacro   = "macro"
	foreignText    = "text"
	foreignOther   = "other"
	macroMaxEvents = 4096

	typeDPICycle = 24 // assignment type: the mouse's DPI cycle function (internal function 6)
	typeText     = 25 // assignment type: text typed by the mouse (the text is in KeyAssignment.DeviceId)
)

// replaceable in tests: macro lookup and the folder for the macro fingerprints
var (
	macroByID   = macro.GetProfile
	keyStoreDir = func() string { return filepath.Join(config.GetConfig().ConfigPath, "database", "key-assignments") }
)

// storedMacro remembers which OpenLinkHub macro a button's macro file came from
type storedMacro struct {
	MacroID int    `json:"macroId"`
	Sum     string `json:"sum"`
}

func fingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// storePath is the macro fingerprint file of this mouse: sabrev3pro-<serial>.json. The serial is the USB serial (see
// deviceSerial) and cannot hold a path separator; the name is kept to letters, digits and dashes here too, so no
// serial can ever leave the folder.
func (d *Device) storePath() string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '_'
	}, d.Serial)
	return filepath.Join(keyStoreDir(), "sabrev3pro-"+name+".json")
}

func (d *Device) loadStore() map[string]storedMacro {
	out := map[string]storedMacro{}
	if data, err := os.ReadFile(d.storePath()); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

func (d *Device) saveStore(store map[string]storedMacro) {
	data, err := json.MarshalIndent(store, "", "    ")
	if err == nil {
		err = os.WriteFile(d.storePath(), data, 0644)
	}
	if err != nil {
		logEvent("warn", logger.Fields{"serial": d.Serial, "error": err}, "SABRE v3 PRO: unable to save the macro assignments")
	}
}

// defaultKeys is the page shape before anything was read
func defaultKeys() map[int]inputmanager.KeyAssignment {
	out := map[int]inputmanager.KeyAssignment{}
	for key, name := range keyNames {
		out[key] = inputmanager.KeyAssignment{Name: name, Default: true, ButtonIndex: key}
	}
	return out
}

// toPage turns what a button holds into the page's representation; foreign = kind that cannot be shown
func toPage(a OnboardAssignment, stored storedMacro, haveStored bool) (ka inputmanager.KeyAssignment, foreign string) {
	switch {
	case a.Native:
		ka.Default = true
	case a.Remap != nil:
		r := a.Remap
		code := r.Codes[0]
		switch r.Kind {
		case Keyboard:
			if id, ok := olhKeyOfHID[code]; ok && len(r.Codes) == 1 {
				ka.ActionType, ka.ActionCommand = 3, id
			} else {
				foreign = foreignCombo
			}
		case MouseButton:
			if id, ok := olhMouseOfButton[code]; ok {
				ka.ActionType, ka.ActionCommand = 9, id
			} else {
				foreign = foreignOther
			}
		case Consumer:
			if id, ok := olhMediaOfUsage[code]; ok {
				ka.ActionType, ka.ActionCommand = 1, id
			} else {
				foreign = foreignOther
			}
		case Internal:
			foreign = foreignOther
			for t, f := range internalFunctions {
				if f == code {
					ka.ActionType, foreign = t, ""
					ka.ActionHold = t == 8 // sniper works while held
				}
			}
		default:
			foreign = foreignOther
		}
	case a.Macro != nil:
		// compare the parsed events re-encoded: padding the mouse may add after the blocks does not matter
		if canonical, err := encodeMacro(a.Macro); err == nil && haveStored && stored.Sum == fingerprint(canonical) {
			ka.ActionType, ka.ActionCommand, ka.IsMacro = 10, uint16(stored.MacroID), true
			ka.ActionHold = a.Options&OptEndOnRelease != 0 // 0x71 (and 0x41 of older versions): while held
		} else {
			foreign = foreignMacro
		}
	case a.Text != nil:
		// a text the mouse could not type by this page's rules (other characters, too long) stays foreign
		if validateText(a.Text.Text) == nil {
			ka.ActionType, ka.DeviceId = typeText, a.Text.Text
		} else {
			foreign = foreignText
		}
	default:
		foreign = foreignOther
	}
	return ka, foreign
}

// loadButtons reads the buttons from the mouse and updates the page data
func (d *Device) loadButtons() {
	if d.driver == nil {
		return
	}
	buttons, err := d.driver.ReadButtons()
	if err != nil {
		logEvent("warn", logger.Fields{"serial": d.Serial, "error": err}, "SABRE v3 PRO: unable to read the button assignments")
		return
	}
	store := d.loadStore()
	keys, foreign := defaultKeys(), map[int]string{}
	for key, button := range keyButtons {
		stored, have := store[fmt.Sprint(key)]
		ka, kind := toPage(buttons[button], stored, have)
		ka.Name, ka.ButtonIndex = keyNames[key], key
		keys[key] = ka
		if kind != "" {
			foreign[key] = kind
		}
	}
	d.mutex.Lock()
	d.KeyAssignment, d.KeyAssignmentForeign = keys, foreign // new maps: the JSON of the device may be read meanwhile
	d.mutex.Unlock()
}

// buildAction translates a page assignment into the action file and trigger options for the mouse. A macro runs to its
// end (0x31) or, with ActionHold, while the button is held (0x71); a text always runs to its end (0x31).
func buildAction(ka inputmanager.KeyAssignment) (data []byte, options uint16, macroID int, err error) {
	if ka.Default {
		return nil, 0, 0, nil
	}
	var action *Action
	switch ka.ActionType {
	case 1:
		if code, ok := consumerKeys[ka.ActionCommand]; ok {
			action = &Action{Kind: Consumer, Codes: []uint16{code}}
		}
	case 2, 4, 8, typeDPICycle:
		action = &Action{Kind: Internal, Codes: []uint16{internalFunctions[ka.ActionType]}}
	case 3:
		if code, ok := hidKeys[ka.ActionCommand]; ok {
			action = &Action{Kind: Keyboard, Codes: []uint16{code}}
		}
	case 9:
		if code, ok := mouseButtons[ka.ActionCommand]; ok {
			action = &Action{Kind: MouseButton, Codes: []uint16{code}}
		}
	case 10:
		m := macroByID(int(ka.ActionCommand))
		if m == nil {
			return nil, 0, 0, fmt.Errorf("macro %d not found", ka.ActionCommand)
		}
		events, err := compileMacro(m)
		if err != nil {
			return nil, 0, 0, err
		}
		data, err = encodeMacro(events)
		options = OptionsRunToEnd
		if ka.ActionHold {
			options = OptionsWhileHeld
		}
		return data, options, m.Id, err
	case typeText:
		data, err = buildText(ka.DeviceId)
		return data, OptionsRunToEnd, 0, err
	default:
		return nil, 0, 0, fmt.Errorf("assignment type %d cannot be stored in the mouse", ka.ActionType)
	}
	if action == nil {
		return nil, 0, 0, fmt.Errorf("value %d of type %d cannot be stored in the mouse", ka.ActionCommand, ka.ActionType)
	}
	data, err = action.encode()
	return data, OptionsSingle, 0, err
}

// delayEvent picks the shortest delay event for ms
func delayEvent(ms int) MacroEvent {
	switch {
	case ms <= 255:
		return MacroEvent{Type: MacroShortDelay, A: ms}
	case ms <= 65535:
		return MacroEvent{Type: MacroDelay, A: ms}
	default:
		return MacroEvent{Type: MacroLongDelay, A: ms}
	}
}

// macroKey is a key code inside a macro file. The mouse expects modifiers as 105-111 inside macro files, so F14-F20
// (the same codes) cannot be used in macros.
func macroKey(code uint16) (int, error) {
	if code >= 0x69 && code <= 0x6f {
		return 0, errors.New("F14–F20 cannot be used in macros stored in the mouse")
	}
	if code >= 0xe0 && code <= 0xe6 {
		return int(code-0xe0) + 105, nil
	}
	return int(code), nil
}

// compileMacro translates an OpenLinkHub macro into onboard events, with the same meaning as the software playback:
// keyboard actions tap (or hold until the end with "hold"), mouse actions click, delays wait, text is typed on US
// key positions, mouse moves are relative.
func compileMacro(m *macro.Macro) ([]MacroEvent, error) {
	indexes := make([]int, 0, len(m.Actions))
	for i := range m.Actions {
		indexes = append(indexes, i)
	}
	sort.Ints(indexes)
	var events, held []MacroEvent
	tap := func(code int) {
		events = append(events, MacroEvent{Type: MacroKeyPress, A: code}, MacroEvent{Type: MacroKeyRelease, A: code})
	}
	for _, i := range indexes {
		a := m.Actions[i]
		switch a.ActionType {
		case 1, 3:
			hid, ok := hidKeys[a.ActionCommand]
			if !ok {
				return nil, fmt.Errorf("macro step %d: this key cannot be stored in the mouse (media keys are not possible in onboard macros)", i+1)
			}
			code, err := macroKey(hid)
			if err != nil {
				return nil, fmt.Errorf("macro step %d: %w", i+1, err)
			}
			if a.ActionHold {
				events = append(events, MacroEvent{Type: MacroKeyPress, A: code})
				held = append(held, MacroEvent{Type: MacroKeyRelease, A: code})
			} else {
				tap(code)
			}
		case 9:
			button, ok := mouseButtons[a.ActionCommand]
			if !ok {
				return nil, fmt.Errorf("macro step %d: unknown mouse button", i+1)
			}
			events = append(events, MacroEvent{Type: MacroMousePress, A: int(button)}, MacroEvent{Type: MacroMouseRelease, A: int(button)})
		case 5:
			if a.ActionDelay > 0 {
				events = append(events, delayEvent(int(a.ActionDelay)))
			}
		case 6:
			repeat := max(int(a.ActionRepeat), 1)
			for r := 0; r < repeat; r++ {
				for _, c := range a.ActionText {
					key, ok := textKeys[c]
					if !ok {
						return nil, fmt.Errorf("macro step %d: the character %q cannot be typed by the mouse", i+1, c)
					}
					if key[1] == 1 {
						shift, _ := macroKey(hidLeftShift)
						events = append(events, MacroEvent{Type: MacroKeyPress, A: shift})
						tap(int(key[0]))
						events = append(events, MacroEvent{Type: MacroKeyRelease, A: shift})
					} else {
						tap(int(key[0]))
					}
				}
				if r < repeat-1 && a.ActionRepeatDelay > 0 {
					events = append(events, delayEvent(int(a.ActionRepeatDelay)))
				}
			}
		case 20:
			if a.MousePositionAbsolute {
				return nil, fmt.Errorf("macro step %d: absolute mouse positions cannot be stored in the mouse", i+1)
			}
			repeat := max(int(a.ActionRepeat), 1)
			for r := 0; r < repeat; r++ {
				x, y := a.MousePositionX, a.MousePositionY
				if x >= -2048 && x <= 2047 && y >= -2048 && y <= 2047 {
					events = append(events, MacroEvent{Type: MacroShortMove, A: x, B: y})
				} else {
					events = append(events, MacroEvent{Type: MacroMove, A: x, B: y})
				}
				if r < repeat-1 && a.ActionRepeatDelay > 0 {
					events = append(events, delayEvent(int(a.ActionRepeatDelay)))
				}
			}
		default:
			return nil, fmt.Errorf("macro step %d: action type %d cannot be stored in the mouse", i+1, a.ActionType)
		}
		if len(events) > macroMaxEvents {
			return nil, errors.New("macro too long for the mouse")
		}
	}
	for i := len(held) - 1; i >= 0; i-- {
		events = append(events, held[i])
	}
	if len(events) == 0 {
		return nil, errors.New("the macro has no steps the mouse can play")
	}
	return events, nil
}

// UpdateDeviceKeyAssignment stores a button assignment in the mouse. 1 = stored, 2 = refused or failed (see the log).
// This is the answer the generic request (POST /api/mouse/updateKeyAssignment) understands; AssignButton tells why.
func (d *Device) UpdateDeviceKeyAssignment(keyIndex int, keyAssignment inputmanager.KeyAssignment) uint8 {
	if d.AssignButton(keyIndex, keyAssignment) == ResultOK {
		return 1
	}
	return 2
}

// AssignButton stores a button assignment in the mouse (key 1 left, 2 right, 4 middle, 8 back, 16 forward) and answers
// with a Result code: ResultOK, ResultNoLeftClick (nothing written: no button would give a left click), ResultInvalid
// (type or value not storable), ResultInvalidText (type 25 with a text the mouse cannot type) or ResultFailed.
func (d *Device) AssignButton(keyIndex int, keyAssignment inputmanager.KeyAssignment) uint8 {
	button, ok := keyButtons[keyIndex]
	d.mutex.Lock()
	connected := d.Connected
	d.mutex.Unlock()
	if !ok || !connected || d.driver == nil {
		return ResultFailed
	}
	data, options, macroID, err := buildAction(keyAssignment)
	if err != nil {
		logEvent("warn", logger.Fields{"serial": d.Serial, "key": keyIndex, "error": err}, "SABRE v3 PRO: assignment refused")
		if !keyAssignment.Default && keyAssignment.ActionType == typeText {
			return ResultInvalidText
		}
		return ResultInvalid
	}
	if err := d.driver.WriteButton(button, data, options); err != nil {
		if errors.Is(err, errNoLeftClick) {
			logEvent("warn", logger.Fields{"serial": d.Serial, "key": keyIndex}, "SABRE v3 PRO: assignment refused, no button would keep the left click")
			return ResultNoLeftClick
		}
		logEvent("error", logger.Fields{"serial": d.Serial, "key": keyIndex, "error": err}, "SABRE v3 PRO: unable to store the assignment")
		d.loadButtons()
		return ResultFailed
	}
	store := d.loadStore()
	if macroID > 0 {
		store[fmt.Sprint(keyIndex)] = storedMacro{MacroID: macroID, Sum: fingerprint(data)}
	} else {
		delete(store, fmt.Sprint(keyIndex))
	}
	d.saveStore(store)
	d.loadButtons()
	return ResultOK
}
