package dualsense

// License: GPL-3.0 or later

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// reportSizes reads a HID report descriptor and returns the size in bytes (with the report id) of every report, by
// kind (0x81 input, 0x91 output, 0xb1 feature) and id. Enough of the HID item format for this descriptor: short items,
// global state with push / pop.
func reportSizes(t *testing.T, d []byte) map[[2]byte]int {
	t.Helper()
	type global struct{ size, count, id int }
	var g global
	var stack []global
	bits := map[[2]byte]int{}
	for i := 0; i < len(d); {
		prefix := d[i]
		if prefix == 0xfe { // long item
			t.Fatalf("long item at %d", i)
		}
		n := int(prefix & 0x03)
		if n == 3 {
			n = 4
		}
		if i+1+n > len(d) {
			t.Fatalf("item at %d runs past the end", i)
		}
		v := 0
		for k := 0; k < n; k++ {
			v |= int(d[i+1+k]) << (8 * k)
		}
		switch prefix &^ 0x03 {
		case 0x74: // report size
			g.size = v
		case 0x94: // report count
			g.count = v
		case 0x84: // report id
			g.id = v
		case 0xa4: // push
			stack = append(stack, g)
		case 0xb4: // pop
			g = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		case 0x80, 0x90, 0xb0: // input, output, feature
			bits[[2]byte{prefix&^0x03 | 0x01, byte(g.id)}] += g.size * g.count
		}
		i += 1 + n
	}
	sizes := map[[2]byte]int{}
	for k, b := range bits {
		if b%8 != 0 {
			t.Fatalf("report %#x/%#x is %d bits", k[0], k[1], b)
		}
		sizes[k] = b/8 + 1
	}
	return sizes
}

// The descriptor declares the reports with the sizes the kernel driver insists on (hid-playstation: DS_INPUT_REPORT_USB_SIZE,
// DS_OUTPUT_REPORT_USB_SIZE, DS_FEATURE_REPORT_*_SIZE); the report the kernel delivers must match the descriptor.
func TestDescriptorReportSizes(t *testing.T) {
	if len(usbDescriptor) != 257 {
		t.Fatalf("descriptor is %d bytes, want 257", len(usbDescriptor))
	}
	sizes := reportSizes(t, usbDescriptor)
	for _, want := range []struct {
		kind, id byte
		size     int
	}{
		{0x81, inputReportID, inputReportSize},
		{0x91, outputReportID, 48}, // 47 data bytes declared (SDL sends 48); the kernel driver sends 63, parseOutput takes both
		{0xb1, featureCalibration, featureCalibrationSize},
		{0xb1, featurePairing, featurePairingSize},
		{0xb1, featureFirmware, featureFirmwareSize},
	} {
		if got := sizes[[2]byte{want.kind, want.id}]; got != want.size {
			t.Errorf("report kind %#x id %#x: %d bytes, want %d", want.kind, want.id, got, want.size)
		}
	}
	// every feature answer has exactly the declared size
	for _, id := range []byte{featureCalibration, featurePairing, featureFirmware} {
		if got, want := len(featureReport(id, [6]byte{})), sizes[[2]byte{0xb1, id}]; got != want {
			t.Errorf("feature %#x answer has %d bytes, descriptor %d", id, got, want)
		}
	}
}

// decode reads an input report back the way hid-playstation does (dualsense_parse_report)
type decoded struct {
	lx, ly, rx, ry, l2, r2, hat, b0, b1, b2 uint8
	touch                                   [2]struct {
		active bool
		id     uint8
		x, y   int
	}
	capacity, charge uint8
}

func decode(r []byte) decoded {
	var d decoded
	d.lx, d.ly, d.rx, d.ry, d.l2, d.r2 = r[1], r[2], r[3], r[4], r[5], r[6]
	d.hat, d.b0, d.b1, d.b2 = r[8]&0x0f, r[8]&0xf0, r[9], r[10]
	for i := 0; i < 2; i++ {
		p := r[33+4*i:]
		d.touch[i].active = p[0]&0x80 == 0
		d.touch[i].id = p[0] & 0x7f
		d.touch[i].x = int(p[2]&0x0f)<<8 | int(p[1])    // DS_TOUCH_POINT_X(x_hi, x_lo)
		d.touch[i].y = int(p[3])<<4 | int(p[2]&0xf0)>>4 // DS_TOUCH_POINT_Y(y_hi, y_lo)
	}
	d.capacity, d.charge = r[53]&0x0f, r[53]>>4
	return d
}

