package gc553g2

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Sample answers of the HDMI timing query for the same 3840x2160 signal with HDR off and on: only bit 4 of payload byte
// 18 differs (and the data after it).
const (
	timingSDR = "a12a00003000ca0830117008000f520080016917ac34000a00580001020002000000401f78255d237e8cc10e7c"
	timingHDR = "a12a00003000ca0830117008000f520080016917ac34100a00580001020002090600401f78255d23b8dec10ed1"
)

func TestHdrDetectionFromTimingAnswers(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		hdr       bool
	}{{"sdr", timingSDR, false}, {"hdr", timingHDR, true}} {
		raw := fromHex(t, spaced(tc.raw))
		payload, err := parseResponse(raw, true)
		if err != nil || len(payload) != 40 {
			t.Fatalf("%s: %d bytes, %v", tc.name, len(payload), err)
		}
		timing, err := parseHdmiTiming(payload)
		if err != nil || *timing != (Timing{Width: 3840, Height: 2160, RefreshHz: 59.93}) {
			t.Fatalf("%s: %+v %v", tc.name, timing, err)
		}
		if hdrDetected(payload) != tc.hdr {
			t.Errorf("%s: hdrDetected = %v", tc.name, !tc.hdr)
		}
		// payload byte 18 is wire byte 22 (the packet has a four byte header)
		if (raw[22]&0x10 != 0) != tc.hdr || payload[18] != raw[22] {
			t.Errorf("%s: byte 22 of the packet is not payload byte 18", tc.name)
		}

		// through ReadStatus: the status carries the flag
		e := healthyCard(t)
		e.handlers[cmdHdmiTiming] = func([]byte) ([]byte, error) { return raw, nil }
		c, _, _ := testCard(t, e)
		st, err := c.ReadStatus()
		if err != nil {
			t.Fatal(err)
		}
		if len(st.Errors) != 0 || st.Hdmi == nil || !st.Hdmi.Stable || st.Hdmi.HdrDetected == nil || *st.Hdmi.HdrDetected != tc.hdr {
			t.Errorf("%s: %+v %v", tc.name, st.Hdmi, st.Errors)
		}
	}
}

// only bit 4 of byte 18 counts
func TestHdrDetectedBit(t *testing.T) {
	for value, want := range map[byte]bool{0x00: false, 0x10: true, 0xEF: false, 0xFF: true, 0x0F: false, 0x11: true} {
		payload := make([]byte, 40)
		payload[18] = value
		if hdrDetected(payload) != want {
			t.Errorf("byte 18 = %#02x: %v", value, !want)
		}
	}
	// the other bytes do not matter
	payload := make([]byte, 40)
	for i := range payload {
		if i != 18 {
			payload[i] = 0xFF
		}
	}
	if hdrDetected(payload) {
		t.Error("another byte set the flag")
	}
	if hdrDetected(make([]byte, 18)) || hdrDetected(nil) {
		t.Error("a short payload carries no flag")
	}
}

// without a stable signal there is no flag; with one the default test card reports "not HDR"
func TestHdrDetectedIsNullWithoutSignal(t *testing.T) {
	e := healthyCard(t)
	e.set(cmdHdmiStable, le(0, 4))
	c, _, _ := testCard(t, e)
	st, err := c.ReadStatus()
	if err != nil || st.Hdmi == nil || st.Hdmi.Stable || st.Hdmi.HdrDetected != nil || st.Hdmi.Timing != nil {
		t.Fatalf("%+v %v", st, err)
	}
	e = healthyCard(t)
	c, _, _ = testCard(t, e)
	st, err = c.ReadStatus()
	if err != nil || st.Hdmi.HdrDetected == nil || *st.Hdmi.HdrDetected {
		t.Fatalf("%+v %v", st.Hdmi, err)
	}
}

// spaced turns "a1020304" into "a1 02 03 04"
func spaced(s string) string {
	var parts []string
	for i := 0; i+1 < len(s); i += 2 {
		parts = append(parts, s[i:i+2])
	}
	return strings.Join(parts, " ")
}

// ---- Automatic VRR ----------------------------------------------------------------------------------------------------

func TestAutoVrrPacketsAndEchoes(t *testing.T) {
	for _, tc := range []struct {
		on      bool
		request string
		reply   string
	}{
		{true, "a1 07 00 00 89 00 00 00 01 ce", "a1 06 00 00 01 00 00 00 58"},
		{false, "a1 07 00 00 89 00 00 00 00 cf", "a1 06 00 00 00 00 00 00 59"},
	} {
		value := byte(0)
		if tc.on {
			value = 1
		}
		if got := hexSpaced(requestPacket(cmdAutoVrrSet, []byte{value})); got != tc.request {
			t.Fatalf("request %s, want %s", got, tc.request)
		}
		e := healthyCard(t)
		e.handlers[cmdAutoVrrSet] = func([]byte) ([]byte, error) { return fromHex(t, tc.reply), nil }
		c, _, sleeps := testCard(t, e)
		r, err := c.SetAutoVrr(tc.on)
		if err != nil || r.Value != tc.on || r.Firmware != "1.0.10.2" {
			t.Fatalf("%v: %+v %v", tc.on, r, err)
		}
		// the firmware check, then the one write: no read before, no readback after
		if got := e.commands(); !reflect.DeepEqual(got, []uint32{cmdFirmware, cmdAutoVrrSet}) {
			t.Fatalf("commands %#x", got)
		}
		if data := e.sentData(cmdAutoVrrSet); len(data) != 1 || len(data[0]) != 1 || data[0][0] != value {
			t.Fatalf("data %v", data)
		}
		wire := false
		for _, l := range e.log {
			wire = wire || l == "OUT 21 01 0100 0400 "+tc.request
		}
		if !wire {
			t.Fatalf("the packet is not on the wire:\n%s", strings.Join(e.log, "\n"))
		}
		if e.opens != 1 || e.closes != 1 {
			t.Fatalf("events %v", e.events)
		}
		if countOf(*sleeps, settleAfterWrite) != 0 {
			t.Fatalf("there is nothing to wait for before a readback: %v", *sleeps)
		}
	}
}

