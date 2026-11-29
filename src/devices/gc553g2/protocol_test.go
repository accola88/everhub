package gc553g2

import (
	"strings"
	"testing"
)

// Request packets worked out by hand from the packet format (header A1 | len | 00 | 00, command LE32, data, checksum
// that makes the sum of all bytes zero modulo 256).
func TestRequestPacketGolden(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command uint32
		data    []byte
		want    string
	}{
		{"firmware", cmdFirmware, nil, "a1 06 00 00 77 00 00 00 e2"},
		{"hdmi stable", cmdHdmiStable, nil, "a1 06 00 00 38 00 00 00 21"},
		{"edid mode merge", cmdEdidModeSet, le(4, 4), "a1 0a 00 00 4d 00 00 00 04 00 00 00 04"},
		{"descriptor index 1", cmdUsbDescriptorSet, append(le(1, 4), le(1, 4)...), "a1 0e 00 00 b0 00 00 00 01 00 00 00 01 00 00 00 9f"},
		{"edid block 0 of preset 0", cmdEdidBlockRead, append(le(0, 2), le(128, 2)...), "a1 0a 00 00 54 00 00 00 00 00 80 00 81"},
		{"edid block 1 of preset 1", cmdEdidBlockRead, append(le(640, 2), le(128, 2)...), "a1 0a 00 00 54 00 00 00 80 02 80 00 ff"},
	} {
		got := hexSpaced(requestPacket(tc.command, tc.data))
		if got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
		if checksumSum(requestPacket(tc.command, tc.data)) != 0 {
			t.Errorf("%s: the sum of the packet is not zero", tc.name)
		}
	}
}

// from 127 bytes of command and data on the long form is used
func TestRequestPacketLongForm(t *testing.T) {
	short := requestPacket(0x77, make([]byte, 120)) // 124 bytes of body
	if short[1]&0x80 != 0 || short[1] != 126 {
		t.Fatalf("124 bytes of body take the short form, got header %s", hexSpaced(short[:4]))
	}
	p := requestPacket(0x77, make([]byte, 200)) // body 204: length 205 = 0xcd
	if hexSpaced(p[:4]) != "a1 80 cd 00" {
		t.Fatalf("long header %s", hexSpaced(p[:4]))
	}
	if len(p) != 4+204+1 || checksumSum(p) != 0 {
		t.Fatalf("long packet length %d or sum wrong", len(p))
	}
	body, err := parseResponse(p, false)
	if err != nil || len(body) != 204 {
		t.Fatalf("a long packet reads back as its body: %d bytes, %v", len(body), err)
	}
	// the boundary: 127 bytes of body is the first long one
	if q := requestPacket(0x77, make([]byte, 123)); hexSpaced(q[:4]) != "a1 80 80 00" {
		t.Fatalf("127 bytes of body: %s", hexSpaced(q[:4]))
	}
}

func TestParseResponse(t *testing.T) {
	fw := fromHex(t, "a1 80 0a 00 31 2e 30 2e 31 30 2e 32 00 57")
	if checksumSum(fw) != 0 {
		t.Fatal("the golden firmware answer has a wrong checksum")
	}
	data, err := parseResponse(fw, false)
	if err != nil || string(data) != "1.0.10.2\x00" {
		t.Fatalf("long answer: %q, %v", data, err)
	}

	// the acknowledgement
	data, err = parseResponse(fromHex(t, "a1 00 5f"), true)
	if err != nil || len(data) != 0 {
		t.Fatalf("acknowledgement: %v %v", data, err)
	}
	if _, err = parseResponse(fromHex(t, "a1 00 5f"), false); err == nil {
		t.Fatal("the short form is refused where only the long form is allowed")
	}
	// short answer with payload: 04 00 00 00 ... "a1 L 00 00 payload cs"
	p := responsePacket([]byte{4}, false)
	if hexSpaced(p) != "a1 03 00 00 04 58" {
		t.Fatalf("short answer %s", hexSpaced(p))
	}
	data, err = parseResponse(p, true)
	if err != nil || len(data) != 1 || data[0] != 4 {
		t.Fatalf("short payload %v %v", data, err)
	}

	for name, raw := range map[string]string{
		"empty":                "",
		"too short":            "a1 00",
		"wrong marker":         "a0 00 60",
		"bad checksum":         "a1 00 5e",
		"short length":         "a1 05 00 00 04 56", // claims 5, has 1 byte of payload
		"short header bytes":   "a1 03 01 00 04 57", // bytes 2 and 3 are not zero
		"long length mismatch": "a1 80 0b 00 31 2e 30 2e 31 30 2e 32 00 56",
		"long header":          "a1 80 0a 01 31 2e 30 2e 31 30 2e 32 00 56",
	} {
		if _, err := parseResponse(fromHex(t, raw), true); err == nil {
			t.Errorf("%s accepted: %s", name, raw)
		}
	}
}

