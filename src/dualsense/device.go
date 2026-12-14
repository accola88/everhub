package dualsense

// Package dualsense makes a virtual DualSense (Sony 054c:0ce6, on the USB bus) through /dev/uhid. The kernel's driver
// hid-playstation takes it like a real controller: games, SDL, Steam and Wine see a PS5 controller with its touchpad.
//
// The owner sends the state of its controller with Send; the controller's answers to the kernel (feature reports) are
// given here, and the rumble games ask for comes back through Config.OnRumble. Done is closed when the kernel stops the
// device (its driver gave up on it); Close removes the device.
//
// uhid events (include/uapi/linux/uhid.h) are a 32-bit type followed by a packed union; offsets below are from the
// start of the event. EverHub's own code; the layout of the reports is documented in report.go, feature.go, output.go.
// License: GPL-3.0 or later

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// uhid event types
const (
	uhidDestroy        = 1
	uhidStart          = 2
	uhidStop           = 3
	uhidOpen           = 4
	uhidClose          = 5
	uhidOutput         = 6
	uhidGetReport      = 9
	uhidGetReportReply = 10
	uhidCreate2        = 11
	uhidInput2         = 12
	uhidSetReport      = 13
	uhidSetReportReply = 14

	uhidEventSize  = 4380 // sizeof(struct uhid_event)
	uhidDataMax    = 4096
	uhidFeature    = 0 // rtype of GET_REPORT / SET_REPORT
	busUSB         = 0x03
	errnoIO        = 5 // EIO: a report the controller does not have
	sonyVendor     = 0x054c
	dsProduct      = 0x0ce6
	dsVersion      = 0x0100
	keepAliveEvery = 100 * time.Millisecond // a state that does not change is sent again this often
	readyTimeout   = 5 * time.Second        // the kernel driver has this long to take the device
	readyPoll      = 25 * time.Millisecond
	driverName     = "playstation" // hid-playstation
	defaultName    = "Sony Interactive Entertainment DualSense Wireless Controller"
)

// file is the open /dev/uhid: one event per Read, Read returns 0 when nothing came within its poll time. Tests replace it.
type file interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Close() error
}

var (
	// openUhid opens /dev/uhid; replaced in tests
	openUhid = openUhidFile
	// sysRoot is where driverBound looks; tests point it at a fake tree
	sysRoot = "/sys"
)

// driverBound tells whether the uhid device with this uniq (its MAC address) is taken by hid-playstation: the driver
// link appears only when its probe succeeded. The kernel starts a device (UHID_START) before the driver has read the
// controller's reports, and a probe that fails after that stops it again, so the start alone proves nothing.
var driverBound = func(uniq string) bool {
	dirs, _ := filepath.Glob(filepath.Join(sysRoot, "devices", "virtual", "misc", "uhid", fmt.Sprintf("0003:%04X:%04X.*", sonyVendor, dsProduct)))
	for _, dir := range dirs {
		ev, err := os.ReadFile(filepath.Join(dir, "uevent"))
		if err != nil || !strings.Contains("\n"+string(ev), "\nHID_UNIQ="+uniq+"\n") {
			continue
		}
		link, err := os.Readlink(filepath.Join(dir, "driver"))
		return err == nil && filepath.Base(link) == driverName
	}
	return false
}

// Config describes the virtual controller
type Config struct {
	Name     string // device name (hidraw and input devices); defaultName when empty
	Phys     string // physical path, for telling several controllers apart
	MAC      [6]byte
	OnRumble func(Rumble) // called on the event goroutine; must not block
}

