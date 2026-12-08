package lsh

import (
	"bytes"
	"testing"
)

// hubAnswering returns a device whose reads get the given answers per endpoint (nil: the read failed)
func hubAnswering(answers map[string][]byte) *Device {
	return &Device{
		Serial: "TESTHUB",
		hubReader: func(endpoint []byte) []byte {
			for _, e := range [][]byte{modeGetDevices, modeGetLeds, cmdDeviceCommandCodes, cmdDeviceCommandLeds} {
				if bytes.Equal(endpoint, e) {
					return answers[string(e)]
				}
			}
			return nil
		},
	}
}

// answer builds a 512-byte answer with the given bytes at the start
func answer(head ...byte) []byte {
	buf := make([]byte, 512)
	copy(buf, head)
	return buf
}

// The answer of upstream PR #543: a faulty hub names 0x7c device slots, the 505 bytes after the header hold 63 of them.
// Before, getDevices read past the end ("index out of range [511] with length 505") and the service ended.
func TestGetDevicesStopsAtTheEndOfTheAnswer(t *testing.T) {
	for name, resp := range map[string][]byte{
		"header names more slots than the answer holds": answer(0x00, 0x00, 0x08, 0x03, 0x03, 0x0a, 0x7c, 0x02),
		"failed read (no answer)":                       nil,
		"answer shorter than the header":                {0x00, 0x00, 0x08},
		// one slot with a device id of 200 bytes in an answer that ends after 20
		"device id longer than the answer": append([]byte{0, 0, 8, 3, 3, 10, 1}, append([]byte{0, 0, 1, 0, 0, 0, 0, 200}, make([]byte, 12)...)...),
	} {
		d := hubAnswering(map[string][]byte{string(modeGetDevices): resp})
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: panic %v", name, r)
				}
			}()
			if n := d.getDevices(); n != 0 {
				t.Errorf("%s: %d devices, want 0", name, n)
			}
			if d.Devices == nil {
				t.Errorf("%s: device map not set", name)
			}
		}()
	}
}

func TestGetLedDevicesStopsAtTheEndOfTheAnswer(t *testing.T) {
	for name, resp := range map[string][]byte{
		"header names 255 channels":      answer(0, 0, 0, 0, 0, 0, 0xff),
		"failed read":                    nil,
		"answer shorter than the header": {0, 0, 0},
	} {
		d := hubAnswering(map[string][]byte{string(modeGetLeds): resp})
		d.Devices = map[int]*Devices{}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: panic %v", name, r)
				}
			}()
			d.getLedDevices()
		}()
	}
}

func TestGetLedDeviceTypesStopsAtTheEndOfTheAnswer(t *testing.T) {
	short := make([]byte, 40)
	short[2], short[6] = 0x08, 0x00 // 0 * 2 - 1 wraps to 255 bytes the answer does not hold
	for name, answers := range map[string]map[string][]byte{
		"failed reads":          {},
		"led answer too short":  {string(cmdDeviceCommandCodes): answer(0, 0, 0, 0, 0, 0, 2), string(cmdDeviceCommandLeds): short},
		"answers of 3 bytes":    {string(cmdDeviceCommandCodes): {0, 0, 0}, string(cmdDeviceCommandLeds): {0, 0, 0x08}},
		"normal length answers": {string(cmdDeviceCommandCodes): answer(0, 0, 0, 0, 0, 0, 2), string(cmdDeviceCommandLeds): answer(0, 0, 0x08, 0, 0, 0, 2, 0, 5, 6, 7)},
	} {
		d := hubAnswering(answers)
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: panic %v", name, r)
				}
			}()
			d.getLedDeviceTypes()
		}()
		if name == "normal length answers" && !bytes.Equal(d.LedDeviceTypeLed, []byte{2, 0, 5, 6, 7}) {
			t.Errorf("normal answer: LED types % x, want 02 00 05 06 07", d.LedDeviceTypeLed)
		}
	}
}
