package devices

import (
	"OpenLinkHub/src/devices/gc553g2"
	"testing"
)

// the AVerMedia capture card registers through its lighting function: the HID LampArray (usage page 0x59)
func TestCaptureCardIsRegistered(t *testing.T) {
	p, ok := deviceRegisterMap[gc553g2.RgbProductID]
	if !ok {
		t.Fatalf("product %#x is not registered", gc553g2.RgbProductID)
	}
	if p.DeviceRegister == nil || p.DeviceRegisterEx != nil {
		t.Fatal("the capture card registers with a plain init function")
	}
	if p.UsagePage != 0x59 || p.InterfaceId != 0 || p.Name == "" {
		t.Fatalf("%+v", p)
	}
	if avermediaVendorId != gc553g2.VendorID {
		t.Fatalf("vendor id %#x, the driver has %#x", avermediaVendorId, gc553g2.VendorID)
	}
	// the capture function itself (07ca:2553) is not a HID device and is never registered
	if _, ok := deviceRegisterMap[gc553g2.CaptureProductID]; ok {
		t.Fatal("the capture function must not be registered")
	}
}
