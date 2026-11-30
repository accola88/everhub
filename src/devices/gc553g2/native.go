package gc553g2

// The card's own lighting presets. The lighting function (07ca:d553) has a second HID interface next to the LampArray; it
// is recognized by the SHA-256 of its report descriptor and takes one 32 byte feature report:
//
//	75 20 00 <effect> 04 01 05 01 00 ... 00        (report id 0x75, the effect code, 24 zero bytes)
//
// The four bytes after the effect code (04 01 05 01) are sent unchanged for every effect; what they mean (colour, speed,
// brightness?) is not known, so the driver offers the presets as they are and no parameters. Like the LampArray this goes
// over hidraw only and does not interrupt the video.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
)

// nativeDescriptorSHA256 is the hash of the HID report descriptor of that interface. The driver sends the preset report
// only to a device with exactly this descriptor.
var nativeDescriptorSHA256 = "6dd103e16388da723b868d3e425b031cfcc777f5e7c3653dc9c6ca0ece6acccd"

const nativeReportLength = 32

// nativeEffects are the presets with the code each takes, in the order the pages list them
var nativeEffects = []struct {
	Name string
	Code byte
}{
	{"static", 0x01}, {"breathing", 0x02}, {"blinking", 0x03}, {"cycle", 0x04}, {"rainbow", 0x05},
	{"rainbow-breath", 0x06}, {"comet", 0x07}, {"rainbow-comet", 0x08}, {"dancing-flash", 0x09},
	{"rainbow-flash", 0x0A}, {"wave", 0x0B}, {"glowing-yoyo", 0x0C}, {"starry-night", 0x0D},
	{"flashing", 0x0F}, {"rainbow-wave", 0x10},
}

// NativeEffectNames are the presets SetRgbEffect takes
func NativeEffectNames() []string {
	out := make([]string, len(nativeEffects))
	for i, e := range nativeEffects {
		out[i] = e.Name
	}
	return out
}

func nativeEffectCode(name string) (byte, bool) {
	for _, e := range nativeEffects {
		if e.Name == name {
			return e.Code, true
		}
	}
	return 0, false
}

// nativeReport is the feature report of a preset
func nativeReport(code byte) []byte {
	report := make([]byte, nativeReportLength)
	copy(report, []byte{0x75, 0x20, 0x00, code, 0x04, 0x01, 0x05, 0x01})
	return report
}

// nativeDevice is the HID device of the preset interface (*hid.Device)
type nativeDevice interface {
	SendFeatureReport(p []byte) (int, error)
	GetFeatureReport(p []byte) (int, error)
	GetReportDescriptor(p []byte) (int, error)
	Close() error
}

// ErrNotNativeRgb: the HID device is not the preset interface of the card (its report descriptor is not the known one)
var ErrNotNativeRgb = errors.New("the HID device is not a recognized GC553G2 lighting preset interface")

// NativeRgb sends the card's lighting presets
type NativeRgb struct {
	mu   sync.Mutex
	dev  nativeDevice
	lock nodeLockFunc // the exclusive lock of the node around a report; nil locks nothing
}

// OpenNativeRgb checks that the device is the preset interface. The device stays owned by the caller.
func OpenNativeRgb(dev nativeDevice) (*NativeRgb, error) {
	buf := make([]byte, maxDescriptorSize)
	n, err := dev.GetReportDescriptor(buf)
	if err != nil {
		return nil, fmt.Errorf("read the HID report descriptor: %w", err)
	}
	if n <= 0 || n > len(buf) {
		return nil, ErrNotNativeRgb
	}
	sum := sha256.Sum256(buf[:n])
	if hex.EncodeToString(sum[:]) != nativeDescriptorSHA256 {
		return nil, ErrNotNativeRgb
	}
	return &NativeRgb{dev: dev}, nil
}

