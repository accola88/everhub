package sabrev3pro

// License: GPL-3.0 or later

import (
	im "OpenLinkHub/src/inputmanager"
	"OpenLinkHub/src/macro"
	"bytes"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
)

func TestMacroBlocksRoundTrip(t *testing.T) {
	events := []MacroEvent{
		{Type: MacroKeyPress, A: 4}, {Type: MacroKeyRelease, A: 4}, {Type: MacroDelay, A: 300}, // 2+2+3 = 7 bytes
		{Type: MacroMove, A: 5, B: -3}, // 5 bytes: does not fit the first block
		{Type: MacroShortMove, A: -2048, B: 2047}, {Type: MacroShortRandomDelay, A: 10, B: 4095},
		{Type: MacroLongDelay, A: 70000}, {Type: MacroRandomDelay, A: 100, B: 200},
		{Type: MacroMousePress, A: 1}, {Type: MacroMouseRelease, A: 1}, {Type: MacroScrollVertical, A: -1},
		{Type: MacroScrollHorizontal, A: 3}, {Type: MacroShortDelay, A: 255}, {Type: MacroMoveAbsolute, A: 60000, B: 1},
	}
	data, err := encodeMacro(events)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(data) != macroMagic || (len(data)-16)%8 != 0 || int(binary.LittleEndian.Uint16(data[2:])) != (len(data)-16)/8 {
		t.Fatalf("header % x, length %d", data[:4], len(data))
	}
	first := data[16:24]
	if !bytes.Equal(first, []byte{1, 4, 2, 4, 7, 0x2c, 0x01, 0}) {
		t.Fatalf("first block % x: the move must start a new block", first)
	}
	back, err := parseMacro(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, events) {
		t.Fatalf("round trip\n got %v\nwant %v", back, events)
	}
	if _, err := encodeMacro([]MacroEvent{{Type: MacroShortDelay, A: 256}}); err == nil {
		t.Fatal("short delay above 255 accepted")
	}
	if _, err := encodeMacro(nil); err == nil {
		t.Fatal("empty macro accepted")
	}
	long := make([]MacroEvent, 0)
	for i := 0; i < maxMacroBlocks*4+1; i++ {
		long = append(long, MacroEvent{Type: MacroKeyPress, A: 4})
	}
	if _, err := encodeMacro(long); err == nil {
		t.Fatal("macro above the file size accepted")
	}
}

func TestTextAndRemapRoundTrip(t *testing.T) {
	text := TextAction{CharacterDelay: 20, Count: 2, Text: "Grüße"}
	data, err := encodeText(text)
	if err != nil {
		t.Fatal(err)
	}
	back, err := parseText(data)
	if err != nil || *back != text {
		t.Fatalf("text %+v, %v", back, err)
	}
	for _, a := range []Action{
		{Kind: Keyboard, Codes: []uint16{0xe0, 0x06}}, {Kind: MouseButton, Codes: []uint16{4}},
		{Kind: Consumer, Codes: []uint16{0xe9}}, {Kind: Internal, Codes: []uint16{2}, DurationMS: 5},
	} {
		data, err := a.encode()
		if err != nil {
			t.Fatal(err)
		}
		var got OnboardAssignment
		if err := parseAction(data, &got); err != nil || !reflect.DeepEqual(*got.Remap, a) {
			t.Fatalf("remap %+v -> %+v, %v", a, got.Remap, err)
		}
	}
	var got OnboardAssignment
	if err := parseAction([]byte{1, 2, 3}, &got); err == nil {
		t.Fatal("unknown file accepted")
	}
}

func TestCompileMacro(t *testing.T) {
	m := &macro.Macro{Id: 3, Actions: map[int]macro.Actions{
		0: {ActionType: 3, ActionCommand: im.KeyLeftCtrl, ActionHold: true},
		1: {ActionType: 3, ActionCommand: im.KeyC},
		2: {ActionType: 5, ActionDelay: 300},
		3: {ActionType: 6, ActionText: "a!"},
		4: {ActionType: 9, ActionCommand: im.BtnBack},
		5: {ActionType: 20, MousePositionX: 3000, MousePositionY: -1},
	}}
	events, err := compileMacro(m)
	if err != nil {
		t.Fatal(err)
	}
	ctrl, shift := 105, 106 // modifiers inside macro files (105-111)
	want := []MacroEvent{
		{Type: MacroKeyPress, A: ctrl}, {Type: MacroKeyPress, A: 0x06}, {Type: MacroKeyRelease, A: 0x06},
		{Type: MacroDelay, A: 300},
		{Type: MacroKeyPress, A: 0x04}, {Type: MacroKeyRelease, A: 0x04},
		{Type: MacroKeyPress, A: shift}, {Type: MacroKeyPress, A: 0x1e}, {Type: MacroKeyRelease, A: 0x1e}, {Type: MacroKeyRelease, A: shift},
		{Type: MacroMousePress, A: 4}, {Type: MacroMouseRelease, A: 4},
		{Type: MacroMove, A: 3000, B: -1},
		{Type: MacroKeyRelease, A: ctrl}, // held keys are released at the end
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events\n got %v\nwant %v", events, want)
	}
	for name, a := range map[string]macro.Actions{
		"media":    {ActionType: 1, ActionCommand: im.VolumeUp},
		"F14":      {ActionType: 3, ActionCommand: im.KeyF14},
		"absolute": {ActionType: 20, MousePositionAbsolute: true},
		"umlaut":   {ActionType: 6, ActionText: "ü"},
		"unknown":  {ActionType: 42},
	} {
		if _, err := compileMacro(&macro.Macro{Actions: map[int]macro.Actions{0: a}}); err == nil {
			t.Errorf("%s accepted in an onboard macro", name)
		}
	}
}