func TestInputReport(t *testing.T) {
	s := Neutral()
	s.LX, s.LY, s.RX, s.RY, s.L2, s.R2 = 0, 255, 10, 200, 77, 255
	s.Hat = HatDownLeft
	s.Buttons = BtnSquare | BtnTriangle | BtnL1 | BtnR2 | BtnCreate | BtnR3 | BtnPS | BtnTouchpad | BtnRightPaddle
	s.Touch[0] = Touch{Active: true, ID: 5, X: 1919, Y: 1079}
	s.Touch[1] = Touch{Active: false, ID: 127, X: 300, Y: 4000} // y beyond the pad is clamped
	s.Battery, s.Charge = 64, Charging
	buf := make([]byte, inputReportSize)
	s.encode(buf, 9, 1234)
	if buf[0] != inputReportID || buf[7] != 9 || binary.LittleEndian.Uint32(buf[28:]) != 1234 {
		t.Fatalf("header %x", buf[:8])
	}
	d := decode(buf)
	if d.lx != 0 || d.ly != 255 || d.rx != 10 || d.ry != 200 || d.l2 != 77 || d.r2 != 255 || d.hat != HatDownLeft {
		t.Fatalf("axes %+v", d)
	}
	if d.b0 != 0x10|0x80 || d.b1 != 0x01|0x08|0x10|0x80 || d.b2 != 0x01|0x02|0x80 {
		t.Fatalf("buttons %#x %#x %#x", d.b0, d.b1, d.b2)
	}
	if !d.touch[0].active || d.touch[0].id != 5 || d.touch[0].x != 1919 || d.touch[0].y != 1079 {
		t.Fatalf("touch 0 %+v", d.touch[0])
	}
	if d.touch[1].active || d.touch[1].id != 127 || d.touch[1].x != 300 || d.touch[1].y != TouchHeight-1 {
		t.Fatalf("touch 1 %+v", d.touch[1])
	}
	if d.capacity != 6 || d.charge != Charging {
		t.Fatalf("battery %d charge %d", d.capacity, d.charge)
	}
	// a neutral state: no direction, nothing pressed, no finger, full battery
	n := Neutral()
	n.encode(buf, 0, 0)
	d = decode(buf)
	if d.hat != HatNone || d.b0 != 0 || d.b1 != 0 || d.b2 != 0 || d.touch[0].active || d.touch[1].active || d.capacity != 10 {
		t.Fatalf("neutral %+v", d)
	}
	if d.lx != 128 || d.ly != 128 || d.rx != 128 || d.ry != 128 {
		t.Fatalf("neutral sticks %+v", d)
	}
}

// the kernel's calibration code divides by these sums; zero would only make it fall back, but they must not be zero
func TestCalibrationReport(t *testing.T) {
	b := calibrationReport()
	v := func(off int) int { return int(int16(binary.LittleEndian.Uint16(b[off:]))) }
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	for _, axis := range []int{7, 11, 15} { // pitch, yaw, roll plus / minus, bias at 1, 3, 5
		bias := v(1 + (axis-7)/2)
		if abs(v(axis)-bias)+abs(v(axis+2)-bias) == 0 {
			t.Errorf("gyro axis at %d has no range", axis)
		}
	}
	if v(19)+v(21) == 0 {
		t.Error("gyro speed is 0")
	}
	for _, axis := range []int{23, 27, 31} {
		if v(axis)-v(axis+2) == 0 {
			t.Errorf("accelerometer axis at %d has no range", axis)
		}
	}
}

func TestPairingAndFirmware(t *testing.T) {
	mac := [6]byte{0x02, 0x11, 0x22, 0x33, 0x44, 0x55}
	p := pairingReport(mac)
	if p[0] != featurePairing || !bytes.Equal(p[1:7], []byte{0x55, 0x44, 0x33, 0x22, 0x11, 0x02}) {
		t.Fatalf("pairing %x", p)
	}
	f := firmwareReport()
	if f[0] != featureFirmware || binary.LittleEndian.Uint32(f[24:]) != 0x00000313 || binary.LittleEndian.Uint32(f[28:]) != 0x0100001e ||
		string(f[1:12]) != "Aug 18 2020" {
		t.Fatalf("firmware %x", f)
	}
	// SDL reads the update version at 44 and uses full rumble strength from 0x0224 on; the kernel the newer rumble
	// format from 2.21 (0x0215) on
	if v := binary.LittleEndian.Uint16(f[44:]); v < 0x0224 {
		t.Fatalf("update version %#x", v)
	}
	if featureReport(0x22, mac) != nil {
		t.Fatal("a report the controller does not have must be refused")
	}
}

