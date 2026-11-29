package scufomega

import (
	"bytes"
	"reflect"
	"testing"
)

// sample data of a controller: all remappable buttons of profile 1
func TestParseAssignmentsSample(t *testing.T) {
	d := hx(t, "1a 01 01 01 02 01 02 03 01 03 04 01 04 05 01 05 06 01 06 07 01 07 08 01 08 09 01 09 0a 01 0a 0b 01 0b 0c 01 0c"+
		" 0d 01 0d 0e 01 0e 12 01 05 13 01 06 14 01 07 15 01 03 16 01 01 17 01 08 18 00 19 01 83 1a 01 81 1b 01 82 1c 00 1d 01 0f")
	m, err := parseAssignments(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 26 {
		t.Fatalf("got %d buttons", len(m))
	}
	want := map[int]KeyAssignment{
		8:  {Type: AssignGamepad, Target: 8},   // cross
		18: {Type: AssignGamepad, Target: 5},   // S1 -> square
		21: {Type: AssignGamepad, Target: 3},   // P2 -> d-pad right
		24: {Type: AssignDefault},              // G1
		25: {Type: AssignGamepad, Target: 131}, // G2 -> volume down
		26: {Type: AssignGamepad, Target: 129}, // G3 -> mic mute
		29: {Type: AssignGamepad, Target: 15},  // touchpad -> create
	}
	for b, w := range want {
		if !reflect.DeepEqual(*m[b], w) {
			t.Fatalf("button %d: got %+v", b, *m[b])
		}
	}
	for _, b := range []int{0, 15, 16, 17} { // PS, create, options, profile are not remappable
		if m[b] != nil {
			t.Fatalf("button %d should not be listed", b)
		}
	}
}

// reference data for writing G1 -> cross and back
func TestWriteChunksReferenceData(t *testing.T) {
	data, err := encodeAssignment(24, &KeyAssignment{Type: AssignGamepad, Target: 8}, 100)
	if err != nil {
		t.Fatal(err)
	}
	start, blocks := writeChunks(1, data)
	if !bytes.Equal(start, hx(t, "01 03 00 01 03 00 18 01 08")) || len(blocks) != 0 {
		t.Fatalf("start % x, %d blocks", start, len(blocks))
	}
	data, _ = encodeAssignment(24, &KeyAssignment{Type: AssignDefault}, 100)
	start, _ = writeChunks(1, data)
	if !bytes.Equal(start, hx(t, "01 02 00 01 02 00 18 00")) {
		t.Fatalf("start % x", start)
	}
}

func TestAssignmentRoundTrip(t *testing.T) {
	cases := []KeyAssignment{
		{Type: AssignDefault},
		{Type: AssignGamepad, Target: 130},
		{Type: AssignKeyboard, Key: 4},
		{Type: AssignKeyboard, Key: 4, Modifiers: []int{225, 224}},
		{Type: AssignMacro, Macro: []MacroEvent{{Type: MacroKeyPress, Value: 4}, {Type: MacroDelay, Value: 300},
			{Type: MacroKeyRelease, Value: 4}, {Type: MacroRandomDelay, Value: 10, Value2: 50},
			{Type: MacroButtonPress, Value: 8}, {Type: MacroButtonRelease, Value: 8}}},
	}
	for _, a := range cases {
		data, err := encodeAssignment(28, &a, 100)
		if err != nil {
			t.Fatalf("%+v: %v", a, err)
		}
		m, err := parseAssignments(append([]byte{1}, readFormat(data)...))
		if err != nil || m[28] == nil || !sameAssignment(m[28], &a) {
			t.Fatalf("%+v: round trip %+v %v", a, m[28], err)
		}
	}
}

// readFormat turns written remap data into what the controller sends back: a macro gets its length in front
func readFormat(data []byte) []byte {
	if len(data) < 2 || data[1] != AssignMacro {
		return data
	}
	body := data[2:]
	n := len(body) + 2
	return append(append([]byte{data[0], data[1]}, byte(n), byte(n>>8)), body...)
}

func TestAssignmentValidation(t *testing.T) {
	bad := []KeyAssignment{
		{Type: 7},
		{Type: AssignGamepad, Target: 99},
		{Type: AssignKeyboard},
		{Type: AssignKeyboard, Key: 4, Modifiers: []int{224, 225, 226, 227}},
		{Type: AssignMacro},
		{Type: AssignMacro, Macro: []MacroEvent{{Type: 9}}},
		{Type: AssignMacro, Macro: []MacroEvent{{Type: MacroRandomDelay, Value: 50, Value2: 10}}},
	}
	for _, a := range bad {
		if _, err := encodeAssignment(28, &a, 100); err == nil {
			t.Fatalf("accepted %+v", a)
		}
	}
	long := KeyAssignment{Type: AssignMacro}
	for i := 0; i < 101; i++ {
		long.Macro = append(long.Macro, MacroEvent{Type: MacroDelay, Value: 10})
	}
	if _, err := encodeAssignment(28, &long, 100); err == nil {
		t.Fatal("macro longer than the manifest allows accepted")
	}
}

// a macro longer than the first chunk continues in the following writes
func TestWriteChunksSplitsLongMacro(t *testing.T) {
	a := KeyAssignment{Type: AssignMacro}
	for i := 0; i < 200; i++ { // 200 random delays = 1000 bytes
		a.Macro = append(a.Macro, MacroEvent{Type: MacroRandomDelay, Value: 1, Value2: 2})
	}
	data, err := encodeAssignment(28, &a, 0)
	if err != nil {
		t.Fatal(err)
	}
	start, blocks := writeChunks(2, data)
	if start[0] != 2 || int(start[1])|int(start[2])<<8 != len(data) || start[3] != 0 || len(start) != 6+firstChunkSize {
		t.Fatalf("unexpected start header % x", start[:6])
	}
	joined := append([]byte{}, start[6:]...)
	for i, b := range blocks {
		size := int(b[1]) | int(b[2])<<8
		if size != len(b)-3 || (b[0] == 1) != (i == len(blocks)-1) {
			t.Fatalf("block %d header % x", i, b[:3])
		}
		joined = append(joined, b[3:]...)
	}
	if !bytes.Equal(joined, data) {
		t.Fatal("chunks do not join to the data")
	}
}
