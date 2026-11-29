package devices

import (
	"OpenLinkHub/src/common"
	"fmt"
	"sort"
	"sync"
	"testing"
)

// fakeProbes answers like a driver with temperature probes
type fakeProbes struct{ serial string }

func (f *fakeProbes) GetTemperatureProbes() []string { return []string{f.serial} }

func addFake(serial string, productType uint16) {
	mutex.Lock()
	devices[serial] = &common.Device{Serial: serial, Product: "fake " + serial, ProductType: productType, Instance: &fakeProbes{serial}}
	mutex.Unlock()
}

func removeFakes(serials ...string) {
	mutex.Lock()
	for _, serial := range serials {
		delete(devices, serial)
	}
	mutex.Unlock()
}

// the snapshot is a copy: later changes of the device list do not reach it, and changing it does not reach the list
func TestSnapshotDevicesIsACopy(t *testing.T) {
	addFake("snap-1", 0)
	t.Cleanup(func() { removeFakes("snap-1", "snap-2") })

	snapshot := SnapshotDevices()
	if snapshot["snap-1"] == nil {
		t.Fatal("registered device is missing from the snapshot")
	}
	addFake("snap-2", 0)
	if _, ok := snapshot["snap-2"]; ok {
		t.Fatal("a device registered later appeared in an earlier snapshot")
	}
	delete(snapshot, "snap-1")
	if LookupDevice("snap-1") == nil {
		t.Fatal("deleting from the snapshot removed the device")
	}
}

func TestLookupDevice(t *testing.T) {
	addFake("look-1", 0)
	t.Cleanup(func() { removeFakes("look-1") })
	if _, ok := LookupDevice("look-1").(*fakeProbes); !ok {
		t.Fatalf("lookup of a registered device: %T", LookupDevice("look-1"))
	}
	if LookupDevice("look-unknown") != nil {
		t.Fatal("lookup of an unknown device must be nil")
	}
}

// the read runs under the package lock (a writer cannot take it meanwhile) and an unknown device is not read
func TestWithDeviceHoldsTheLock(t *testing.T) {
	addFake("with-1", 0)
	t.Cleanup(func() { removeFakes("with-1") })

	called := false
	ok := WithDevice("with-1", func(instance interface{}) {
		called = true
		if _, isFake := instance.(*fakeProbes); !isFake {
			t.Errorf("instance %T", instance)
		}
		if mutex.TryLock() {
			mutex.Unlock()
			t.Error("the package lock was not held while reading")
		}
	})
	if !ok || !called {
		t.Fatal("registered device was not read")
	}
	if !mutex.TryLock() {
		t.Fatal("the package lock was not released after reading")
	}
	mutex.Unlock()

	if WithDevice("with-unknown", func(interface{}) { t.Error("read called for an unknown device") }) {
		t.Fatal("unknown device reported as read")
	}
}

// A reader that works through the list while devices come and go must not crash the process (go test -race also
// reports a read of the live map)
func TestSnapshotWhileDevicesChange(t *testing.T) {
	t.Cleanup(func() {
		for i := 0; i < 50; i++ {
			removeFakes(fmt.Sprintf("churn-%d", i))
		}
	})
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				for serial := range SnapshotDevices() {
					LookupDevice(serial)
					WithDevice(serial, func(interface{}) {})
				}
			}
		}()
	}
	for round := 0; round < 40; round++ {
		for i := 0; i < 50; i++ {
			addFake(fmt.Sprintf("churn-%d", i), 0)
		}
		for i := 0; i < 50; i++ {
			deleteDevice(fmt.Sprintf("churn-%d", i))
		}
	}
	close(stop)
	wg.Wait()
}

func flattenProbes(t *testing.T, list interface{}) []string {
	t.Helper()
	items, ok := list.([]interface{})
	if list != nil && !ok {
		t.Fatalf("probe list is %T", list)
	}
	var out []string
	for _, item := range items {
		out = append(out, item.([]string)...)
	}
	sort.Strings(out)
	return out
}

// SnapshotTemperatureProbes must ask exactly the devices GetTemperatureProbes asks: a device of every product type is
// registered, so an upstream update that changes the list of types in GetTemperatureProbes fails here
func TestSnapshotTemperatureProbesMatchesUpstream(t *testing.T) {
	var serials []string
	for productType := uint16(0); productType < 64; productType++ {
		serial := fmt.Sprintf("probe-type-%d", productType)
		serials = append(serials, serial)
		addFake(serial, productType)
	}
	t.Cleanup(func() { removeFakes(serials...) })

	got := flattenProbes(t, SnapshotTemperatureProbes())
	want := flattenProbes(t, GetTemperatureProbes())
	if len(want) == 0 {
		t.Fatal("upstream reported no probes for any product type, the comparison proves nothing")
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("snapshot probes %v differ from upstream %v", got, want)
	}
}