func TestParseOutput(t *testing.T) {
	r := make([]byte, outputReportSize)
	r[0] = outputReportID
	r[1] = flag0Vibration
	r[3], r[4] = 40, 200
	if got, ok := parseOutput(r); !ok || got != (Rumble{Left: 200, Right: 40}) {
		t.Fatalf("v1 rumble %+v %v", got, ok)
	}
	r[1] = 0
	r[offsetValidFlag2] = flag2VibrationV2
	r[3], r[4] = 0, 0
	if got, ok := parseOutput(r); !ok || got != (Rumble{}) {
		t.Fatalf("v2 stop %+v %v", got, ok)
	}
	// a report for the lights only: the emulated rumble ends, as on the controller
	r[offsetValidFlag2] = 0x02 // lightbar setup only
	r[3], r[4] = 99, 99
	if got, ok := parseOutput(r); !ok || got != (Rumble{}) {
		t.Fatalf("lights only %+v %v", got, ok)
	}
	// SDL's stop (HIDAPI_DriverPS5_UpdateEffects with rumble 0): 48 bytes, only "disable audio haptics" (0x02) in the
	// first enable byte, no vibration bit; SDL's own start sets bit 0 with the motors
	sdl := make([]byte, 48)
	sdl[0], sdl[1], sdl[3], sdl[4] = outputReportID, 0x01|0x02, 64, 192
	if got, ok := parseOutput(sdl); !ok || got != (Rumble{Left: 192, Right: 64}) {
		t.Fatalf("SDL start %+v %v", got, ok)
	}
	sdl[1], sdl[3], sdl[4] = 0x02, 0, 0
	if got, ok := parseOutput(sdl); !ok || got != (Rumble{}) {
		t.Fatalf("SDL stop %+v %v: the rumble must end", got, ok)
	}
	if _, ok := parseOutput(r[:10]); ok {
		t.Fatal("short report")
	}
	r[0] = 0x31
	r[1] = flag0Vibration
	if _, ok := parseOutput(r); ok {
		t.Fatal("bluetooth report on a USB device")
	}
}

// fakeUhid plays the kernel's side of /dev/uhid
type fakeUhid struct {
	in     chan []byte // events the "kernel" sends
	mu     sync.Mutex
	writes [][]byte
	closed bool
	failOn uint32 // event type whose write fails
}

func newFake() *fakeUhid { return &fakeUhid{in: make(chan []byte, 16)} }

func (f *fakeUhid) Read(p []byte) (int, error) {
	select {
	case ev := <-f.in:
		return copy(p, ev), nil
	case <-time.After(5 * time.Millisecond):
		return 0, nil
	}
}

func (f *fakeUhid) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, errors.New("closed")
	}
	if len(p) >= 4 && binary.NativeEndian.Uint32(p) == f.failOn {
		return 0, errors.New("refused")
	}
	f.writes = append(f.writes, append([]byte(nil), p...))
	return len(p), nil
}

func (f *fakeUhid) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

// written returns the events of one type written so far
func (f *fakeUhid) written(kind uint32) [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out [][]byte
	for _, w := range f.writes {
		if binary.NativeEndian.Uint32(w) == kind {
			out = append(out, w)
		}
	}
	return out
}

