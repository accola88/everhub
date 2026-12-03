package gc553g2

import (
	"errors"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

// the control transfers of one firmware read, worked out from the exchange: announce the length on selector 2, send
// the packet on selector 1, wait, then read the status length, the status, the response length and the response
func TestFirmwareReadExactSequence(t *testing.T) {
	e := healthyCard(t)
	c, _, sleeps := testCard(t, e)
	var fw string
	c.mu.Lock()
	err := c.withSession(func(s *session) (err error) { fw, err = s.readFirmware(); return })
	c.mu.Unlock()
	if err != nil || fw != "1.0.10.2" {
		t.Fatalf("firmware %q, %v", fw, err)
	}
	want := []string{
		"OUT 21 01 0200 0400 09 00",
		"OUT 21 01 0100 0400 a1 06 00 00 77 00 00 00 e2",
		"IN a1 85 0200 0400 2",
		"IN a1 81 0200 0400 2",
		"IN a1 85 0100 0400 2",
		"IN a1 81 0100 0400 14",
	}
	if !reflect.DeepEqual(e.log, want) {
		t.Fatalf("control transfers:\n%s\nwant:\n%s", strings.Join(e.log, "\n"), strings.Join(want, "\n"))
	}
	if !reflect.DeepEqual(e.events, []string{"open", "close"}) {
		t.Fatalf("session events %v", e.events)
	}
	if !equalDurations(*sleeps, ms(50)) {
		t.Fatalf("waits %v", *sleeps)
	}
	// a second read in the same session is answered from memory
	e.reset()
	c.mu.Lock()
	_ = c.withSession(func(s *session) error {
		for i := 0; i < 2; i++ {
			if _, err := s.readFirmware(); err != nil {
				return err
			}
		}
		return nil
	})
	c.mu.Unlock()
	if n := len(e.sentData(cmdFirmware)); n != 1 {
		t.Fatalf("firmware asked %d times in one session", n)
	}
}

func TestReadStatusOneSession(t *testing.T) {
	e := healthyCard(t)
	c, _, _ := testCard(t, e)
	st, err := c.ReadStatus()
	if err != nil {
		t.Fatal(err)
	}
	if e.opens != 1 || e.closes != 1 {
		t.Fatalf("the card was taken %d times: reading everything is one interruption", e.opens)
	}
	if len(st.Errors) != 0 {
		t.Fatalf("errors: %v", st.Errors)
	}
	if st.Firmware != "1.0.10.2" || !st.WriteSupported {
		t.Errorf("firmware %q %v", st.Firmware, st.WriteSupported)
	}
	if st.Usb == nil || st.Usb.Address != 5 || !st.Usb.TenGbps {
		t.Errorf("usb %+v", st.Usb)
	}
	if st.Hdmi == nil || !st.Hdmi.Stable || st.Hdmi.Timing == nil || *st.Hdmi.Timing != (Timing{Width: 3840, Height: 2160, RefreshHz: 119.88}) {
		t.Errorf("hdmi %+v", st.Hdmi)
	}
	if st.EdidMode == nil || st.EdidMode.Name != "merge" || st.EdidMode.Code != 4 {
		t.Errorf("edid mode %+v", st.EdidMode)
	}
	if st.HdmiPreset == nil || st.HdmiPreset.Name != "2.1-144" {
		t.Errorf("preset %+v", st.HdmiPreset)
	}
	if st.HdrToSdr == nil || *st.HdrToSdr {
		t.Errorf("hdr to sdr %v", st.HdrToSdr)
	}
	if st.Audio == nil || st.Audio.Gains["headphones"].Value != -6 || st.Audio.Gains["controller"].Value != -100 ||
		st.Audio.Gains["microphone"] != (Gain{Value: 10, Min: -18, Max: 52}) || *st.Audio.HdmiFormatCode != 2 || *st.Audio.HdmiSamplingRateCode != 7 || *st.Audio.NonPcmUsb {
		t.Errorf("audio %+v", st.Audio)
	}
	if st.HdcpDetection == nil || !*st.HdcpDetection {
		t.Errorf("hdcp %v", st.HdcpDetection)
	}
	if st.UsbMode == nil || st.UsbMode.Index != 1 || st.UsbMode.Mode != "4k144" {
		t.Errorf("usb mode %+v", st.UsbMode)
	}
	if st.HdrMetadata == nil || st.HdrMetadata.InputEotf != "PQ (SMPTE ST 2084)" || st.HdrMetadata.MasteringValuesPresent == nil || *st.HdrMetadata.MasteringValuesPresent {
		t.Errorf("hdr metadata %+v", st.HdrMetadata)
	}
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("reading sent writing commands %v", w)
	}
	want := []uint32{cmdFirmware, cmdHdmiStable, cmdHdmiTiming, cmdEdidModeGet, cmdHdmiPresetGet, cmdHdrToSdrGet,
		cmdAudioHdmiGet, cmdAudioHeadphoneGet, cmdAudioMicGet, cmdAudioControlGet, cmdHdmiAudioFormat, cmdHdmiSamplingRate, cmdNonPcmGet,
		cmdHdcpDetectionGet, cmdUsbDescriptorGet, cmdHdrMetadata}
	if got := e.commands(); !reflect.DeepEqual(got, want) {
		t.Fatalf("commands %#x\nwant %#x", got, want)
	}
}

