package gc553g2

// Reading EDID tables. The driver only reads: the tables stored in the card (one 512 byte slot per preset) and the EDID
// the card currently offers its HDMI source. Writing EDID tables is not part of this driver.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const (
	edidBlockSize   = 128
	edidMaxBlocks   = 4
	edidPresetSlots = 7 // presets 0 to 6, 512 bytes (4 blocks) each
)

var edidHeader = []byte{0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00}

// EdidTiming is a detailed timing of an EDID
type EdidTiming struct {
	Width      int
	Height     int // frame height
	RefreshHz  float64
	Interlaced bool
}

// AudioFormat is one short audio descriptor of the CTA extension
type AudioFormat struct {
	FormatCode     int
	Format         string // Linear PCM, AC-3, DTS, Enhanced AC-3; empty for the others
	DescriptorHex  string
	MaxChannels    int   `json:",omitempty"`
	SampleRatesHz  []int `json:",omitempty"`
	SampleSizes    []int `json:",omitempty"` // bits, Linear PCM only
	MaxBitrateKbps int   `json:",omitempty"` // AC-3 and DTS
}

// EdidInfo describes an EDID: what the display it stands for can show
type EdidInfo struct {
	Bytes               int
	Sha256              string
	ExtensionBlocks     int
	BaseDetailedTimings []EdidTiming
	CtaDetailedTimings  []EdidTiming
	CtaVideoIds         []int
	CtaBasicAudio       bool
	AudioFormats        []AudioFormat
	Hex                 string
}

// EdidTable is an EDID table stored in the card
type EdidTable struct {
	Preset     int // the slot: the preset code
	PresetName string
	Info       EdidInfo
}

// EdidLive is the EDID the card currently offers its HDMI source
type EdidLive struct {
	Mode     string
	ModeCode int
	Info     EdidInfo
}

func validBlock(block []byte) bool { return checksumSum(block) == 0 }

func validBase(first []byte) error {
	if len(first) < edidBlockSize || !bytes.HasPrefix(first, edidHeader) || first[126] > edidMaxBlocks-1 {
		return fmt.Errorf("invalid EDID base block or extension count")
	}
	return nil
}

// parseEdidTiming reads one 18 byte detailed timing descriptor; nil for a display descriptor (no pixel clock)
func parseEdidTiming(t []byte) *EdidTiming {
	if len(t) < 18 {
		return nil
	}
	pixelClock := (int(t[0]) | int(t[1])<<8) * 10000
	width := int(t[2]) | int(t[4]&0xF0)<<4
	height := int(t[5]) | int(t[7]&0xF0)<<4
	if pixelClock == 0 || width == 0 || height == 0 {
		return nil
	}
	hBlank := int(t[3]) | int(t[4]&0x0F)<<8
	vBlank := int(t[6]) | int(t[7]&0x0F)<<8
	interlaced := t[17]&0x80 != 0
	extra := 0.0
	frameHeight := height
	if interlaced {
		extra = 0.5
		frameHeight = height * 2
	}
	return &EdidTiming{
		Width:      width,
		Height:     frameHeight,
		RefreshHz:  round3(float64(pixelClock) / (float64(width+hBlank) * (float64(height+vBlank) + extra))),
		Interlaced: interlaced,
	}
}

func detailedTimings(block []byte, start, stop int) []EdidTiming {
	out := []EdidTiming{}
	for offset := start; offset < stop-17; offset += 18 {
		if offset+18 > len(block) {
			break
		}
		if t := parseEdidTiming(block[offset : offset+18]); t != nil {
			out = append(out, *t)
		}
	}
	return out
}

type ctaDataBlock struct {
	tag         int
	start, stop int
}