func TestBuildActionTypes(t *testing.T) {
	for _, c := range []struct {
		ka   im.KeyAssignment
		want Action
	}{
		{im.KeyAssignment{ActionType: 1, ActionCommand: im.MediaPlayPause}, Action{Kind: Consumer, Codes: []uint16{0xcd}}},
		{im.KeyAssignment{ActionType: 2}, Action{Kind: Internal, Codes: []uint16{1}}},
		{im.KeyAssignment{ActionType: 4}, Action{Kind: Internal, Codes: []uint16{2}}},
		{im.KeyAssignment{ActionType: 8, ActionHold: true}, Action{Kind: Internal, Codes: []uint16{3}}},
		{im.KeyAssignment{ActionType: 3, ActionCommand: im.KeyF13}, Action{Kind: Keyboard, Codes: []uint16{0x68}}},
		{im.KeyAssignment{ActionType: 9, ActionCommand: im.BtnForward}, Action{Kind: MouseButton, Codes: []uint16{5}}},
	} {
		data, options, _, err := buildAction(c.ka)
		if err != nil || options != OptionsSingle {
			t.Fatalf("%+v: options %#x, %v", c.ka, options, err)
		}
		got, _ := parseRemap(data)
		if !reflect.DeepEqual(*got, c.want) {
			t.Fatalf("%+v -> %+v, want %+v", c.ka, got, c.want)
		}
		// and back to the page representation
		page, foreign := toPage(OnboardAssignment{Remap: got}, storedMacro{}, false)
		if foreign != "" || page.ActionType != c.ka.ActionType || page.ActionCommand != c.ka.ActionCommand {
			t.Fatalf("%+v read back as %+v (%s)", c.ka, page, foreign)
		}
	}
	for _, ka := range []im.KeyAssignment{{ActionType: 0}, {ActionType: 23}, {ActionType: 3, ActionCommand: 9999}, {ActionType: 1, ActionCommand: im.KeyA}} {
		if _, _, _, err := buildAction(ka); err == nil {
			t.Errorf("%+v accepted", ka)
		}
	}
	if data, _, _, err := buildAction(im.KeyAssignment{Default: true, ActionType: 3}); data != nil || err != nil {
		t.Fatal("default must restore the native function")
	}
}

func keysMouse(t *testing.T) (*Device, *bragiEmu) {
	t.Helper()
	dir := t.TempDir()
	keyStoreDir = func() string { return dir }
	d, emu := wiredMouse(t)
	d.loadButtons()
	return d, emu
}

func TestAssignReadBackAndReset(t *testing.T) {
	d, emu := keysMouse(t)
	if !d.KeyAssignment[8].Default || len(d.KeyAssignmentForeign) != 0 {
		t.Fatalf("factory state %+v", d.KeyAssignment)
	}

	// DPI + on the back button
	if got := d.UpdateDeviceKeyAssignment(8, im.KeyAssignment{ActionType: 2}); got != 1 {
		t.Fatalf("assign = %d", got)
	}
	files := emu.files[0]
	if files[keyMappingsFile][Back]&1 != 0 {
		t.Fatal("back button still native")
	}
	file, options, found, _ := buttonRecord(files[assignmentFile], Back)
	if !found || file != assignmentFile+uint16(Back) || options != OptionsSingle {
		t.Fatalf("record file %d options %#x found %v", file, options, found)
	}
	if ka := d.KeyAssignment[8]; ka.Default || ka.ActionType != 2 || ka.Name != "Back" {
		t.Fatalf("read back %+v", ka)
	}

	// a macro from the macro editor on the forward button
	macroByID = func(id int) *macro.Macro {
		return &macro.Macro{Id: id, Actions: map[int]macro.Actions{0: {ActionType: 6, ActionText: "gg"}}}
	}
	if got := d.UpdateDeviceKeyAssignment(16, im.KeyAssignment{ActionType: 10, ActionCommand: 7}); got != 1 {
		t.Fatalf("macro assign = %d", got)
	}
	_, options, _, _ = buttonRecord(files[assignmentFile], Forward)
	if ka := d.KeyAssignment[16]; ka.ActionType != 10 || ka.ActionCommand != 7 || ka.ActionHold || options != OptionsRunToEnd {
		t.Fatalf("macro read back %+v, options %#x", ka, options)
	}
	if ka := d.KeyAssignment[8]; ka.ActionType != 2 {
		t.Fatalf("other button lost: %+v", ka)
	}

	// back to the native function
	if got := d.UpdateDeviceKeyAssignment(8, im.KeyAssignment{Default: true}); got != 1 {
		t.Fatalf("reset = %d", got)
	}
	if files[keyMappingsFile][Back]&1 == 0 || !d.KeyAssignment[8].Default {
		t.Fatal("back button not native again")
	}
	if emu.props[0][propertyOperatingMode] != selfOperated {
		t.Fatal("operating mode not restored")
	}

	// refused without touching any file
	before := len(emu.fileWrites)
	for key, ka := range map[int]im.KeyAssignment{1: {ActionType: 2}, 3: {ActionType: 2}, 2: {ActionType: 0}, 4: {ActionType: 10, ActionCommand: 1}} {
		if key == 4 {
			macroByID = func(int) *macro.Macro { return nil }
		}
		if got := d.UpdateDeviceKeyAssignment(key, ka); got != 2 {
			t.Errorf("key %d %+v = %d, want refused", key, ka, got)
		}
	}
	if len(emu.fileWrites) != before {
		t.Fatalf("refused assignments wrote files %v", emu.fileWrites[before:])
	}
}

