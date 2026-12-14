package scufomega

// License: GPL-3.0 or later
//
// The DualSense bridge against fakes only: a sysfs tree in a temporary directory (laid out like the receiver's on the
// test machine), evdev nodes that are channels, and a virtual controller that records what it is sent. Nothing here
// opens /sys, /dev/input or /dev/uhid (main_test.go also points the bridge away from them for every other test).

import (
	"OpenLinkHub/src/dualsense"
	"OpenLinkHub/src/stats"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// capability bitmaps as the kernel shows them for the OMEGA receiver (/proc/bus/input/devices, 2026-12-14)
const (
	xpadKeyCaps    = "7cdb000000000000 0 0 0 0"
	xpadAbsCaps    = "3003f"
	touchKeyCaps   = "2420 10000 0 0 0 0"
	touchAbsCaps   = "2e0800000000003"
	keyboardKeys   = "1000000000007 ff800000000007ff f2beffdf73cfffff fffffffffffffffe"
	genericPadKeys = "3fff000000000000 0 0 0 0" // the receiver's hid-generic gamepad (interface 0)
	receiverUSBDir = "devices/pci0000:00/0000:00:02.1/usb10/10-5/10-5.4"
)

func TestCapabilityBits(t *testing.T) {
	for _, c := range []struct {
		bitmap string
		bit    int
		want   bool
	}{
		{xpadKeyCaps, btnSouth, true}, {xpadKeyCaps, btnNorth, true}, {xpadKeyCaps, btnWest, true}, {xpadKeyCaps, btnMode, true},
		{xpadKeyCaps, btnC, false}, {xpadKeyCaps, btnLeft, false},
		{xpadAbsCaps, absX, true}, {xpadAbsCaps, absHat0Y, true}, {xpadAbsCaps, absMTPositionX, false},
		{touchAbsCaps, absMTPositionX, true}, {touchAbsCaps, absMTTrackingID, true}, {touchAbsCaps, absX, true},
		{touchKeyCaps, btnLeft, true}, {touchKeyCaps, btnSouth, false},
		{"", absX, false}, {"zz", absX, false},
	} {
		if got := hasBit(c.bitmap, c.bit); got != c.want {
			t.Errorf("bit %#x of %q: %v, want %v", c.bit, c.bitmap, got, c.want)
		}
	}
}

// fakeSys builds /sys/class/{hidraw,input} links into a devices tree like the receiver's
type fakeSys struct{ root string }

func newFakeSys(t *testing.T) *fakeSys {
	t.Helper()
	root := t.TempDir()
	old, oldDev := sysRoot, devRoot
	sysRoot, devRoot = root, filepath.Join(root, "dev")
	t.Cleanup(func() { sysRoot, devRoot = old, oldDev })
	for _, d := range []string{"class/hidraw", "class/input", "bus/drivers"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &fakeSys{root: root}
}

func (f *fakeSys) hidraw(t *testing.T, usbDir, iface, name string) {
	t.Helper()
	dir := filepath.Join(f.root, usbDir, iface, "0003:1B1C:3A2A.0029", "hidraw", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(f.root, "class", "hidraw", name)); err != nil {
		t.Fatal(err)
	}
}

// input adds an input device below parent (relative to usbDir: the USB interface for xpad, the HID device for HID
// drivers) with its driver, as sysfs has them: inputNN/device -> parent, parent/driver -> the driver
func (f *fakeSys) input(t *testing.T, usbDir, parent, driver, input, event, key, abs string) {
	t.Helper()
	pdir := filepath.Join(f.root, usbDir, parent)
	dir := filepath.Join(pdir, "input", input)
	for _, d := range []string{filepath.Join(dir, event), filepath.Join(dir, "capabilities"), filepath.Join(f.root, "bus", "drivers", driver)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "capabilities", "key"), []byte(key+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "capabilities", "abs"), []byte(abs+"\n"), 0o644)
	_ = os.Symlink(pdir, filepath.Join(dir, "device"))
	_ = os.Symlink(filepath.Join(f.root, "bus", "drivers", driver), filepath.Join(pdir, "driver"))
	if err := os.Symlink(filepath.Join(dir, event), filepath.Join(f.root, "class", "input", event)); err != nil {
		t.Fatal(err)
	}
}

func (f *fakeSys) remove(t *testing.T, event string) {
	t.Helper()
	_ = os.Remove(filepath.Join(f.root, "class", "input", event))
}

// the receiver as it is with a linked controller: xpad gamepad, keyboard and touchpad, plus the hid-generic gamepad of
// interface 0 that is not the controller's input
func (f *fakeSys) receiver(t *testing.T) {
	t.Helper()
	f.hidraw(t, receiverUSBDir, "10-5.4:1.0", "hidraw13")
	f.input(t, receiverUSBDir, "10-5.4:1.0/0003:1B1C:3A2A.0029", "hid-generic", "input42", "event10", genericPadKeys, xpadAbsCaps)
	f.input(t, receiverUSBDir, "10-5.4:1.5", "xpad", "input43", "event8", xpadKeyCaps, xpadAbsCaps)
	f.input(t, receiverUSBDir, "10-5.4:1.1/0003:1B1C:3A2A.002A", "hid-multitouch", "input44", "event20", keyboardKeys, "0")
	f.input(t, receiverUSBDir, "10-5.4:1.1/0003:1B1C:3A2A.002A", "hid-multitouch", "input45", "event21", touchKeyCaps, touchAbsCaps)
	if err := os.MkdirAll(filepath.Join(f.root, receiverUSBDir, "10-5.4:1.1/0003:1B1C:3A2A.002A", "hidraw", "hidraw14"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// the receiver's nodes are found by their drivers; another device's gamepad, the keyboard node and the hid-generic
// gamepad are not taken
func TestFindPadNodes(t *testing.T) {
	f := newFakeSys(t)
	f.receiver(t)
	// an xpad gamepad of another USB device
	f.input(t, "devices/pci0000:00/0000:00:08.1/usb5/5-2", "5-2:1.0", "xpad", "input7", "event4", xpadKeyCaps, xpadAbsCaps)

	dir, err := usbDirOf("/dev/hidraw13")
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(f.root, receiverUSBDir) {
		t.Fatalf("usb dir %s", dir)
	}
	n, ok := findPadNodes(dir)
	if !ok || n.gamepad != filepath.Join(devRoot, "input", "event8") || n.touchpad != filepath.Join(devRoot, "input", "event21") ||
		n.touchRaw != filepath.Join(devRoot, "hidraw14") {
		t.Fatalf("nodes %+v %v (event10 is the hid-generic gamepad and sorts first)", n, ok)
	}
	// without the xpad gamepad there is nothing to bridge, the hid-generic one does not count
	f.remove(t, "event8")
	if n, ok := findPadNodes(dir); ok {
		t.Fatalf("took %+v without the xpad gamepad", n)
	}
	if _, err := usbDirOf("/dev/hidraw99"); err == nil {
		t.Fatal("unknown hidraw node")
	}
}

// the ACL check: the uaccess entry of the desktop user (a named user) makes a node visible
func TestAclGrantsNamed(t *testing.T) {
	acl := func(entries ...[2]uint16) []byte {
		b := make([]byte, 4+8*len(entries))
		binary.LittleEndian.PutUint32(b, 2)
		for i, e := range entries {
			binary.LittleEndian.PutUint16(b[4+8*i:], e[0])
			binary.LittleEndian.PutUint16(b[6+8*i:], e[1])
			binary.LittleEndian.PutUint32(b[8+8*i:], 1000)
		}
		return b
	}
	const userObj, groupObj, mask, other = 0x01, 0x04, 0x10, 0x20
	// as getfacl showed for the OMEGA's event node: user::rw- user:accola:rw- group::rw- mask::rw- other::---
	if !aclGrantsNamed(acl([2]uint16{userObj, 6}, [2]uint16{aclUser, 6}, [2]uint16{groupObj, 6}, [2]uint16{mask, 6}, [2]uint16{other, 0})) {
		t.Fatal("a named user with rw must count")
	}
	if !aclGrantsNamed(acl([2]uint16{aclGroup, 4})) {
		t.Fatal("a named group with read must count")
	}
	if aclGrantsNamed(acl([2]uint16{userObj, 6}, [2]uint16{groupObj, 6}, [2]uint16{other, 0})) {
		t.Fatal("owner and group only: hidden")
	}
	if aclGrantsNamed(acl([2]uint16{aclUser, 0})) {
		t.Fatal("a named user without rights does not count")
	}
	if aclGrantsNamed([]byte{2, 0, 0, 0, 1}) {
		t.Fatal("a cut entry is ignored")
	}
}

// fakeNode is an evdev node fed by the test
type fakeNode struct {
	mu      sync.Mutex
	events  chan []inputEvent
	abs     map[uint16]absInfo
	held    []uint16
	slots   map[uint16][]int32
	grabbed bool
	grabErr error
	closed  bool
	rumbles [][2]uint16
	gone    chan struct{}
}

func newFakeNode(abs map[uint16]absInfo) *fakeNode {
	return &fakeNode{events: make(chan []inputEvent, 64), abs: abs, slots: map[uint16][]int32{}, gone: make(chan struct{})}
}

func (n *fakeNode) Read(evs []inputEvent) (int, error) {
	select {
	case batch := <-n.events:
		return copy(evs, batch), nil
	case <-n.gone:
		return 0, errors.New("no such device")
	case <-time.After(5 * time.Millisecond):
		return 0, nil
	}
}

func (n *fakeNode) Grab() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.grabErr != nil {
		return n.grabErr
	}
	n.grabbed = true
	return nil
}

func (n *fakeNode) AbsInfo(code uint16) (absInfo, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	i, ok := n.abs[code]
	return i, ok
}

func (n *fakeNode) Keys() ([]uint16, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]uint16(nil), n.held...), nil
}

func (n *fakeNode) MTSlots(code uint16, count int) ([]int32, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	v := n.slots[code]
	out := make([]int32, count)
	for i := range out {
		if code == absMTTrackingID {
			out[i] = -1
		}
		if i < len(v) {
			out[i] = v[i]
		}
	}
	return out, nil
}

func (n *fakeNode) Rumble(strong, weak uint16) error {
	n.mu.Lock()
	n.rumbles = append(n.rumbles, [2]uint16{strong, weak})
	n.mu.Unlock()
	return nil
}

func (n *fakeNode) Close() error {
	n.mu.Lock()
	n.closed = true
	n.mu.Unlock()
	return nil
}

func (n *fakeNode) state() (grabbed, closed bool, rumbles [][2]uint16) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.grabbed, n.closed, append([][2]uint16(nil), n.rumbles...)
}

