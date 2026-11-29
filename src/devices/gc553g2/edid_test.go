package gc553g2

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

// timingDescriptor builds an 18 byte detailed timing descriptor
func timingDescriptor(pixelClock10kHz, width, height, hBlank, vBlank int, interlaced bool) []byte {
	d := make([]byte, 18)
	d[0], d[1] = byte(pixelClock10kHz), byte(pixelClock10kHz>>8)
	d[2], d[3], d[4] = byte(width), byte(hBlank), byte(width>>4)&0xF0|byte(hBlank>>8)
	d[5], d[6], d[7] = byte(height), byte(vBlank), byte(height>>4)&0xF0|byte(vBlank>>8)
	if interlaced {
		d[17] = 0x80
	}
	return d
}

func fixBlock(b []byte) []byte {
	b[127] = byte(-checksumSum(b[:127]))
	return b
}

// testEdid is a base block with a 1080p60 timing and one CTA block: three video ids (the first flagged native), a
// linear PCM descriptor (2 channels, 32/44.1/48 kHz, 16/20/24 bit), AC-3 (6 channels, 640 kbit/s) and a 720p60 timing.
func testEdid(extensions int) []byte {
	base := make([]byte, 128)
	copy(base, edidHeader)
	copy(base[54:], timingDescriptor(14850, 1920, 1080, 280, 45, false))
	copy(base[72:], timingDescriptor(7425, 1280, 720, 370, 30, false))
	base[126] = byte(extensions)
	out := fixBlock(base)
	for i := 0; i < extensions; i++ {
		cta := make([]byte, 128)
		cta[0], cta[1] = 2, 3
		off := 4
		for _, blk := range [][]byte{
			{0x43, 0x90, 97, 118},                      // video: VIC 16 (native flag), 97, 118
			{0x26, 0x09, 0x07, 0x07, 0x15, 0x07, 0x50}, // audio: LPCM 2ch, AC-3 6ch 32/44.1/48k 640 kbit/s (80 * 8)
		} {
			copy(cta[off:], blk)
			off += len(blk)
		}
		cta[2] = byte(off)
		cta[3] = 0x40
		copy(cta[off:], timingDescriptor(7425, 1280, 720, 370, 30, false))
		out = append(out, fixBlock(cta)...)
	}
	return out
}

func TestDescribeEdid(t *testing.T) {
	data := testEdid(1)
	info, err := describeEdid(data)
	if err != nil {
		t.Fatal(err)
	}
	if info.Bytes != 256 || info.ExtensionBlocks != 1 {
		t.Fatalf("%+v", info)
	}
	sum := sha256.Sum256(data)
	if info.Sha256 != hex.EncodeToString(sum[:]) || info.Hex != hex.EncodeToString(data) {
		t.Error("hash or hex of the table")
	}
	want := []EdidTiming{{Width: 1920, Height: 1080, RefreshHz: 60}, {Width: 1280, Height: 720, RefreshHz: 60}}
	if !reflect.DeepEqual(info.BaseDetailedTimings, want) {
		t.Errorf("base timings %+v", info.BaseDetailedTimings)
	}
	if !reflect.DeepEqual(info.CtaDetailedTimings, []EdidTiming{{Width: 1280, Height: 720, RefreshHz: 60}}) {
		t.Errorf("cta timings %+v", info.CtaDetailedTimings)
	}
	if !reflect.DeepEqual(info.CtaVideoIds, []int{16, 97, 118}) {
		t.Errorf("video ids %v", info.CtaVideoIds)
	}
	if !info.CtaBasicAudio {
		t.Error("basic audio flag")
	}
	if len(info.AudioFormats) != 2 {
		t.Fatalf("audio formats %+v", info.AudioFormats)
	}
	pcm, ac3 := info.AudioFormats[0], info.AudioFormats[1]
	if pcm.Format != "Linear PCM" || pcm.MaxChannels != 2 || !reflect.DeepEqual(pcm.SampleRatesHz, []int{32000, 44100, 48000}) ||
		!reflect.DeepEqual(pcm.SampleSizes, []int{16, 20, 24}) || pcm.DescriptorHex != "090707" {
		t.Errorf("pcm %+v", pcm)
	}
	if ac3.Format != "AC-3" || ac3.MaxChannels != 6 || ac3.MaxBitrateKbps != 640 || ac3.FormatCode != 2 || len(ac3.SampleRatesHz) != 3 {
		t.Errorf("ac3 %+v", ac3)
	}

	// a single block
	one, err := describeEdid(testEdid(0))
	if err != nil || one.ExtensionBlocks != 0 || len(one.CtaVideoIds) != 0 || len(one.AudioFormats) != 0 || one.CtaBasicAudio {
		t.Fatalf("%+v %v", one, err)
	}
}

