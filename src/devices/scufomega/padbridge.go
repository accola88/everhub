package scufomega

// License: GPL-3.0 or later
//
// DualSense bridge: games see the OMEGA as a PS5 controller (DualSense) with its touchpad.
//
// In PC mode the OMEGA speaks the Xbox 360 protocol: the kernel's xpad driver makes a "Generic X-Box pad" of it, and the
// touchpad is a separate touchpad device (hid-multitouch) whose press is a mouse click. A game therefore sees an Xbox
// controller without a touchpad button, whatever it supports. The bridge takes both nodes exclusively, makes a virtual
// DualSense (src/dualsense) and passes buttons, sticks, triggers, D-pad and touchpad (fingers and press) to it; the
// rumble a game asks for goes back to the OMEGA. Which games get a PS5 and which an Xbox controller is decided where
// that is known per game: Steam Input for Steam games, GE-Proton's automatic Xbox fallback for others.
//
// Games must not see the OMEGA's own Xbox pad next to the virtual DualSense (a grab only takes its events, the device
// stays listed, often as the first controller). The udev rule 72-everhub-omega.rules keeps the Xbox pad's nodes from
// the desktop user while EverHub runs (/run/everhub exists, the service's RuntimeDirectory), so no game can open them.
// The bridge only starts when the gamepad node is hidden like that (nodeHidden); otherwise (EverHub started after the
// controller was turned on, the Xbox flag, an installation that runs EverHub as the desktop user) it leaves the OMEGA an
// Xbox controller rather than show two controllers. Turning the controller off and on announces the nodes again.
//
// One bridge runs per USB device of the OMEGA (the receiver with a linked controller, or the controller on the cable).
// It looks for the nodes every second (they come and go with the USB device). A session ends when a node goes away
// (controller asleep or unplugged: the receiver re-enumerates), when the kernel stops the virtual controller, or when
// the Xbox flag is set. While a session runs the controller's entry in the battery list is not offered to the
// desktop's battery indicator (padBridged), which shows the battery of the virtual controller instead.

import (
	"OpenLinkHub/src/dualsense"
	"OpenLinkHub/src/logger"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	bridgeScanEvery  = time.Second
	bridgeRetryAfter = 30 * time.Second // after a failed start (no uhid, no driver, refused grab); a node that went away is retried at once
	bridgeTick       = 100 * time.Millisecond
	triggerDigitalAt = 8 // L2 / R2 count as pressed from this value on (0..255)
	touchMaxSlots    = 2
	gamepadDriver    = "xpad"
	touchpadDriver   = "hid-multitouch"
)

// linux/input-event-codes.h: the codes the bridge reads
const (
	absX, absY, absZ, absRX, absRY, absRZ = 0x00, 0x01, 0x02, 0x03, 0x04, 0x05
	absHat0X, absHat0Y                    = 0x10, 0x11
	absMTSlot, absMTPositionX             = 0x2f, 0x35
	absMTPositionY, absMTTrackingID       = 0x36, 0x39
	btnLeft                               = 0x110
	btnSouth, btnEast, btnC               = 0x130, 0x131, 0x132
	btnNorth, btnWest                     = 0x133, 0x134 // xpad: BTN_X (0x133) is the left face button, BTN_Y (0x134) the top one
	btnTL, btnTR, btnTL2, btnTR2          = 0x136, 0x137, 0x138, 0x139
	btnSelect, btnStart, btnMode          = 0x13a, 0x13b, 0x13c
	btnThumbL, btnThumbR                  = 0x13d, 0x13e
	btnDpadUp, btnDpadDown                = 0x220, 0x221
	btnDpadLeft, btnDpadRight             = 0x222, 0x223
)

// The OMEGA's touchpad declares a height of 0..900 but sends up to 1079 (a firmware fault; see the device notes): the
// real range is the DualSense's 1920 x 1080, so a declared height below that is taken as 1079.
const omegaTouchHeight = 1079

var (
	sysRoot = "/sys" // tests point it at a fake tree
	devRoot = "/dev"
	// createPad makes the virtual controller; tests replace it
	createPad = func(cfg dualsense.Config) (virtualPad, error) { return dualsense.Create(cfg) }
	// nodeHidden tells whether only the service can open the node; tests replace it
	nodeHidden = nodeHiddenFromUsers
)

