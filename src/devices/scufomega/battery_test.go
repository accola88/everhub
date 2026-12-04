package scufomega

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/stats"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

// the battery list is global: every run (go test -count=N) lists its controllers under serials of its own
var listSeq atomic.Int64

func listSerial(base string) string { return fmt.Sprintf("%s%d", base, listSeq.Add(1)) }

// The controller gives level, charge state and connection to the battery list (XENEON EDGE and Nexus widgets, tray,
// sidebar of the modern UI); the charge state in the codes of that list.
func TestBatteryGoesToTheBatteryList(t *testing.T) {
	d := &Device{Product: productController, Serial: listSerial("battery-list-pad-"), BatteryLevel: -1, Connected: true}
	d.setConnected(true) // nothing read yet: nothing to list
	if _, ok := stats.GetBatteryStats()[d.Serial]; ok {
		t.Fatal("the controller is listed before its battery was read")
	}
	for _, c := range []struct {
		level, charging int
		status          uint8
		label           string
	}{
		{80, 1, 1, "Charging"},
		{100, 2, 3, "Full"},
		{99, 0, 2, "Not Charging"},
	} {
		d.setBattery(&battery{Level: c.level, Charging: c.charging})
		b, ok := stats.GetBatteryStats()[d.Serial]
		if !ok {
			t.Fatalf("level %d: the controller is not in the battery list", c.level)
		}
		if int(b.Level) != c.level || b.Charging != c.status || b.ChargingLabel != c.label || !b.Connected ||
			b.Device != productController || b.DeviceType != batteryDeviceType {
			t.Fatalf("level %d charging %d: battery list has %+v, want status %d %q, connected", c.level, c.charging, b, c.status, c.label)
		}
	}
	d.setConnected(false)
	if b := stats.GetBatteryStats()[d.Serial]; b.Connected || b.Level != 99 {
		t.Fatalf("after the controller went away the list has %+v, want level 99, not connected", b)
	}
	d.setConnected(true)
	if b := stats.GetBatteryStats()[d.Serial]; !b.Connected {
		t.Fatalf("after the controller came back the list has %+v, want connected", b)
	}
}

// Notifications, the battery poll and the link changes report at the same time; the list must end with the state the
// controller ends with.
func TestBatteryReportsDoNotPassEachOther(t *testing.T) {
	d := &Device{Product: productController, Serial: listSerial("battery-list-race-"), BatteryLevel: -1}
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			switch i % 3 {
			case 0:
				d.setConnected(i%2 == 0)
			default:
				d.setBattery(&battery{Level: i, Charging: i % 3})
			}
		}(i)
	}
	wg.Wait()
	d.mutex.Lock()
	level, charging, connected := d.BatteryLevel, d.Charging, d.Connected
	d.mutex.Unlock()
	b := stats.GetBatteryStats()[d.Serial]
	if int(b.Level) != level || b.Charging != chargeStatus(charging) || b.Connected != connected {
		t.Fatalf("battery list ended with %+v, the controller with level %d charging %d connected %v", b, level, charging, connected)
	}
}

// the connection goes to the battery list as soon as the receiver finds the controller, also when the battery read that
// follows gets no answer
func TestConnectGoesToTheBatteryListAtOnce(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	t.Cleanup(func() {
		r.StopDirty()
		r.stateRefresh.Lock()
		r.stateRefresh.Unlock()
	})
	d.Serial = listSerial("BATTCONNECT")
	d.BatteryLevel = 50
	d.setConnected(false)
	r.setControllerConnected(false)
	if b := stats.GetBatteryStats()[d.Serial]; b.Connected || b.Level != 50 {
		t.Fatalf("start: battery list has %+v", b)
	}
	f.mu.Lock()
	f.silent[cmdGetBattery] = true
	f.mu.Unlock()
	if !r.controllerFound(&deviceInfo{Serial: d.Serial}, r.linkRevision) {
		t.Fatal("controller not found")
	}
	if b := stats.GetBatteryStats()[d.Serial]; !b.Connected {
		t.Fatalf("after the connect the battery list has %+v, want connected", b)
	}
}

// The cable and the receiver instance of one controller write the same entry of the battery list. The one that lost the
// controller must not mark it gone while the other still reaches it, and the entry follows the one that remains.
func TestBatteryEntrySharedByCableAndReceiver(t *testing.T) {
	serial := listSerial("battery-list-shared-")
	radio := &Device{Product: productController, Serial: serial, BatteryLevel: 60, Connected: true}
	cable := &Device{Product: productController, Serial: serial, BatteryLevel: 61, Connected: true, Wired: true}
	t.Cleanup(func() { forgetBatteryEntry(radio); forgetBatteryEntry(cable) })
	radio.setConnected(true)
	cable.setConnected(true)
	want := func(step string, level uint16, connected bool) {
		t.Helper()
		if b := stats.GetBatteryStats()[serial]; b.Level != level || b.Connected != connected {
			t.Fatalf("%s: battery list has level %d connected %v, want %d %v", step, b.Level, b.Connected, level, connected)
		}
	}
	want("both reach it", 61, true)
	radio.setConnected(false) // the receiver notices late that the controller went to the cable
	want("the receiver lost it, the cable still has it", 61, true)
	cable.setConnected(true) // the cable monitor's next tick
	want("cable tick", 61, true)
	// cable pulled while the receiver does not reach the controller either: what StopDirty does for the list
	cable.setConnected(false)
	forgetBatteryEntry(cable)
	want("nobody reaches it", 61, false)
	radio.setConnected(true) // the controller is back on the radio
	want("back on the radio", 60, true)
}