// the axis ranges of xpad (sticks at rest) and of the OMEGA touchpad (declared height 900, see omegaTouchHeight)
func xpadAbs() map[uint16]absInfo {
	stick := absInfo{Min: -32768, Max: 32767}
	trig := absInfo{Min: 0, Max: 255}
	hat := absInfo{Min: -1, Max: 1}
	return map[uint16]absInfo{absX: stick, absY: stick, absRX: stick, absRY: stick, absZ: trig, absRZ: trig, absHat0X: hat, absHat0Y: hat}
}

func touchAbs() map[uint16]absInfo {
	return map[uint16]absInfo{absMTPositionX: {Min: 0, Max: 1920}, absMTPositionY: {Min: 0, Max: 900}, absMTSlot: {Min: 0, Max: 1}}
}

func key(code uint16, down bool) inputEvent {
	v := int32(0)
	if down {
		v = 1
	}
	return inputEvent{Type: evKey, Code: code, Value: v}
}

func abs(code uint16, v int32) inputEvent { return inputEvent{Type: evAbs, Code: code, Value: v} }

var (
	syn     = inputEvent{Type: evSyn, Code: synReport}
	dropped = inputEvent{Type: evSyn, Code: synDropped}
)

// xpad's events become the DualSense state the positions say: the left face button (xpad BTN_X) is square, the top
// one (BTN_Y) triangle, Back create, Start options, Guide PS
func TestMapperButtonsAndAxes(t *testing.T) {
	m := newPadMapper(newFakeNode(xpadAbs()), newFakeNode(touchAbs()))
	s := m.state(100, 0)
	if s.LX != 128 || s.LY != 128 || s.RX != 128 || s.RY != 128 || s.L2 != 0 || s.R2 != 0 || s.Hat != dualsense.HatNone || s.Buttons != 0 {
		t.Fatalf("rest state %+v", s)
	}
	for _, c := range []struct {
		code uint16
		btn  dualsense.Buttons
	}{
		{btnSouth, dualsense.BtnCross}, {btnEast, dualsense.BtnCircle}, {btnNorth, dualsense.BtnSquare}, {btnWest, dualsense.BtnTriangle},
		{btnTL, dualsense.BtnL1}, {btnTR, dualsense.BtnR1}, {btnSelect, dualsense.BtnCreate}, {btnStart, dualsense.BtnOptions},
		{btnMode, dualsense.BtnPS}, {btnThumbL, dualsense.BtnL3}, {btnThumbR, dualsense.BtnR3},
	} {
		m.gamepad(key(c.code, true))
		if got := m.state(100, 0).Buttons; got != c.btn {
			t.Errorf("key %#x: buttons %b, want %b", c.code, got, c.btn)
		}
		m.gamepad(key(c.code, false))
	}
	// sticks: xpad's up is negative, the DualSense's up is 0
	m.gamepad(abs(absX, -32768))
	m.gamepad(abs(absY, -32768))
	m.gamepad(abs(absRX, 32767))
	m.gamepad(abs(absRY, 0))
	m.gamepad(abs(absZ, 255))
	m.gamepad(abs(absRZ, 4))
	s = m.state(100, 0)
	if s.LX != 0 || s.LY != 0 || s.RX != 255 || s.RY != 128 || s.L2 != 255 || s.R2 != 4 {
		t.Fatalf("axes %+v", s)
	}
	if s.Buttons&dualsense.BtnL2 == 0 || s.Buttons&dualsense.BtnR2 != 0 {
		t.Fatalf("trigger buttons %b: L2 fully pressed, R2 barely touched", s.Buttons)
	}
	// triggers reported as buttons (xpad's other mapping)
	m.gamepad(abs(absZ, 0))
	m.gamepad(key(btnTR2, true))
	if s = m.state(100, 0); s.R2 != 255 || s.Buttons&dualsense.BtnR2 == 0 || s.L2 != 0 {
		t.Fatalf("trigger as button %+v", s)
	}
}

