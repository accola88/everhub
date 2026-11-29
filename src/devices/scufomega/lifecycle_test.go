package scufomega

import (
	"OpenLinkHub/src/common"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Closing the HID handle frees it: after shutdown returned true neither the reader nor a command may be inside it
func TestShutdownWaitsForReaderAndCommands(t *testing.T) {
	f := newFakeHID()
	tr := newTransport(f, nil)
	tr.start()

	var wg sync.WaitGroup
	var stop atomic.Bool
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stop.Load() {
				if _, err := tr.command(addrGamepad, cmdKeepAlive); err != nil {
					return
				}
			}
		}()
	}
	time.Sleep(50 * time.Millisecond) // reader and commands are busy
	if !tr.shutdown() {
		t.Fatal("reader did not stop")
	}
	f.Close() // what the owner does after shutdown
	stop.Store(true)
	wg.Wait()
	time.Sleep(2 * readTimeout) // a reader that was missed would touch the handle by now
	if n := f.misuse.Load(); n != 0 {
		t.Fatalf("%d uses of the handle during or after its close", n)
	}
	before := len(f.commands(cmdKeepAlive))
	if _, err := tr.command(addrGamepad, cmdKeepAlive); err == nil {
		t.Fatal("command on a closed transport succeeded")
	}
	if after := len(f.commands(cmdKeepAlive)); after != before {
		t.Fatal("a closed transport wrote to the handle")
	}
	if !tr.shutdown() { // idempotent
		t.Fatal("second shutdown failed")
	}
}

// a transport whose reader was never started has nothing to wait for
func TestShutdownWithoutReader(t *testing.T) {
	tr := newTransport(newFakeHID(), nil)
	start := time.Now()
	if !tr.shutdown() || time.Since(start) > shutdownWait/2 {
		t.Fatal("shutdown of an unstarted transport waited")
	}
	tr.start() // starting after the close ends at once
	select {
	case <-tr.done:
	case <-time.After(2 * time.Second):
		t.Fatal("reader of a closed transport kept running")
	}
}

// StopDirty and the re-registration of a wireless controller run on different goroutines
func TestReceiverExitFlagIsRaceFree(t *testing.T) {
	ctrl := &Device{Serial: "pad", ReportedSerial: "pad", Connected: true, instance: nil}
	var registered atomic.Int32
	r := &Receiver{Serial: "rx", Controller: ctrl, ControllerConnected: true, t: newTransport(newFakeHID(), nil), stopChan: make(chan struct{})}
	r.register = func(*common.Device) { registered.Add(1) }
	receiversMutex.Lock()
	receivers[r] = struct{}{}
	receiversMutex.Unlock()
	t.Cleanup(r.forget)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			reRegisterWireless("pad")
		}
	}()
	r.StopDirty()
	<-done
	n := registered.Load()
	reRegisterWireless("pad")
	if registered.Load() != n {
		t.Fatal("a stopped receiver registered its controller again")
	}
}

// Maps that were published are never changed: the HTTP handlers encode them while the driver keeps working.
func TestPublishedMapsAreNotChanged(t *testing.T) {
	d, _ := newFakeController(t)
	d.Remappable = []int{24}
	tmp := t.TempDir()
	d.DeviceProfile = &DeviceProfile{Active: true, Path: filepath.Join(tmp, "profile.json"), Serial: "faketest"}

	effect := func(c byte) LightingEffect {
		return LightingEffect{Type: EffectStatic, Color: RGB{c, 0, 0}, Leds: []int{0, 1}}
	}
	if d.SetLightingEffect(0, effect(1)) != 1 {
		t.Fatal("lighting refused")
	}
	d.mutex.Lock()
	setIn(&d.StickSettings, 0, 0, &StickSettings{})
	setIn(&d.TriggerCurves, 0, 1, &Curve{Points: [][2]int{{0, 0}, {100, 100}}})
	d.KeyAssignments = cowPut2(d.KeyAssignments, 0, 24, &KeyAssignment{Type: AssignGamepad, Target: 1})
	d.mutex.Unlock()
	d.saveDeviceProfile()
	d.mutex.Lock()
	lighting, sticks, curves, keys, profile := d.Lighting, d.StickSettings, d.TriggerCurves, d.KeyAssignments, d.DeviceProfile
	d.mutex.Unlock()

	// what a handler holds while it encodes; walked by one goroutine while the driver replaces everything
	var wg sync.WaitGroup
	var stop atomic.Bool
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			for _, v := range []any{lighting, sticks, curves, keys, profile} {
				if _, err := json.Marshal(v); err != nil {
					t.Error(err)
					return
				}
			}
		}
	}()
	for i := 0; i < 200; i++ {
		d.SetLightingEffect(i%3, effect(byte(i)))
		d.mutex.Lock()
		setIn(&d.StickSettings, i%3, i%2, &StickSettings{Shape: i % 3})
		setIn(&d.TriggerCurves, i%3, i%2, &Curve{Points: [][2]int{{0, 0}, {50, i % 100}, {100, 100}}})
		d.KeyAssignments = cowPut2(d.KeyAssignments, i%3, 24+i%2, &KeyAssignment{Type: AssignGamepad, Target: i % 8})
		d.Remappable = append([]int{}, d.Remappable...)
		d.mutex.Unlock()
		d.saveDeviceProfile()
	}
	stop.Store(true)
	wg.Wait()

	if len(lighting) != 1 || lighting[0].Color.Red != 1 {
		t.Fatalf("published lighting changed: %+v", lighting)
	}
	if len(sticks) != 1 || len(sticks[0]) != 1 || len(curves) != 1 || len(keys) != 1 || len(keys[0]) != 1 {
		t.Fatalf("published settings changed: %v %v %v", sticks, curves, keys)
	}
	if len(profile.Lighting) != 1 || len(profile.KeyAssignments) != 1 || profile.Brightness != 0 {
		t.Fatalf("published profile changed: %+v", profile)
	}
	if d.DeviceProfile == profile {
		t.Fatal("the profile was not replaced")
	}
	// the file holds the latest state
	buf, err := os.ReadFile(d.DeviceProfile.Path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk DeviceProfile
	if err := json.Unmarshal(buf, &onDisk); err != nil || len(onDisk.Lighting) != 3 || len(onDisk.KeyAssignments) != 3 {
		t.Fatalf("profile file: %v %+v", err, onDisk)
	}
}

