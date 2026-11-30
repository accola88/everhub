package gc553g2

import (
	"errors"
	"testing"
)

// On a host where the devices package handed over the preset interface (interface 1) the LampArray (interface 2) is
// found among the interfaces with the same serial, and the preset interface is then found as well: both lights work.
func TestLampArrayFoundOnAnotherInterface(t *testing.T) {
	lamp, native := newFakeLamp(10), newFakeNative("preset descriptor")
	lamp.trust(t)
	native.trust(t)
	devs := map[string]nativeDevice{"/dev/hidraw9": native, "/dev/hidraw8": lamp}
	opened := map[string]int{}
	lookup := nativeLookup{
		enumerate: func(serial string) ([]string, error) {
			if serial != "SERIAL1" {
				return nil, nil
			}
			return []string{"/dev/hidraw9", "/dev/hidraw8", "/dev/hidraw8", "/dev/hidraw9"}, nil
		},
		open: func(path string) (nativeDevice, error) { opened[path]++; return devs[path], nil },
	}

	// the interface handed over is the preset one: not a LampArray
	if _, err := OpenLampArray(native); !errors.Is(err, ErrNotLampArray) {
		t.Fatalf("preset interface taken for the LampArray: %v", err)
	}
	got, dev, path, err := lookup.findLamp("SERIAL1")
	if err != nil || got == nil || path != "/dev/hidraw8" || dev != nativeDevice(lamp) {
		t.Fatalf("findLamp: %v %v %q", got, err, path)
	}
	if got.lamps != 10 {
		t.Fatalf("lamps %d", got.lamps)
	}
	if len(native.sets) != 0 {
		t.Fatalf("something was sent to the preset interface while looking for the LampArray: %x", native.sets)
	}
	if native.closed != 1 {
		t.Fatalf("the preset interface was not closed after the look (%d)", native.closed)
	}
	// the preset interface is found next to it (only the LampArray's path is skipped)
	if n, _, p, err := lookup.find("SERIAL1", path); err != nil || n == nil || p != "/dev/hidraw9" {
		t.Fatalf("presets: %v %q", err, p)
	}
}

func TestLampArrayNotFound(t *testing.T) {
	native := newFakeNative("preset descriptor")
	native.trust(t)
	lookup := nativeLookup{
		enumerate: func(string) ([]string, error) { return []string{"/dev/hidraw9"}, nil },
		open:      func(string) (nativeDevice, error) { return native, nil },
	}
	if _, _, _, err := lookup.findLamp("SERIAL1"); !errors.Is(err, ErrNotLampArray) {
		t.Fatalf("want ErrNotLampArray, got %v", err)
	}
	if _, _, _, err := lookup.findLamp(""); err == nil {
		t.Fatal("an empty serial must be refused")
	}
}