// the state the nodes are in when the bridge starts (a held button, a stick off centre, a finger resting) is read
// from the nodes, not assumed
func TestMapperStartsFromTheNodes(t *testing.T) {
	gp := newFakeNode(xpadAbs())
	gp.held = []uint16{btnEast, btnTL}
	gp.abs[absX] = absInfo{Value: 32767, Min: -32768, Max: 32767}
	gp.abs[absHat0Y] = absInfo{Value: 1, Min: -1, Max: 1}
	tp := newFakeNode(touchAbs())
	tp.held = []uint16{btnLeft}
	tp.abs[absMTSlot] = absInfo{Value: 1, Min: 0, Max: 1}
	tp.slots[absMTTrackingID] = []int32{-1, 9}
	tp.slots[absMTPositionX] = []int32{0, 1920}
	tp.slots[absMTPositionY] = []int32{0, 1079}
	m := newPadMapper(gp, tp)
	s := m.state(100, 0)
	if s.Buttons != dualsense.BtnCircle|dualsense.BtnL1|dualsense.BtnTouchpad || s.LX != 255 || s.Hat != dualsense.HatDown {
		t.Fatalf("start state %+v", s)
	}
	if s.Touch[0].Active || !s.Touch[1].Active || s.Touch[1].X != dualsense.TouchWidth-1 || s.Touch[1].Y != dualsense.TouchHeight-1 {
		t.Fatalf("touch %+v", s.Touch)
	}
	// the next finger event goes to the slot the node is at
	m.touch(abs(absMTPositionX, 0))
	if s := m.state(100, 0); s.Touch[1].X != 0 {
		t.Fatalf("slot after start %+v", s.Touch)
	}
}

func TestMapperDpad(t *testing.T) {
	m := newPadMapper(newFakeNode(xpadAbs()), nil)
	for _, c := range []struct {
		x, y int32
		want uint8
	}{
		{0, -1, dualsense.HatUp}, {1, -1, dualsense.HatUpRight}, {1, 0, dualsense.HatRight}, {1, 1, dualsense.HatDownRight},
		{0, 1, dualsense.HatDown}, {-1, 1, dualsense.HatDownLeft}, {-1, 0, dualsense.HatLeft}, {-1, -1, dualsense.HatUpLeft}, {0, 0, dualsense.HatNone},
	} {
		m.gamepad(abs(absHat0X, c.x))
		m.gamepad(abs(absHat0Y, c.y))
		if got := m.state(100, 0).Hat; got != c.want {
			t.Errorf("hat %d,%d: %d, want %d", c.x, c.y, got, c.want)
		}
	}
	// D-pad as buttons
	m.gamepad(key(btnDpadDown, true))
	m.gamepad(key(btnDpadLeft, true))
	if got := m.state(100, 0).Hat; got != dualsense.HatDownLeft {
		t.Fatalf("dpad buttons: hat %d", got)
	}
}