func TestLittleEndianHelpers(t *testing.T) {
	if got := hexSpaced(le(-6, 4)); got != "fa ff ff ff" {
		t.Errorf("le(-6,4) = %s", got)
	}
	if got := hexSpaced(le(-6, 2)); got != "fa ff" {
		t.Errorf("le(-6,2) = %s", got)
	}
	if got := hexSpaced(le(10000, 2)); got != "10 27" {
		t.Errorf("le(10000,2) = %s", got)
	}
	for _, v := range []int{-10000, -72, -1, 0, 1, 30, 52, 10000} {
		if got := leInt(le(v, 2), true); got != v {
			t.Errorf("round trip of %d through 2 signed bytes: %d", v, got)
		}
		if got := leInt(le(v, 4), true); got != v {
			t.Errorf("round trip of %d through 4 signed bytes: %d", v, got)
		}
	}
	if leInt([]byte{0xfa, 0xff}, false) != 0xfffa {
		t.Error("unsigned read")
	}
}

// the allowlists: no firmware update, no reset, no EDID write
func TestCommandAllowlists(t *testing.T) {
	for c := range writeCommands {
		if readCommands[c] {
			t.Errorf("command %#04x is both a read and a write", c)
		}
	}
	for _, c := range []uint32{0x57, 0x00, 0x01, 0x10, 0x20, 0x30, 0x40, 0xA0, 0xB2, 0xFF, 0x1000} {
		if readCommands[c] || writeCommands[c] {
			t.Errorf("command %#04x must not be sendable", c)
		}
	}
}

func TestPresetAndModeTables(t *testing.T) {
	for code, want := range map[int]string{0: "2.1-144", 1: "2.1-120", 2: "2.0", 3: "1.4", 4: "2.1-144", 5: "2.1-120", 6: "2.0", 7: "", 9: ""} {
		if got := hdmiPresetName(code); got != want {
			t.Errorf("preset code %d: %q, want %q", code, got, want)
		}
	}
	for name, code := range map[string]int{"merge": 4, "copy": 1, "internal": 0} {
		got, ok := edidModeCode(name)
		if !ok || got != code || edidModeName(code) != name {
			t.Errorf("edid mode %s", name)
		}
	}
	if _, ok := edidModeCode("other"); ok {
		t.Error("unknown mode accepted")
	}
	if edidModeName(2) != "" || edidModeName(3) != "" {
		t.Error("unknown mode code named")
	}
	ranges := AudioGainRanges()
	want := map[string][2]int{"hdmi": {-72, 30}, "headphones": {-50, 12}, "microphone": {-18, 52}, "controller": {-10000, 10000}}
	if len(ranges) != len(want) {
		t.Fatalf("audio channels %v", ranges)
	}
	for name, r := range want {
		if ranges[name].Min != r[0] || ranges[name].Max != r[1] {
			t.Errorf("%s range %v", name, ranges[name])
		}
	}
	// read commands, write commands and widths of the mixer
	for _, c := range audioChannels {
		if !readCommands[c.ReadCmd] || !writeCommands[c.WriteCmd] {
			t.Errorf("%s commands are not in the allowlists", c.Name)
		}
	}
	if strings.Join(UsbModeNames(), ",") != "4k60,4k144" || UsbModeName(0) != "4k60" || UsbModeName(1) != "4k144" {
		t.Error("usb mode names")
	}
}