type virtualPad interface {
	Send(dualsense.State) error
	Tick() error
	Done() <-chan struct{}
	Close()
}

// padNodes are the nodes of one OMEGA: the evdev nodes /dev/input/eventN of gamepad and touchpad, and the hidraw node of
// the touchpad's HID device (its raw reports, padbridge_rawtouch.go)
type padNodes struct{ gamepad, touchpad, touchRaw string }

var usbInterfaceDir = regexp.MustCompile(`^\d+-[\d.]+:\d+\.\d+$`)

// usbDirOf returns the sysfs directory of the USB device a hidraw node belongs to ("/dev/hidraw13" -> ".../usb10/10-5/10-5.4")
func usbDirOf(hidrawPath string) (string, error) {
	real, err := filepath.EvalSymlinks(filepath.Join(sysRoot, "class", "hidraw", filepath.Base(hidrawPath)))
	if err != nil {
		return "", err
	}
	for dir := real; dir != "/" && dir != "." && dir != sysRoot; dir = filepath.Dir(dir) {
		if usbInterfaceDir.MatchString(filepath.Base(dir)) {
			return filepath.Dir(dir), nil
		}
	}
	return "", fmt.Errorf("no USB device above %s", real)
}

// driverOf names the driver of an input device's parent (the USB interface for xpad, the HID device for hid-multitouch)
func driverOf(inputDir string) string {
	link, err := os.Readlink(filepath.Join(inputDir, "device", "driver"))
	if err != nil {
		return ""
	}
	return filepath.Base(link)
}

// findPadNodes looks for the gamepad and touchpad evdev nodes below a USB device: the gamepad is xpad's (left stick and
// south button), the touchpad hid-multitouch's (multitouch positions). The receiver has another gamepad-like device
// (hid-generic, interface 0) that is not the controller's input; the driver tells them apart. A touchpad alone is not
// enough.
func findPadNodes(usbDir string) (padNodes, bool) {
	var n padNodes
	events, _ := filepath.Glob(filepath.Join(sysRoot, "class", "input", "event*"))
	for _, ev := range events {
		real, err := filepath.EvalSymlinks(ev)
		if err != nil || !strings.HasPrefix(real, usbDir+string(filepath.Separator)) {
			continue
		}
		input := filepath.Dir(real) // .../inputNN
		key, _ := os.ReadFile(filepath.Join(input, "capabilities", "key"))
		abs, _ := os.ReadFile(filepath.Join(input, "capabilities", "abs"))
		node := filepath.Join(devRoot, "input", filepath.Base(ev))
		switch drv := driverOf(input); {
		case drv == gamepadDriver && hasBit(string(abs), absX) && hasBit(string(key), btnSouth) && n.gamepad == "":
			n.gamepad = node
		case drv == touchpadDriver && hasBit(string(abs), absMTPositionX) && n.touchpad == "":
			n.touchpad = node
			if raws, _ := filepath.Glob(filepath.Join(input, "device", "hidraw", "hidraw*")); len(raws) > 0 {
				n.touchRaw = filepath.Join(devRoot, filepath.Base(raws[0]))
			}
		}
	}
	return n, n.gamepad != ""
}

// hasBit reads a sysfs capability bitmap (hex words of the machine's long, highest first, separated by spaces)
func hasBit(bitmap string, bit int) bool {
	words := strings.Fields(bitmap)
	const wordBits = 64
	idx := len(words) - 1 - bit/wordBits
	if idx < 0 || idx >= len(words) {
		return false
	}
	v, err := strconv.ParseUint(words[idx], 16, 64)
	return err == nil && v&(1<<(uint(bit)%wordBits)) != 0
}

// posix_acl_xattr: a 32-bit version, then entries of tag (16), permissions (16) and id (32)
const (
	aclXattr    = "system.posix_acl_access"
	aclUser     = 0x02
	aclGroup    = 0x08
	aclReadable = 0x04 | 0x02 // read or write
)

