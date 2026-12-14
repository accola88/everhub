package scufomega

// License: GPL-3.0 or later
//
// The evdev side of the DualSense bridge (padbridge.go): the gamepad and touchpad nodes of the OMEGA, opened by the
// service, taken exclusively (EVIOCGRAB: no other reader, also not the desktop or the joystick node, gets their events
// while EverHub holds them; closing the node, also when the service ends, gives them back) and read. The rumble games
// ask for goes back to the gamepad node as a force-feedback effect of the kernel's xpad driver.

import (
	"encoding/binary"
	"errors"
	"unsafe"

	"golang.org/x/sys/unix"
)

// linux/input.h
const (
	evSyn         = 0x00
	evKey         = 0x01
	evAbs         = 0x03
	evFF          = 0x15
	synReport     = 0
	synDropped    = 3
	ffRumble      = 0x50
	inputEventLen = 24 // struct input_event on 64-bit: timeval (16), type, code, value

	eviocgrab   = 0x40044590 // _IOW('E', 0x90, int)
	eviocgabs   = 0x80184540 // _IOR('E', 0x40 + abs, struct input_absinfo)
	eviocsff    = 0x40304580 // _IOW('E', 0x80, struct ff_effect)
	eviocgkey   = 0x80604518 // _IOC(_IOC_READ, 'E', 0x18, 96): the keys held now, KEY_MAX+1 bits
	keyBytes    = 96
	ffEffectLen = 48 // struct ff_effect on 64-bit
	nodePollMs  = 200
)

type inputEvent struct {
	Type, Code uint16
	Value      int32
}

type absInfo struct{ Value, Min, Max int32 }

// evdevNode is an open evdev node; tests replace it (openEvdev)
type evdevNode interface {
	// Read returns the events that came within the poll time (0 when none); an error means the node is gone
	Read(evs []inputEvent) (int, error)
	Grab() error
	AbsInfo(code uint16) (absInfo, bool)
	// Keys returns the codes of the keys held now
	Keys() ([]uint16, error)
	// MTSlots returns the value of a multitouch code in each of the first n slots
	MTSlots(code uint16, n int) ([]int32, error)
	Rumble(strong, weak uint16) error
	Close() error
}

var openEvdev = openEvdevFile

type evdevFile struct {
	fd       int
	effectID int16 // the uploaded rumble effect, -1 before the first
	buf      []byte
}

func openEvdevFile(path string, write bool) (evdevNode, error) {
	mode := unix.O_RDONLY
	if write {
		mode = unix.O_RDWR
	}
	fd, err := unix.Open(path, mode|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return &evdevFile{fd: fd, effectID: -1, buf: make([]byte, 64*inputEventLen)}, nil
}

func (e *evdevFile) Read(evs []inputEvent) (int, error) {
	fds := []unix.PollFd{{Fd: int32(e.fd), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, nodePollMs)
	if err != nil {
		if errors.Is(err, unix.EINTR) {
			return 0, nil
		}
		return 0, err
	}
	if n == 0 {
		return 0, nil
	}
	if fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 && fds[0].Revents&unix.POLLIN == 0 {
		return 0, unix.ENODEV
	}
	max := len(evs) * inputEventLen
	if max > len(e.buf) {
		max = len(e.buf) - len(e.buf)%inputEventLen
	}
	r, err := unix.Read(e.fd, e.buf[:max])
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if r == 0 {
		return 0, unix.ENODEV
	}
	count := r / inputEventLen
	for i := 0; i < count; i++ {
		b := e.buf[i*inputEventLen:]
		evs[i] = inputEvent{Type: binary.NativeEndian.Uint16(b[16:]), Code: binary.NativeEndian.Uint16(b[18:]), Value: int32(binary.NativeEndian.Uint32(b[20:]))}
	}
	return count, nil
}

func (e *evdevFile) Grab() error { return unix.IoctlSetInt(e.fd, eviocgrab, 1) }

func (e *evdevFile) AbsInfo(code uint16) (absInfo, bool) {
	var info [6]int32 // value, minimum, maximum, fuzz, flat, resolution
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(e.fd), uintptr(eviocgabs+uint32(code)), uintptr(unsafe.Pointer(&info[0])))
	if errno != 0 {
		return absInfo{}, false
	}
	return absInfo{Value: info[0], Min: info[1], Max: info[2]}, true
}

func (e *evdevFile) Keys() ([]uint16, error) {
	var bits [keyBytes]byte
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(e.fd), eviocgkey, uintptr(unsafe.Pointer(&bits[0]))); errno != 0 {
		return nil, errno
	}
	var held []uint16
	for i, b := range bits {
		for bit := 0; bit < 8; bit++ {
			if b&(1<<bit) != 0 {
				held = append(held, uint16(i*8+bit))
			}
		}
	}
	return held, nil
}

// MTSlots: EVIOCGMTSLOTS(len) = _IOC(_IOC_READ, 'E', 0x0a, len) with the code followed by one int32 per slot
func (e *evdevFile) MTSlots(code uint16, n int) ([]int32, error) {
	buf := make([]int32, n+1)
	buf[0] = int32(code)
	req := uintptr(2<<30 | uint32(4*(n+1))<<16 | 0x45<<8 | 0x0a)
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(e.fd), req, uintptr(unsafe.Pointer(&buf[0]))); errno != 0 {
		return nil, errno
	}
	return buf[1:], nil
}

// Rumble uploads (the first time) or updates the rumble effect and plays it; both 0 stops it
func (e *evdevFile) Rumble(strong, weak uint16) error {
	if strong == 0 && weak == 0 {
		if e.effectID < 0 {
			return nil
		}
		return e.play(0)
	}
	var effect [ffEffectLen]byte
	binary.NativeEndian.PutUint16(effect[0:], ffRumble)
	binary.NativeEndian.PutUint16(effect[2:], uint16(e.effectID))
	// direction, trigger and replay stay 0: no delay, played until changed or stopped
	binary.NativeEndian.PutUint16(effect[16:], strong)
	binary.NativeEndian.PutUint16(effect[18:], weak)
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(e.fd), eviocsff, uintptr(unsafe.Pointer(&effect[0])))
	if errno != 0 {
		return errno
	}
	e.effectID = int16(binary.NativeEndian.Uint16(effect[2:]))
	return e.play(1)
}

func (e *evdevFile) play(value int32) error {
	var ev [inputEventLen]byte
	binary.NativeEndian.PutUint16(ev[16:], evFF)
	binary.NativeEndian.PutUint16(ev[18:], uint16(e.effectID))
	binary.NativeEndian.PutUint32(ev[20:], uint32(value))
	_, err := unix.Write(e.fd, ev[:])
	return err
}

// Close gives the node back (the grab ends with the file, and so do the effects this file uploaded)
func (e *evdevFile) Close() error { return unix.Close(e.fd) }
