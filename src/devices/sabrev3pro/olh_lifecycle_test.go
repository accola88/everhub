package sabrev3pro

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	im "OpenLinkHub/src/inputmanager"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// lifecycle tests: the serial a device is registered with, registering under the devices lock, stopping

type fakeSerial struct {
	serial string
	err    error
}

func (f fakeSerial) GetSerialNbr() (string, error) { return f.serial, f.err }

func TestDeviceSerialIsTheUSBSerial(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  fakeSerial
		want string
	}{
		{"hex serial", fakeSerial{serial: "0123456789AB"}, "0123456789AB"},
		{"dashes are fine", fakeSerial{serial: "AB-12-cd"}, "AB-12-cd"},
		{"no serial", fakeSerial{}, "11071"},
		{"unreadable", fakeSerial{err: errors.New("hid error")}, "11071"},
		{"hidraw path", fakeSerial{serial: "/dev/hidraw5"}, "11071"},
		{"underscore", fakeSerial{serial: "AB_12"}, "11071"},
		{"space", fakeSerial{serial: "AB 12"}, "11071"},
	} {
		got := deviceSerial(tc.src, MouseID)
		if got != tc.want {
			t.Errorf("%s: serial = %q, want %q", tc.name, got, tc.want)
		}
		if !common.AlphanumericDashRegex.MatchString(got) {
			t.Errorf("%s: serial %q would be refused by the server", tc.name, got)
		}
	}
	if got := deviceSerial(fakeSerial{}, ReceiverID); got != "11074" {
		t.Errorf("receiver without serial = %q, want its product id", got)
	}
}

func TestSerialsOfMouseAndReceiverAreSafe(t *testing.T) {
	dir := t.TempDir()
	keyStoreDir = func() string { return dir }
	wired := newMouse(deviceSerial(fakeSerial{serial: "AB12"}, MouseID), true)
	if wired.Serial != "AB12" || wired.instance.Serial != "AB12" {
		t.Fatalf("wired serial %q / %q", wired.Serial, wired.instance.Serial)
	}
	for _, rxSerial := range []string{"CD34", deviceSerial(fakeSerial{}, ReceiverID)} {
		r := newReceiver(rxSerial, nil, nil)
		if r.instance.Serial != rxSerial {
			t.Fatalf("receiver registered as %q, want %q", r.instance.Serial, rxSerial)
		}
		mouse := newMouse(r.Serial+wirelessKeySuffix, false)
		if mouse.instance.Serial != rxSerial+"-W" || !common.AlphanumericDashRegex.MatchString(mouse.instance.Serial) {
			t.Fatalf("wireless mouse serial %q", mouse.instance.Serial)
		}
	}
	// the macro fingerprint file sits in the key store folder under the serial
	if got, want := wired.storePath(), filepath.Join(dir, "sabrev3pro-AB12.json"); got != want {
		t.Fatalf("store path %q, want %q", got, want)
	}
	// whatever a serial holds, the file stays in the folder
	for _, serial := range []string{"/dev/hidraw5", "../../etc/passwd", "a/b"} {
		p := newMouse(serial, true).storePath()
		if filepath.Dir(p) != dir {
			t.Errorf("serial %q: store path %q leaves %q", serial, p, dir)
		}
	}
}