func kernelEvent(kind uint32, fill func(ev []byte)) []byte {
	ev := make([]byte, uhidEventSize)
	binary.NativeEndian.PutUint32(ev, kind)
	if fill != nil {
		fill(ev)
	}
	return ev
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// withDriver replaces the check of the kernel driver's binding; the returned flag says whether it bound
func withDriver(t *testing.T) *atomic.Bool {
	t.Helper()
	var bound atomic.Bool
	old := driverBound
	driverBound = func(string) bool { return bound.Load() }
	t.Cleanup(func() { driverBound = old })
	return &bound
}

func withFake(t *testing.T, f *fakeUhid) {
	t.Helper()
	old := openUhid
	openUhid = func() (file, error) { return f, nil }
	t.Cleanup(func() { openUhid = old })
}

// the whole conversation with the kernel: create, start, the three feature reports, input, rumble, destroy
func TestDeviceLifecycle(t *testing.T) {
	f := newFake()
	withFake(t, f)
	var rumbleMu sync.Mutex
	var rumbles []Rumble
	bound := withDriver(t)
	go func() {
		// the kernel starts the device, then the driver reads the controller and binds
		waitFor(t, "create", func() bool { return len(f.written(uhidCreate2)) == 1 })
		f.in <- kernelEvent(uhidStart, nil)
		time.Sleep(3 * readyPoll)
		bound.Store(true)
	}()
	mac := [6]byte{0x02, 0xeb, 0x00, 0x00, 0x00, 0x01}
	d, err := Create(Config{Phys: "everhub/omega/test", MAC: mac, OnRumble: func(r Rumble) {
		rumbleMu.Lock()
		rumbles = append(rumbles, r)
		rumbleMu.Unlock()
	}})
	if err != nil {
		t.Fatal(err)
	}
	c := f.written(uhidCreate2)[0]
	if len(c) != uhidEventSize || binary.NativeEndian.Uint32(c[264:]) != sonyVendor || binary.NativeEndian.Uint32(c[268:]) != dsProduct ||
		binary.NativeEndian.Uint16(c[262:]) != busUSB || int(binary.NativeEndian.Uint16(c[260:])) != len(usbDescriptor) ||
		!bytes.Equal(c[280:280+len(usbDescriptor)], usbDescriptor) || string(bytes.TrimRight(c[4:132], "\x00")) != defaultName ||
		string(bytes.TrimRight(c[196:260], "\x00")) != "02:eb:00:00:00:01" {
		t.Fatal("create event is not a DualSense on USB with the descriptor")
	}
	// the start sends the neutral state at once
	waitFor(t, "first input", func() bool { return len(f.written(uhidInput2)) >= 1 })

	// feature reports the driver asks for
	for i, id := range []byte{featurePairing, featureFirmware, featureCalibration, 0x22} {
		f.in <- kernelEvent(uhidGetReport, func(ev []byte) {
			binary.NativeEndian.PutUint32(ev[4:], uint32(100+i))
			ev[8], ev[9] = id, uhidFeature
		})
	}
	waitFor(t, "replies", func() bool { return len(f.written(uhidGetReportReply)) == 4 })
	for i, r := range f.written(uhidGetReportReply) {
		if binary.NativeEndian.Uint32(r[4:]) != uint32(100+i) {
			t.Fatalf("reply %d answers request %d", i, binary.NativeEndian.Uint32(r[4:]))
		}
	}
	rep := f.written(uhidGetReportReply)
	size := binary.NativeEndian.Uint16(rep[0][10:])
	if binary.NativeEndian.Uint16(rep[0][8:]) != 0 || size != featurePairingSize || rep[0][12] != featurePairing || rep[0][13] != 0x01 {
		t.Fatalf("pairing reply %x", rep[0][:20])
	}
	if binary.NativeEndian.Uint16(rep[3][8:]) != errnoIO {
		t.Fatal("an unknown feature report must be refused")
	}

	// a SET_REPORT is acknowledged
	f.in <- kernelEvent(uhidSetReport, func(ev []byte) { binary.NativeEndian.PutUint32(ev[4:], 7) })
	waitFor(t, "set reply", func() bool { return len(f.written(uhidSetReportReply)) == 1 })

	// input: the state goes out once, an equal state is not repeated at once, a changed one is
	before := len(f.written(uhidInput2))
	s := Neutral()
	s.Buttons = BtnCross
	if err := d.Send(s); err != nil {
		t.Fatal(err)
	}
	if err := d.Send(s); err != nil {
		t.Fatal(err)
	}
	if got := len(f.written(uhidInput2)) - before; got != 1 {
		t.Fatalf("%d input events for one state", got)
	}
	in := f.written(uhidInput2)
	last := in[len(in)-1]
	if binary.NativeEndian.Uint16(last[4:]) != inputReportSize || last[6] != inputReportID || last[6+8]&0x20 == 0 {
		t.Fatalf("input event %x", last[:16])
	}
	// the keep-alive repeats the state after a while
	time.Sleep(keepAliveEvery + 10*time.Millisecond)
	if err := d.Tick(); err != nil {
		t.Fatal(err)
	}
	if got := len(f.written(uhidInput2)) - before; got != 2 {
		t.Fatalf("keep-alive: %d input events", got)
	}

	// rumble from a game
	f.in <- kernelEvent(uhidOutput, func(ev []byte) {
		ev[4], ev[5], ev[7], ev[8] = outputReportID, flag0Vibration, 11, 222
		binary.NativeEndian.PutUint16(ev[4+uhidDataMax:], outputReportSize)
	})
	waitFor(t, "rumble", func() bool { rumbleMu.Lock(); defer rumbleMu.Unlock(); return len(rumbles) == 1 })
	if rumbles[0] != (Rumble{Left: 222, Right: 11}) {
		t.Fatalf("rumble %+v", rumbles[0])
	}

	d.Close()
	if len(f.written(uhidDestroy)) != 1 || !f.closed {
		t.Fatal("close must destroy the device and close /dev/uhid")
	}
	d.Close() // a second close is harmless
}

// before the kernel started the device no input is written (the kernel would refuse it)
func TestNoInputBeforeStart(t *testing.T) {
	f := newFake()
	d := &Device{cfg: Config{}, f: f, state: Neutral(), startCh: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	close(d.done)
	if err := d.Send(Neutral()); err != nil {
		t.Fatal(err)
	}
	if err := d.Tick(); err != nil {
		t.Fatal(err)
	}
	if len(f.written(uhidInput2)) != 0 {
		t.Fatal("input before start")
	}
}

// a kernel that never starts the device (no driver): Create gives up and removes it
func TestCreateWithoutStart(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the start timeout")
	}
	f := newFake()
	withFake(t, f)
	start := time.Now()
	if _, err := Create(Config{}); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("err %v", err)
	}
	if time.Since(start) < readyTimeout {
		t.Fatal("gave up too early")
	}
	if len(f.written(uhidDestroy)) != 1 || !f.closed {
		t.Fatal("the device must be removed again")
	}
}