func TestReadStatusWithoutSignalAndOtherFirmware(t *testing.T) {
	e := healthyCard(t)
	e.set(cmdHdmiStable, le(0, 4))
	e.setLong(cmdFirmware, append([]byte("1.0.9.0"), 0))
	c, _, _ := testCard(t, e)
	st, err := c.ReadStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.Hdmi == nil || st.Hdmi.Stable || st.Hdmi.Timing != nil {
		t.Errorf("hdmi %+v", st.Hdmi)
	}
	for _, c := range e.commands() {
		if c == cmdHdmiTiming || c == cmdHdrMetadata {
			t.Errorf("command %#x asked without a signal", c)
		}
	}
	if st.WriteSupported || st.UsbMode != nil || st.Errors["usbMode"] == "" {
		t.Errorf("the USB mode is only read on the supported firmware: %+v %v", st.UsbMode, st.Errors)
	}
	for _, c := range e.commands() {
		if c == cmdUsbDescriptorGet {
			t.Error("descriptor index asked on another firmware")
		}
	}
	// everything else is read
	if st.EdidMode == nil || st.Audio == nil || st.HdmiPreset == nil {
		t.Errorf("status %+v", st)
	}
}

func TestReadStatusInterlacedTiming(t *testing.T) {
	timing := make([]byte, 40)
	timing[0] = 1
	timing[6], timing[8], timing[14], timing[15] = 540&255, 1920&255, 6000&255, 6000>>8
	timing[7], timing[9] = 540>>8, 1920>>8
	tm, err := parseHdmiTiming(timing)
	if err != nil || tm.Height != 1080 || !tm.Interlaced || tm.Width != 1920 || tm.RefreshHz != 60 {
		t.Fatalf("%+v %v", tm, err)
	}
	for _, bad := range [][]byte{make([]byte, 39), make([]byte, 40)} {
		if _, err := parseHdmiTiming(bad); err == nil {
			t.Errorf("accepted %d bytes of zeros", len(bad))
		}
	}
}

// an item that cannot be read is named; a failing transfer stops the read
func TestReadStatusErrors(t *testing.T) {
	e := healthyCard(t)
	e.values[cmdEdidModeGet] = nil // an empty payload
	c, _, _ := testCard(t, e)
	st, err := c.ReadStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.EdidMode != nil || !strings.Contains(st.Errors["edidMode"], "HDMI query 0x4e") || len(st.Errors) != 1 {
		t.Errorf("errors %v, mode %+v", st.Errors, st.EdidMode)
	}
	if st.Audio == nil || st.HdmiPreset == nil {
		t.Error("an unreadable item must not stop the others")
	}

	// the card leaves: the transfers fail with ENODEV, reading stops after the first failure
	e = healthyCard(t)
	c, _, _ = testCard(t, e)
	e.failControl[8] = syscall.ENODEV // the 2nd command (HDMI stable): selector 2 length announce is transfer 7
	st, err = c.ReadStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.Firmware == "" || st.Errors["hdmi"] == "" || !strings.Contains(st.Errors["hdmi"], "no such device") {
		t.Fatalf("errors %v", st.Errors)
	}
	if len(st.Errors) != 1 || st.EdidMode != nil {
		t.Fatalf("a failing transfer ends the read: %v", st.Errors)
	}
	if e.opens != 1 || e.closes != 1 {
		t.Fatalf("session not closed: %v", e.events)
	}

	// no session at all
	e = healthyCard(t)
	e.openErr = ErrNoCard
	c, _, _ = testCard(t, e)
	if _, err := c.ReadStatus(); !errors.Is(err, ErrNoCard) {
		t.Fatalf("error %v", err)
	}
}

// a status read tries again while the card settles, with the same waits every time
func TestStatusReadRetriesWithDelays(t *testing.T) {
	e := healthyCard(t)
	c, _, sleeps := testCard(t, e)
	// the card answers the first two firmware queries with a short reply, then correctly
	e.shortControl[6] = 3  // response read of the 1st exchange
	e.shortControl[12] = 3 // response read of the 2nd exchange
	var fw string
	c.mu.Lock()
	err := c.withSession(func(s *session) (err error) { fw, err = s.readFirmware(); return })
	c.mu.Unlock()
	if err != nil || fw != "1.0.10.2" {
		t.Fatalf("%q %v", fw, err)
	}
	if !equalDurations(*sleeps, ms(50, 150, 50, 350, 50)) {
		t.Fatalf("waits %v", *sleeps)
	}
	if n := len(e.sentData(cmdFirmware)); n != 3 {
		t.Fatalf("firmware asked %d times", n)
	}
}

func TestStatusReadGivesUpAfterFourTries(t *testing.T) {
	e := healthyCard(t)
	e.set(cmdHdrToSdrGet, nil) // an answer without payload, every time
	c, _, sleeps := testCard(t, e)
	c.mu.Lock()
	err := c.withSession(func(s *session) error { _, err := s.readHdrToSdr(); return err })
	c.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "AT query 0x76") || !strings.Contains(err.Error(), "missing response payload") || !strings.Contains(err.Error(), "response: a1 00 5f") && !strings.Contains(err.Error(), "response: a1 02 00 00") {
		t.Fatalf("error %v", err)
	}
	if !equalDurations(*sleeps, ms(50, 150, 50, 350, 50, 700, 50)) {
		t.Fatalf("waits %v", *sleeps)
	}
	if n := len(e.sentData(cmdHdrToSdrGet)); n != 4 {
		t.Fatalf("asked %d times", n)
	}

	// four short replies: no response to report
	e = healthyCard(t)
	for _, n := range []int{6, 12, 18, 24} {
		e.shortControl[n] = 1
	}
	c, _, _ = testCard(t, e)
	c.mu.Lock()
	err = c.withSession(func(s *session) error { _, err := s.readFirmware(); return err })
	c.mu.Unlock()
	if err == nil || !errors.Is(err, ErrShortReply) || strings.Contains(err.Error(), "response:") {
		t.Fatalf("error %v", err)
	}

	// a transfer error is not retried
	e = healthyCard(t)
	e.failControl[1] = syscall.EIO
	c, _, _ = testCard(t, e)
	c.mu.Lock()
	err = c.withSession(func(s *session) error { _, err := s.readFirmware(); return err })
	c.mu.Unlock()
	if !errors.Is(err, syscall.EIO) || !IsTransport(err) || len(e.sent) != 0 {
		t.Fatalf("error %v", err)
	}
}

