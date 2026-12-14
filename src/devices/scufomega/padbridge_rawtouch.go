package scufomega

// License: GPL-3.0 or later
//
// The OMEGA's touchpad read from its raw HID reports instead of the kernel's touchpad node.
//
// The touchpad describes itself as a Windows precision touchpad (report 0x02, from its report descriptor): two finger
// fields of confidence, tip switch, contact id (3 bits), X (0..1920) and Y (declared 0..900, sent up to 1079), then scan
// time, contact count and the button. When a finger is lifted the controller leaves it out of the next report (the
// contact count drops) instead of reporting it once with the tip switch off. hid-multitouch releases a finger only on
// the tip switch or when reports stop for a while, and the OMEGA sends reports all the time, so a lifted finger stays
// down in the kernel: both slots fill up, and a new finger finds none (touches are not recognised, the desktop sees
// jumps). Read from the raw report, the contact count says which fingers are down.
//
//	byte 0      report id 0x02
//	byte 1      finger 1: bit 0 confidence, bit 1 tip switch, bits 2-4 contact id
//	bytes 2-3   finger 1 X (little endian), 4-5 finger 1 Y
//	byte 6      finger 2 flags, 7-8 X, 9-10 Y
//	bytes 11-12 scan time
//	byte 13     contact count: the first n finger fields are valid
//	byte 14     bit 0 button (the press of the pad)

import (
	"errors"

	"golang.org/x/sys/unix"
)

const (
	touchReportID  = 0x02
	touchReportLen = 15
)

type rawFinger struct {
	id   uint8
	x, y int32
}

// rawTouch is what one touchpad report says
type rawTouch struct {
	fingers []rawFinger // the fingers on the pad (tip switch and confidence set), at most two
	button  bool
}

// parseTouchReport reads a touchpad report; ok is false for any other report of the interface (keyboard, media keys)
func parseTouchReport(b []byte) (t rawTouch, ok bool) {
	if len(b) < touchReportLen || b[0] != touchReportID {
		return rawTouch{}, false
	}
	count := int(b[13])
	if count > 2 {
		count = 2
	}
	for i := 0; i < count; i++ {
		f := b[1+5*i:]
		confidence, tip := f[0]&0x01 != 0, f[0]&0x02 != 0
		if !confidence || !tip {
			continue // a palm, or a finger that is being lifted
		}
		t.fingers = append(t.fingers, rawFinger{
			id: (f[0] >> 2) & 0x07,
			x:  int32(uint16(f[1]) | uint16(f[2])<<8),
			y:  int32(uint16(f[3]) | uint16(f[4])<<8),
		})
	}
	t.button = b[14]&0x01 != 0
	return t, true
}

func (t rawTouch) equal(o rawTouch) bool {
	if t.button != o.button || len(t.fingers) != len(o.fingers) {
		return false
	}
	for i := range t.fingers {
		if t.fingers[i] != o.fingers[i] {
			return false
		}
	}
	return true
}

// raw applies a touchpad report: each finger keeps its DualSense slot while it stays on the pad (by its contact id), a
// finger that is no longer in the report is lifted, a new one takes a free slot and a new touch id
func (m *padMapper) raw(t rawTouch) {
	m.clicked = t.button
	down := map[int32]rawFinger{}
	for _, f := range t.fingers {
		down[int32(f.id)] = f
	}
	for i := range m.slots { // lift what is gone
		s := &m.slots[i]
		if s.tracking >= 0 {
			if _, ok := down[s.tracking]; !ok {
				s.tracking = -1
			}
		}
	}
	for _, f := range t.fingers {
		slot := -1
		for i := range m.slots {
			if m.slots[i].tracking == int32(f.id) {
				slot = i
				break
			}
		}
		if slot < 0 {
			for i := range m.slots {
				if m.slots[i].tracking < 0 {
					slot = i
					m.slots[i].id = m.nextID
					m.nextID = (m.nextID + 1) & 0x7f
					break
				}
			}
		}
		if slot < 0 {
			continue
		}
		m.slots[slot].tracking, m.slots[slot].x, m.slots[slot].y = int32(f.id), f.x, f.y
	}
}

// rawNode is an open hidraw node; tests replace it (openRaw)
type rawNode interface {
	// Read returns one report, or 0 when none came within the poll time; an error means the node is gone
	Read(p []byte) (int, error)
	Close() error
}

var openRaw = openRawFile

type rawFile struct{ fd int }

func openRawFile(path string) (rawNode, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return &rawFile{fd: fd}, nil
}

func (r *rawFile) Read(p []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(r.fd), Events: unix.POLLIN}}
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
	c, err := unix.Read(r.fd, p)
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
		return 0, nil
	}
	if err == nil && c == 0 {
		return 0, unix.ENODEV
	}
	return c, err
}

func (r *rawFile) Close() error { return unix.Close(r.fd) }