// cowPut and cowPut2 leave their input alone and tolerate nil maps
func TestCopyOnWriteHelpers(t *testing.T) {
	var nilMap map[int]map[int]*Curve
	one := cowPut2(nilMap, 1, 2, &Curve{})
	two := cowPut2(one, 1, 3, &Curve{})
	three := cowPut2(two, 4, 0, &Curve{})
	if len(nilMap) != 0 || len(one) != 1 || len(one[1]) != 1 || len(two[1]) != 2 || len(three) != 2 || len(two) != 1 {
		t.Fatalf("copies share state: %v %v %v %v", nilMap, one, two, three)
	}
	if got := cowPut(map[int]string(nil), 5, "x"); len(got) != 1 || got[5] != "x" {
		t.Fatalf("cowPut on nil: %v", got)
	}
}

// The monitor switches the reports off after the lease, the UI switches them on: whichever comes last must win,
// so the state and what the controller was told never disagree.
func TestLiveOnOffStayConsistent(t *testing.T) {
	d, f := newFakeController(t)
	var wg sync.WaitGroup
	var stop atomic.Bool
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			d.mutex.Lock()
			d.live.until = time.Now().Add(-time.Second) // the lease ran out
			d.mutex.Unlock()
			d.liveTick()
		}
	}()
	for i := 0; i < 150; i++ {
		if _, ok := d.LiveState(false); !ok {
			t.Fatal("live state refused")
		}
	}
	stop.Store(true)
	wg.Wait()
	// last writer wins: the final state must match the last command that went out (the reports are switched on in the
	// background, LiveState does not wait for it)
	if _, ok := d.LiveState(false); !ok {
		t.Fatal("live state refused")
	}
	waitFor(t, "reports switched on", func() bool {
		d.mutex.Lock()
		defer d.mutex.Unlock()
		return d.live.on && !d.liveBusy.Load()
	})
	cmds := f.commands(cmdButtonReporting)
	last := cmds[len(cmds)-1].args[0]
	d.mutex.Lock()
	on := d.live.on
	d.mutex.Unlock()
	if !on || last != 1 {
		t.Fatalf("state says on=%v but the last command was %d", on, last)
	}
	// and the commands alternate: never two of the same in a row (a late off after an on, or the reverse, would show here)
	for i := 1; i < len(cmds); i++ {
		if cmds[i].args[0] == cmds[i-1].args[0] {
			t.Fatalf("commands %d and %d are both %d", i-1, i, cmds[i].args[0])
		}
	}
	d.liveStop()
	cmds = f.commands(cmdButtonReporting)
	if cmds[len(cmds)-1].args[0] != 0 {
		t.Fatal("liveStop did not switch the reports off")
	}
}

// no reports are switched on once the device is stopping
func TestLiveRefusedAfterStop(t *testing.T) {
	d, f := newFakeController(t)
	d.exit.Store(true)
	if _, ok := d.LiveState(true); ok {
		t.Fatal("live state served after stop")
	}
	if n := len(f.commands(cmdButtonReporting)); n != 0 {
		t.Fatalf("%d live commands after stop", n)
	}
}