// nodeHiddenFromUsers: no one but the owner and the node's group can open it — no permissions for others and no named
// user or group in its ACL (the desktop user gets one through udev's uaccess, which 72-everhub-omega.rules takes away).
// The node's group is "input", which desktop users are not given.
func nodeHiddenFromUsers(path string) bool {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil || st.Mode&0o006 != 0 {
		return false
	}
	buf := make([]byte, 256)
	n, err := unix.Getxattr(path, aclXattr, buf)
	if errors.Is(err, unix.ENODATA) {
		return true // no ACL at all
	}
	if err != nil {
		return false
	}
	return !aclGrantsNamed(buf[:n])
}

// aclGrantsNamed tells whether an ACL (posix_acl_xattr) gives a named user or group read or write access
func aclGrantsNamed(acl []byte) bool {
	for off := 4; off+8 <= len(acl); off += 8 {
		tag, perm := binary.LittleEndian.Uint16(acl[off:]), binary.LittleEndian.Uint16(acl[off+2:])
		if (tag == aclUser || tag == aclGroup) && perm&aclReadable != 0 {
			return true
		}
	}
	return false
}

// padMapper turns the evdev events of the two nodes into the DualSense state
type padMapper struct {
	abs     map[uint16]int32
	keys    map[uint16]bool
	info    map[uint16]absInfo
	slot    int
	slots   [touchMaxSlots]touchSlot
	touchX  absInfo // touchpad X and Y ranges
	touchY  absInfo
	clicked bool
	nextID  uint8
}

type touchSlot struct {
	tracking int32 // -1: no finger
	id       uint8
	x, y     int32
}

func newPadMapper(gamepad, touchpad evdevNode) *padMapper {
	m := &padMapper{abs: map[uint16]int32{}, keys: map[uint16]bool{}, info: map[uint16]absInfo{}}
	m.touchX = absInfo{Min: 0, Max: dualsense.TouchWidth - 1}
	m.touchY = absInfo{Min: 0, Max: omegaTouchHeight}
	if touchpad != nil {
		if i, ok := touchpad.AbsInfo(absMTPositionX); ok && i.Max > i.Min {
			m.touchX = i
		}
		if i, ok := touchpad.AbsInfo(absMTPositionY); ok && i.Max > i.Min {
			if i.Max < omegaTouchHeight {
				i.Max = omegaTouchHeight
			}
			m.touchY = i
		}
	}
	for i := range m.slots {
		m.slots[i].tracking = -1
	}
	m.resync(gamepad, touchpad)
	return m
}

// resync reads the state the nodes are in now: at the start and after the kernel dropped events (SYN_DROPPED). The
// events in between are lost, so what is held, where the sticks are and which fingers rest is asked for directly.
func (m *padMapper) resync(gamepad, touchpad evdevNode) {
	for _, code := range []uint16{absX, absY, absRX, absRY, absZ, absRZ, absHat0X, absHat0Y} {
		if i, ok := gamepad.AbsInfo(code); ok {
			if i.Max > i.Min && code != absHat0X && code != absHat0Y {
				m.info[code] = i
			}
			m.abs[code] = i.Value
		}
	}
	if held, err := gamepad.Keys(); err == nil {
		m.keys = map[uint16]bool{}
		for _, k := range held {
			m.keys[k] = true
		}
	}
	if touchpad == nil {
		return
	}
	if held, err := touchpad.Keys(); err == nil {
		m.clicked = false
		for _, k := range held {
			if k == btnLeft {
				m.clicked = true
			}
		}
	}
	if i, ok := touchpad.AbsInfo(absMTSlot); ok {
		m.slot = int(i.Value)
	}
	ids, errID := touchpad.MTSlots(absMTTrackingID, touchMaxSlots)
	xs, errX := touchpad.MTSlots(absMTPositionX, touchMaxSlots)
	ys, errY := touchpad.MTSlots(absMTPositionY, touchMaxSlots)
	if errID != nil || errX != nil || errY != nil {
		return
	}
	for i := range m.slots {
		s := &m.slots[i]
		if ids[i] >= 0 && s.tracking < 0 {
			s.id = m.nextID
			m.nextID = (m.nextID + 1) & 0x7f
		}
		s.tracking, s.x, s.y = ids[i], xs[i], ys[i]
	}
}