// Device is a virtual DualSense
type Device struct {
	cfg     Config
	f       file
	writeMu sync.Mutex // one event written at a time; taken before mu

	mu       sync.Mutex
	started  bool
	stateSet bool
	state    State
	seq      uint8
	ts       uint32
	lastSent time.Time
	startCh  chan struct{} // closed when the kernel started the device
	gone     chan struct{} // closed when the kernel stopped it or /dev/uhid failed
	goneOnce sync.Once

	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// ErrNotStarted: the kernel's DualSense driver did not take the device in time
var ErrNotStarted = errors.New("virtual DualSense was not taken by the kernel's DualSense driver")

// Create makes the virtual controller and waits until the kernel's DualSense driver took it
func Create(cfg Config) (*Device, error) {
	if cfg.Name == "" {
		cfg.Name = defaultName
	}
	f, err := openUhid()
	if err != nil {
		return nil, err
	}
	d := &Device{cfg: cfg, f: f, state: Neutral(), startCh: make(chan struct{}), gone: make(chan struct{}),
		stop: make(chan struct{}), done: make(chan struct{})}
	if err := d.write(d.createEvent()); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("create virtual DualSense: %w", err)
	}
	go d.run()
	deadline := time.NewTimer(readyTimeout)
	defer deadline.Stop()
	select {
	case <-d.startCh:
	case <-d.gone:
		d.Close()
		return nil, ErrNotStarted
	case <-deadline.C:
		d.Close()
		return nil, ErrNotStarted
	}
	uniq := macText(cfg.MAC)
	tick := time.NewTicker(readyPoll)
	defer tick.Stop()
	for !driverBound(uniq) {
		select {
		case <-d.gone: // the driver's probe failed after the start
			d.Close()
			return nil, ErrNotStarted
		case <-deadline.C:
			d.Close()
			return nil, ErrNotStarted
		case <-tick.C:
		}
	}
	return d, nil
}

func (d *Device) createEvent() []byte {
	ev := make([]byte, uhidEventSize)
	binary.NativeEndian.PutUint32(ev[0:], uhidCreate2)
	copy(ev[4:4+127], d.cfg.Name)
	copy(ev[132:132+63], d.cfg.Phys)
	copy(ev[196:196+63], macText(d.cfg.MAC))
	binary.NativeEndian.PutUint16(ev[260:], uint16(len(usbDescriptor)))
	binary.NativeEndian.PutUint16(ev[262:], busUSB)
	binary.NativeEndian.PutUint32(ev[264:], sonyVendor)
	binary.NativeEndian.PutUint32(ev[268:], dsProduct)
	binary.NativeEndian.PutUint32(ev[272:], dsVersion)
	binary.NativeEndian.PutUint32(ev[276:], 0)
	copy(ev[280:], usbDescriptor)
	return ev
}

// macText is the MAC address as the kernel prints it (uniq of the device)
func macText(m [6]byte) string {
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", m[0], m[1], m[2], m[3], m[4], m[5])
}

// Done is closed when the device is gone on the kernel's side: its driver stopped it, or /dev/uhid failed
func (d *Device) Done() <-chan struct{} { return d.gone }

func (d *Device) markGone() { d.goneOnce.Do(func() { close(d.gone) }) }

// Send gives the controller's state to the kernel. A state equal to the last one is sent again only every
// keepAliveEvery (Tick does that).
func (d *Device) Send(s State) error {
	d.mu.Lock()
	if s == d.state && d.stateSet && time.Since(d.lastSent) < keepAliveEvery {
		d.mu.Unlock()
		return nil
	}
	d.state, d.stateSet = s, true
	d.mu.Unlock()
	return d.sendState()
}

// Tick sends the last state again when nothing was sent for keepAliveEvery: a controller reports continuously, and
// some readers count a controller that stays silent as gone
func (d *Device) Tick() error {
	d.mu.Lock()
	due := time.Since(d.lastSent) >= keepAliveEvery
	d.mu.Unlock()
	if !due {
		return nil
	}
	return d.sendState()
}