// the firmware answer must be the long form; the status checks refuse a mismatching one
func TestFirmwareAnswerValidation(t *testing.T) {
	for name, payload := range map[string][]byte{"empty": {0}, "binary": {0x80, 0x81, 0}, "control": {'1', 7, 0}} {
		e := healthyCard(t)
		e.setLong(cmdFirmware, payload)
		c, _, _ := testCard(t, e)
		c.mu.Lock()
		err := c.withSession(func(s *session) error { _, err := s.readFirmware(); return err })
		c.mu.Unlock()
		if err == nil {
			t.Errorf("%s firmware accepted", name)
		}
	}
	// the short form is not accepted for the firmware
	e := healthyCard(t)
	e.long[cmdFirmware] = false
	e.values[cmdFirmware] = []byte("1.0.10.2\x00")
	c, _, _ := testCard(t, e)
	c.mu.Lock()
	err := c.withSession(func(s *session) error { _, err := s.readFirmware(); return err })
	c.mu.Unlock()
	if err == nil {
		t.Error("short form firmware answer accepted")
	}
	// a string without a terminator is read as it is
	e = healthyCard(t)
	e.setLong(cmdFirmware, []byte("1.0.10.2"))
	c, _, _ = testCard(t, e)
	c.mu.Lock()
	var fw string
	err = c.withSession(func(s *session) (err error) { fw, err = s.readFirmware(); return })
	c.mu.Unlock()
	if err != nil || fw != "1.0.10.2" {
		t.Fatalf("%q %v", fw, err)
	}
}

// ---- the firmware gate and the allowlists -----------------------------------------------------------------------------

func TestSessionRefusesWritesWithoutGate(t *testing.T) {
	e := healthyCard(t)
	c, _, _ := testCard(t, e)
	c.mu.Lock()
	defer c.mu.Unlock()
	err := c.withSession(func(s *session) error {
		if _, err := s.send(cmdHdrToSdrSet, []byte{1}); !errors.Is(err, ErrNotGated) {
			t.Errorf("write before the gate: %v", err)
		}
		if err := s.sendIndex(1); !errors.Is(err, ErrNotGated) {
			t.Errorf("descriptor switch before the gate: %v", err)
		}
		for _, command := range []uint32{0x57, 0x20, 0x00, 0xfe} {
			if _, err := s.send(command, nil); err == nil || !strings.Contains(err.Error(), "not one this driver sends") {
				t.Errorf("command %#x: %v", command, err)
			}
		}
		// data-carrying reads are not status queries
		if _, err := s.status(cmdEdidBlockRead); err == nil {
			t.Error("EDID block read without data accepted as a status query")
		}
		if _, err := s.status(cmdHdrToSdrSet); err == nil {
			t.Error("a write command accepted as a status query")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.sent) != 0 {
		t.Fatalf("something reached the card: %v", e.sent)
	}
}

func TestEverySettingIsGatedByFirmware(t *testing.T) {
	type call func(c *Card) error
	calls := map[string]call{
		"edid mode":     func(c *Card) error { _, err := c.SetEdidMode("internal"); return err },
		"hdmi preset":   func(c *Card) error { _, err := c.SetHdmiPreset("2.0"); return err },
		"hdr to sdr":    func(c *Card) error { _, err := c.SetHdrToSdr(true); return err },
		"audio gain":    func(c *Card) error { _, err := c.SetAudioGain("hdmi", 3); return err },
		"bitstream":     func(c *Card) error { _, err := c.SetAudioBitstream(true); return err },
		"hdcp":          func(c *Card) error { _, err := c.SetHdcpDetection(false); return err },
		"usb mode read": func(c *Card) error { _, err := c.ReadUsbMode(); return err },
		"usb mode":      func(c *Card) error { _, err := c.SetUsbMode("4k60"); return err },
		"auto vrr":      func(c *Card) error { _, err := c.SetAutoVrr(true); return err },
	}
	for name, call := range calls {
		for _, firmware := range []string{"1.0.10.3", "1.0.10.20", "1.0.9.2", "2.0.0.0", "1.0.10.2 "} {
			e := healthyCard(t)
			e.setLong(cmdFirmware, append([]byte(firmware), 0))
			e.set(cmdHdrToSdrGet, le(0, 4))
			e.set(cmdHdcpDetectionGet, []byte{1})
			c, _, _ := testCard(t, e)
			err := call(c)
			var fe *FirmwareError
			if !errors.As(err, &fe) || fe.Firmware != firmware {
				t.Errorf("%s on firmware %q: %v", name, firmware, err)
			}
			if w := e.writes(); len(w) != 0 {
				t.Errorf("%s on firmware %q sent writes %#x", name, firmware, w)
			}
			if e.opens != e.closes {
				t.Errorf("%s: session left open", name)
			}
		}
	}
}

// a value that already is what was asked for is never written, on any firmware
func TestUnchangedValuesAreNotWritten(t *testing.T) {
	e := healthyCard(t)
	e.setLong(cmdFirmware, append([]byte("9.9.9.9"), 0))
	e.set(cmdEdidModeGet, []byte{4})
	e.set(cmdHdrToSdrGet, le(0, 4))
	e.set(cmdAudioHdmiGet, le(5, 2))
	e.set(cmdNonPcmGet, []byte{0})
	e.set(cmdHdcpDetectionGet, []byte{1})
	c, _, _ := testCard(t, e)
	if r, err := c.SetEdidMode("merge"); err != nil || r.Changed {
		t.Errorf("edid: %+v %v", r, err)
	}
	if r, err := c.SetHdrToSdr(false); err != nil || r.Changed {
		t.Errorf("hdr: %+v %v", r, err)
	}
	if r, err := c.SetAudioGain("hdmi", 5); err != nil || r.Changed || r.Value != 5 {
		t.Errorf("gain: %+v %v", r, err)
	}
	if r, err := c.SetAudioBitstream(false); err != nil || r.Changed {
		t.Errorf("bitstream: %+v %v", r, err)
	}
	if r, err := c.SetHdcpDetection(true); err != nil || r.Changed {
		t.Errorf("hdcp: %+v %v", r, err)
	}
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("writes %#x", w)
	}
}

// ---- settings ---------------------------------------------------------------------------------------------------------

func TestSetEdidModeWritesAndVerifies(t *testing.T) {
	e := healthyCard(t)
	mode := byte(0)
	e.handlers[cmdEdidModeGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{mode}, false), nil }
	e.handlers[cmdEdidModeSet] = func(data []byte) ([]byte, error) {
		mode = data[0]
		return responsePacket(data, false), nil // the card echoes the value
	}
	c, _, sleeps := testCard(t, e)
	r, err := c.SetEdidMode("merge")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Changed || r.PreviousMode != "internal" || r.Mode != "merge" || r.Code != 4 || r.Firmware != "1.0.10.2" {
		t.Fatalf("%+v", r)
	}
	if got := e.commands(); !reflect.DeepEqual(got, []uint32{cmdFirmware, cmdEdidModeGet, cmdEdidModeSet, cmdEdidModeGet}) {
		t.Fatalf("commands %#x", got)
	}
	if data := e.sentData(cmdEdidModeSet); len(data) != 1 || hexSpaced(data[0]) != "04 00 00 00" {
		t.Fatalf("data %v", data)
	}
	// the exact packet on the wire: a1 0a 00 00 4d 00 00 00 04 00 00 00 04
	found := false
	for _, l := range e.log {
		found = found || l == "OUT 21 01 0100 0400 a1 0a 00 00 4d 00 00 00 04 00 00 00 04"
	}
	if !found {
		t.Fatalf("the packet of the EDID mode write is not on the wire:\n%s", strings.Join(e.log, "\n"))
	}
	if e.opens != 1 || e.closes != 1 {
		t.Fatalf("events %v", e.events)
	}
	// waits: settle after every exchange, 200 ms before the readback
	if !equalDurations(*sleeps, ms(50, 50, 50, 200, 50)) {
		t.Fatalf("waits %v", *sleeps)
	}
}