// TestAPICallsNeverRegister: the devices package holds its lock while it calls UpdateActiveDPI & co, and registering a
// device takes that lock. A call that registered (a mouse that looks newly linked) would wait for itself forever.
func TestAPICallsNeverRegister(t *testing.T) {
	dir := t.TempDir()
	keyStoreDir = func() string { return dir }
	type apiCall struct {
		call    func(m *Device) uint8
		rereads bool // reads the mouse again through the receiver (and so sees the mouse as newly linked)
	}
	calls := map[string]apiCall{
		"UpdateActiveDPI":           {func(m *Device) uint8 { return m.UpdateActiveDPI(4) }, true},
		"UpdatePollingRate":         {func(m *Device) uint8 { return m.UpdatePollingRate(6) }, true},
		"SaveMouseDPI":              {func(m *Device) uint8 { return m.SaveMouseDPI(map[int]uint16{1: 900}) }, true},
		"UpdateDeviceKeyAssignment": {func(m *Device) uint8 { return m.UpdateDeviceKeyAssignment(8, im.KeyAssignment{ActionType: 2}) }, false},
		"AssignButton":              {func(m *Device) uint8 { return m.AssignButton(8, im.KeyAssignment{ActionType: 24}) }, false},
		"SetLiftHeight":             {func(m *Device) uint8 { return m.SetLiftHeight(4) }, false},
		"SetSleep":                  {func(m *Device) uint8 { return m.SetSleep(true, 5) }, false},
		"SetDPIColor":               {func(m *Device) uint8 { return m.SetDPIColor(1, 1, 2, 3) }, false},
		"SetDPIStageEnabled":        {func(m *Device) uint8 { return m.SetDPIStageEnabled(0, false) }, true},
		"ResetDPIDefaults":          {func(m *Device) uint8 { return m.ResetDPIDefaults() }, true},
	}
	for name, api := range calls {
		t.Run(name, func(t *testing.T) {
			driver, err := New(newEmu(true), ReceiverID)
			if err != nil {
				t.Fatal(err)
			}
			var devicesLock sync.Mutex // devices.mutex: addDevice takes it, CallDeviceMethod holds it
			var registered atomic.Int32
			r := newReceiver("RX-TEST", driver, func(*common.Device) {
				devicesLock.Lock()
				defer devicesLock.Unlock()
				registered.Add(1)
			})
			r.refresh()
			if mouse := r.takeNewMouse(); mouse == nil {
				t.Fatal("mouse not offered for registration")
			} else {
				r.register(mouse)
			}
			m := r.Mouse
			// the monitor has not noticed that the mouse is back: the next read looks like a new link
			r.mutex.Lock()
			r.MouseConnected = false
			r.mutex.Unlock()

			devicesLock.Lock()
			defer devicesLock.Unlock()
			done := make(chan uint8, 1)
			go func() { done <- api.call(m) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("deadlock: the call waits for the devices lock it runs under")
			}
			if n := registered.Load(); n != 1 {
				t.Fatalf("registered %d times, only the monitor registers", n)
			}
			// the mouse that re-appeared is not lost: the monitor registers it on its next round
			if offered := r.takeNewMouse() != nil; offered != api.rereads {
				t.Fatalf("re-appeared mouse offered to the monitor = %v, want %v", offered, api.rereads)
			}
			if r.takeNewMouse() != nil {
				t.Fatal("mouse offered twice")
			}
		})
	}
}

// gatedTransport blocks the first write after arm() until release is closed: a read of the device in progress
type gatedTransport struct {
	Transport
	armed   atomic.Bool
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func newGate(inner Transport) *gatedTransport {
	return &gatedTransport{Transport: inner, entered: make(chan struct{}), release: make(chan struct{})}
}

func (g *gatedTransport) Write(b []byte) (int, error) {
	if g.armed.Load() {
		g.once.Do(func() { close(g.entered) })
		<-g.release
	}
	return g.Transport.Write(b)
}

// fakeHandle records closing the HID handle
type fakeHandle struct {
	closes  atomic.Int32
	onClose func()
}

func (h *fakeHandle) Close() error {
	if h.onClose != nil {
		h.onClose()
	}
	h.closes.Add(1)
	return nil
}

func waitFor(t *testing.T, c <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout: %s", what)
	}
}

// stopWhileReading starts stop in a goroutine while the monitor is reading the device, checks that it waits for the
// read, lets the read finish and checks that stop returns
func stopWhileReading(t *testing.T, gate *gatedTransport, stop func()) {
	t.Helper()
	waitFor(t, gate.entered, "monitor did not start reading")
	returned := make(chan struct{})
	go func() {
		stop()
		close(returned)
	}()
	select {
	case <-returned:
		t.Fatal("stop returned while the monitor was still reading the device")
	case <-time.After(100 * time.Millisecond):
	}
	close(gate.release)
	waitFor(t, returned, "stop did not return after the read finished")
}

