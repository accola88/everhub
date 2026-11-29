package gc553g2

// Package: AVerMedia Live Gamer Ultra 2.1 (GC553G2) capture card
// License: GPL-3.0 or later
//
// The card (USB 07ca:2553) is a USB video class device. Video and audio belong to the kernel drivers (uvcvideo,
// snd-usb-audio). Next to them the card has a command channel: the extension unit 4 on interface 0, which answers
// two control selectors:
//
//	selector 2  length: the host announces the size of the next command (SET_CUR, 2 bytes little endian); the card
//	            keeps a short status for it that can be read back (GET_LEN / GET_CUR)
//	selector 1  data:   the host sends the command packet (SET_CUR); the card's answer is read back (GET_LEN, GET_CUR)
//
// A packet is
//
//	short form  A1 | len | 00 | 00 | command (4 bytes LE) | data ... | checksum      len = bytes of command + data + 2
//	long form   A1 | 80|len>>8 | len&FF | 00 | command (4 bytes LE) | data ... | checksum      len = bytes of command + data + 1
//
// where the checksum makes the sum of all bytes of the packet zero modulo 256. The short form is used while the
// command and its data take fewer than 127 bytes. The card answers in the same format; an answer without payload is
// the three bytes A1 00 5F. The card answers command 0x77 with its firmware version, for example.
//
// This file holds the packet format and the tables of the commands this driver may send. Which commands the driver
// sends at all is limited by the allowlists below: firmware updates, factory resets and writing EDID tables are not
// part of the driver and cannot be sent through it.

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const (
	// VendorID is the USB vendor id of AVerMedia
	VendorID uint16 = 0x07ca
	// CaptureProductID is the USB product id of the card itself (video, audio and the command channel)
	CaptureProductID uint16 = 0x2553
	// RgbProductID is the USB product id of the HID LampArray function of the card (its lighting)
	RgbProductID uint16 = 0xd553

	// SupportedWriteFirmware is the only firmware the driver changes settings on. The card is only known to behave on
	// this version; on every other one the driver reads but never writes.
	SupportedWriteFirmware = "1.0.10.2"

	commandInterface = 0 // the interface that carries the extension unit
	extensionUnit    = 4

	selectorData   = 1
	selectorLength = 2

	reqTypeOut = 0x21 // host to device, class, interface
	reqTypeIn  = 0xA1 // device to host, class, interface
	reqSetCur  = 0x01
	reqGetCur  = 0x81
	reqGetLen  = 0x85
	reqGetInfo = 0x86

	controlTimeout    = time.Second
	settleAfterSubmit = 50 * time.Millisecond  // the card needs a moment between a command and its answer
	settleAfterWrite  = 200 * time.Millisecond // ... and between a setting and reading it back
	maxControlLength  = 4096
)

// commands the driver reads with (they change nothing in the card)
const (
	cmdHdmiAudioFormat   = 0x04 // 1 byte: format code of the audio at the HDMI input
	cmdHdmiSamplingRate  = 0x06 // 1 byte: sampling rate code
	cmdHdmiTiming        = 0x37 // timing of the HDMI input (40 bytes; bit 4 of payload byte 18 is set while the input carries HDR)
	cmdHdmiStable        = 0x38 // 4 bytes LE: 1 when the HDMI input carries a stable signal
	cmdEdidModeGet       = 0x4E // 1 byte: EDID mode code
	cmdEdidBlockRead     = 0x54 // read 128 bytes of the EDID tables kept in the card (preset * 512 + block * 128)
	cmdHdmiPresetGet     = 0x56 // 1 byte: preset code
	cmdHdmiRxEdidRead    = 0x58 // read one 128 byte block of the EDID the card currently offers its HDMI source
	cmdHdrMetadata       = 0x65 // the HDR InfoFrame of the HDMI input
	cmdHdcpDetectionGet  = 0x72
	cmdHdrToSdrGet       = 0x76
	cmdFirmware          = 0x77 // zero terminated ASCII version string
	cmdNonPcmGet         = 0x95
	cmdUsbDescriptorGet  = 0xB1 // 132 bytes: LE32(1), then the descriptor index in byte 4
	cmdAudioHdmiGet      = 0x0D
	cmdAudioHeadphoneGet = 0x67
	cmdAudioMicGet       = 0x0B
	cmdAudioControlGet   = 0x7F
)