func TestSetEdidModeReadbackFailsAndAcknowledgementMismatch(t *testing.T) {
	e := healthyCard(t)
	e.set(cmdEdidModeGet, []byte{0})
	e.handlers[cmdEdidModeSet] = func([]byte) ([]byte, error) { return ack(), nil } // accepted, but nothing changes
	c, _, sleeps := testCard(t, e)
	if _, err := c.SetEdidMode("merge"); err == nil || !strings.Contains(err.Error(), "EDID readback was 0, expected 4") {
		t.Fatalf("error %v", err)
	}
	if n := countOf(*sleeps, 200*time.Millisecond); n != 5 {
		t.Fatalf("%d polls of the readback, want 5", n)
	}

	e = healthyCard(t)
	e.set(cmdEdidModeGet, []byte{0})
	e.handlers[cmdEdidModeSet] = func([]byte) ([]byte, error) { return responsePacket(le(3, 4), false), nil } // another value echoed
	c, _, _ = testCard(t, e)
	if _, err := c.SetEdidMode("merge"); err == nil || !strings.Contains(err.Error(), "did not match the requested setting") || !strings.Contains(err.Error(), "response: a1 06 00 00 03 00 00 00") {
		t.Fatalf("error %v", err)
	}

	// an unknown current mode: no write
	e = healthyCard(t)
	e.set(cmdEdidModeGet, []byte{9})
	c, _, _ = testCard(t, e)
	if _, err := c.SetEdidMode("merge"); err == nil || !strings.Contains(err.Error(), "unknown current EDID mode code 9") || len(e.writes()) != 0 {
		t.Fatalf("error %v, writes %v", err, e.writes())
	}

	// not a mode: no session at all
	e = healthyCard(t)
	c, _, _ = testCard(t, e)
	if _, err := c.SetEdidMode("both"); err == nil || e.opens != 0 {
		t.Fatalf("error %v, opens %d", err, e.opens)
	}
}

func countOf(list []time.Duration, d time.Duration) int {
	n := 0
	for _, v := range list {
		if v == d {
			n++
		}
	}
	return n
}

