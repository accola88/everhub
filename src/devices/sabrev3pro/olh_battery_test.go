package sabrev3pro

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/stats"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func permille(v uint32) *uint32 { return &v }

// the battery list is global: every run (go test -count=N) lists its mice under serials of its own
var listSeq atomic.Int64

func listSerial(base string) string { return fmt.Sprintf("%s-%d", base, listSeq.Add(1)) }

// The mouse behind a receiver gives its level and connection to the battery list (XENEON EDGE and Nexus widgets, tray,
// sidebar of the modern UI) as a mouse, the way the other mouse drivers do.
func TestBatteryGoesToTheBatteryList(t *testing.T) {
	m := newMouse(listSerial("battery-list-rx")+wirelessKeySuffix, false)
	m.setConnected(true) // nothing read yet: nothing to list
	if _, ok := stats.GetBatteryStats()[m.Serial]; ok {
		t.Fatal("the mouse is listed before its battery was read")
	}
	check := func(step string, level uint16, connected bool) {
		t.Helper()
		b, ok := stats.GetBatteryStats()[m.Serial]
		if !ok {
			t.Fatalf("%s: the mouse is not in the battery list", step)
		}
		if b.Level != level || b.Connected != connected || b.Device != productMouse || b.DeviceType != batteryDeviceType {
			t.Fatalf("%s: battery list has %+v, want level %d, connected %v, %q, type %d", step, b, level, connected, productMouse, batteryDeviceType)
		}
	}
	m.applyLive(Live{Linked: true, BatteryPermille: permille(874)})
	check("small read", 87, true)
	m.apply(&MouseInfo{Firmware: "1.0", BatteryPermille: permille(861), DPIEnableMask: 1}, 1000, "2.0")
	check("full read", 86, true)
	m.setConnected(false)
	check("link lost", 86, false)
	m.applyLive(Live{Linked: true, BatteryPermille: permille(855)})
	check("back", 85, true)
}

// On the cable the battery is not read: the mouse stays out of the battery list.
func TestWiredMouseIsNotInTheBatteryList(t *testing.T) {
	m := newMouse(listSerial("battery-list-wired"), true)
	m.apply(&MouseInfo{Firmware: "1.0", DPIEnableMask: 1}, 1000, "")
	m.applyLive(Live{Linked: true})
	m.setConnected(false)
	if b, ok := stats.GetBatteryStats()[m.Serial]; ok {
		t.Fatalf("a mouse on the cable is in the battery list: %+v", b)
	}
}

// Reports from the monitor and from API calls run at the same time; the list must end with the state the mouse ends
// with (a report that passes a newer one would leave an old level or connection behind).
func TestBatteryReportsDoNotPassEachOther(t *testing.T) {
	m := newMouse(listSerial("battery-list-race")+wirelessKeySuffix, false)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%3 == 0 {
				m.setConnected(false)
				return
			}
			m.applyLive(Live{Linked: true, BatteryPermille: permille(uint32(100 + i*10))})
		}(i)
	}
	wg.Wait()
	m.mutex.Lock()
	level, connected := m.BatteryLevel, m.Connected
	m.mutex.Unlock()
	b := stats.GetBatteryStats()[m.Serial]
	if int(b.Level) != level || b.Connected != connected {
		t.Fatalf("battery list ended with level %d connected %v, the mouse with %d %v", b.Level, b.Connected, level, connected)
	}
}