// clearTouch lifts every finger and releases the press
func (m *padMapper) clearTouch() {
	for i := range m.slots {
		m.slots[i].tracking = -1
	}
	m.clicked = false
}

// gamepad applies an event of the gamepad node
func (m *padMapper) gamepad(ev inputEvent) {
	switch ev.Type {
	case evKey:
		m.keys[ev.Code] = ev.Value != 0
	case evAbs:
		m.abs[ev.Code] = ev.Value
	}
}

// touch applies an event of the touchpad node (multitouch protocol B)
func (m *padMapper) touch(ev inputEvent) {
	switch ev.Type {
	case evKey:
		if ev.Code == btnLeft {
			m.clicked = ev.Value != 0
		}
	case evAbs:
		switch ev.Code {
		case absMTSlot:
			m.slot = int(ev.Value)
		case absMTTrackingID:
			if m.slot < 0 || m.slot >= touchMaxSlots {
				return
			}
			s := &m.slots[m.slot]
			if ev.Value >= 0 && s.tracking < 0 {
				s.id = m.nextID // every new finger gets a new touch id, as the DualSense counts them
				m.nextID = (m.nextID + 1) & 0x7f
			}
			s.tracking = ev.Value
		case absMTPositionX:
			if m.slot >= 0 && m.slot < touchMaxSlots {
				m.slots[m.slot].x = ev.Value
			}
		case absMTPositionY:
			if m.slot >= 0 && m.slot < touchMaxSlots {
				m.slots[m.slot].y = ev.Value
			}
		}
	}
}

// scale maps v from info's range onto 0..top
func scale(v int32, info absInfo, top int) int {
	if info.Max <= info.Min {
		return 0
	}
	if v < info.Min {
		v = info.Min
	}
	if v > info.Max {
		v = info.Max
	}
	return int((int64(v-info.Min)*int64(top) + int64(info.Max-info.Min)/2) / int64(info.Max-info.Min))
}

func (m *padMapper) axis(code uint16) uint8 {
	info, ok := m.info[code]
	if !ok {
		if code == absZ || code == absRZ {
			return 0
		}
		return 128
	}
	return uint8(scale(m.abs[code], info, 255))
}

// hat combines the D-pad (as a hat or as buttons, xpad reports either) into the DualSense hat value
func (m *padMapper) hat() uint8 {
	x, y := m.abs[absHat0X], m.abs[absHat0Y]
	if m.keys[btnDpadLeft] {
		x = -1
	} else if m.keys[btnDpadRight] {
		x = 1
	}
	if m.keys[btnDpadUp] {
		y = -1
	} else if m.keys[btnDpadDown] {
		y = 1
	}
	switch {
	case x == 0 && y < 0:
		return dualsense.HatUp
	case x > 0 && y < 0:
		return dualsense.HatUpRight
	case x > 0 && y == 0:
		return dualsense.HatRight
	case x > 0 && y > 0:
		return dualsense.HatDownRight
	case x == 0 && y > 0:
		return dualsense.HatDown
	case x < 0 && y > 0:
		return dualsense.HatDownLeft
	case x < 0 && y == 0:
		return dualsense.HatLeft
	case x < 0 && y < 0:
		return dualsense.HatUpLeft
	}
	return dualsense.HatNone
}