func TestEdidTimingParsing(t *testing.T) {
	// 3840x2160 at 60 Hz: 594 MHz over 4400 x 2250
	t4k := parseEdidTiming(timingDescriptor(59400, 3840, 2160, 560, 90, false))
	if t4k == nil || t4k.Width != 3840 || t4k.Height != 2160 || t4k.RefreshHz != 60 {
		t.Fatalf("%+v", t4k)
	}
	// interlaced: the frame has twice the field height and half a line more
	il := parseEdidTiming(timingDescriptor(7425, 1920, 540, 280, 22, true))
	if il == nil || !il.Interlaced || il.Height != 1080 || il.RefreshHz != 60 {
		t.Fatalf("%+v", il)
	}
	if parseEdidTiming(make([]byte, 18)) != nil {
		t.Error("a display descriptor is no timing")
	}
	if parseEdidTiming(make([]byte, 17)) != nil {
		t.Error("a short descriptor is no timing")
	}
}

func TestDescribeEdidRejectsBrokenCta(t *testing.T) {
	data := testEdid(1)
	for name, patch := range map[string]func(b []byte){
		"offset below 4":   func(b []byte) { b[128+2] = 3 },
		"offset above 127": func(b []byte) { b[128+2] = 128 },
		"block too long":   func(b []byte) { b[128+4] = 0x40 | 31 }, // a video block claiming 31 bytes
	} {
		d := append([]byte(nil), data...)
		patch(d)
		if _, err := describeEdid(d); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := describeEdid(nil); err == nil {
		t.Error("empty table accepted")
	}
	if _, err := describeEdid(make([]byte, 100)); err == nil {
		t.Error("partial block accepted")
	}
}

// wire an EDID store into the emulated card: 7 slots of 512 bytes
func edidStore(e *emuCard, slots map[int][]byte) {
	e.handlers[cmdEdidBlockRead] = func(data []byte) ([]byte, error) {
		offset := leInt(data[:2], false)
		if leInt(data[2:4], false) != 128 || len(data) != 4 {
			e.t.Errorf("bad EDID read request %s", hexSpaced(data))
		}
		slot, block := offset/512, offset%512/128
		table := slots[slot]
		out := make([]byte, 128)
		if len(table) >= (block+1)*128 {
			copy(out, table[block*128:])
		}
		return responsePacket(out, true), nil
	}
}

func TestReadEdidTable(t *testing.T) {
	e := healthyCard(t)
	table := testEdid(1)
	edidStore(e, map[int][]byte{0: table, 5: testEdid(0)})
	c, _, _ := testCard(t, e)

	// the active preset (code 0): preset code read first, then block 0 and the extension
	res, err := c.ReadEdidTable(-1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Preset != 0 || res.PresetName != "2.1-144" || res.Info.ExtensionBlocks != 1 || res.Info.Bytes != 256 || res.Info.Hex != hex.EncodeToString(table) {
		t.Fatalf("%+v", res)
	}
	if got := e.commands(); !reflect.DeepEqual(got, []uint32{cmdHdmiPresetGet, cmdEdidBlockRead, cmdEdidBlockRead}) {
		t.Fatalf("commands %#x", got)
	}
	reads := e.sentData(cmdEdidBlockRead)
	if hexSpaced(reads[0]) != "00 00 80 00" || hexSpaced(reads[1]) != "80 00 80 00" {
		t.Fatalf("read requests %s | %s", hexSpaced(reads[0]), hexSpaced(reads[1]))
	}
	// the wire packet of the first block of preset 0
	found := false
	for _, l := range e.log {
		found = found || l == "OUT 21 01 0100 0400 a1 0a 00 00 54 00 00 00 00 00 80 00 81"
	}
	if !found {
		t.Fatal("packet of the first EDID block read not on the wire")
	}
	if len(e.writes()) != 0 {
		t.Fatalf("writes %v", e.writes())
	}

	// an explicit preset does not ask for the active one: slot 5 = 5 * 512 = 0xa00
	e.reset()
	res, err = c.ReadEdidTable(5)
	if err != nil || res.Preset != 5 || res.PresetName != "2.1-120" || res.Info.ExtensionBlocks != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if got := e.commands(); !reflect.DeepEqual(got, []uint32{cmdEdidBlockRead}) {
		t.Fatalf("commands %#x", got)
	}
	if hexSpaced(e.sentData(cmdEdidBlockRead)[0]) != "00 0a 80 00" {
		t.Fatalf("offset %s", hexSpaced(e.sentData(cmdEdidBlockRead)[0]))
	}
	// preset 1 block 1 (offset 640)
	edidStore(e, map[int][]byte{1: testEdid(1)})
	e.reset()
	if _, err = c.ReadEdidTable(1); err != nil {
		t.Fatal(err)
	}
	if hexSpaced(e.sentData(cmdEdidBlockRead)[1]) != "80 02 80 00" {
		t.Fatalf("offset %s", hexSpaced(e.sentData(cmdEdidBlockRead)[1]))
	}

	// out of range
	e.reset()
	for _, p := range []int{-2, 7, 100} {
		if _, err := c.ReadEdidTable(p); err == nil {
			t.Errorf("preset %d accepted", p)
		}
	}
	if len(e.sent) != 0 {
		t.Fatal("something reached the card")
	}
}

func TestReadEdidTableValidation(t *testing.T) {
	bad := testEdid(1)
	bad[128+10] ^= 0xff // the extension's checksum no longer holds
	for name, tc := range map[string]struct {
		table []byte
		want  string
	}{
		"checksum of the base block": {func() []byte { b := testEdid(1); b[20] ^= 1; return b }(), "invalid EDID block checksum"},
		"checksum of the extension":  {bad, "invalid EDID block checksum"},
		"header":                     {func() []byte { b := testEdid(0); b[1] = 0; return fixBlock(b) }(), "invalid EDID base block"},
		"extension count":            {func() []byte { b := testEdid(0); b[126] = 4; return fixBlock(b) }(), "invalid EDID base block"},
		"empty slot":                 {nil, "invalid EDID base block"},
	} {
		e := healthyCard(t)
		edidStore(e, map[int][]byte{0: tc.table})
		c, _, _ := testCard(t, e)
		if _, err := c.ReadEdidTable(0); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// a short answer
	e := healthyCard(t)
	e.handlers[cmdEdidBlockRead] = func([]byte) ([]byte, error) { return responsePacket(make([]byte, 64), false), nil }
	c, _, _ := testCard(t, e)
	if _, err := c.ReadEdidTable(0); err == nil || !strings.Contains(err.Error(), "expected 128 EDID bytes, received 64") {
		t.Fatalf("error %v", err)
	}
	// the answer without payload
	e = healthyCard(t)
	e.handlers[cmdEdidBlockRead] = func([]byte) ([]byte, error) { return ack(), nil }
	c, _, _ = testCard(t, e)
	if _, err := c.ReadEdidTable(0); err == nil {
		t.Fatal("acknowledgement taken as an EDID block")
	}
}

func TestReadEdidLive(t *testing.T) {
	e := healthyCard(t)
	table := testEdid(1)
	e.handlers[cmdHdmiRxEdidRead] = func(data []byte) ([]byte, error) {
		if len(data) != 6 || data[1] != 0 || leInt(data[2:4], false) != 128 {
			e.t.Errorf("bad request %s", hexSpaced(data))
		}
		total := leInt(data[4:6], false)
		index := 0
		if data[0] == 1 {
			index = total/128 - 1 // the last block
		}
		return responsePacket(table[index*128:(index+1)*128], true), nil
	}
	c, _, _ := testCard(t, e)
	res, err := c.ReadEdidLive()
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "merge" || res.ModeCode != 4 || res.Info.Bytes != 256 || len(res.Info.AudioFormats) != 2 {
		t.Fatalf("%+v", res)
	}
	want := []uint32{cmdEdidModeGet, cmdHdmiRxEdidRead, cmdHdmiRxEdidRead, cmdHdmiRxEdidRead}
	if got := e.commands(); !reflect.DeepEqual(got, want) {
		t.Fatalf("commands %#x", got)
	}
	// first the base block alone (1 block, last), then both blocks: "last" is set on the final one
	reads := e.sentData(cmdHdmiRxEdidRead)
	for i, w := range []string{"01 00 80 00 80 00", "00 00 80 00 00 01", "01 00 80 00 00 01"} {
		if hexSpaced(reads[i]) != w {
			t.Errorf("request %d: %s, want %s", i, hexSpaced(reads[i]), w)
		}
	}
	if len(e.writes()) != 0 {
		t.Fatalf("writes %v", e.writes())
	}
	// the EDID write command is never sent
	for _, c := range e.commands() {
		if c == 0x57 {
			t.Fatal("command 0x57 sent")
		}
	}

	// a single block table is read once
	e = healthyCard(t)
	single := testEdid(0)
	e.handlers[cmdHdmiRxEdidRead] = func([]byte) ([]byte, error) { return responsePacket(single, true), nil }
	c, _, _ = testCard(t, e)
	if res, err = c.ReadEdidLive(); err != nil || res.Info.Bytes != 128 || len(e.sentData(cmdHdmiRxEdidRead)) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestReadEdidLiveValidation(t *testing.T) {
	table := testEdid(1)
	// the table changes between the two reads
	e := healthyCard(t)
	calls := 0
	e.handlers[cmdHdmiRxEdidRead] = func(data []byte) ([]byte, error) {
		calls++
		block := append([]byte(nil), table[:128]...)
		if calls >= 2 {
			block[100] ^= 1
			fixBlock(block)
		}
		if calls == 3 {
			block = table[128:]
		}
		return responsePacket(block, true), nil
	}
	c, _, _ := testCard(t, e)
	if _, err := c.ReadEdidLive(); err == nil {
		t.Fatal("a changing EDID accepted")
	}
	// a bad checksum in a block
	e = healthyCard(t)
	e.handlers[cmdHdmiRxEdidRead] = func([]byte) ([]byte, error) {
		b := append([]byte(nil), table[:128]...)
		b[5] ^= 1
		return responsePacket(b, true), nil
	}
	c, _, _ = testCard(t, e)
	if _, err := c.ReadEdidLive(); err == nil || !strings.Contains(err.Error(), "invalid EDID block length or checksum") {
		t.Fatalf("error %v", err)
	}
	// an extension count that cannot be
	e = healthyCard(t)
	big := testEdid(0)
	big[126] = 7
	fixBlock(big)
	e.handlers[cmdHdmiRxEdidRead] = func([]byte) ([]byte, error) { return responsePacket(big, true), nil }
	c, _, _ = testCard(t, e)
	if _, err := c.ReadEdidLive(); err == nil || !strings.Contains(err.Error(), "invalid EDID base block") {
		t.Fatalf("error %v", err)
	}
}
