package scufomega

import "testing"

// evtButtonState: u32 LE bit mask, bit = button id (ButtonNames order)
func TestParseButtonState(t *testing.T) {
	cases := []struct {
		data []byte
		want []int
	}{
		{[]byte{0x00, 0x00, 0x00, 0x00}, nil},
		{[]byte{0x00, 0x10, 0x00, 0x00}, []int{12}},             // R1
		{[]byte{0x00, 0x00, 0x0c, 0x00}, []int{18, 19}},         // S1 + S2
		{[]byte{0x00, 0x00, 0xf0, 0x00}, []int{20, 21, 22, 23}}, // P1-P4
		{[]byte{0x01, 0x00, 0x00, 0x3f}, []int{0, 24, 25, 26, 27, 28, 29}},
	}
	for _, c := range cases {
		mask, ok := parseButtonState(c.data)
		if !ok {
			t.Fatalf("% x refused", c.data)
		}
		var got []int
		for b := 0; b < 32; b++ {
			if mask&(1<<b) != 0 {
				got = append(got, b)
			}
		}
		if len(got) != len(c.want) {
			t.Fatalf("% x: got %v want %v", c.data, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("% x: got %v want %v", c.data, got, c.want)
			}
			if _, named := ButtonNames[got[i]]; !named {
				t.Fatalf("bit %d is no button", got[i])
			}
		}
	}
	if _, ok := parseButtonState([]byte{1, 2, 3}); ok {
		t.Fatal("short data accepted")
	}
}

// evtStickPosition: 8 x int16 LE (left phys X, Y, left logical X, Y, right phys X, Y, right logical X, Y)
func TestParseStickPosition(t *testing.T) {
	data := []byte{0xff, 0x7f, 0x01, 0x80, 0x00, 0x00, 0xff, 0xff, 0x34, 0x12, 0xcc, 0xed, 0x10, 0x00, 0xf0, 0xff}
	v, ok := parseStickPosition(data)
	if !ok {
		t.Fatal("refused")
	}
	want := [8]int16{32767, -32767, 0, -1, 0x1234, -0x1234, 16, -16}
	if v != want {
		t.Fatalf("got %v want %v", v, want)
	}
	if _, ok := parseStickPosition(data[:15]); ok {
		t.Fatal("short data accepted")
	}
}

// evtTriggerPosition: 4 x u8 (left phys, left logical, right phys, right logical)
func TestParseTriggerPosition(t *testing.T) {
	v, ok := parseTriggerPosition([]byte{0, 12, 255, 200})
	if !ok || v != [4]uint8{0, 12, 255, 200} {
		t.Fatalf("got %v %v", v, ok)
	}
	if _, ok := parseTriggerPosition([]byte{1, 2}); ok {
		t.Fatal("short data accepted")
	}
}