// fingers, their ids, the press and the height the firmware really sends
func TestMapperTouchpad(t *testing.T) {
	m := newPadMapper(newFakeNode(xpadAbs()), newFakeNode(touchAbs()))
	for _, ev := range []inputEvent{
		abs(absMTSlot, 0), abs(absMTTrackingID, 40), abs(absMTPositionX, 1920), abs(absMTPositionY, 1079),
		abs(absMTSlot, 1), abs(absMTTrackingID, 41), abs(absMTPositionX, 960), abs(absMTPositionY, 0),
		key(btnLeft, true),
	} {
		m.touch(ev)
	}
	s := m.state(100, 0)
	if !s.Touch[0].Active || s.Touch[0].X != dualsense.TouchWidth-1 || s.Touch[0].Y != dualsense.TouchHeight-1 {
		t.Fatalf("finger 1 %+v", s.Touch[0])
	}
	if !s.Touch[1].Active || s.Touch[1].X != 960 || s.Touch[1].Y != 0 || s.Touch[1].ID == s.Touch[0].ID {
		t.Fatalf("finger 2 %+v (ids must differ)", s.Touch[1])
	}
	if s.Buttons&dualsense.BtnTouchpad == 0 {
		t.Fatal("touchpad press")
	}
	// the declared height 900 is not the limit: 900 is the middle of the real pad, not its bottom edge
	m.touch(abs(absMTSlot, 0))
	m.touch(abs(absMTPositionY, 900))
	if y := m.state(100, 0).Touch[0].Y; y < 895 || y > 905 {
		t.Fatalf("y 900 -> %d", y)
	}
	// lifting a finger and touching again gives a new id
	first := m.state(100, 0).Touch[0].ID
	m.touch(abs(absMTTrackingID, -1))
	if m.state(100, 0).Touch[0].Active {
		t.Fatal("lifted finger still active")
	}
	m.touch(abs(absMTTrackingID, 42))
	if again := m.state(100, 0).Touch[0]; !again.Active || again.ID == first {
		t.Fatalf("new touch %+v, first id %d", again, first)
	}
	m.touch(key(btnLeft, false))
	if m.state(100, 0).Buttons&dualsense.BtnTouchpad != 0 {
		t.Fatal("released press")
	}
	// a slot beyond two is ignored
	m.touch(abs(absMTSlot, 5))
	m.touch(abs(absMTTrackingID, 7))
	m.touch(abs(absMTPositionX, 3))
}

func TestMapperBattery(t *testing.T) {
	m := newPadMapper(newFakeNode(xpadAbs()), nil)
	for _, c := range []struct{ level, charging, wantCharge int }{
		{37, 0, dualsense.Discharging}, {80, 1, dualsense.Charging}, {100, 2, dualsense.Full},
	} {
		s := m.state(c.level, c.charging)
		if s.Battery != c.level || s.Charge != c.wantCharge {
			t.Errorf("battery %d/%d: %d/%d", c.level, c.charging, s.Battery, s.Charge)
		}
	}
}

// fakePad records what the bridge sends
type fakePad struct {
	mu     sync.Mutex
	cfg    dualsense.Config
	states []dualsense.State
	closed bool
	done   chan struct{}
}

func (p *fakePad) Send(s dualsense.State) error {
	p.mu.Lock()
	p.states = append(p.states, s)
	p.mu.Unlock()
	return nil
}
func (p *fakePad) Tick() error           { return nil }
func (p *fakePad) Done() <-chan struct{} { return p.done }
func (p *fakePad) Close() {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
}
func (p *fakePad) last() (dualsense.State, int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.states) == 0 {
		return dualsense.State{}, 0, p.closed
	}
	return p.states[len(p.states)-1], len(p.states), p.closed
}

type fakeWorld struct {
	sys     *fakeSys
	gp, tp  *fakeNode
	raw     *fakeRaw
	rawErr  error
	mu      sync.Mutex
	pads    []*fakePad
	padErr  error
	opened  []string
	active  []bool
	enabled bool
	hidden  bool
	battery [2]int
}

func newFakeWorld(t *testing.T) *fakeWorld {
	t.Helper()
	w := &fakeWorld{sys: newFakeSys(t), gp: newFakeNode(xpadAbs()), tp: newFakeNode(touchAbs()), enabled: true, hidden: true, battery: [2]int{55, 0}}
	w.sys.receiver(t)
	oldOpen, oldCreate, oldHidden, oldRaw := openEvdev, createPad, nodeHidden, openRaw
	t.Cleanup(func() { openEvdev, createPad, nodeHidden, openRaw = oldOpen, oldCreate, oldHidden, oldRaw })
	w.raw = newFakeRaw()
	openRaw = func(path string) (rawNode, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		if filepath.Base(path) != "hidraw14" {
			t.Errorf("raw node %s", path)
		}
		if w.rawErr != nil {
			return nil, w.rawErr
		}
		return w.raw, nil
	}
	nodeHidden = func(path string) bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		if filepath.Base(path) != "event8" {
			t.Errorf("hidden check of %s", path)
		}
		return w.hidden
	}
	openEvdev = func(path string, write bool) (evdevNode, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.opened = append(w.opened, filepath.Base(path))
		switch filepath.Base(path) {
		case "event8":
			if !write {
				t.Error("the gamepad node must be opened for writing (rumble)")
			}
			return w.gp, nil
		case "event21":
			return w.tp, nil
		}
		return nil, errors.New("unexpected node " + path)
	}
	createPad = func(cfg dualsense.Config) (virtualPad, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.padErr != nil {
			return nil, w.padErr
		}
		p := &fakePad{cfg: cfg, done: make(chan struct{})}
		w.pads = append(w.pads, p)
		return p, nil
	}
	return w
}

func (w *fakeWorld) bridge(t *testing.T) *padBridge {
	t.Helper()
	b := startPadBridge("/dev/hidraw13", "B762TESTRECEIVER",
		func() (int, int) { w.mu.Lock(); defer w.mu.Unlock(); return w.battery[0], w.battery[1] },
		func() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.enabled },
		func(on bool) { w.mu.Lock(); w.active = append(w.active, on); w.mu.Unlock() })
	if b == nil {
		t.Fatal("no bridge")
	}
	t.Cleanup(b.close)
	return b
}

func (w *fakeWorld) pad(i int) *fakePad {
	w.mu.Lock()
	defer w.mu.Unlock()
	if i >= len(w.pads) {
		return nil
	}
	return w.pads[i]
}

func (w *fakeWorld) node(gamepad bool) *fakeNode {
	w.mu.Lock()
	defer w.mu.Unlock()
	if gamepad {
		return w.gp
	}
	return w.tp
}

