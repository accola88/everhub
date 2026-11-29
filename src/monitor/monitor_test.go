package monitor

import (
	"OpenLinkHub/src/devices/gc553g2"
	"testing"
)

// the hotplug handling follows the lighting function of the AVerMedia capture card only
func TestCaptureCardIds(t *testing.T) {
	if avermediaVendorId != gc553g2.VendorID || avermediaRgbProductId != gc553g2.RgbProductID {
		t.Fatalf("monitor has %#x:%#x, the driver %#x:%#x", avermediaVendorId, avermediaRgbProductId, gc553g2.VendorID, gc553g2.RgbProductID)
	}
	if avermediaRgbProductId == gc553g2.CaptureProductID {
		t.Fatal("the capture function must not be the device that is initialised")
	}
}