func TestSetSwitches(t *testing.T) {
	type sw struct {
		name   string
		call   func(c *Card, on bool) (*SwitchResult, error)
		get    uint32
		set    uint32
		value  func(on bool) []byte // what the getter returns
		packet string               // the data of the write when switching on
	}
	for _, tc := range []sw{
		{"hdr to sdr", func(c *Card, on bool) (*SwitchResult, error) { return c.SetHdrToSdr(on) }, cmdHdrToSdrGet, cmdHdrToSdrSet,
			func(on bool) []byte {
				if on {
					return le(1, 4)
				}
				return le(0, 4)
			}, "01"},
		{"bitstream", func(c *Card, on bool) (*SwitchResult, error) { return c.SetAudioBitstream(on) }, cmdNonPcmGet, cmdNonPcmSet,
			func(on bool) []byte {
				if on {
					return []byte{1}
				}
				return []byte{0}
			}, "01 00 00 00"},
		{"hdcp", func(c *Card, on bool) (*SwitchResult, error) { return c.SetHdcpDetection(on) }, cmdHdcpDetectionGet, cmdHdcpDetectionSet,
			func(on bool) []byte {
				if on {
					return []byte{1}
				}
				return []byte{0}
			}, "01 00 00 00"},
	} {
		for _, on := range []bool{true, false} {
			e := healthyCard(t)
			state := !on
			e.handlers[tc.get] = func([]byte) ([]byte, error) { return responsePacket(tc.value(state), false), nil }
			e.handlers[tc.set] = func(data []byte) ([]byte, error) {
				state = data[0] != 0
				return responsePacket(data[:1], false), nil // an echo of the first byte is accepted
			}
			c, _, sleeps := testCard(t, e)
			r, err := tc.call(c, on)
			if err != nil || !r.Changed || r.Value != on || r.Before == on {
				t.Fatalf("%s %v: %+v %v", tc.name, on, r, err)
			}
			if r.Firmware != "1.0.10.2" {
				t.Errorf("%s: firmware %q", tc.name, r.Firmware)
			}
			if got := e.commands(); !reflect.DeepEqual(got, []uint32{tc.get, cmdFirmware, tc.set, tc.get}) {
				t.Fatalf("%s: commands %#x", tc.name, got)
			}
			if on {
				if data := e.sentData(tc.set)[0]; hexSpaced(data) != tc.packet {
					t.Errorf("%s: data %s, want %s", tc.name, hexSpaced(data), tc.packet)
				}
			}
			if countOf(*sleeps, 200*time.Millisecond) != 1 {
				t.Errorf("%s: waits %v", tc.name, *sleeps)
			}
		}
		// readback does not match
		e := healthyCard(t)
		e.handlers[tc.get] = func([]byte) ([]byte, error) { return responsePacket(tc.value(false), false), nil }
		e.handlers[tc.set] = func([]byte) ([]byte, error) { return ack(), nil }
		c, _, _ := testCard(t, e)
		if _, err := tc.call(c, true); err == nil || !strings.Contains(err.Error(), "readback differs") {
			t.Fatalf("%s: error %v", tc.name, err)
		}
	}
}

func TestSetAudioGain(t *testing.T) {
	for _, tc := range []struct {
		channel string
		gain    int
		write   string
		echo    []byte
	}{
		{"hdmi", -6, "fa ff ff ff", []byte{0xfa, 0xff}},
		{"headphones", 12, "0c 00", []byte{0x0c, 0x00}},
		{"microphone", 52, "34 00 00 00", []byte{0x34, 0x00, 0x00, 0x00}},
		{"controller", -10000, "f0 d8", []byte{1}},
		{"controller", 10000, "10 27", []byte{1, 0, 0, 0}},
	} {
		ch, _ := audioChannelByName(tc.channel)
		e := healthyCard(t)
		value := 0
		e.handlers[ch.ReadCmd] = func([]byte) ([]byte, error) { return responsePacket(le(value, 2), false), nil }
		e.handlers[ch.WriteCmd] = func(data []byte) ([]byte, error) {
			value = leInt(data[:2], true)
			return responsePacket(tc.echo, false), nil
		}
		c, _, _ := testCard(t, e)
		r, err := c.SetAudioGain(tc.channel, tc.gain)
		if err != nil || !r.Changed || r.Value != tc.gain || r.Min != ch.Min || r.Max != ch.Max {
			t.Fatalf("%s %d: %+v %v", tc.channel, tc.gain, r, err)
		}
		if data := e.sentData(ch.WriteCmd); len(data) != 1 || hexSpaced(data[0]) != tc.write {
			t.Fatalf("%s %d: data %v, want %s", tc.channel, tc.gain, data, tc.write)
		}
	}

	// out of range, unknown channel: refused before the card is touched
	e := healthyCard(t)
	c, _, _ := testCard(t, e)
	for channel, gain := range map[string]int{"hdmi": 31, "headphones": -51, "microphone": -19, "controller": 10001, "speakers": 0} {
		if _, err := c.SetAudioGain(channel, gain); err == nil {
			t.Errorf("%s %d accepted", channel, gain)
		}
	}
	if e.opens != 0 {
		t.Fatalf("a refused gain opened %d sessions", e.opens)
	}

	// an echo that does not belong to the value
	e = healthyCard(t)
	e.set(cmdAudioHdmiGet, le(0, 2))
	e.handlers[cmdAudioHdmiSet] = func([]byte) ([]byte, error) { return responsePacket([]byte{9, 9}, false), nil }
	c, _, _ = testCard(t, e)
	if _, err := c.SetAudioGain("hdmi", 4); err == nil || !strings.Contains(err.Error(), "did not match") {
		t.Fatalf("error %v", err)
	}
	// readback differs
	e = healthyCard(t)
	e.set(cmdAudioHdmiGet, le(0, 2))
	e.handlers[cmdAudioHdmiSet] = func([]byte) ([]byte, error) { return ack(), nil }
	c, _, _ = testCard(t, e)
	if _, err := c.SetAudioGain("hdmi", 4); err == nil || !strings.Contains(err.Error(), "readback was 0, expected 4") {
		t.Fatalf("error %v", err)
	}
}

// ---- restart and USB mode ---------------------------------------------------------------------------------------------