func (w *fakeWorld) activity() []bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]bool(nil), w.active...)
}

func (w *fakeWorld) openCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.opened)
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// a whole session: the nodes are taken, the virtual controller comes, input passes, rumble goes back and ends, and when
// the controller goes (node gone) everything is undone; when it comes back a new session starts
func TestBridgeSession(t *testing.T) {
	w := newFakeWorld(t)
	b := w.bridge(t)
	eventually(t, "a session", func() bool { g, _, _ := w.gp.state(); t2, _, _ := w.tp.state(); return w.pad(0) != nil && g && t2 })
	p := w.pad(0)
	if p.cfg.Name != "SCUF OMEGA" || p.cfg.MAC[0]&0x03 != 0x02 || p.cfg.Phys != "everhub/scufomega/10-5.4" {
		t.Fatalf("virtual controller config %+v", p.cfg)
	}
	if p.cfg.MAC != b.mac() {
		t.Fatal("the MAC must stay the same for the same receiver")
	}
	eventually(t, "active", func() bool { a := w.activity(); return len(a) == 1 && a[0] })
	eventually(t, "the first state", func() bool { s, n, _ := p.last(); return n > 0 && s.Battery == 55 })

	// a button press and a touch, each sent with its SYN_REPORT
	w.gp.events <- []inputEvent{key(btnSouth, true), syn}
	eventually(t, "cross", func() bool { s, _, _ := p.last(); return s.Buttons&dualsense.BtnCross != 0 })
	w.raw.reports <- touchReport(1, true, tf{id: 1, x: 100, y: 1000, tip: true})
	eventually(t, "touch", func() bool {
		s, _, _ := p.last()
		return s.Touch[0].Active && s.Touch[0].Y == 1000 && s.Buttons&dualsense.BtnTouchpad != 0 && s.Buttons&dualsense.BtnCross != 0
	})

	// the battery changes: the next tick sends it; a controller out of reach keeps the last level
	w.mu.Lock()
	w.battery = [2]int{90, 1}
	w.mu.Unlock()
	eventually(t, "battery", func() bool { s, _, _ := p.last(); return s.Battery == 90 && s.Charge == dualsense.Charging })
	w.mu.Lock()
	w.battery = [2]int{-1, 0}
	w.mu.Unlock()
	time.Sleep(3 * bridgeTick)
	if s, _, _ := p.last(); s.Battery != 90 {
		t.Fatalf("an unknown battery must keep the last level, shows %d", s.Battery)
	}

	// a game asks for rumble: it goes to the gamepad node, scaled to the force-feedback range; the same state again is
	// not passed on; the stop is
	p.cfg.OnRumble(dualsense.Rumble{Left: 255, Right: 1})
	eventually(t, "rumble", func() bool { _, _, r := w.gp.state(); return len(r) == 1 && r[0] == [2]uint16{65535, 257} })
	p.cfg.OnRumble(dualsense.Rumble{Left: 255, Right: 1})
	time.Sleep(3 * bridgeTick)
	p.cfg.OnRumble(dualsense.Rumble{})
	eventually(t, "rumble stop", func() bool { _, _, r := w.gp.state(); return len(r) == 2 && r[1] == [2]uint16{0, 0} })
	time.Sleep(3 * bridgeTick)
	if _, _, r := w.gp.state(); len(r) != 2 {
		t.Fatalf("rumbles %v", r)
	}

	// the controller goes to sleep: the node goes away
	close(w.gp.gone)
	w.sys.remove(t, "event8")
	eventually(t, "the session to end", func() bool {
		_, _, closed := p.last()
		_, gc, _ := w.gp.state()
		_, tc, _ := w.tp.state()
		return closed && gc && tc
	})
	eventually(t, "inactive", func() bool { a := w.activity(); return len(a) == 2 && !a[1] })

	// it wakes up: new nodes, new session
	w.mu.Lock()
	w.gp = newFakeNode(xpadAbs())
	w.tp = newFakeNode(touchAbs())
	w.mu.Unlock()
	_ = os.Symlink(filepath.Join(w.sys.root, receiverUSBDir, "10-5.4:1.5", "input", "input43", "event8"), filepath.Join(w.sys.root, "class", "input", "event8"))
	eventually(t, "a second session", func() bool { return w.pad(1) != nil })
	w.node(true).events <- []inputEvent{key(btnEast, true), syn}
	eventually(t, "circle", func() bool { s, _, _ := w.pad(1).last(); return s.Buttons&dualsense.BtnCircle != 0 })
	w.pad(1).cfg.OnRumble(dualsense.Rumble{Left: 10})
	eventually(t, "rumble 2", func() bool { _, _, r := w.node(true).state(); return len(r) == 1 })

	// closing the bridge stops the rumble, removes the virtual controller and gives the nodes back
	b.close()
	_, _, closed := w.pad(1).last()
	g, gc, r := w.node(true).state()
	if !closed || !g || !gc || len(r) != 2 || r[1] != [2]uint16{0, 0} {
		t.Fatalf("after close: pad closed %v, node grabbed %v closed %v, rumbles %v (want a stop)", closed, g, gc, r)
	}
}

// events the kernel dropped: the rest of that frame is ignored and the state is read from the nodes again
func TestBridgeResyncAfterDrop(t *testing.T) {
	w := newFakeWorld(t)
	w.bridge(t)
	eventually(t, "a session", func() bool { return w.pad(0) != nil })
	p := w.pad(0)
	// the press of circle was lost with the drop; the node says it is held now, the cross event of the dropped frame
	// must not count
	w.gp.mu.Lock()
	w.gp.held = []uint16{btnEast}
	w.gp.mu.Unlock()
	w.gp.events <- []inputEvent{dropped, key(btnSouth, true), syn}
	eventually(t, "resync", func() bool {
		s, _, _ := p.last()
		return s.Buttons == dualsense.BtnCircle
	})
}

