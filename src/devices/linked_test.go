package devices

import (
	"OpenLinkHub/src/common"
	"testing"
)

// a wireless device whose receiver is unplugged leaves the device list, but a wired entry of the same device that
// took over the serial stays
func TestDeleteLinkedDevice(t *testing.T) {
	wireless := &common.Device{Serial: "ctrl-1"}
	mutex.Lock()
	devices["ctrl-1"] = wireless
	mutex.Unlock()
	deleteLinkedDevice(wireless)
	if _, ok := devices["ctrl-1"]; ok {
		t.Fatal("wireless entry of an unplugged receiver is still listed")
	}

	wired := &common.Device{Serial: "ctrl-2"}
	mutex.Lock()
	devices["ctrl-2"] = wired
	mutex.Unlock()
	deleteLinkedDevice(&common.Device{Serial: "ctrl-2"}) // the receiver's old entry, replaced by the wired one
	if devices["ctrl-2"] != wired {
		t.Fatal("wired entry with the same serial was removed")
	}
	deleteLinkedDevice(nil)
	mutex.Lock()
	delete(devices, "ctrl-2")
	mutex.Unlock()
}