// state builds the DualSense state; battery: percent and the controller's charge state (0 not charging, 1 charging,
// 2 full)
func (m *padMapper) state(battery, charging int) dualsense.State {
	s := dualsense.Neutral()
	s.LX, s.LY, s.RX, s.RY = m.axis(absX), m.axis(absY), m.axis(absRX), m.axis(absRY)
	s.L2, s.R2 = m.axis(absZ), m.axis(absRZ)
	if m.keys[btnTL2] {
		s.L2 = 255
	}
	if m.keys[btnTR2] {
		s.R2 = 255
	}
	s.Hat = m.hat()
	buttons := []struct {
		code uint16
		btn  dualsense.Buttons
	}{
		{btnSouth, dualsense.BtnCross}, {btnEast, dualsense.BtnCircle}, {btnNorth, dualsense.BtnSquare}, {btnWest, dualsense.BtnTriangle},
		{btnTL, dualsense.BtnL1}, {btnTR, dualsense.BtnR1}, {btnSelect, dualsense.BtnCreate}, {btnStart, dualsense.BtnOptions},
		{btnMode, dualsense.BtnPS}, {btnThumbL, dualsense.BtnL3}, {btnThumbR, dualsense.BtnR3},
	}
	for _, b := range buttons {
		if m.keys[b.code] {
			s.Buttons |= b.btn
		}
	}
	if s.L2 >= triggerDigitalAt {
		s.Buttons |= dualsense.BtnL2
	}
	if s.R2 >= triggerDigitalAt {
		s.Buttons |= dualsense.BtnR2
	}
	if m.clicked {
		s.Buttons |= dualsense.BtnTouchpad
	}
	for i, sl := range m.slots {
		s.Touch[i] = dualsense.Touch{
			Active: sl.tracking >= 0,
			ID:     sl.id,
			X:      uint16(scale(sl.x, m.touchX, dualsense.TouchWidth-1)),
			Y:      uint16(scale(sl.y, m.touchY, dualsense.TouchHeight-1)),
		}
	}
	s.Battery, s.Charge = battery, dualsense.Discharging
	if charging == 1 {
		s.Charge = dualsense.Charging
	} else if charging == 2 {
		s.Charge = dualsense.Full
	}
	return s
}

// padBridge runs the sessions of one OMEGA USB device
type padBridge struct {
	usbDir  string
	id      string // names the virtual controller (phys, MAC); the USB serial of the receiver or cable
	battery func() (level, charging int)
	enabled func() bool // false: the OMEGA stays the Xbox controller it is
	active  func(bool)  // tells the driver whether a session runs (battery entry)
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once

	// the battery shown, kept from the last reading: a controller that is not read yet or out of reach keeps its last
	// level (100 until the first one, rather than an empty battery the desktop would warn about)
	batMu      sync.Mutex
	batLevel   int
	batCharge  int
	lastRumble dualsense.Rumble
}

// startPadBridge starts the bridge for the USB device of hidrawPath; nil when that device cannot be found in sysfs
func startPadBridge(hidrawPath, id string, battery func() (int, int), enabled func() bool, active func(bool)) *padBridge {
	dir, err := usbDirOf(hidrawPath)
	if err != nil {
		logger.Log(logger.Fields{"error": err, "path": hidrawPath}).Warn("SCUF OMEGA: USB device not found, no DualSense for games")
		return nil
	}
	b := &padBridge{usbDir: dir, id: id, battery: battery, enabled: enabled, active: active,
		stop: make(chan struct{}), done: make(chan struct{}), batLevel: 100}
	go b.run()
	return b
}

// close ends the bridge and waits until the virtual controller is gone and the nodes are given back
func (b *padBridge) close() {
	if b == nil {
		return
	}
	b.once.Do(func() { close(b.stop) })
	<-b.done
}

// mac is a locally administered address derived from the id, the same for the same receiver or cable
func (b *padBridge) mac() [6]byte {
	sum := sha256.Sum256([]byte("everhub-omega-dualsense:" + b.id))
	var m [6]byte
	copy(m[:], sum[:6])
	m[0] = m[0]&0xfc | 0x02 // locally administered, unicast
	return m
}

// readBattery takes a new reading when the controller has one
func (b *padBridge) readBattery() {
	if b.battery == nil {
		return
	}
	level, charging := b.battery()
	if level < 0 {
		return
	}
	b.batMu.Lock()
	b.batLevel, b.batCharge = level, charging
	b.batMu.Unlock()
}

func (b *padBridge) shownBattery() (int, int) {
	b.batMu.Lock()
	defer b.batMu.Unlock()
	return b.batLevel, b.batCharge
}