// a virtual controller that cannot be made: the nodes taken for it are given back, and the bridge waits before it tries again
func TestBridgeWithoutUhid(t *testing.T) {
	w := newFakeWorld(t)
	w.padErr = errors.New("permission denied")
	w.bridge(t)
	eventually(t, "a try", func() bool { return w.openCount() >= 1 })
	eventually(t, "the nodes to be given back", func() bool { _, gc, _ := w.gp.state(); _, tc, _ := w.tp.state(); return gc && tc })
	opened := w.openCount()
	time.Sleep(3 * bridgeScanEvery)
	if w.openCount() != opened {
		t.Fatal("tried again before the retry time")
	}
	if a := w.activity(); len(a) != 0 {
		t.Fatalf("activity %v without a session", a)
	}
}

// a gamepad node somebody else holds: no virtual controller is made at all (no appearing and vanishing controller)
func TestBridgeGrabRefused(t *testing.T) {
	w := newFakeWorld(t)
	w.gp.grabErr = errors.New("device or resource busy")
	w.bridge(t)
	eventually(t, "a try", func() bool { _, gc, _ := w.gp.state(); return gc })
	time.Sleep(2 * bridgeScanEvery)
	if w.pad(0) != nil {
		t.Fatal("a virtual controller without the nodes")
	}
}

// a gamepad node the desktop user can still open: no session (games would see two controllers)
func TestBridgeNodeNotHidden(t *testing.T) {
	w := newFakeWorld(t)
	w.hidden = false
	w.bridge(t)
	time.Sleep(3 * bridgeScanEvery)
	if w.pad(0) != nil || w.openCount() != 0 {
		t.Fatal("bridged a node the desktop user can open")
	}
	// once hidden (the controller was turned off and on) it starts
	w.mu.Lock()
	w.hidden = true
	w.mu.Unlock()
	eventually(t, "a session", func() bool { return w.pad(0) != nil })
}

// the kernel stops the virtual controller (its driver gave up): the session ends, the nodes are given back, and the
// next try waits
func TestBridgeKernelStops(t *testing.T) {
	w := newFakeWorld(t)
	w.bridge(t)
	eventually(t, "a session", func() bool { return w.pad(0) != nil })
	close(w.pad(0).done)
	eventually(t, "the session to end", func() bool { _, gc, _ := w.gp.state(); _, _, closed := w.pad(0).last(); return gc && closed })
	time.Sleep(2 * bridgeScanEvery)
	if w.pad(1) != nil {
		t.Fatal("a new try before the retry time")
	}
}

// the Xbox flag was set: the session ends and none starts while it stays so
func TestBridgeDisabled(t *testing.T) {
	w := newFakeWorld(t)
	w.bridge(t)
	eventually(t, "a session", func() bool { return w.pad(0) != nil })
	w.mu.Lock()
	w.enabled = false
	w.mu.Unlock()
	eventually(t, "the session to end", func() bool { _, _, closed := w.pad(0).last(); return closed })
	time.Sleep(2 * bridgeScanEvery)
	if w.pad(1) != nil {
		t.Fatal("a new session while disabled")
	}
	if _, gc, _ := w.gp.state(); !gc {
		t.Fatal("the node must be given back")
	}
}

// a touchpad that cannot be taken: the gamepad is bridged all the same
func TestBridgeWithoutTouchpad(t *testing.T) {
	w := newFakeWorld(t)
	w.tp.grabErr = errors.New("busy")
	w.bridge(t)
	eventually(t, "a session", func() bool { g, _, _ := w.gp.state(); return w.pad(0) != nil && g })
	w.gp.events <- []inputEvent{key(btnEast, true), syn}
	eventually(t, "circle", func() bool { s, _, _ := w.pad(0).last(); return s.Buttons&dualsense.BtnCircle != 0 })
	if _, tc, _ := w.tp.state(); !tc {
		t.Fatal("the touchpad node must be closed again")
	}
}

// while games see the controller as a DualSense its battery entry is kept out of the desktop's battery indicator
// (type outside 1..3); the tray, widgets and sidebar keep the entry
func TestBatteryEntryWhileBridged(t *testing.T) {
	d := &Device{Product: productController, Serial: listSerial("battery-bridged-"), BatteryLevel: -1, Connected: true}
	d.setBattery(&battery{Level: 70})
	if b := stats.GetBatteryStats()[d.Serial]; b.DeviceType != batteryDeviceType {
		t.Fatalf("type %d before the bridge", b.DeviceType)
	}
	d.padActive(true)
	if b := stats.GetBatteryStats()[d.Serial]; b.DeviceType != batteryDeviceTypeBridged || b.Level != 70 || !b.Connected {
		t.Fatalf("while bridged: %+v", b)
	}
	d.padActive(false)
	if b := stats.GetBatteryStats()[d.Serial]; b.DeviceType != batteryDeviceType {
		t.Fatalf("type %d after the bridge", b.DeviceType)
	}
	// behind a receiver: the receiver's session counts
	r := &Receiver{}
	c := &Device{Product: productController, Serial: listSerial("battery-bridged-rx-"), BatteryLevel: -1, Connected: true, rx: r}
	r.Controller, r.ControllerConnected = c, true
	c.setBattery(&battery{Level: 40})
	r.padActive(true)
	if b := stats.GetBatteryStats()[c.Serial]; b.DeviceType != batteryDeviceTypeBridged {
		t.Fatalf("receiver session: type %d", b.DeviceType)
	}
	if lvl, _ := r.padBattery(); lvl != 40 {
		t.Fatalf("receiver battery %d", lvl)
	}
	r.padActive(false)
	if b := stats.GetBatteryStats()[c.Serial]; b.DeviceType != batteryDeviceType {
		t.Fatalf("after the receiver session: type %d", b.DeviceType)
	}
}

// the type that keeps the entry out of the desktop's battery indicator works only while OpenLinkHub's battery list
// skips types above 3; a merge that changes that must not bring the second battery back unnoticed
func TestBatteryListSkipsBridgedType(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "battery", "battery.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "data.DeviceType > 3") || batteryDeviceTypeBridged <= 3 {
		t.Fatal("src/battery no longer skips battery types above 3: find another way to keep the OMEGA's entry out (padbridge_hooks.go)")
	}
}

