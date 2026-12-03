package gc553g2

// The lighting of the card is a standard HID LampArray (usage page 0x59) on its own USB device (07ca:d553). It is
// driven with feature reports; it does not touch the video side and needs no interruption of the capture.
//
//	1  LampArrayAttributes  (get)  LampCount u16, bounding box 3 x u32, LampArrayKind u32, MinUpdateInterval u32 (us)
//	2  LampAttributesRequest (set) LampId u16
//	3  LampAttributesResponse (get) LampId u16, position 3 x u32, UpdateLatency u32, LampPurposes u32,
//	                                RedLevelCount, GreenLevelCount, BlueLevelCount, IntensityLevelCount, IsProgrammable
//	4  LampMultiUpdate      (set)  LampCount u8, flags u8 (1 = last update), 10 x LampId u16, 10 x (R, G, B, intensity)
//	6  LampArrayControl     (set)  AutonomousMode u8: 1 = the card runs its own effect, 0 = the host sets the colours

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// lampDescriptorSHA256 is the hash of the HID report descriptor of the LampArray of a GC553G2. The driver sends feature
// reports only to a device with exactly this descriptor.
var lampDescriptorSHA256 = "82475fa450cf24b689ecebcf0b342470412c19ac4f1970ff6a4fad66840b6d39"

const (
	maxDescriptorSize = 4096
	multiUpdateLamps  = 10
	minLamps          = 1
	maxLamps          = 256
	reportAttributes  = 1
	reportRequest     = 2
	reportResponse    = 3
	reportMultiUpdate = 4
	reportControl     = 6
)

// lampDevice is the HID device the LampArray is on (*hid.Device)
type lampDevice interface {
	SendFeatureReport(p []byte) (int, error)
	GetFeatureReport(p []byte) (int, error)
	GetReportDescriptor(p []byte) (int, error)
	Close() error
}

// lampAttrs is what one lamp reports about itself
type lampAttrs struct {
	red, green, blue, intensity uint8
	programmable                bool
	x                           uint32
}

// LampArray is the lighting of the card
type LampArray struct {
	mu          sync.Mutex
	dev         lampDevice
	pause       func(time.Duration) // replaced in tests
	lamps       int
	kind        uint32
	minUpdateUs uint32
	attrs       []lampAttrs  // read on the first colour change
	lock        nodeLockFunc // the exclusive lock of the node around every operation; nil locks nothing
}

// LampInfo is what the LampArray reports about itself
type LampInfo struct {
	Lamps       int
	Kind        uint32
	MinUpdateUs uint32
}

// ErrNotLampArray: the HID device is not the card's LampArray (its report descriptor is not the known one)
var ErrNotLampArray = errors.New("the HID device is not a recognized GC553G2 LampArray")

// OpenLampArray checks that the device is the card's LampArray and reads its attributes. The device stays owned by
// the caller (Close of the array does not close it).
func OpenLampArray(dev lampDevice) (*LampArray, error) {
	l := &LampArray{dev: dev, pause: time.Sleep}
	buf := make([]byte, maxDescriptorSize)
	n, err := dev.GetReportDescriptor(buf)
	if err != nil {
		return nil, fmt.Errorf("read the HID report descriptor: %w", err)
	}
	if n <= 0 || n > len(buf) {
		return nil, ErrNotLampArray
	}
	sum := sha256.Sum256(buf[:n])
	if hex.EncodeToString(sum[:]) != lampDescriptorSHA256 {
		return nil, ErrNotLampArray
	}
	if err := l.readAttributes(); err != nil {
		return nil, err
	}
	return l, nil
}

// featureIO is the feature report side of a HID device
type featureIO interface {
	SendFeatureReport(p []byte) (int, error)
	GetFeatureReport(p []byte) (int, error)
}

// featureReport sends (read = false) or fetches a feature report; the device has to move the whole report and the first
// byte (the report id) has to be the one asked for
func featureReport(dev featureIO, report []byte, read bool) ([]byte, error) {
	buf := append([]byte(nil), report...)
	var n int
	var err error
	if read {
		n, err = dev.GetFeatureReport(buf)
	} else {
		n, err = dev.SendFeatureReport(buf)
	}
	if err != nil {
		return nil, err
	}
	if n != len(buf) || buf[0] != report[0] {
		return nil, fmt.Errorf("incomplete HID feature report %d: %d/%d bytes", report[0], n, len(buf))
	}
	return buf, nil
}

func (l *LampArray) feature(report []byte, read bool) ([]byte, error) {
	return featureReport(l.dev, report, read)
}

func (l *LampArray) readAttributes() error {
	r, err := l.feature(append([]byte{reportAttributes}, make([]byte, 22)...), true)
	if err != nil {
		return err
	}
	count := int(binary.LittleEndian.Uint16(r[1:]))
	if count < minLamps || count > maxLamps {
		return fmt.Errorf("unexpected LampArray lamp count: %d", count)
	}
	l.lamps = count
	l.kind = binary.LittleEndian.Uint32(r[15:])
	l.minUpdateUs = binary.LittleEndian.Uint32(r[19:])
	return nil
}