// commands that change a setting of the card. They are only sent after the firmware check of the same session.
const (
	cmdHdcpDetectionSet  = 0x03
	cmdAudioMicSet       = 0x0A
	cmdAudioHdmiSet      = 0x0C
	cmdHdrToSdrSet       = 0x1F
	cmdRestart           = 0x25 // restarts the card (needed for a new HDMI preset to take effect)
	cmdEdidModeSet       = 0x4D
	cmdHdmiPresetSet     = 0x55
	cmdAudioHeadphoneSet = 0x66
	cmdAudioControlSet   = 0x80
	cmdAutoVrrSet        = 0x89 // one data byte (1 on, 0 off); the card echoes the setting as 4 bytes. There is no command to read it back.
	cmdNonPcmSet         = 0x94
	cmdUsbDescriptorSet  = 0xB0 // LE32(1), LE32(index): 0 or 1
)

// readCommands and writeCommands are everything the driver can send. send refuses any other command number.
var (
	readCommands = map[uint32]bool{
		cmdHdmiAudioFormat: true, cmdHdmiSamplingRate: true, cmdHdmiTiming: true, cmdHdmiStable: true, cmdEdidModeGet: true,
		cmdEdidBlockRead: true, cmdHdmiPresetGet: true, cmdHdmiRxEdidRead: true, cmdHdrMetadata: true, cmdHdcpDetectionGet: true,
		cmdHdrToSdrGet: true, cmdFirmware: true, cmdNonPcmGet: true, cmdUsbDescriptorGet: true, cmdAudioHdmiGet: true,
		cmdAudioHeadphoneGet: true, cmdAudioMicGet: true, cmdAudioControlGet: true,
	}
	writeCommands = map[uint32]bool{
		cmdHdcpDetectionSet: true, cmdAudioMicSet: true, cmdAudioHdmiSet: true, cmdHdrToSdrSet: true, cmdRestart: true,
		cmdEdidModeSet: true, cmdHdmiPresetSet: true, cmdAudioHeadphoneSet: true, cmdAudioControlSet: true, cmdNonPcmSet: true,
		cmdUsbDescriptorSet: true, cmdAutoVrrSet: true,
	}
)

// edidMode is one EDID mode of the card: what it offers the HDMI source (the console or PC) as its display
type edidMode struct {
	Name string
	Code int
}

// EdidModes in the order the pages show them: merge (what card and monitor have in common), copy (the monitor's EDID)
// and internal (the card's own)
var edidModes = []edidMode{{"merge", 4}, {"copy", 1}, {"internal", 0}}

// EdidModeNames are the values SetEdidMode takes
func EdidModeNames() []string {
	out := make([]string, len(edidModes))
	for i, m := range edidModes {
		out[i] = m.Name
	}
	return out
}

func edidModeName(code int) string {
	for _, m := range edidModes {
		if m.Code == code {
			return m.Name
		}
	}
	return ""
}

func edidModeCode(name string) (int, bool) {
	for _, m := range edidModes {
		if m.Name == name {
			return m.Code, true
		}
	}
	return 0, false
}

// hdmiPresets are the compatibility presets (the stored EDID tables) a user can pick. The card reports the same preset
// with the code plus 4 in one of its two groups; 3 is the HDMI 1.4 table, which is read but not selected.
var hdmiPresets = []struct {
	Name string
	Code int
}{{"2.1-144", 0}, {"2.1-120", 1}, {"2.0", 2}}

// HdmiPresetNames are the values SetHdmiPreset takes
func HdmiPresetNames() []string {
	out := make([]string, len(hdmiPresets))
	for i, p := range hdmiPresets {
		out[i] = p.Name
	}
	return out
}

func hdmiPresetName(code int) string {
	if code == 3 {
		return "1.4"
	}
	for _, p := range hdmiPresets {
		if p.Code == code || p.Code+4 == code {
			return p.Name
		}
	}
	return ""
}

func hdmiPresetBase(name string) (int, bool) {
	for _, p := range hdmiPresets {
		if p.Name == name {
			return p.Code, true
		}
	}
	return 0, false
}

// audioChannel is one gain of the card's mixer. The card reports every gain as 2 bytes (signed); the write takes WriteSize bytes.
type audioChannel struct {
	Name      string
	ReadCmd   uint32
	WriteCmd  uint32
	WriteSize int
	Min, Max  int
}