// the API setting "xboxOutput" sets and removes the flag the bridge and the udev rule read
func TestSetXboxOutput(t *testing.T) {
	t.Cleanup(func() { _ = os.Remove(xboxOutputFlagPath()) })
	if !padOutputWanted() {
		t.Fatal("DualSense is the default")
	}
	d := &Device{Serial: "xbox-output-test"}
	if d.SetSetting("xboxOutput", 0, 0, []byte("true")) != 1 || padOutputWanted() {
		t.Fatal("switch to Xbox")
	}
	if _, err := os.Stat(xboxOutputFlagPath()); err != nil {
		t.Fatalf("flag file: %v", err)
	}
	if filepath.Base(xboxOutputFlagPath()) != "omega-xbox-output" {
		t.Fatal("the udev rule 72-everhub-omega.rules looks for omega-xbox-output")
	}
	if d.SetSetting("xboxOutput", 0, 0, []byte(`"yes"`)) != 0 {
		t.Fatal("a value that is no bool must be refused")
	}
	if d.SetSetting("xboxOutput", 0, 0, []byte("false")) != 1 || !padOutputWanted() {
		t.Fatal("back to DualSense")
	}
	if SetXboxOutput(false) != 1 {
		t.Fatal("removing a flag that is not there is fine")
	}
}