func TestWiredStopWaitsForTheMonitorBeforeClosing(t *testing.T) {
	gate := newGate(newEmu(false))
	driver, err := New(gate, MouseID)
	if err != nil {
		t.Fatal(err)
	}
	d := newMouse("SABRE-TEST", true)
	d.driver, d.interval = driver, time.Millisecond
	h := &fakeHandle{}
	h.onClose = func() {
		select {
		case <-d.done:
		default:
			t.Error("HID handle closed while the monitor was still running")
		}
	}
	d.dev = h
	d.refresh()
	gate.armed.Store(true)
	d.startMonitor()

	stopWhileReading(t, gate, d.Stop)
	if h.closes.Load() != 1 || d.Connected {
		t.Fatalf("closes = %d, connected = %v", h.closes.Load(), d.Connected)
	}
	d.Stop() // nothing is closed twice (a double hid_close frees the handle twice)
	if d.StopDirty() != 2 || h.closes.Load() != 1 {
		t.Fatalf("closed again: %d", h.closes.Load())
	}
	if d.refresh(); d.Connected {
		t.Fatal("a stopped mouse was read again")
	}
}

func TestWiredStopDirtyWaitsAndReleasesTheHandle(t *testing.T) {
	gate := newGate(newEmu(false))
	driver, err := New(gate, MouseID)
	if err != nil {
		t.Fatal(err)
	}
	d := newMouse("SABRE-TEST", true)
	d.driver, d.interval = driver, time.Millisecond
	h := &fakeHandle{}
	h.onClose = func() {
		select {
		case <-d.done:
		default:
			t.Error("HID handle closed while the monitor was still running")
		}
	}
	d.dev = h
	d.refresh()
	gate.armed.Store(true)
	d.startMonitor()

	var result uint8
	stopWhileReading(t, gate, func() { result = d.StopDirty() })
	if result != 2 || h.closes.Load() != 1 {
		t.Fatalf("StopDirty = %d (2 removes the entry), closes = %d", result, h.closes.Load())
	}
}

func TestReceiverStopWaitsForTheMonitorBeforeClosing(t *testing.T) {
	for name, stop := range map[string]func(r *Receiver){
		"Stop":      func(r *Receiver) { r.Stop() },
		"StopDirty": func(r *Receiver) { r.StopDirty() },
	} {
		t.Run(name, func(t *testing.T) {
			gate := newGate(newEmu(true))
			driver, err := New(gate, ReceiverID)
			if err != nil {
				t.Fatal(err)
			}
			r := newReceiver("RX-TEST", driver, func(*common.Device) {})
			r.interval = time.Millisecond
			h := &fakeHandle{}
			h.onClose = func() {
				select {
				case <-r.done:
				default:
					t.Error("HID handle closed while the monitor was still running")
				}
			}
			r.dev = h
			r.refresh()
			mouse := r.Mouse
			gate.armed.Store(true)
			r.startMonitor()

			stopWhileReading(t, gate, func() { stop(r) })
			if h.closes.Load() != 1 {
				t.Fatalf("closes = %d", h.closes.Load())
			}
			// without the receiver there is no mouse: it is stopped and shown as gone, nothing reads it any more
			if mouse == nil || mouse.Connected || r.MouseConnected || !stopped(mouse.stopChan) {
				t.Fatalf("mouse behind the receiver still running: mouse %v, receiver link %v, stopped %v", mouse != nil && mouse.Connected, r.MouseConnected, mouse != nil && stopped(mouse.stopChan))
			}
			if got := mouse.SaveMouseDPI(map[int]uint16{1: 1000}); got != 0 {
				t.Fatal("written to a mouse whose receiver is gone")
			}
			r.Stop()
			if r.StopDirty() != 2 || h.closes.Load() != 1 {
				t.Fatalf("closed again: %d", h.closes.Load())
			}
		})
	}
}