func (b *padBridge) run() {
	defer close(b.done)
	var retryAt time.Time
	var lastNote string
	note := func(msg string, fields logger.Fields) { // each reason once, until something else happens
		if msg != lastNote {
			lastNote = msg
			fields["id"] = b.id
			logger.Log(fields).Warn(msg)
		}
	}
	for {
		if !b.wait(bridgeScanEvery) {
			return
		}
		if !b.enabled() || time.Now().Before(retryAt) {
			continue
		}
		nodes, ok := findPadNodes(b.usbDir)
		if !ok {
			continue
		}
		if !nodeHidden(nodes.gamepad) {
			note("SCUF OMEGA: its Xbox pad is open to the desktop user, so games would see two controllers; it stays an Xbox controller. Turn the controller off and on (EverHub must be running) to show it as a DualSense",
				logger.Fields{"gamepad": nodes.gamepad})
			continue
		}
		gone, err := b.session(nodes)
		if err != nil && !gone {
			retryAt = time.Now().Add(bridgeRetryAfter)
			note("SCUF OMEGA: no DualSense for games, the controller stays an Xbox controller", logger.Fields{"error": err})
			continue
		}
		lastNote = ""
	}
}

// wait sleeps d; false when the bridge is closed meanwhile
func (b *padBridge) wait(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-b.stop:
		return false
	case <-t.C:
		return true
	}
}

type nodeEvent struct {
	touch bool
	ev    inputEvent
	raw   *rawTouch // a touchpad report read from the hidraw node
	err   error
}