// Info reads the attributes again and returns them
func (l *LampArray) Info() (LampInfo, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	release, err := acquireNode(l.lock)
	if err != nil {
		return LampInfo{}, err
	}
	defer release()
	if err := l.readAttributes(); err != nil {
		return LampInfo{}, err
	}
	return LampInfo{Lamps: l.lamps, Kind: l.kind, MinUpdateUs: l.minUpdateUs}, nil
}

// Count is the number of lamps found when the array was opened
func (l *LampArray) Count() int { return l.lamps }

func (l *LampArray) readLamps() error {
	attrs := make([]lampAttrs, l.lamps)
	programmable := false
	for i := range attrs {
		if _, err := l.feature(append([]byte{reportRequest}, le(i, 2)...), false); err != nil {
			return err
		}
		r, err := l.feature(append([]byte{reportResponse}, make([]byte, 28)...), true)
		if err != nil {
			return err
		}
		if id := int(binary.LittleEndian.Uint16(r[1:])); id != i {
			return fmt.Errorf("lamp %d attributes returned for lamp %d", i, id)
		}
		attrs[i] = lampAttrs{red: r[23], green: r[24], blue: r[25], intensity: r[26], programmable: r[27] != 0,
			x: binary.LittleEndian.Uint32(r[3:])}
		programmable = programmable || attrs[i].programmable
	}
	if !programmable {
		return errors.New("the LampArray has no programmable LEDs")
	}
	l.attrs = attrs
	return nil
}

// colorReports builds the multi update reports that give every lamp the colour at a brightness of 0 to 100 percent.
// The colour channels are scaled even when a lamp's overall intensity is binary.
func colorReports(lamps []lampAttrs, rgb [3]uint8, brightness int) [][]byte {
	return lampReports(lamps, func(float64) [3]uint8 { return rgb }, brightness)
}

// lampReports encodes a spatial frame, committing it with the last report.
func lampReports(lamps []lampAttrs, colorAt func(float64) [3]uint8, brightness int) [][]byte {
	if len(lamps) == 0 {
		return nil
	}
	left, right := lamps[0].x, lamps[0].x
	for _, lamp := range lamps[1:] {
		left, right = min(left, lamp.x), max(right, lamp.x)
	}
	var out [][]byte
	for start := 0; start < len(lamps); start += multiUpdateLamps {
		end := min(start+multiUpdateLamps, len(lamps))
		updates := make([]byte, 0, 4*multiUpdateLamps)
		for i, lamp := range lamps[start:end] {
			position := float64(start+i) / float64(max(1, len(lamps)-1))
			if right > left {
				position = float64(lamp.x-left) / float64(right-left)
			}
			rgb := colorAt(position)
			levels := [3]uint8{lamp.red, lamp.green, lamp.blue}
			if !lamp.programmable {
				levels = [3]uint8{}
			}
			lit := false
			var channels [3]byte
			for i := range channels {
				channels[i] = byte((int(rgb[i])*int(levels[i])*brightness + 12750) / 25500)
				lit = lit || channels[i] != 0
			}
			intensity := byte(0)
			if lit {
				intensity = lamp.intensity
			}
			updates = append(updates, channels[0], channels[1], channels[2], intensity)
		}
		last := byte(0)
		if end == len(lamps) {
			last = 1
		}
		header := []byte{reportMultiUpdate, byte(end - start), last}
		for i := 0; i < multiUpdateLamps; i++ {
			id := 0
			if start+i < end {
				id = start + i
			}
			header = binary.LittleEndian.AppendUint16(header, uint16(id))
		}
		report := append(header, updates...)
		for len(report) < len(header)+4*multiUpdateLamps {
			report = append(report, 0)
		}
		out = append(out, report)
	}
	return out
}

// SetColor gives every lamp one colour at a brightness of 0 to 100 percent and takes the lighting over from the card
func (l *LampArray) SetColor(red, green, blue uint8, brightness int) error {
	return l.setColor([3]uint8{red, green, blue}, brightness, true)
}

func (l *LampArray) setColor(color [3]uint8, brightness int, takeControl bool) error {
	return l.setFrame(func(float64) [3]uint8 { return color }, brightness, takeControl)
}

func (l *LampArray) setFrame(colorAt func(float64) [3]uint8, brightness int, takeControl bool) error {
	if brightness < 0 || brightness > 100 {
		return errors.New("brightness must be from 0 to 100")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	release, err := acquireNode(l.lock)
	if err != nil {
		return err
	}
	defer release()
	if l.attrs == nil {
		if err := l.readLamps(); err != nil {
			return err
		}
	}
	if takeControl {
		if _, err := l.feature([]byte{reportControl, 0}, false); err != nil {
			return err
		}
	}
	for i, report := range lampReports(l.attrs, colorAt, brightness) {
		if i > 0 && l.minUpdateUs > 0 {
			l.pause(time.Duration(l.minUpdateUs) * time.Microsecond)
		}
		if _, err := l.feature(report, false); err != nil {
			return err
		}
	}
	return nil
}

// Autonomous gives the lighting back to the card's own effect
func (l *LampArray) Autonomous() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	release, err := acquireNode(l.lock)
	if err != nil {
		return err
	}
	defer release()
	_, err = l.feature([]byte{reportControl, 1}, false)
	return err
}