func TestSetHdmiPresetRestartsAndVerifies(t *testing.T) {
	for _, tc := range []struct {
		start  byte
		preset string
		target byte
	}{{0, "2.1-120", 1}, {1, "2.0", 2}, {2, "2.1-144", 0}, {4, "2.1-120", 5}, {6, "2.1-144", 4}} {
		e := healthyCard(t)
		code := tc.start
		e.handlers[cmdHdmiPresetGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{code}, false), nil }
		e.handlers[cmdHdmiPresetSet] = func(data []byte) ([]byte, error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			return responsePacket(data, false), nil
		}
		restarted := false
		e.handlers[cmdRestart] = func([]byte) ([]byte, error) {
			restarted = true
			// the card takes the new preset with the restart
			code = e.sent[len(e.sent)-2].data[0]
			return nil, syscall.ENODEV // it leaves the bus before the answer
		}
		e.closeErr = syscall.ENODEV
		// the address changes after two polls, the capture node a poll later
		c, loc, sleeps := testCard(t, e, card5(), card5(), card5(),
			Identity{Port: "2-1", Bus: 2, Address: 6}, Identity{Port: "2-1", Bus: 2, Address: 6, VideoDevice: "/dev/video0", TenGbps: true})
		r, err := c.SetHdmiPreset(tc.preset)
		if err != nil {
			t.Fatalf("%v -> %s: %v", tc.start, tc.preset, err)
		}
		if !restarted || !r.Changed || !r.Restarted || r.Code != int(tc.target) || r.Preset != tc.preset || r.PreviousPreset != hdmiPresetName(int(tc.start)) {
			t.Fatalf("%+v restarted=%v", r, restarted)
		}
		if r.Usb == nil || r.Usb.Address != 6 || r.Usb.VideoDevice != "/dev/video0" {
			t.Fatalf("usb %+v", r.Usb)
		}
		// the group of the stored code is kept: codes 4 to 6 are the same presets in the second group
		if data := e.sentData(cmdHdmiPresetSet); len(data) != 1 || data[0][0] != tc.target || len(data[0]) != 1 {
			t.Fatalf("preset write %v, want %d", data, tc.target)
		}
		want := []uint32{cmdFirmware, cmdHdmiPresetGet, cmdHdmiPresetSet, cmdRestart, cmdHdmiPresetGet}
		if got := e.commands(); !reflect.DeepEqual(got, want) {
			t.Fatalf("commands %#x", got)
		}
		if e.opens != 2 || e.closes != 2 {
			t.Fatalf("events %v: the card is taken for the change and once more for the check", e.events)
		}
		if n := countOf(*sleeps, 250*time.Millisecond); n < 3 {
			t.Fatalf("waited %d polls for the card to come back: %v", n, *sleeps)
		}
		if loc.calls < 5 {
			t.Fatalf("locator asked %d times", loc.calls)
		}
		if countOf(*sleeps, 200*time.Millisecond) != 1 {
			t.Fatalf("200 ms between the preset and the restart: %v", *sleeps)
		}
	}
}

func TestSetHdmiPresetUnchangedAndRefusals(t *testing.T) {
	e := healthyCard(t)
	c, _, _ := testCard(t, e)
	r, err := c.SetHdmiPreset("2.1-144") // code 0
	if err != nil || r.Changed || r.Restarted || r.Preset != "2.1-144" {
		t.Fatalf("%+v %v", r, err)
	}
	if e.opens != 1 || len(e.writes()) != 0 {
		t.Fatalf("an unchanged preset sends nothing: %v", e.writes())
	}

	// the HDMI 1.4 table cannot be left through a group
	e = healthyCard(t)
	e.set(cmdHdmiPresetGet, []byte{3})
	c, _, _ = testCard(t, e)
	if _, err := c.SetHdmiPreset("2.0"); err == nil || !strings.Contains(err.Error(), "cannot determine") || len(e.writes()) != 0 {
		t.Fatalf("error %v writes %v", err, e.writes())
	}
	// an unknown preset code
	e = healthyCard(t)
	e.set(cmdHdmiPresetGet, []byte{7})
	c, _, _ = testCard(t, e)
	if _, err := c.SetHdmiPreset("2.0"); err == nil || len(e.writes()) != 0 {
		t.Fatalf("error %v writes %v", err, e.writes())
	}
	// unknown name
	e = healthyCard(t)
	c, _, _ = testCard(t, e)
	if _, err := c.SetHdmiPreset("1.4"); err == nil || e.opens != 0 {
		t.Fatalf("1.4 is read, never selected: %v %d", err, e.opens)
	}
}

func TestSetHdmiPresetFailures(t *testing.T) {
	// the card never re-enumerates
	e := healthyCard(t)
	code := byte(0)
	e.handlers[cmdHdmiPresetGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{code}, false), nil }
	e.handlers[cmdHdmiPresetSet] = func(d []byte) ([]byte, error) { return responsePacket(d, false), nil }
	e.handlers[cmdRestart] = func([]byte) ([]byte, error) { return ack(), nil }
	c, loc, sleeps := testCard(t, e)
	if _, err := c.SetHdmiPreset("2.0"); err == nil || !strings.Contains(err.Error(), "did not become ready") {
		t.Fatalf("error %v", err)
	}
	if n := countOf(*sleeps, 250*time.Millisecond); n != 72 {
		t.Fatalf("%d polls, want 72 (18 s)", n)
	}
	if loc.calls != 73 || e.opens != 1 {
		t.Fatalf("locator %d, opens %d", loc.calls, e.opens)
	}

	// the card comes back with another preset
	e = healthyCard(t)
	e.handlers[cmdHdmiPresetGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{0}, false), nil }
	e.handlers[cmdHdmiPresetSet] = func(d []byte) ([]byte, error) { return responsePacket(d, false), nil }
	e.handlers[cmdRestart] = func([]byte) ([]byte, error) { return ack(), nil }
	c, _, _ = testCard(t, e, card5(), Identity{Address: 6, VideoDevice: "/dev/video0"})
	if _, err := c.SetHdmiPreset("2.0"); err == nil || !strings.Contains(err.Error(), "readback was 0, expected 2") {
		t.Fatalf("error %v", err)
	}

	// the restart is refused by the card
	e = healthyCard(t)
	e.handlers[cmdHdmiPresetGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{0}, false), nil }
	e.handlers[cmdHdmiPresetSet] = func(d []byte) ([]byte, error) { return responsePacket(d, false), nil }
	e.handlers[cmdRestart] = func([]byte) ([]byte, error) { return responsePacket([]byte{9}, false), nil }
	c, _, _ = testCard(t, e)
	if _, err := c.SetHdmiPreset("2.0"); err == nil || !strings.Contains(err.Error(), "could not be restarted") {
		t.Fatalf("error %v", err)
	}

	// the card is not on the bus at all
	e = healthyCard(t)
	c, loc, _ = testCard(t, e)
	loc.err = ErrNoCard
	if _, err := c.SetHdmiPreset("2.0"); !errors.Is(err, ErrNoCard) || e.opens != 0 {
		t.Fatalf("error %v opens %d", err, e.opens)
	}
}