// TestStopDoesNotWaitForRegister: Stop runs under the devices lock, and registering a device takes that lock; the
// monitor has to be able to return while its registration waits for it.
func TestStopDoesNotWaitForRegister(t *testing.T) {
	driver, err := New(newEmu(true), ReceiverID)
	if err != nil {
		t.Fatal(err)
	}
	var devicesLock sync.Mutex
	attempt := make(chan struct{}, 4)
	r := newReceiver("RX-TEST", driver, func(*common.Device) {
		attempt <- struct{}{}
		devicesLock.Lock()
		devicesLock.Unlock()
	})
	r.interval = time.Millisecond
	h := &fakeHandle{}
	r.dev = h

	devicesLock.Lock() // CallDeviceMethod(..., "Stop") holds it
	r.startMonitor()
	waitFor(t, func() <-chan struct{} {
		c := make(chan struct{})
		go func() { <-attempt; close(c) }()
		return c
	}(), "the monitor did not register the mouse")

	returned := make(chan struct{})
	go func() {
		r.Stop()
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		devicesLock.Unlock()
		t.Fatal("deadlock: Stop waits for a monitor that waits for the devices lock")
	}
	devicesLock.Unlock()
	if h.closes.Load() != 1 {
		t.Fatalf("closes = %d", h.closes.Load())
	}
}

// TestRegisterNotRepeatedAfterStop: a mouse that appears after the receiver was stopped is not registered
func TestRegisterLateSkipsAStoppedReceiver(t *testing.T) {
	driver, err := New(newEmu(true), ReceiverID)
	if err != nil {
		t.Fatal(err)
	}
	var registered atomic.Int32
	r := newReceiver("RX-TEST", driver, func(*common.Device) { registered.Add(1) })
	r.refresh()
	mouse := r.takeNewMouse()
	r.Stop()
	r.registerLate(mouse)
	if registered.Load() != 0 {
		t.Fatal("registered after Stop")
	}
}

// failingTransport fails every write: the device does not answer
type failingTransport struct{}

func (failingTransport) Write([]byte) (int, error) { return 0, errors.New("no device") }
func (failingTransport) ReadWithTimeout([]byte, time.Duration) (int, error) {
	return 0, errors.New("no device")
}

// TestConcurrentRefresh: the monitor and API calls refresh the receiver at the same time (run with -race)
func TestConcurrentRefresh(t *testing.T) {
	t.Run("unreadable", func(t *testing.T) {
		driver, _ := New(failingTransport{}, ReceiverID)
		r := newReceiver("RX-TEST", driver, nil)
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 200; j++ {
					r.refresh()
				}
			}()
		}
		wg.Wait()
	})
	t.Run("readable", func(t *testing.T) {
		dir := t.TempDir()
		keyStoreDir = func() string { return dir }
		driver, _ := New(newEmu(true), ReceiverID)
		r := newReceiver("RX-TEST", driver, func(*common.Device) {})
		var wg sync.WaitGroup
		var offered, mice atomic.Int32
		seen := make(chan *Device, 8)
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 20; j++ {
					r.refresh()
					if r.takeNewMouse() != nil {
						offered.Add(1)
					}
					r.mutex.Lock()
					m := r.Mouse
					r.mutex.Unlock()
					select {
					case seen <- m:
					default:
					}
				}
			}()
		}
		wg.Wait()
		close(seen)
		var first *Device
		for m := range seen {
			if first == nil {
				first = m
			}
			if m != first {
				mice.Add(1)
			}
		}
		if offered.Load() != 1 || mice.Load() != 0 {
			t.Fatalf("mouse offered %d times, %d different mouse objects", offered.Load(), mice.Load())
		}
	})
}