// ctaDataBlocks lists the data blocks of a CTA extension block
func ctaDataBlocks(block []byte) ([]ctaDataBlock, error) {
	end := int(block[2])
	if end == 0 {
		return nil, nil
	}
	if end < 4 || end > 127 {
		return nil, fmt.Errorf("invalid CTA timing descriptor offset")
	}
	var out []ctaDataBlock
	for offset := 4; offset < end; {
		header := block[offset]
		next := offset + 1 + int(header&31)
		if next > end {
			return nil, fmt.Errorf("CTA data block exceeds its declared boundary")
		}
		out = append(out, ctaDataBlock{tag: int(header >> 5), start: offset + 1, stop: next})
		offset = next
	}
	return out, nil
}

// ctaVideoId maps the native-flagged codes 129 to 192 onto their video id
func ctaVideoId(code byte) int {
	if code >= 129 && code <= 192 {
		return int(code & 127)
	}
	return int(code)
}

var ctaAudioNames = map[int]string{1: "Linear PCM", 2: "AC-3", 7: "DTS", 10: "Enhanced AC-3"}
var ctaSampleRates = []int{32000, 44100, 48000, 88200, 96000, 176400, 192000}

func ctaAudioFormats(block []byte, blocks []ctaDataBlock) []AudioFormat {
	var out []AudioFormat
	for _, b := range blocks {
		if b.tag != 1 {
			continue
		}
		for offset := b.start; offset < b.stop-2; offset += 3 {
			d := block[offset : offset+3]
			code := int(d[0]>>3) & 15
			f := AudioFormat{FormatCode: code, Format: ctaAudioNames[code], DescriptorHex: hex.EncodeToString(d)}
			if code >= 1 && code <= 14 {
				f.MaxChannels = int(d[0]&7) + 1
				f.SampleRatesHz = []int{}
				for bit, rate := range ctaSampleRates {
					if d[1]&(1<<bit) != 0 {
						f.SampleRatesHz = append(f.SampleRatesHz, rate)
					}
				}
			}
			if code == 1 {
				f.SampleSizes = []int{}
				for bit, size := range []int{16, 20, 24} {
					if d[2]&(1<<bit) != 0 {
						f.SampleSizes = append(f.SampleSizes, size)
					}
				}
			} else if code == 2 || code == 7 {
				f.MaxBitrateKbps = int(d[2]) * 8
			}
			out = append(out, f)
		}
	}
	return out
}

// describeEdid reads what an EDID offers: detailed timings, CTA video ids and the audio formats
func describeEdid(data []byte) (EdidInfo, error) {
	if len(data) == 0 || len(data)%edidBlockSize != 0 {
		return EdidInfo{}, fmt.Errorf("EDID size is not a multiple of %d", edidBlockSize)
	}
	sum := sha256.Sum256(data)
	first := data[:edidBlockSize]
	info := EdidInfo{
		Bytes:               len(data),
		Sha256:              hex.EncodeToString(sum[:]),
		ExtensionBlocks:     int(first[126]),
		BaseDetailedTimings: detailedTimings(first, 54, 126),
		CtaDetailedTimings:  []EdidTiming{},
		CtaVideoIds:         []int{},
		AudioFormats:        []AudioFormat{},
		Hex:                 hex.EncodeToString(data),
	}
	for offset := edidBlockSize; offset+edidBlockSize <= len(data); offset += edidBlockSize {
		block := data[offset : offset+edidBlockSize]
		if block[0] != 2 {
			continue
		}
		blocks, err := ctaDataBlocks(block)
		if err != nil {
			return EdidInfo{}, err
		}
		for _, b := range blocks {
			if b.tag == 2 {
				for _, code := range block[b.start:b.stop] {
					info.CtaVideoIds = append(info.CtaVideoIds, ctaVideoId(code))
				}
			}
		}
		if block[2] != 0 {
			info.CtaDetailedTimings = append(info.CtaDetailedTimings, detailedTimings(block, int(block[2]), 127)...)
		}
		info.AudioFormats = append(info.AudioFormats, ctaAudioFormats(block, blocks)...)
		info.CtaBasicAudio = info.CtaBasicAudio || block[3]&0x40 != 0
	}
	return info, nil
}