// Send selects a preset
func (n *NativeRgb) Send(effect string) error {
	code, ok := nativeEffectCode(effect)
	if !ok {
		return fmt.Errorf("unknown lighting preset %q", effect)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	release, err := acquireNode(n.lock)
	if err != nil {
		return err
	}
	defer release()
	_, err = featureReport(n.dev, nativeReport(code), false)
	return err
}

// nativeLookup finds the preset interface among the HID interfaces of the card's lighting function
type nativeLookup struct {
	// enumerate lists the paths of the HID interfaces of 07ca:d553 that have this USB serial number
	enumerate func(serial string) ([]string, error)
	open      func(path string) (nativeDevice, error)
}

// hidapi can enumerate one node once per top-level HID usage. The node
// represents one interface even when several entries carry the same path.
func (l nativeLookup) paths(serial string) ([]string, error) {
	paths, err := l.enumerate(serial)
	if err != nil {
		return nil, err
	}
	unique := make([]string, 0, len(paths))
	for _, path := range paths {
		if !slices.Contains(unique, path) {
			unique = append(unique, path)
		}
	}
	return unique, nil
}

// findLamp opens the one interface that is the card's LampArray. The devices package hands over one HID interface of
// 07ca:d553, and which one depends on the host (on one machine it was the preset interface): the LampArray is looked
// for among all interfaces with this USB serial. Of an interface that is not the LampArray only the report descriptor
// is read (a local query, nothing is sent to the card). The returned device is open (the caller closes it).
func (l nativeLookup) findLamp(serial string) (*LampArray, nativeDevice, string, error) {
	if serial == "" {
		return nil, nil, "", errors.New("the USB serial number is required to match the LampArray interface")
	}
	paths, err := l.paths(serial)
	if err != nil {
		return nil, nil, "", err
	}
	var (
		found     *LampArray
		foundDev  nativeDevice
		foundPath string
		failures  []error
	)
	for _, path := range paths {
		dev, err := l.open(path)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		lamp, err := OpenLampArray(dev)
		if err != nil {
			_ = dev.Close()
			if !errors.Is(err, ErrNotLampArray) {
				failures = append(failures, err)
			}
			continue
		}
		if found != nil {
			_ = dev.Close()
			_ = foundDev.Close()
			return nil, nil, "", errors.New("expected one GC553G2 LampArray interface for this USB serial, found several")
		}
		found, foundDev, foundPath = lamp, dev, path
	}
	if found == nil {
		if len(failures) > 0 {
			return nil, nil, "", errors.Join(failures...)
		}
		return nil, nil, "", ErrNotLampArray
	}
	return found, foundDev, foundPath, nil
}

// find opens the one interface whose report descriptor is the known one. skip is the path of the LampArray interface,
// which is not looked at. The returned device is open (the caller closes it).
func (l nativeLookup) find(serial, skip string) (*NativeRgb, nativeDevice, string, error) {
	if serial == "" {
		return nil, nil, "", errors.New("the USB serial number is required to match the lighting preset interface")
	}
	paths, err := l.paths(serial)
	if err != nil {
		return nil, nil, "", err
	}
	var (
		found     *NativeRgb
		foundDev  nativeDevice
		foundPath string
		failures  []error
	)
	for _, path := range paths {
		if path == skip {
			continue
		}
		dev, err := l.open(path)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		native, err := OpenNativeRgb(dev)
		if err != nil {
			_ = dev.Close()
			if !errors.Is(err, ErrNotNativeRgb) {
				failures = append(failures, err)
			}
			continue
		}
		if found != nil {
			// two interfaces with that descriptor: ambiguous, none is used
			_ = dev.Close()
			_ = foundDev.Close()
			return nil, nil, "", errors.New("expected one recognized GC553G2 lighting preset interface for this USB serial, found several")
		}
		found, foundDev, foundPath = native, dev, path
	}
	if found == nil {
		if len(failures) > 0 {
			return nil, nil, "", errors.Join(failures...)
		}
		return nil, nil, "", errors.New("no recognized GC553G2 lighting preset interface for this USB serial")
	}
	return found, foundDev, foundPath, nil
}