func TestForeignAssignmentsAreMarked(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	put := func(button Button, data []byte, options uint16) {
		next, err := replaceButtonRecord(files[assignmentFile], button, assignmentFile+uint16(button), options, true)
		if err != nil {
			t.Fatal(err)
		}
		files[assignmentFile], files[assignmentFile+uint16(button)] = next, data
		files[keyMappingsFile][button] &^= 1
	}
	text, _ := encodeText(TextAction{Text: "Grüße"}) // not ASCII: the mouse's own typing rules are not met
	put(Right, text, OptionsSingle)
	combo, _ := (&Action{Kind: Keyboard, Codes: []uint16{0xe0, 0x06}}).encode()
	put(Middle, combo, OptionsSingle)
	macroFile, _ := encodeMacro([]MacroEvent{{Type: MacroKeyPress, A: 4}, {Type: MacroKeyRelease, A: 4}})
	put(Back, macroFile, OptionsRunToEnd)
	profileCycle, _ := (&Action{Kind: Internal, Codes: []uint16{8}}).encode() // no assignment type for it
	put(Forward, profileCycle, OptionsSingle)
	d.loadButtons()
	want := map[int]string{2: foreignText, 4: foreignCombo, 8: foreignMacro, 16: foreignOther}
	if !reflect.DeepEqual(d.KeyAssignmentForeign, want) {
		t.Fatalf("foreign = %v, want %v", d.KeyAssignmentForeign, want)
	}
	for key := range want {
		if d.KeyAssignment[key].Default {
			t.Errorf("key %d shown as default", key)
		}
	}
	if !strings.Contains(strings.Join([]string{d.KeyAssignmentTypes[2], d.KeyAssignmentTypes[10]}, ","), "DPI +,Macro") {
		t.Fatalf("types %v", d.KeyAssignmentTypes)
	}
}

// F13 on the forward button, then back to native, against the factory files: the
// record of button 5 (the mouse's own DPI button) and every byte of the other buttons stay as they were
func TestF13OnForwardKeepsTheFactoryRecords(t *testing.T) {
	d, emu := keysMouse(t)
	files := emu.files[0]
	mappings := bytes.Clone(files[keyMappingsFile])
	list := bytes.Clone(files[assignmentFile])

	if got := d.UpdateDeviceKeyAssignment(16, im.KeyAssignment{ActionType: 3, ActionCommand: im.KeyF13}); got != 1 {
		t.Fatalf("assign F13 = %d", got)
	}
	if want := []byte{1, 1, 1, 1, 0, 0}; !bytes.Equal(files[keyMappingsFile], want) {
		t.Fatalf("key mappings % x, want % x", files[keyMappingsFile], want)
	}
	if file, options, found, _ := buttonRecord(files[assignmentFile], 5); !found || file != 28005 || options != 2 {
		t.Fatalf("record of button 5 changed: file %d options %#x found %v (% x)", file, options, found, files[assignmentFile])
	}
	if file, _, found, _ := buttonRecord(files[assignmentFile], Forward); !found || file != assignmentFile+uint16(Forward) {
		t.Fatalf("forward record file %d found %v", file, found)
	}
	if ka := d.KeyAssignment[16]; ka.Default || ka.ActionType != 3 || ka.ActionCommand != im.KeyF13 {
		t.Fatalf("read back %+v", ka)
	}

	if got := d.UpdateDeviceKeyAssignment(16, im.KeyAssignment{Default: true}); got != 1 {
		t.Fatalf("reset = %d", got)
	}
	if !bytes.Equal(files[keyMappingsFile], mappings) || !bytes.Equal(files[assignmentFile], list) {
		t.Fatalf("not back to the factory files: mappings % x, list % x", files[keyMappingsFile], files[assignmentFile])
	}
	if !d.KeyAssignment[16].Default || emu.props[0][propertyOperatingMode] != selfOperated {
		t.Fatal("forward not native again or operating mode not restored")
	}
}