func TestAutoVrrNeedsTheMatchingEcho(t *testing.T) {
	long4 := func(payload []byte) []byte { return responsePacket(payload, true) }
	for name, reply := range map[string][]byte{
		"the other value":     fromHex(t, "a1 06 00 00 00 00 00 00 59"),
		"acknowledgement":     ack(),
		"bad checksum":        fromHex(t, "a1 06 00 00 01 00 00 00 00"),
		"one byte":            responsePacket([]byte{1}, false),
		"three bytes":         responsePacket([]byte{1, 0, 0}, false),
		"five bytes":          responsePacket([]byte{1, 0, 0, 0, 0}, false),
		"value in the middle": responsePacket([]byte{0, 1, 0, 0}, false),
		"big endian":          responsePacket([]byte{0, 0, 0, 1}, false),
		"truncated":           fromHex(t, "a1 06 00 00 01 00"),
	} {
		e := healthyCard(t)
		e.handlers[cmdAutoVrrSet] = func([]byte) ([]byte, error) { return reply, nil }
		c, _, _ := testCard(t, e)
		r, err := c.SetAutoVrr(true)
		if err == nil || r != nil {
			t.Errorf("%s accepted: %+v", name, r)
			continue
		}
		if name != "bad checksum" && name != "truncated" && !strings.Contains(err.Error(), "response: ") {
			t.Errorf("%s: the answer is not part of the error: %v", name, err)
		}
		if e.opens != e.closes {
			t.Errorf("%s: session left open", name)
		}
	}
	// the long form with the right payload is as good as the short one (like every other acknowledgement)
	e := healthyCard(t)
	e.handlers[cmdAutoVrrSet] = func([]byte) ([]byte, error) { return long4(le(1, 4)), nil }
	c, _, _ := testCard(t, e)
	if r, err := c.SetAutoVrr(true); err != nil || !r.Value {
		t.Fatalf("long form echo: %+v %v", r, err)
	}
	// a transfer error is an error
	e = healthyCard(t)
	e.handlers[cmdAutoVrrSet] = func([]byte) ([]byte, error) { return nil, errors.New("pipe") }
	c, _, _ = testCard(t, e)
	if _, err := c.SetAutoVrr(true); err == nil {
		t.Fatal("transfer error accepted")
	}
}

func TestAutoVrrIsGatedByFirmware(t *testing.T) {
	for _, firmware := range []string{"1.0.10.3", "1.0.9.2", "2.0.0.0", "1.0.10.2 "} {
		e := healthyCard(t)
		e.setLong(cmdFirmware, append([]byte(firmware), 0))
		e.handlers[cmdAutoVrrSet] = func([]byte) ([]byte, error) { return fromHex(t, "a1 06 00 00 01 00 00 00 58"), nil }
		c, _, _ := testCard(t, e)
		_, err := c.SetAutoVrr(true)
		var fe *FirmwareError
		if !errors.As(err, &fe) || fe.Firmware != firmware {
			t.Errorf("firmware %q: %v", firmware, err)
		}
		if len(e.sentData(cmdAutoVrrSet)) != 0 || len(e.writes()) != 0 {
			t.Errorf("firmware %q: a write was sent", firmware)
		}
	}
}

// 0x89 is a write command: no gate, no sending; and it is no status query
func TestAutoVrrIsOnTheWriteAllowlistOnly(t *testing.T) {
	if !writeCommands[cmdAutoVrrSet] || readCommands[cmdAutoVrrSet] || cmdAutoVrrSet != 0x89 {
		t.Fatal("0x89 belongs on the write allowlist and only there")
	}
	e := healthyCard(t)
	c, _, _ := testCard(t, e)
	c.mu.Lock()
	err := c.withSession(func(s *session) error {
		if _, err := s.send(cmdAutoVrrSet, []byte{1}); !errors.Is(err, ErrNotGated) {
			t.Errorf("before the gate: %v", err)
		}
		if _, err := s.status(cmdAutoVrrSet); err == nil {
			t.Error("0x89 accepted as a status query")
		}
		return nil
	})
	c.mu.Unlock()
	if err != nil || len(e.sent) != 0 {
		t.Fatalf("%v %v", err, e.sent)
	}
	// the neighbours of 0x89 are still not sendable
	for _, command := range []uint32{0x88, 0x8a, 0x8b, 0x57} {
		if readCommands[command] || writeCommands[command] {
			t.Errorf("command %#x became sendable", command)
		}
	}
}