// a create the kernel refuses (no uhid support, no rights) is an error and closes the file
func TestCreateRefused(t *testing.T) {
	f := newFake()
	f.failOn = uhidCreate2
	withFake(t, f)
	if _, err := Create(Config{}); err == nil {
		t.Fatal("no error")
	}
	if !f.closed {
		t.Fatal("file left open")
	}
}

// the kernel started the device but the driver's probe failed (duplicate MAC, LED registration ...): it stops the
// device again; Create must not report a working controller
func TestCreateProbeFails(t *testing.T) {
	f := newFake()
	withFake(t, f)
	withDriver(t) // never binds
	go func() {
		waitFor(t, "create", func() bool { return len(f.written(uhidCreate2)) == 1 })
		f.in <- kernelEvent(uhidStart, nil)
		f.in <- kernelEvent(uhidStop, nil)
	}()
	start := time.Now()
	if _, err := Create(Config{}); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("err %v", err)
	}
	if time.Since(start) > readyTimeout/2 {
		t.Fatal("a stop must end the wait at once")
	}
	if len(f.written(uhidDestroy)) != 1 || !f.closed {
		t.Fatal("the device must be removed again")
	}
}

// a device the driver gives up later: Done tells the owner
func TestDoneOnStop(t *testing.T) {
	f := newFake()
	withFake(t, f)
	bound := withDriver(t)
	bound.Store(true)
	go func() {
		waitFor(t, "create", func() bool { return len(f.written(uhidCreate2)) == 1 })
		f.in <- kernelEvent(uhidStart, nil)
	}()
	d, err := Create(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	select {
	case <-d.Done():
		t.Fatal("done before the stop")
	default:
	}
	f.in <- kernelEvent(uhidStop, nil)
	select {
	case <-d.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Done not closed after the stop")
	}
}

// the real check of the driver's binding, against a sysfs tree like the kernel's
func TestDriverBound(t *testing.T) {
	root := t.TempDir()
	old := sysRoot
	sysRoot = root
	t.Cleanup(func() { sysRoot = old })
	dir := filepath.Join(root, "devices", "virtual", "misc", "uhid", "0003:054C:0CE6.0042")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "uevent"), []byte("DRIVER=playstation\nHID_ID=0003:0000054C:00000CE6\nHID_NAME=x\nHID_UNIQ=02:eb:00:00:00:01\n"), 0o644)
	if driverBound("02:eb:00:00:00:01") {
		t.Fatal("no driver link yet")
	}
	drv := filepath.Join(root, "bus", "hid", "drivers", "hid-generic")
	_ = os.MkdirAll(drv, 0o755)
	if err := os.Symlink(drv, filepath.Join(dir, "driver")); err != nil {
		t.Fatal(err)
	}
	if driverBound("02:eb:00:00:00:01") {
		t.Fatal("hid-generic is not the DualSense driver")
	}
	_ = os.Remove(filepath.Join(dir, "driver"))
	drv = filepath.Join(root, "bus", "hid", "drivers", "playstation")
	_ = os.MkdirAll(drv, 0o755)
	_ = os.Symlink(drv, filepath.Join(dir, "driver"))
	if !driverBound("02:eb:00:00:00:01") {
		t.Fatal("bound to playstation")
	}
	if driverBound("02:eb:00:00:00:02") {
		t.Fatal("another controller's MAC")
	}
}