// keyboard keys, macros and audio functions put on buttons (paddles, S1/S2, G keys) arrive on the receiver's keyboard
// node and its audio device: the bridge never takes the keyboard node, also not when the touchpad node is missing
// (keyboard and touchpad are two input devices of one HID device, and a grab takes only the input device it is made on)
func TestKeyboardNodeIsNeverTaken(t *testing.T) {
	f := newFakeSys(t)
	f.receiver(t)
	dir, err := usbDirOf("/dev/hidraw13")
	if err != nil {
		t.Fatal(err)
	}
	keyboard := filepath.Join(devRoot, "input", "event20")
	n, ok := findPadNodes(dir)
	if !ok || n.gamepad == keyboard || n.touchpad == keyboard {
		t.Fatalf("nodes %+v", n)
	}
	f.remove(t, "event21") // no touchpad node
	if n, ok := findPadNodes(dir); !ok || n.touchpad != "" || n.gamepad == keyboard {
		t.Fatalf("without the touchpad: %+v", n)
	}
	// the udev rule hides only game controller nodes, not the keyboard
	rule, err := os.ReadFile(filepath.Join("..", "..", "..", "72-everhub-omega.rules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(rule), "\n") {
		if strings.HasPrefix(line, "SUBSYSTEM==\"input\"") && !strings.Contains(line, `ENV{ID_INPUT_JOYSTICK}=="1"`) {
			t.Fatalf("a rule for input nodes that is not limited to game controllers: %s", line)
		}
	}
}

// fakeRaw is the touchpad's hidraw node fed by the test
type fakeRaw struct {
	reports chan []byte
	mu      sync.Mutex
	closed  bool
}

func newFakeRaw() *fakeRaw { return &fakeRaw{reports: make(chan []byte, 64)} }

func (r *fakeRaw) Read(p []byte) (int, error) {
	select {
	case b := <-r.reports:
		return copy(p, b), nil
	case <-time.After(5 * time.Millisecond):
		return 0, nil
	}
}

func (r *fakeRaw) Close() error {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	return nil
}

// touchReport builds a report of the OMEGA's touchpad: fingers (contact id, x, y; tip and confidence set unless
// lifted / palm), the contact count and the button
type tf struct {
	id        uint8
	x, y      uint16
	tip, palm bool
}

func touchReport(count int, button bool, fingers ...tf) []byte {
	b := make([]byte, touchReportLen)
	b[0] = touchReportID
	for i, f := range fingers {
		o := 1 + 5*i
		flags := f.id << 2
		if !f.palm {
			flags |= 0x01
		}
		if f.tip {
			flags |= 0x02
		}
		b[o] = flags
		binary.LittleEndian.PutUint16(b[o+1:], f.x)
		binary.LittleEndian.PutUint16(b[o+3:], f.y)
	}
	b[11], b[12] = 0x34, 0x12 // scan time
	b[13] = byte(count)
	if button {
		b[14] = 1
	}
	return b
}

func TestParseTouchReport(t *testing.T) {
	r, ok := parseTouchReport(touchReport(1, false, tf{id: 3, x: 1920, y: 1079, tip: true}))
	if !ok || len(r.fingers) != 1 || r.fingers[0] != (rawFinger{id: 3, x: 1920, y: 1079}) || r.button {
		t.Fatalf("one finger %+v %v", r, ok)
	}
	r, _ = parseTouchReport(touchReport(2, true, tf{id: 1, x: 10, y: 20, tip: true}, tf{id: 2, x: 30, y: 40, tip: true}))
	if len(r.fingers) != 2 || r.fingers[1].id != 2 || !r.button {
		t.Fatalf("two fingers and the press %+v", r)
	}
	// a lifted finger: left out (count 0) or reported with the tip switch off; a palm (no confidence) is no finger
	for name, rep := range map[string][]byte{
		"count 0": touchReport(0, false, tf{id: 1, x: 10, y: 20, tip: true}),
		"tip off": touchReport(1, false, tf{id: 1, x: 10, y: 20}),
		"palm":    touchReport(1, false, tf{id: 1, x: 10, y: 20, tip: true, palm: true}),
	} {
		if r, ok := parseTouchReport(rep); !ok || len(r.fingers) != 0 {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// a count beyond the two fields is held to two
	if r, _ := parseTouchReport(touchReport(9, false, tf{id: 1, tip: true}, tf{id: 2, tip: true})); len(r.fingers) != 2 {
		t.Fatalf("count 9: %+v", r)
	}
	// other reports of the interface (keyboard 0x01, media keys 0x03) and short ones are not touch reports
	if _, ok := parseTouchReport([]byte{0x01, 0, 0, 0, 0, 0, 0, 0, 0}); ok {
		t.Fatal("keyboard report")
	}
	if _, ok := parseTouchReport(touchReport(1, false)[:10]); ok {
		t.Fatal("short report")
	}
}

// fingers keep their slot by contact id, a lifted finger frees its slot, a new one gets a new touch id
func TestMapperRawTouch(t *testing.T) {
	m := newPadMapper(newFakeNode(xpadAbs()), newFakeNode(touchAbs()))
	m.clearTouch()
	m.raw(rawTouch{fingers: []rawFinger{{id: 4, x: 960, y: 1079}}})
	s := m.state(100, 0)
	if !s.Touch[0].Active || s.Touch[1].Active || s.Touch[0].X != 960 || s.Touch[0].Y != dualsense.TouchHeight-1 {
		t.Fatalf("one finger %+v", s.Touch)
	}
	first := s.Touch[0].ID
	m.raw(rawTouch{fingers: []rawFinger{{id: 4, x: 100, y: 100}, {id: 5, x: 1900, y: 50}}})
	s = m.state(100, 0)
	if s.Touch[0].X != 100 || s.Touch[0].ID != first || !s.Touch[1].Active || s.Touch[1].ID == first {
		t.Fatalf("second finger %+v", s.Touch)
	}
	// the first finger goes, the second stays in its slot
	m.raw(rawTouch{fingers: []rawFinger{{id: 5, x: 1800, y: 60}}})
	s = m.state(100, 0)
	if s.Touch[0].Active || !s.Touch[1].Active || !near(s.Touch[1].X, 1800) {
		t.Fatalf("first lifted %+v", s.Touch)
	}
	// all lifted, then touched again: a new touch id
	m.raw(rawTouch{})
	if s = m.state(100, 0); s.Touch[0].Active || s.Touch[1].Active {
		t.Fatalf("all lifted %+v", s.Touch)
	}
	m.raw(rawTouch{fingers: []rawFinger{{id: 4, x: 1, y: 1}}, button: true})
	s = m.state(100, 0)
	if !s.Touch[0].Active || s.Touch[0].ID == first || s.Buttons&dualsense.BtnTouchpad == 0 {
		t.Fatalf("new touch %+v", s)
	}
}

// the fault this was built for: the kernel's touchpad node keeps lifted fingers down (both slots full, the next finger
// is not recognised); read from the raw reports a lifted finger is lifted, and the kernel's stuck slots are not taken over
func TestBridgeRawTouch(t *testing.T) {
	w := newFakeWorld(t)
	// the kernel's touchpad node says two fingers are down (lifted long ago)
	w.tp.slots[absMTTrackingID] = []int32{7, 8}
	w.tp.slots[absMTPositionX] = []int32{0, 1500}
	w.tp.slots[absMTPositionY] = []int32{0, 0}
	w.bridge(t)
	eventually(t, "a session", func() bool { return w.pad(0) != nil })
	p := w.pad(0)
	eventually(t, "the first state", func() bool { _, n, _ := p.last(); return n > 0 })
	if s, _, _ := p.last(); s.Touch[0].Active || s.Touch[1].Active {
		t.Fatalf("stuck kernel fingers taken over: %+v", s.Touch)
	}
	// touch, move, lift (left out of the report), touch again, press
	w.raw.reports <- touchReport(1, false, tf{id: 2, x: 100, y: 1000, tip: true})
	eventually(t, "finger", func() bool { s, _, _ := p.last(); return s.Touch[0].Active && s.Touch[0].Y == 1000 })
	w.raw.reports <- touchReport(1, false, tf{id: 2, x: 400, y: 900, tip: true})
	eventually(t, "move", func() bool { s, _, _ := p.last(); return near(s.Touch[0].X, 400) })
	w.raw.reports <- touchReport(0, false, tf{id: 2, x: 400, y: 900, tip: true})
	eventually(t, "lift", func() bool { s, _, _ := p.last(); return !s.Touch[0].Active && !s.Touch[1].Active })
	w.raw.reports <- touchReport(1, true, tf{id: 3, x: 1900, y: 10, tip: true})
	eventually(t, "touch and press", func() bool {
		s, _, _ := p.last()
		return s.Touch[0].Active && near(s.Touch[0].X, 1900) && s.Buttons&dualsense.BtnTouchpad != 0
	})
	// the kernel's touchpad events are not used meanwhile
	w.tp.events <- []inputEvent{abs(absMTSlot, 1), abs(absMTTrackingID, 9), abs(absMTPositionX, 5), key(btnLeft, false), syn}
	time.Sleep(3 * bridgeTick)
	if s, _, _ := p.last(); s.Touch[1].Active || s.Buttons&dualsense.BtnTouchpad == 0 {
		t.Fatalf("kernel touch events used: %+v", s)
	}
	// the same report again changes nothing and is not passed on
	_, before, _ := p.last()
	for i := 0; i < 20; i++ {
		w.raw.reports <- touchReport(1, true, tf{id: 3, x: 1900, y: 10, tip: true})
	}
	time.Sleep(50 * time.Millisecond)
	if _, after, _ := p.last(); after-before > 1 {
		t.Fatalf("%d sends for unchanged reports", after-before)
	}
}

// no raw node (or it cannot be opened): the kernel's touchpad node is used as before
func TestBridgeTouchWithoutRaw(t *testing.T) {
	w := newFakeWorld(t)
	w.rawErr = errors.New("permission denied")
	w.bridge(t)
	eventually(t, "a session", func() bool { return w.pad(0) != nil })
	w.tp.events <- []inputEvent{abs(absMTSlot, 0), abs(absMTTrackingID, 1), abs(absMTPositionX, 100), abs(absMTPositionY, 50), syn}
	eventually(t, "touch from the node", func() bool { s, _, _ := w.pad(0).last(); return s.Touch[0].Active && s.Touch[0].X == 100 })
}

// near: X positions are scaled from the pad's 0..1920 onto the DualSense's 0..1919
func near(got uint16, want int) bool { d := int(got) - want; return d >= -2 && d <= 2 }
