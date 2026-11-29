package sabrev3pro

// License: GPL-3.0 or later

import (
	im "OpenLinkHub/src/inputmanager"
	"OpenLinkHub/src/macro"
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// the left button is key 1; the buttons of the emulated mouse start in the factory state (all native)

func assertNoFileWrites(t *testing.T, emu *bragiEmu, before int, what string) {
	t.Helper()
	if len(emu.fileWrites) != before {
		t.Fatalf("%s wrote files %v", what, emu.fileWrites[before:])
	}
}

func TestLeftButtonCannotLoseTheLastLeftClick(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	mappings, list := bytes.Clone(files[keyMappingsFile]), bytes.Clone(files[assignmentFile])
	before := len(emu.fileWrites)

	// the factory state: the left button is the only left click, so it cannot be given another job
	for name, ka := range map[string]im.KeyAssignment{
		"keyboard": {ActionType: 3, ActionCommand: im.KeyF13}, "DPI cycle": {ActionType: typeDPICycle}, "text": {ActionType: typeText, DeviceId: "x"},
		"right click": {ActionType: 9, ActionCommand: im.BtnRight},
	} {
		if got := d.AssignButton(1, ka); got != ResultNoLeftClick {
			t.Errorf("%s on the left button = %d, want %d", name, got, ResultNoLeftClick)
		}
		if got := d.UpdateDeviceKeyAssignment(1, ka); got != 2 {
			t.Errorf("%s through the generic path = %d, want 2", name, got)
		}
	}
	assertNoFileWrites(t, emu, before, "refused left button changes")
	if !bytes.Equal(files[keyMappingsFile], mappings) || !bytes.Equal(files[assignmentFile], list) {
		t.Fatal("files changed by a refused write")
	}
	if emu.props[0][propertyOperatingMode] != selfOperated {
		t.Fatal("operating mode not restored after a refusal")
	}

	// the left button as a left click itself is fine (it stays what it is)
	if got := d.AssignButton(1, im.KeyAssignment{ActionType: 9, ActionCommand: im.BtnLeft}); got != ResultOK {
		t.Fatalf("left button -> left click = %d", got)
	}
	if file, options, found, _ := buttonRecord(files[assignmentFile], Left); !found || file != 28006 || options != OptionsSingle {
		t.Fatalf("left record: file %d options %#x found %v", file, options, found)
	}
	if got := d.AssignButton(1, im.KeyAssignment{Default: true}); got != ResultOK {
		t.Fatalf("left button back to native = %d", got)
	}
}

func TestLeftButtonAssignmentWhenAnotherButtonClicksLeft(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	factoryMappings, factoryList := bytes.Clone(files[keyMappingsFile]), bytes.Clone(files[assignmentFile])

	// right button -> left click, then the left button may be reassigned
	if got := d.AssignButton(2, im.KeyAssignment{ActionType: 9, ActionCommand: im.BtnLeft}); got != ResultOK {
		t.Fatalf("right -> left click = %d", got)
	}
	if got := d.AssignButton(1, im.KeyAssignment{ActionType: 2}); got != ResultOK {
		t.Fatalf("left -> DPI + = %d", got)
	}
	// the left button's action file is 28006, its record has the button key 0, byte 0 of the key mappings is cleared
	if files[keyMappingsFile][0]&1 != 0 {
		t.Fatalf("key mappings % x: left still native", files[keyMappingsFile])
	}
	file, options, found, err := buttonRecord(files[assignmentFile], Left)
	if err != nil || !found || file != 28006 || options != OptionsSingle {
		t.Fatalf("left record: file %d options %#x found %v err %v", file, options, found, err)
	}
	action, err := parseRemap(files[28006])
	if err != nil || action.Kind != Internal || action.Codes[0] != 1 {
		t.Fatalf("file 28006 = %+v, %v", action, err)
	}
	// the assignment list file 28000 was not used as an action file (action file = 28000 + button 0 would have been it)
	if binary.LittleEndian.Uint16(files[assignmentFile]) != assignmentMagic {
		t.Fatal("the assignment list was overwritten")
	}
	if ka := d.KeyAssignment[1]; ka.Default || ka.ActionType != 2 || ka.Name != "Left Button" {
		t.Fatalf("read back %+v", ka)
	}
	// the record of button 5 (the mouse's own DPI button) is untouched
	if file, options, found, _ := buttonRecord(files[assignmentFile], 5); !found || file != 28005 || options != 2 {
		t.Fatalf("record of button 5 changed: file %d options %#x found %v", file, options, found)
	}

	// now the right button is the only left click: it cannot go away, neither reset nor reassigned
	before := len(emu.fileWrites)
	if got := d.AssignButton(2, im.KeyAssignment{Default: true}); got != ResultNoLeftClick {
		t.Fatalf("right back to native = %d", got)
	}
	if got := d.AssignButton(2, im.KeyAssignment{ActionType: 3, ActionCommand: im.KeyF13}); got != ResultNoLeftClick {
		t.Fatalf("right -> F13 = %d", got)
	}
	assertNoFileWrites(t, emu, before, "refused right button changes")
	// another button as a left click too: then the right one is free
	if got := d.AssignButton(16, im.KeyAssignment{ActionType: 9, ActionCommand: im.BtnLeft}); got != ResultOK {
		t.Fatalf("forward -> left click = %d", got)
	}
	if got := d.AssignButton(2, im.KeyAssignment{Default: true}); got != ResultOK {
		t.Fatalf("right back to native = %d", got)
	}
	// and the left button back to native returns everything to the factory files
	if got := d.AssignButton(16, im.KeyAssignment{Default: true}); got != ResultNoLeftClick {
		t.Fatalf("forward back to native while left is remapped = %d", got)
	}
	if got := d.AssignButton(1, im.KeyAssignment{Default: true}); got != ResultOK {
		t.Fatalf("left back to native = %d", got)
	}
	if got := d.AssignButton(16, im.KeyAssignment{Default: true}); got != ResultOK {
		t.Fatalf("forward back to native = %d", got)
	}
	if !bytes.Equal(files[keyMappingsFile], factoryMappings) || !bytes.Equal(files[assignmentFile], factoryList) {
		t.Fatalf("not the factory files again: mappings % x, list % x", files[keyMappingsFile], files[assignmentFile])
	}
}

// only a remap to mouse button 1 counts: a macro or another remap does not, whatever it does on the PC
func TestOnlyARemapToLeftClickCounts(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	put := func(button Button, data []byte, options uint16) {
		next, err := replaceButtonRecord(files[assignmentFile], button, actionFileOf(button), options, true)
		if err != nil {
			t.Fatal(err)
		}
		files[assignmentFile], files[actionFileOf(button)] = next, data
		files[keyMappingsFile][button] &^= 1
	}
	// state written by another tool: left button -> F13, right button -> a macro that clicks the left button
	f13, _ := (&Action{Kind: Keyboard, Codes: []uint16{0x68}}).encode()
	put(Left, f13, OptionsSingle)
	click, _ := encodeMacro([]MacroEvent{{Type: MacroMousePress, A: 1}, {Type: MacroMouseRelease, A: 1}})
	put(Right, click, OptionsRunToEnd)
	d.loadButtons()
	before := len(emu.fileWrites)
	if got := d.AssignButton(4, im.KeyAssignment{ActionType: 2}); got != ResultNoLeftClick {
		t.Fatalf("a change with no left click left = %d", got)
	}
	assertNoFileWrites(t, emu, before, "refused change")
	// giving any button a left click is accepted, and then everything else is allowed again
	if got := d.AssignButton(8, im.KeyAssignment{ActionType: 9, ActionCommand: im.BtnLeft}); got != ResultOK {
		t.Fatalf("back -> left click = %d", got)
	}
	if got := d.AssignButton(4, im.KeyAssignment{ActionType: 2}); got != ResultOK {
		t.Fatalf("middle -> DPI + = %d", got)
	}
}

func TestSetButtonOfTheDriverStillRefusesTheLeftButton(t *testing.T) {
	_, emu := keysMouse(t)
	driver, _ := New(emu, MouseID)
	if err := driver.SetButton(Left, &Action{Kind: Keyboard, Codes: []uint16{0x68}}); err == nil {
		t.Fatal("SetButton accepted the left button")
	}
}

func TestDPICycleAssignment(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	if d.KeyAssignmentTypes[typeDPICycle] != "DPI Cycle" || d.KeyAssignmentTypes[typeText] != "Text" {
		t.Fatalf("types %v", d.KeyAssignmentTypes)
	}
	for _, existing := range []int{0, 1, 2, 3, 4, 8, 9, 10} {
		if existing == typeDPICycle || existing == typeText {
			t.Fatalf("type %d clashes with an existing type", existing)
		}
	}
	if got := d.UpdateDeviceKeyAssignment(16, im.KeyAssignment{ActionType: typeDPICycle}); got != 1 {
		t.Fatalf("assign DPI cycle = %d", got)
	}
	action, err := parseRemap(files[28004])
	if err != nil || action.Kind != Internal || len(action.Codes) != 1 || action.Codes[0] != 6 {
		t.Fatalf("file 28004 = %+v, %v", action, err)
	}
	if _, options, found, _ := buttonRecord(files[assignmentFile], Forward); !found || options != OptionsSingle {
		t.Fatalf("options %#x found %v", options, found)
	}
	if ka := d.KeyAssignment[16]; ka.Default || ka.ActionType != typeDPICycle || ka.ActionHold || len(d.KeyAssignmentForeign) != 0 {
		t.Fatalf("read back %+v foreign %v", ka, d.KeyAssignmentForeign)
	}
	// the factory record of button 5 stays
	if file, options, found, _ := buttonRecord(files[assignmentFile], 5); !found || file != 28005 || options != 2 {
		t.Fatalf("record of button 5 changed: file %d options %#x found %v", file, options, found)
	}
	// the other internal functions stay what they were
	for ty, code := range map[uint8]uint16{2: 1, 4: 2, 8: 3, typeDPICycle: 6} {
		if internalFunctions[ty] != code {
			t.Fatalf("internal function of type %d = %d, want %d", ty, internalFunctions[ty], code)
		}
	}
}

func macroByIDForTest() {
	macroByID = func(id int) *macro.Macro {
		return &macro.Macro{Id: id, Actions: map[int]macro.Actions{0: {ActionType: 3, ActionCommand: im.KeyC}}}
	}
}

func TestMacroOptionsRunToEndOrWhileHeld(t *testing.T) {
	if OptionsRunToEnd != 0x31 || OptionsWhileHeld != 0x71 {
		t.Fatalf("options %#x / %#x, want 0x31 / 0x71", OptionsRunToEnd, OptionsWhileHeld)
	}
	d, emu := keysMouse(t)
	files := emu.files[0]
	macroByIDForTest()

	// a new macro runs to its end by default
	if got := d.AssignButton(16, im.KeyAssignment{ActionType: 10, ActionCommand: 7}); got != ResultOK {
		t.Fatalf("macro = %d", got)
	}
	if _, options, _, _ := buttonRecord(files[assignmentFile], Forward); options != 0x31 {
		t.Fatalf("options %#x, want 0x31", options)
	}
	if ka := d.KeyAssignment[16]; ka.ActionType != 10 || ka.ActionCommand != 7 || ka.ActionHold || !ka.IsMacro {
		t.Fatalf("read back %+v", ka)
	}

	// while held
	if got := d.AssignButton(16, im.KeyAssignment{ActionType: 10, ActionCommand: 7, ActionHold: true}); got != ResultOK {
		t.Fatalf("macro while held = %d", got)
	}
	if _, options, _, _ := buttonRecord(files[assignmentFile], Forward); options != 0x71 {
		t.Fatalf("options %#x, want 0x71", options)
	}
	if ka := d.KeyAssignment[16]; ka.ActionType != 10 || !ka.ActionHold || len(d.KeyAssignmentForeign) != 0 {
		t.Fatalf("read back %+v foreign %v", ka, d.KeyAssignmentForeign)
	}
	// the record of button 5 and the other buttons stay
	if file, options, found, _ := buttonRecord(files[assignmentFile], 5); !found || file != 28005 || options != 2 {
		t.Fatalf("record of button 5 changed: file %d options %#x found %v", file, options, found)
	}

	// back to the default: runs to the end
	if got := d.AssignButton(16, im.KeyAssignment{ActionType: 10, ActionCommand: 7}); got != ResultOK {
		t.Fatalf("macro = %d", got)
	}
	if _, options, _, _ := buttonRecord(files[assignmentFile], Forward); options != 0x31 || d.KeyAssignment[16].ActionHold {
		t.Fatalf("options %#x, hold %v", options, d.KeyAssignment[16].ActionHold)
	}
}

// records written by older versions hold options 0x41 (press, stop on release): still the same macro, shown as "while held"
func TestLegacyMacroOptionsAreReadCorrectly(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	macroByIDForTest()
	if got := d.AssignButton(8, im.KeyAssignment{ActionType: 10, ActionCommand: 3}); got != ResultOK {
		t.Fatal("macro not stored")
	}
	next, err := replaceButtonRecord(files[assignmentFile], Back, actionFileOf(Back), 0x41, true)
	if err != nil {
		t.Fatal(err)
	}
	files[assignmentFile] = next
	d.loadButtons()
	ka := d.KeyAssignment[8]
	if ka.ActionType != 10 || ka.ActionCommand != 3 || !ka.IsMacro || !ka.ActionHold || len(d.KeyAssignmentForeign) != 0 {
		t.Fatalf("legacy macro read back as %+v (foreign %v)", ka, d.KeyAssignmentForeign)
	}
	// saved again without the switch it moves to the new scheme
	if got := d.AssignButton(8, im.KeyAssignment{ActionType: 10, ActionCommand: 3}); got != ResultOK {
		t.Fatal("macro not stored again")
	}
	if _, options, _, _ := buttonRecord(files[assignmentFile], Back); options != 0x31 {
		t.Fatalf("options %#x, want 0x31", options)
	}
}

func TestTextAssignment(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	text := "Hello, World 123!\nSecond line ~ {}"
	if got := d.AssignButton(4, im.KeyAssignment{ActionType: typeText, DeviceId: text}); got != ResultOK {
		t.Fatalf("text = %d", got)
	}
	data := files[28002]                                             // the middle button
	want := []byte{0xac, 0x03}                                       // magic 940
	want = append(want, 0, 0, 0, 0)                                  // delay between the characters
	want = binary.LittleEndian.AppendUint16(want, uint16(len(text))) // count: number of characters
	want = append(want, 0, 0)                                        // second action
	want = append(want, make([]byte, 6)...)                          // reserved
	want = append(want, text...)
	if !bytes.Equal(data, want) {
		t.Fatalf("text file\n got % x\nwant % x", data, want)
	}
	if _, options, found, _ := buttonRecord(files[assignmentFile], Middle); !found || options != 0x31 {
		t.Fatalf("options %#x found %v", options, found)
	}
	// read back as a text assignment, not as a foreign one; the text is in DeviceId
	ka := d.KeyAssignment[4]
	if ka.Default || ka.ActionType != typeText || ka.DeviceId != text || len(d.KeyAssignmentForeign) != 0 {
		t.Fatalf("read back %+v foreign %v", ka, d.KeyAssignmentForeign)
	}
	// the factory record of button 5 stays
	if file, options, found, _ := buttonRecord(files[assignmentFile], 5); !found || file != 28005 || options != 2 {
		t.Fatalf("record of button 5 changed: file %d options %#x found %v", file, options, found)
	}
	// reset
	if got := d.AssignButton(4, im.KeyAssignment{Default: true}); got != ResultOK || !d.KeyAssignment[4].Default {
		t.Fatalf("reset = %d", got)
	}
}

func TestTextAssignmentFromAnotherTool(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	// a text with a delay between the characters and a second action, as other software may write it
	raw, _ := encodeText(TextAction{CharacterDelay: 20, Count: 5, SecondAction: 3, Text: "hello"})
	next, _ := replaceButtonRecord(files[assignmentFile], Right, actionFileOf(Right), OptionsRunToEnd, true)
	files[assignmentFile], files[28001] = next, raw
	files[keyMappingsFile][Right] &^= 1
	d.loadButtons()
	if ka := d.KeyAssignment[2]; ka.ActionType != typeText || ka.DeviceId != "hello" || len(d.KeyAssignmentForeign) != 0 {
		t.Fatalf("read back %+v foreign %v", ka, d.KeyAssignmentForeign)
	}
}

func TestTextLimits(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	before := len(emu.fileWrites)
	for name, text := range map[string]string{
		"empty": "", "901 characters": strings.Repeat("a", 901), "umlaut": "Grüße", "tab": "a\tb", "carriage return": "a\r\nb", "DEL": "a\x7fb",
		"control": "a\x01", "emoji": "hi 😀", "NUL": "a\x00b",
	} {
		if got := d.AssignButton(4, im.KeyAssignment{ActionType: typeText, DeviceId: text}); got != ResultInvalidText {
			t.Errorf("%s: result %d, want %d", name, got, ResultInvalidText)
		}
		if got := d.UpdateDeviceKeyAssignment(4, im.KeyAssignment{ActionType: typeText, DeviceId: text}); got != 2 {
			t.Errorf("%s through the generic path: %d, want 2", name, got)
		}
	}
	assertNoFileWrites(t, emu, before, "refused texts")
	// the limit itself, and every character that is allowed
	var all strings.Builder
	for c := 32; c <= 126; c++ {
		all.WriteByte(byte(c))
	}
	all.WriteByte('\n')
	for _, c := range []struct{ name, text string }{
		{"900 characters", strings.Repeat("a", 900)}, {"one", "a"}, {"every allowed character", all.String()}, {"only a line break", "\n"},
	} {
		if got := d.AssignButton(4, im.KeyAssignment{ActionType: typeText, DeviceId: c.text}); got != ResultOK {
			t.Fatalf("%s: result %d", c.name, got)
		}
		if got := d.KeyAssignment[4].DeviceId; got != c.text {
			t.Fatalf("%s: read back %d characters, want %d", c.name, len(got), len(c.text))
		}
		if n := binary.LittleEndian.Uint16(files[28002][6:]); int(n) != len(c.text) {
			t.Fatalf("%s: count %d, want %d", c.name, n, len(c.text))
		}
		if len(files[28002]) != 16+len(c.text) {
			t.Fatalf("%s: file length %d", c.name, len(files[28002]))
		}
	}
}

func TestAssignButtonRefusals(t *testing.T) {
	d, emu := keysMouse(t)
	before := len(emu.fileWrites)
	if got := d.AssignButton(3, im.KeyAssignment{ActionType: 2}); got != ResultFailed { // no such button
		t.Fatalf("key 3 = %d", got)
	}
	if got := d.AssignButton(2, im.KeyAssignment{ActionType: 0}); got != ResultInvalid {
		t.Fatalf("type 0 = %d", got)
	}
	if got := d.AssignButton(2, im.KeyAssignment{ActionType: 26}); got != ResultInvalid {
		t.Fatalf("type 26 = %d", got)
	}
	if got := d.AssignButton(2, im.KeyAssignment{ActionType: 23}); got != ResultInvalid { // global profile: not for this mouse
		t.Fatalf("type 23 = %d", got)
	}
	d.setConnected(false)
	if got := d.AssignButton(2, im.KeyAssignment{ActionType: 2}); got != ResultFailed {
		t.Fatalf("disconnected = %d", got)
	}
	assertNoFileWrites(t, emu, before, "refused assignments")
}
