package gc553g2

import (
	"fmt"
	"math"
)

// The values of one read of the card. A value that was not read (or could not be) is nil and, when reading it failed,
// has its message in Errors. The JSON names are the Go names, like the other drivers.

// Timing is what the HDMI input receives
type Timing struct {
	Width      int
	Height     int // the frame height: twice the field height when interlaced
	RefreshHz  float64
	Interlaced bool
}

// HdmiInput is the state of the HDMI input of the card
type HdmiInput struct {
	Stable      bool    // the receiver has locked onto a signal
	Timing      *Timing // nil without a stable signal
	HdrDetected *bool   // the receiver flags the signal as HDR; nil without a stable signal
}

// AutoVrrState is Automatic VRR. The card has no command to read it: this is what OpenLinkHub last set (and the card
// acknowledged), not a value read from the card. It is nil until OpenLinkHub has set it. It is kept in a small file per
// card and loaded when the device starts (autovrr_store.go), so it survives a restart of OpenLinkHub.
type AutoVrrState struct {
	Value  bool
	Source string // always "set"
	At     string // when it was set (RFC 3339, UTC)
}

// EdidModeState is the EDID mode: what the card shows the HDMI source as its display
type EdidModeState struct {
	Code int
	Name string // merge, copy, internal; empty for a code the driver does not know
}

// PresetState is the HDMI compatibility preset (the EDID table stored in the card that internal and merge start from)
type PresetState struct {
	Code int
	Name string // 2.1-144, 2.1-120, 2.0, 1.4; empty for a code the driver does not know
}

// Gain is one mixer gain with the range the card takes
type Gain struct {
	Value int
	Min   int
	Max   int
}

// AudioState is the audio side of the card
type AudioState struct {
	Gains                map[string]Gain // hdmi, headphones, microphone, controller
	HdmiFormatCode       *int            // format code of the audio at the HDMI input (what the codes mean is not verified)
	HdmiSamplingRateCode *int
	NonPcmUsb            *bool // non-PCM (bitstream) audio on the USB side
}

// UsbModeState is the USB descriptor the card presents: index 0 offers 4K up to 60 fps, index 1 the 4K120/144 modes
type UsbModeState struct {
	Index int
	Mode  string // 4k60 or 4k144
}

// HdrMetadata is the HDR InfoFrame the HDMI receiver reports
type HdrMetadata struct {
	Bytes                  int
	Hex                    string
	InputEotfCode          *int
	InputEotf              string
	StaticMetadataType     *int
	MasteringValuesPresent *bool
}

// Status is the result of reading the card
type Status struct {
	ReadAt         string // when the card was read (RFC 3339, UTC); empty when never
	UpdatedAt      string // when a single value was last changed by a command after that
	Firmware       string
	WriteSupported bool // the firmware is the one settings are written on (SupportedWriteFirmware)
	Usb            *Identity
	Hdmi           *HdmiInput
	EdidMode       *EdidModeState
	HdmiPreset     *PresetState
	HdrToSdr       *bool
	HdrMetadata    *HdrMetadata
	Audio          *AudioState
	HdcpDetection  *bool
	UsbMode        *UsbModeState
	AutoVrr        *AutoVrrState     // set by OpenLinkHub, not read from the card
	Errors         map[string]string // item name -> why it could not be read
}

// UsbModeName is the name of a descriptor index
func UsbModeName(index int) string {
	if index == 1 {
		return "4k144"
	}
	return "4k60"
}

// UsbModeNames are the values SetUsbMode takes
func UsbModeNames() []string { return []string{"4k60", "4k144"} }

// parseHdmiTiming reads the 40 byte timing answer of the HDMI input
func parseHdmiTiming(data []byte) (*Timing, error) {
	if len(data) < 40 {
		return nil, fmt.Errorf("incomplete HDMI input timing response")
	}
	interlaced := data[0]&1 != 0
	height := int(data[6]) | int(data[7])<<8
	width := int(data[8]) | int(data[9])<<8
	refresh := float64(int(data[14])|int(data[15])<<8) / 100
	if width == 0 || height == 0 || refresh == 0 {
		return nil, fmt.Errorf("HDMI input timing is not available")
	}
	if interlaced {
		height *= 2
	}
	return &Timing{Width: width, Height: height, RefreshHz: refresh, Interlaced: interlaced}, nil
}

// hdrDetected is the HDR flag of the HDMI timing answer: bit 4 of payload byte 18
func hdrDetected(timing []byte) bool { return len(timing) > 18 && timing[18]&0x10 != 0 }

// parseHdrMetadata describes the InfoFrame. The receiver leaves out the HDMI checksum byte and pads the end.
func parseHdrMetadata(data []byte) *HdrMetadata {
	m := &HdrMetadata{Bytes: len(data), Hex: hexSpaced(data)}
	if len(data) >= 29 && data[0] == 0x87 && data[1] == 0x01 && data[2] == 0x1a {
		eotf := int(data[3])
		kind := int(data[4])
		m.InputEotfCode = &eotf
		m.InputEotf = map[int]string{0: "SDR", 1: "traditional HDR", 2: "PQ (SMPTE ST 2084)", 3: "HLG"}[eotf]
		m.StaticMetadataType = &kind
		if kind == 0 {
			present := false
			for _, b := range data[5:29] {
				if b != 0 {
					present = true
				}
			}
			m.MasteringValuesPresent = &present
		}
	}
	return m
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