// session runs one virtual controller for the nodes until a node goes away (gone), the kernel stops the virtual
// controller, or the bridge is closed. The nodes are taken first: when that fails nothing was made, and when the
// virtual controller cannot be made they are given back, so the OMEGA is left as it was in both cases.
func (b *padBridge) session(nodes padNodes) (gone bool, err error) {
	gp, err := openEvdev(nodes.gamepad, true)
	if err != nil {
		return false, fmt.Errorf("open %s: %w", nodes.gamepad, err)
	}
	defer gp.Close()
	if err := gp.Grab(); err != nil {
		return false, fmt.Errorf("take %s: %w", nodes.gamepad, err)
	}
	var tp evdevNode
	if nodes.touchpad != "" {
		if t, err := openEvdev(nodes.touchpad, false); err == nil {
			if err := t.Grab(); err == nil {
				tp = t
			} else {
				_ = t.Close() // without the touchpad the gamepad still works; the touchpad stays a mouse touchpad
			}
		}
	}
	if tp != nil {
		defer tp.Close()
	}
	// the fingers come from the touchpad's raw reports where they can be read (the kernel's touchpad node keeps lifted
	// fingers down, see padbridge_rawtouch.go); its node stays taken so the desktop does not use the pad as well
	var raw rawNode
	if tp != nil && nodes.touchRaw != "" {
		if r, err := openRaw(nodes.touchRaw); err == nil {
			raw = r
			defer raw.Close()
		}
	}

	rumble := make(chan dualsense.Rumble, 1)
	pad, err := createPad(dualsense.Config{
		// shown as the SCUF OMEGA (desktop, battery indicator, game controller lists); games, SDL, Steam, Wine and the
		// kernel take it for a DualSense by its USB ids, not by its name
		Name: productController,
		Phys: "everhub/scufomega/" + filepath.Base(b.usbDir),
		MAC:  b.mac(),
		OnRumble: func(r dualsense.Rumble) {
			select { // only the newest matters
			case <-rumble:
			default:
			}
			rumble <- r
		},
	})
	if err != nil {
		return false, fmt.Errorf("virtual DualSense: %w", err)
	}
	defer pad.Close()

	m := newPadMapper(gp, tp)
	touchState := tp // where a resync reads the touchpad from
	if raw != nil {
		// the kernel's slots may hold fingers that were lifted long ago: the pad starts empty, its next report fills it
		touchState = nil
		m.clearTouch()
	}
	b.readBattery()
	if b.active != nil {
		b.active(true)
		defer b.active(false)
	}
	logger.Log(logger.Fields{"id": b.id, "gamepad": nodes.gamepad, "touchpad": nodes.touchpad, "touchRaw": raw != nil}).Info("SCUF OMEGA: shown to games as a DualSense")

	events := make(chan nodeEvent, 256)
	readersStop := make(chan struct{})
	var readers sync.WaitGroup
	read := func(n evdevNode, touch bool) {
		defer readers.Done()
		buf := make([]inputEvent, 64)
		for {
			select {
			case <-readersStop:
				return
			default:
			}
			c, err := n.Read(buf)
			if err != nil {
				select {
				case events <- nodeEvent{touch: touch, err: err}:
				case <-readersStop:
				}
				return
			}
			for _, ev := range buf[:c] {
				select {
				case events <- nodeEvent{touch: touch, ev: ev}:
				case <-readersStop:
					return
				}
			}
		}
	}
	readers.Add(1)
	go read(gp, false)
	if tp != nil {
		readers.Add(1)
		go read(tp, true)
	}
	if raw != nil {
		readers.Add(1)
		go func() {
			defer readers.Done()
			buf := make([]byte, 64)
			var last rawTouch
			first := true
			for {
				select {
				case <-readersStop:
					return
				default:
				}
				n, err := raw.Read(buf)
				if err != nil {
					select {
					case events <- nodeEvent{touch: true, err: err}:
					case <-readersStop:
					}
					return
				}
				t, ok := parseTouchReport(buf[:n])
				if !ok || (!first && t.equal(last)) {
					continue // the pad reports all the time; only a change is passed on
				}
				first, last = false, t
				select {
				case events <- nodeEvent{touch: true, raw: &t}:
				case <-readersStop:
					return
				}
			}
		}()
	}
	defer func() {
		close(readersStop)
		readers.Wait()
	}()

	send := func() { _ = pad.Send(m.state(b.shownBattery())) }
	stopRumble := func() {
		if b.lastRumble != (dualsense.Rumble{}) {
			_ = gp.Rumble(0, 0)
			b.lastRumble = dualsense.Rumble{}
		}
	}
	defer stopRumble()
	send()
	tick := time.NewTicker(bridgeTick)
	defer tick.Stop()
	rumbleWarned := false // a rumble that fails is logged once per session
	dropped := [2]bool{}  // per node: events were dropped, wait for the next SYN_REPORT and read the state again
	for {
		select {
		case <-b.stop:
			return false, nil
		case <-pad.Done():
			return false, errors.New("the kernel stopped the virtual DualSense")
		case e := <-events:
			if e.err != nil {
				logger.Log(logger.Fields{"id": b.id, "error": e.err}).Info("SCUF OMEGA: controller gone, DualSense for games removed")
				return true, nil
			}
			if e.raw != nil {
				m.raw(*e.raw)
				send()
				continue
			}
			if e.touch && raw != nil {
				continue // the fingers and the press come from the raw reports
			}
			which := 0
			if e.touch {
				which = 1
			}
			if e.ev.Type == evSyn {
				switch e.ev.Code {
				case synDropped:
					dropped[which] = true
				case synReport:
					if dropped[which] {
						dropped[which] = false
						m.resync(gp, touchState)
					}
					send()
				}
				continue
			}
			if dropped[which] {
				continue // the events of a dropped frame are incomplete; the resync reads the state instead
			}
			if e.touch {
				m.touch(e.ev)
			} else {
				m.gamepad(e.ev)
			}
		case r := <-rumble:
			if r == b.lastRumble {
				continue // light and audio reports repeat the rumble state; nothing changed
			}
			b.lastRumble = r
			if err := gp.Rumble(uint16(r.Left)*257, uint16(r.Right)*257); err != nil && !rumbleWarned {
				rumbleWarned = true
				logger.Log(logger.Fields{"id": b.id, "error": err}).Warn("SCUF OMEGA: rumble not passed on")
			}
		case <-tick.C:
			if !b.enabled() { // the Xbox flag was set: give the nodes back
				logger.Log(logger.Fields{"id": b.id}).Info("SCUF OMEGA: shown to games as an Xbox controller again")
				return false, nil
			}
			b.readBattery()
			send() // the battery may have changed; Send skips an equal state until its keep-alive is due
			_ = pad.Tick()
		}
	}
}