func TestUsbModeSwitch(t *testing.T) {
	for _, tc := range []struct {
		start int
		mode  string
		want  int
	}{{0, "4k144", 1}, {1, "4k60", 0}} {
		e := healthyCard(t)
		index := tc.start
		get := func([]byte) ([]byte, error) {
			payload := make([]byte, 132)
			copy(payload, []byte{1, 0, 0, 0})
			payload[4] = byte(index)
			return responsePacket(payload, true), nil
		}
		e.handlers[cmdUsbDescriptorGet] = get
		e.handlers[cmdUsbDescriptorSet] = func(data []byte) ([]byte, error) {
			index = int(data[4])
			return nil, syscall.ENODEV // the card leaves before the answer is read
		}
		e.closeErr = syscall.ENODEV
		c, _, sleeps := testCard(t, e, card5(), card5(), Identity{Address: 9, VideoDevice: "/dev/video1", TenGbps: true})
		r, err := c.SetUsbMode(tc.mode)
		if err != nil {
			t.Fatalf("%s: %v", tc.mode, err)
		}
		if !r.Changed || r.Index != tc.want || r.IndexBefore != tc.start || r.Mode != tc.mode || !r.Reenumerated || r.Usb == nil || r.Usb.Address != 9 || r.Firmware != "1.0.10.2" {
			t.Fatalf("%+v", r)
		}
		// the packet: a1 0e 00 00 b0 00 00 00 01 00 00 00 <index> 00 00 00 <cs>
		sent := e.sentData(cmdUsbDescriptorSet)
		if len(sent) != 1 || hexSpaced(sent[0]) != "01 00 00 00 "+hexSpaced([]byte{byte(tc.want), 0, 0, 0}) {
			t.Fatalf("data %v", sent)
		}
		if tc.want == 1 {
			found := false
			for _, l := range e.log {
				found = found || l == "OUT 21 01 0100 0400 a1 0e 00 00 b0 00 00 00 01 00 00 00 01 00 00 00 9f"
			}
			if !found {
				t.Fatalf("the packet of the descriptor switch is not on the wire:\n%s", strings.Join(e.log, "\n"))
			}
		}
		want := []uint32{cmdFirmware, cmdUsbDescriptorGet, cmdUsbDescriptorSet, cmdFirmware, cmdUsbDescriptorGet}
		if got := e.commands(); !reflect.DeepEqual(got, want) {
			t.Fatalf("commands %#x", got)
		}
		if e.opens != 2 {
			t.Fatalf("sessions %d: one for the switch, one to check", e.opens)
		}
		if countOf(*sleeps, 200*time.Millisecond) != 1 {
			t.Fatalf("waits %v", *sleeps)
		}
	}
}

func TestUsbModeReadbackWaitsForUdev(t *testing.T) {
	e := healthyCard(t)
	index := 0
	e.handlers[cmdUsbDescriptorGet] = func([]byte) ([]byte, error) {
		payload := make([]byte, 132)
		payload[0], payload[4] = 1, byte(index)
		return responsePacket(payload, true), nil
	}
	e.handlers[cmdUsbDescriptorSet] = func(data []byte) ([]byte, error) {
		index = int(data[4])
		e.openErr = syscall.EACCES
		return ack(), nil
	}
	c, _, _ := testCard(t, e, card5(), Identity{Address: 6, VideoDevice: "/dev/video0"})
	paused := 0
	c.pause = func(delay time.Duration) bool {
		if delay == reenumerationPoll {
			paused++
			e.openErr = nil
		}
		return true
	}
	r, err := c.SetUsbMode("4k144")
	if err != nil || r.Index != 1 || r.IndexBefore != 0 || !r.Reenumerated {
		t.Fatalf("switch did not verify: %+v %v", r, err)
	}
	if paused != 1 || len(e.sentData(cmdUsbDescriptorSet)) != 1 {
		t.Fatal("expected one permission retry and one descriptor write")
	}
}