// sendState writes the current state; the write lock is held from the sequence number to the write, so reports
// reach the kernel in the order of their numbers
func (d *Device) sendState() error {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	d.mu.Lock()
	if !d.started {
		d.mu.Unlock()
		return nil // the kernel refuses input before the device was started; the state goes out with the next one
	}
	now := time.Now()
	if !d.lastSent.IsZero() {
		d.ts += uint32(now.Sub(d.lastSent).Microseconds() * 3) // 0.33 µs units
	}
	d.seq++
	ev := make([]byte, 6+inputReportSize)
	binary.NativeEndian.PutUint32(ev[0:], uhidInput2)
	binary.NativeEndian.PutUint16(ev[4:], inputReportSize)
	d.state.encode(ev[6:], d.seq, d.ts)
	d.lastSent = now
	d.mu.Unlock()
	return d.writeLocked(ev)
}

func (d *Device) write(ev []byte) error {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	return d.writeLocked(ev)
}

func (d *Device) writeLocked(ev []byte) error {
	n, err := d.f.Write(ev)
	if err != nil {
		return err
	}
	if n != len(ev) {
		return fmt.Errorf("short uhid write: %d of %d bytes", n, len(ev))
	}
	return nil
}

// run answers the kernel until Close
func (d *Device) run() {
	defer close(d.done)
	defer d.markGone()
	buf := make([]byte, uhidEventSize)
	for {
		select {
		case <-d.stop:
			return
		default:
		}
		n, err := d.f.Read(buf)
		if err != nil {
			return
		}
		if n < 4 {
			continue
		}
		d.handle(buf[:n])
	}
}

func (d *Device) handle(ev []byte) {
	switch binary.NativeEndian.Uint32(ev[0:]) {
	case uhidStart:
		d.mu.Lock()
		first := !d.started
		d.started = true
		d.mu.Unlock()
		if first {
			close(d.startCh)
			_ = d.sendState()
		}
	case uhidStop:
		d.mu.Lock()
		was := d.started
		d.started = false
		d.mu.Unlock()
		if was {
			d.markGone()
		}
	case uhidGetReport:
		if len(ev) < 10 {
			return
		}
		id := binary.NativeEndian.Uint32(ev[4:])
		rnum, rtype := ev[8], ev[9]
		var data []byte
		if rtype == uhidFeature {
			data = featureReport(rnum, d.cfg.MAC)
		}
		reply := make([]byte, 12+len(data))
		binary.NativeEndian.PutUint32(reply[0:], uhidGetReportReply)
		binary.NativeEndian.PutUint32(reply[4:], id)
		if data == nil {
			binary.NativeEndian.PutUint16(reply[8:], errnoIO)
		} else {
			binary.NativeEndian.PutUint16(reply[10:], uint16(len(data)))
			copy(reply[12:], data)
		}
		_ = d.write(reply)
	case uhidSetReport:
		if len(ev) < 8 {
			return
		}
		// accepted and ignored: a real controller stores settings here that the virtual one does not have
		reply := make([]byte, 10)
		binary.NativeEndian.PutUint32(reply[0:], uhidSetReportReply)
		binary.NativeEndian.PutUint32(reply[4:], binary.NativeEndian.Uint32(ev[4:]))
		_ = d.write(reply)
	case uhidOutput:
		if len(ev) < 4+uhidDataMax+2 {
			return
		}
		size := int(binary.NativeEndian.Uint16(ev[4+uhidDataMax:]))
		if size > uhidDataMax {
			return
		}
		if r, ok := parseOutput(ev[4 : 4+size]); ok && d.cfg.OnRumble != nil {
			d.cfg.OnRumble(r)
		}
	}
}

// Close removes the virtual controller (games see it unplugged)
func (d *Device) Close() {
	d.once.Do(func() {
		close(d.stop)
		ev := make([]byte, 4)
		binary.NativeEndian.PutUint32(ev, uhidDestroy)
		_ = d.write(ev)
		<-d.done // the reader returns within its poll time
		_ = d.f.Close()
	})
}