var audioChannels = []audioChannel{
	{"hdmi", cmdAudioHdmiGet, cmdAudioHdmiSet, 4, -72, 30},
	{"headphones", cmdAudioHeadphoneGet, cmdAudioHeadphoneSet, 2, -50, 12},
	{"microphone", cmdAudioMicGet, cmdAudioMicSet, 4, -18, 52},
	{"controller", cmdAudioControlGet, cmdAudioControlSet, 2, -10000, 10000},
}

func audioChannelByName(name string) (audioChannel, bool) {
	for _, c := range audioChannels {
		if c.Name == name {
			return c, true
		}
	}
	return audioChannel{}, false
}

// AudioGainRange is the range of one mixer gain, for the pages
type AudioGainRange struct {
	Min int
	Max int
}

// AudioGainRanges are the mixer channels the card has and the range of each
func AudioGainRanges() map[string]AudioGainRange {
	out := make(map[string]AudioGainRange, len(audioChannels))
	for _, c := range audioChannels {
		out[c.Name] = AudioGainRange{Min: c.Min, Max: c.Max}
	}
	return out
}

// requestPacket builds the packet of a command (see the description of the format at the top of this file)
func requestPacket(command uint32, data []byte) []byte {
	body := make([]byte, 4, 4+len(data))
	binary.LittleEndian.PutUint32(body, command)
	body = append(body, data...)
	var header []byte
	if len(body) < 127 {
		header = []byte{0xA1, byte((len(body) + 2) & 127), 0, 0}
	} else {
		length := len(body) + 1
		header = []byte{0xA1, byte(0x80 | length>>8), byte(length & 255), 0}
	}
	payload := append(header, body...)
	return append(payload, byte(-checksumSum(payload)))
}

// checksumSum is the sum of all bytes modulo 256
func checksumSum(b []byte) int {
	sum := 0
	for _, v := range b {
		sum += int(v)
	}
	return sum & 255
}

// parseResponse checks the packet the card answered with and returns its payload. allowShort accepts the short form
// (without payload that is the plain acknowledgement A1 00 5F, which gives an empty payload); without it only the long
// form is accepted, which the card uses for the larger answers (firmware, the USB descriptor index).
func parseResponse(raw []byte, allowShort bool) ([]byte, error) {
	if len(raw) < 3 || raw[0] != 0xA1 || checksumSum(raw) != 0 {
		return nil, fmt.Errorf("invalid AT response header/checksum")
	}
	if raw[1]&0x80 != 0 {
		if len(raw) < 5 || raw[3] != 0 {
			return nil, fmt.Errorf("invalid extended AT response header")
		}
		encoded := int(raw[1]&0x7F)<<8 | int(raw[2])
		if encoded != len(raw)-4 {
			return nil, fmt.Errorf("extended AT response length mismatch")
		}
		return raw[4 : len(raw)-1], nil
	}
	if !allowShort {
		return nil, fmt.Errorf("unexpected short AT response format")
	}
	if int(raw[1]) != len(raw)-3 {
		return nil, fmt.Errorf("short AT response length mismatch")
	}
	if raw[1] == 0 {
		return []byte{}, nil // acknowledgement without payload
	}
	if len(raw) < 5 || raw[2] != 0 || raw[3] != 0 {
		return nil, fmt.Errorf("invalid short AT response header")
	}
	return raw[4 : len(raw)-1], nil
}

// hexSpaced writes bytes as "a1 00 5f" for messages
func hexSpaced(b []byte) string {
	parts := make([]string, len(b))
	for i, v := range b {
		parts[i] = fmt.Sprintf("%02x", v)
	}
	return strings.Join(parts, " ")
}

// le encodes a value as little endian bytes of the given size (two's complement for negative values)
func le(value int, size int) []byte {
	out := make([]byte, size)
	v := uint64(int64(value))
	for i := range out {
		out[i] = byte(v >> (8 * i))
	}
	return out
}

// leInt reads little endian bytes as an integer, signed or not
func leInt(b []byte, signed bool) int {
	var v uint64
	for i, x := range b {
		v |= uint64(x) << (8 * i)
	}
	if signed && len(b) > 0 && len(b) < 8 && b[len(b)-1]&0x80 != 0 {
		v |= ^uint64(0) << (8 * len(b))
	}
	return int(int64(v))
}