func TestUsbModeAcknowledged(t *testing.T) {
	// a card that answers the switch (and stays) is fine as long as the answer is the acknowledgement
	e := healthyCard(t)
	index := 0
	e.handlers[cmdUsbDescriptorGet] = func([]byte) ([]byte, error) {
		payload := make([]byte, 132)
		copy(payload, []byte{1, 0, 0, 0})
		payload[4] = byte(index)
		return responsePacket(payload, true), nil
	}
	e.handlers[cmdUsbDescriptorSet] = func(data []byte) ([]byte, error) { index = int(data[4]); return ack(), nil }
	c, _, _ := testCard(t, e, card5(), Identity{Address: 6, VideoDevice: "/dev/video0"})
	if r, err := c.SetUsbMode("4k144"); err != nil || r.Index != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	// another answer is refused
	e = healthyCard(t)
	e.handlers[cmdUsbDescriptorGet] = func([]byte) ([]byte, error) {
		payload := make([]byte, 132)
		copy(payload, []byte{1, 0, 0, 0})
		return responsePacket(payload, true), nil
	}
	e.handlers[cmdUsbDescriptorSet] = func([]byte) ([]byte, error) { return responsePacket([]byte{2}, false), nil }
	c, _, _ = testCard(t, e)
	if _, err := c.SetUsbMode("4k144"); err == nil || !strings.Contains(err.Error(), "unexpected mode command reply") {
		t.Fatalf("error %v", err)
	}
	// the address does not change: the switch is not confirmed
	e = healthyCard(t)
	e.handlers[cmdUsbDescriptorGet] = func([]byte) ([]byte, error) {
		payload := make([]byte, 132)
		copy(payload, []byte{1, 0, 0, 0})
		return responsePacket(payload, true), nil
	}
	e.handlers[cmdUsbDescriptorSet] = func([]byte) ([]byte, error) { return ack(), nil }
	c, _, _ = testCard(t, e)
	if _, err := c.SetUsbMode("4k144"); err == nil || !strings.Contains(err.Error(), "did not become ready") {
		t.Fatalf("error %v", err)
	}
	// the card is back but the index is not what was asked
	e = healthyCard(t)
	e.handlers[cmdUsbDescriptorGet] = func([]byte) ([]byte, error) {
		payload := make([]byte, 132)
		copy(payload, []byte{1, 0, 0, 0})
		return responsePacket(payload, true), nil
	}
	e.handlers[cmdUsbDescriptorSet] = func([]byte) ([]byte, error) { return ack(), nil }
	c, _, _ = testCard(t, e, card5(), Identity{Address: 6, VideoDevice: "/dev/video0"})
	if _, err := c.SetUsbMode("4k144"); err == nil || !strings.Contains(err.Error(), "readback was 0, expected 1") {
		t.Fatalf("error %v", err)
	}
	// a transfer that fails for another reason than the card leaving is an error
	e = healthyCard(t)
	e.handlers[cmdUsbDescriptorGet] = func([]byte) ([]byte, error) {
		payload := make([]byte, 132)
		copy(payload, []byte{1, 0, 0, 0})
		return responsePacket(payload, true), nil
	}
	e.handlers[cmdUsbDescriptorSet] = func([]byte) ([]byte, error) { return nil, syscall.EIO }
	c, _, _ = testCard(t, e)
	if _, err := c.SetUsbMode("4k144"); !errors.Is(err, syscall.EIO) {
		t.Fatalf("error %v", err)
	}
}

func TestUsbModeUnchangedReadAndInvalid(t *testing.T) {
	e := healthyCard(t) // index 1 = 4k144
	c, _, _ := testCard(t, e)
	r, err := c.SetUsbMode("4k144")
	if err != nil || r.Changed || r.Reenumerated || r.Mode != "4k144" {
		t.Fatalf("%+v %v", r, err)
	}
	if len(e.sentData(cmdUsbDescriptorSet)) != 0 {
		t.Fatal("the switch was sent although the mode is set")
	}
	r, err = c.ReadUsbMode()
	if err != nil || r.Index != 1 || r.Mode != "4k144" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := c.SetUsbMode("8k"); err == nil {
		t.Fatal("unknown mode accepted")
	}
	// malformed index answers are refused
	for name, payload := range map[string][]byte{
		"short":      make([]byte, 131),
		"bad header": append([]byte{2, 0, 0, 0, 0}, make([]byte, 127)...),
		"bad index":  append([]byte{1, 0, 0, 0, 2}, make([]byte, 127)...),
	} {
		e := healthyCard(t)
		e.setLong(cmdUsbDescriptorGet, payload)
		c, _, _ := testCard(t, e)
		if _, err := c.ReadUsbMode(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// ---- stopping ---------------------------------------------------------------------------------------------------------

func TestAbortStopsWaitingAndClosesTheSession(t *testing.T) {
	e := healthyCard(t)
	e.handlers[cmdHdmiPresetGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{0}, false), nil }
	e.handlers[cmdHdmiPresetSet] = func(d []byte) ([]byte, error) { return responsePacket(d, false), nil }
	e.handlers[cmdRestart] = func([]byte) ([]byte, error) { return ack(), nil }
	c := NewCard(e, &emuLocator{ids: []Identity{card5()}})
	c.pause = nil
	done := make(chan error, 1)
	go func() {
		_, err := c.SetHdmiPreset("2.0")
		done <- err
	}()
	// wait until the card was told to restart, then abort during the wait for it to come back
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(e.sentData(cmdRestart)) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.Abort()
	select {
	case err := <-done:
		if !errors.Is(err, ErrAborted) {
			t.Fatalf("error %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the command did not stop")
	}
	if e.opens != e.closes {
		t.Fatalf("session left open: %v", e.events)
	}
	if _, err := c.ReadStatus(); !errors.Is(err, ErrAborted) {
		t.Fatalf("an aborted card refuses new commands: %v", err)
	}
}

func TestSessionClosedOnPanicFreeErrorPaths(t *testing.T) {
	// every error path closes the session exactly once (the emulated session fails the test on a second Close)
	e := healthyCard(t)
	e.failControl[3] = syscall.EPIPE
	c, _, _ := testCard(t, e)
	if _, err := c.ReadEdidLive(); err == nil {
		t.Fatal("no error")
	}
	if e.opens != 1 || e.closes != 1 {
		t.Fatalf("events %v", e.events)
	}
	// a Close that fails is reported next to the command's own result
	e = healthyCard(t)
	e.closeErr = syscall.EIO
	c, _, _ = testCard(t, e)
	_, err := c.ReadStatus()
	if err == nil || !strings.Contains(err.Error(), "give the card back") || !errors.Is(err, syscall.EIO) {
		t.Fatalf("error %v", err)
	}
	// ENODEV on Close is the card re-enumerating: not an error
	e = healthyCard(t)
	e.closeErr = syscall.ENODEV
	c, _, _ = testCard(t, e)
	if _, err := c.ReadStatus(); err != nil {
		t.Fatalf("error %v", err)
	}
}
