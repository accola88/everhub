package gc553g2

// Package: gc553g2
// V4L2 access to the video node of the card (/dev/videoN, created by uvcvideo). Unlike the command channel of the card
// (usbfs.go) this never takes the card away from the video driver: it only uses the ordinary V4L2 query and control
// ioctls of the node, which work while a capture program (OBS) streams. Nothing here starts streaming or changes the
// capture format: no VIDIOC_STREAMON, VIDIOC_S_FMT, VIDIOC_REQBUFS (a test checks that every request the code makes is one
// of the eight ioctls below).
//
// The structures and ioctl numbers follow <linux/videodev2.h> for the architectures with the generic ioctl layout
// (amd64, arm64, 386, arm, riscv64); v4l2_test.go checks the sizes and the numbers against the values of the kernel header.
// The structures that hold a union are written with the union as an array of 32 bit words (the way they are laid out).
// License: GPL-3.0 or later

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	v4l2IocType = 'V'

	v4l2BufTypeVideoCapture = 1

	v4l2CapVideoCapture = 0x00000001
	v4l2CapDeviceCaps   = 0x80000000

	v4l2FmtFlagCompressed = 0x00000001

	v4l2FrmSizeDiscrete   = 1
	v4l2FrmSizeContinuous = 2
	v4l2FrmSizeStepwise   = 3

	v4l2FrmIvalDiscrete   = 1
	v4l2FrmIvalContinuous = 2
	v4l2FrmIvalStepwise   = 3

	v4l2CtrlTypeInteger = 1
	v4l2CtrlTypeBoolean = 2
	v4l2CtrlTypeMenu    = 3

	v4l2CtrlFlagDisabled = 0x0001
	v4l2CtrlFlagGrabbed  = 0x0002
	v4l2CtrlFlagReadOnly = 0x0004
	v4l2CtrlFlagInactive = 0x0010
	v4l2CtrlFlagWrite    = 0x0040 // write only

	v4l2PixFmtBigEndian = 1 << 31

	// the loops stop here, whatever the driver answers
	v4l2MaxFormats   = 64
	v4l2MaxSizes     = 256
	v4l2MaxIntervals = 128
	v4l2MaxMenu      = 64
)

// v4l2Capability is struct v4l2_capability
type v4l2Capability struct {
	Driver       [16]byte
	Card         [32]byte
	BusInfo      [32]byte
	Version      uint32
	Capabilities uint32
	DeviceCaps   uint32
	Reserved     [3]uint32
}

// v4l2FmtDesc is struct v4l2_fmtdesc
type v4l2FmtDesc struct {
	Index       uint32
	Type        uint32
	Flags       uint32
	Description [32]byte
	PixelFormat uint32
	MbusCode    uint32
	Reserved    [3]uint32
}

// v4l2FrmSizeEnum is struct v4l2_frmsizeenum. Union: discrete = width, height; stepwise = min_width, max_width,
// step_width, min_height, max_height, step_height.
type v4l2FrmSizeEnum struct {
	Index       uint32
	PixelFormat uint32
	Type        uint32
	Union       [6]uint32
	Reserved    [2]uint32
}

// v4l2FrmIvalEnum is struct v4l2_frmivalenum. Union: discrete = a v4l2_fract (numerator, denominator); stepwise = min,
// max and step, each a v4l2_fract.
type v4l2FrmIvalEnum struct {
	Index       uint32
	PixelFormat uint32
	Width       uint32
	Height      uint32
	Type        uint32
	Union       [6]uint32
	Reserved    [2]uint32
}

// v4l2QueryCtrl is struct v4l2_queryctrl
type v4l2QueryCtrl struct {
	ID       uint32
	Type     uint32
	Name     [32]byte
	Minimum  int32
	Maximum  int32
	Step     int32
	Default  int32
	Flags    uint32
	Reserved [2]uint32
}

// v4l2QueryMenu is struct v4l2_querymenu (packed in the header; every member is 4 byte aligned anyway, so the layout is
// the natural one). The union holds the name of a menu entry (an integer menu would hold a 64 bit value there).
type v4l2QueryMenu struct {
	ID       uint32
	Index    uint32
	Name     [32]byte
	Reserved uint32
}

// v4l2Control is struct v4l2_control
type v4l2Control struct {
	ID    uint32
	Value int32
}

// the ioctl numbers (generic layout, see ioc in usbfs.go)
var (
	vidiocQueryCap           = ioc(iocRead, v4l2IocType, 0, unsafe.Sizeof(v4l2Capability{}))
	vidiocEnumFmt            = ioc(iocRead|iocWrite, v4l2IocType, 2, unsafe.Sizeof(v4l2FmtDesc{}))
	vidiocGCtrl              = ioc(iocRead|iocWrite, v4l2IocType, 27, unsafe.Sizeof(v4l2Control{}))
	vidiocSCtrl              = ioc(iocRead|iocWrite, v4l2IocType, 28, unsafe.Sizeof(v4l2Control{}))
	vidiocQueryCtrl          = ioc(iocRead|iocWrite, v4l2IocType, 36, unsafe.Sizeof(v4l2QueryCtrl{}))
	vidiocQueryMenu          = ioc(iocRead|iocWrite, v4l2IocType, 37, unsafe.Sizeof(v4l2QueryMenu{}))
	vidiocEnumFrameSizes     = ioc(iocRead|iocWrite, v4l2IocType, 74, unsafe.Sizeof(v4l2FrmSizeEnum{}))
	vidiocEnumFrameIntervals = ioc(iocRead|iocWrite, v4l2IocType, 75, unsafe.Sizeof(v4l2FrmIvalEnum{}))
)

// v4l2Sys is what the V4L2 code needs from the operating system. Tests replace it with a fake: no test ever opens a real
// video node.
type v4l2Sys struct {
	open  func(path string) (int, error)
	close func(fd int) error
	ioctl func(fd int, req uintptr, arg unsafe.Pointer) error
	// rdev is the device number (major, minor) of the node the descriptor refers to
	rdev func(fd int) (major, minor uint32, err error)
}

func realV4l2Sys() v4l2Sys {
	return v4l2Sys{
		// read-write and non-blocking: the controls need write access, and nothing here waits for frames
		open: func(path string) (int, error) {
			for attempt := 0; ; attempt++ {
				fd, err := unix.Open(path, unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
				if !errors.Is(err, syscall.EINTR) || attempt >= eintrRetries {
					return fd, err
				}
			}
		},
		close: unix.Close,
		ioctl: func(fd int, req uintptr, arg unsafe.Pointer) error {
			// every V4L2 request used here can safely be repeated, so one that a signal interrupted is
			for attempt := 0; ; attempt++ {
				_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg))
				if errno == 0 {
					return nil
				}
				if errno != syscall.EINTR || attempt >= eintrRetries {
					return errno
				}
			}
		},
		rdev: func(fd int) (uint32, uint32, error) {
			var st unix.Stat_t
			if err := unix.Fstat(fd, &st); err != nil {
				return 0, 0, err
			}
			return unix.Major(uint64(st.Rdev)), unix.Minor(uint64(st.Rdev)), nil
		},
	}
}

// v4l2Node is an opened video node
type v4l2Node struct {
	sys  v4l2Sys
	fd   int
	path string
}

func (n *v4l2Node) close() { _ = n.sys.close(n.fd) }

func (n *v4l2Node) ioctl(req uintptr, arg unsafe.Pointer) error { return n.sys.ioctl(n.fd, req, arg) }

// cString is the text of a NUL terminated byte array
func cString(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// fourCC is the name of a pixel format code: its four characters, least significant byte first
func fourCC(code uint32) string {
	be := code&v4l2PixFmtBigEndian != 0
	code &^= v4l2PixFmtBigEndian
	b := []byte{byte(code), byte(code >> 8), byte(code >> 16), byte(code >> 24)}
	for i, c := range b {
		if c < 0x20 || c > 0x7e {
			b[i] = '?'
		}
	}
	s := strings.TrimRight(string(b), " ")
	if be {
		s += "-BE"
	}
	return s
}

// queryCap reads what the node can do
func (n *v4l2Node) queryCap() (v4l2Capability, error) {
	var c v4l2Capability
	err := n.ioctl(vidiocQueryCap, unsafe.Pointer(&c))
	return c, err
}

// caps are the capabilities of this node (not of the whole device): device_caps when the driver gives them
func (c v4l2Capability) caps() uint32 {
	if c.Capabilities&v4l2CapDeviceCaps != 0 {
		return c.DeviceCaps
	}
	return c.Capabilities
}

// isCapture tells a video capture node from the metadata node (and from the other nodes a device can have)
func (c v4l2Capability) isCapture() bool { return c.caps()&v4l2CapVideoCapture != 0 }

// fps is the frame rate of a frame interval (seconds per frame), rounded to two decimals (29.97, 119.88)
func fps(numerator, denominator uint32) float64 {
	if numerator == 0 || denominator == 0 {
		return 0
	}
	return math.Round(float64(denominator)/float64(numerator)*100) / 100
}

// ended tells that an enumeration is over: EINVAL is the end of the list, ENOTTY that the driver has no such request
func ended(err error) bool { return errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTTY) }

// enumFormats lists the capture formats with their sizes and frame rates, largest picture first
func (n *v4l2Node) enumFormats() ([]VideoFormat, error) {
	formats := []VideoFormat{}
	for i := uint32(0); i < v4l2MaxFormats; i++ {
		d := v4l2FmtDesc{Index: i, Type: v4l2BufTypeVideoCapture}
		if err := n.ioctl(vidiocEnumFmt, unsafe.Pointer(&d)); err != nil {
			if ended(err) {
				break
			}
			return nil, fmt.Errorf("list the formats: %w", err)
		}
		f := VideoFormat{
			FourCC:      fourCC(d.PixelFormat),
			Description: cString(d.Description[:]),
			Compressed:  d.Flags&v4l2FmtFlagCompressed != 0,
		}
		sizes, err := n.enumSizes(d.PixelFormat)
		if err != nil {
			return nil, fmt.Errorf("list the sizes of %s: %w", f.FourCC, err)
		}
		f.Sizes = sizes
		formats = append(formats, f)
	}
	sort.SliceStable(formats, func(a, b int) bool {
		if pa, pb := formats[a].area(), formats[b].area(); pa != pb {
			return pa > pb
		}
		return formats[a].FourCC < formats[b].FourCC
	})
	return formats, nil
}

// enumSizes lists the frame sizes of one pixel format. A discrete list gives every size; a stepwise or continuous range
// is one entry with its largest size and the range in SizeRange.
func (n *v4l2Node) enumSizes(pixelFormat uint32) ([]VideoSize, error) {
	sizes := []VideoSize{}
	for i := uint32(0); i < v4l2MaxSizes; i++ {
		e := v4l2FrmSizeEnum{Index: i, PixelFormat: pixelFormat}
		if err := n.ioctl(vidiocEnumFrameSizes, unsafe.Pointer(&e)); err != nil {
			if ended(err) {
				break
			}
			return nil, err
		}
		var s VideoSize
		switch e.Type {
		case v4l2FrmSizeDiscrete:
			s.Width, s.Height = int(e.Union[0]), int(e.Union[1])
		case v4l2FrmSizeStepwise, v4l2FrmSizeContinuous:
			r := &VideoSizeRange{
				MinWidth: int(e.Union[0]), MaxWidth: int(e.Union[1]), StepWidth: int(e.Union[2]),
				MinHeight: int(e.Union[3]), MaxHeight: int(e.Union[4]), StepHeight: int(e.Union[5]),
			}
			if e.Type == v4l2FrmSizeContinuous {
				r.StepWidth, r.StepHeight = 1, 1
			}
			s.Width, s.Height, s.SizeRange = r.MaxWidth, r.MaxHeight, r
		default:
			continue
		}
		if s.Width <= 0 || s.Height <= 0 {
			continue
		}
		rates, rng, err := n.enumIntervals(pixelFormat, s.Width, s.Height)
		if err != nil {
			return nil, fmt.Errorf("%dx%d: %w", s.Width, s.Height, err)
		}
		s.Fps, s.FpsRange = rates, rng
		sizes = append(sizes, s)
		if s.SizeRange != nil {
			break // a range is reported once
		}
	}
	sort.SliceStable(sizes, func(a, b int) bool {
		if pa, pb := sizes[a].Width*sizes[a].Height, sizes[b].Width*sizes[b].Height; pa != pb {
			return pa > pb
		}
		return sizes[a].Width > sizes[b].Width
	})
	return sizes, nil
}

// enumIntervals lists the frame rates of one size, highest first. A stepwise or continuous range gives its extremes and
// the range.
func (n *v4l2Node) enumIntervals(pixelFormat uint32, width, height int) ([]float64, *VideoFpsRange, error) {
	rates := []float64{}
	for i := uint32(0); i < v4l2MaxIntervals; i++ {
		e := v4l2FrmIvalEnum{Index: i, PixelFormat: pixelFormat, Width: uint32(width), Height: uint32(height)}
		if err := n.ioctl(vidiocEnumFrameIntervals, unsafe.Pointer(&e)); err != nil {
			if ended(err) {
				break
			}
			return nil, nil, err
		}
		switch e.Type {
		case v4l2FrmIvalDiscrete:
			if r := fps(e.Union[0], e.Union[1]); r > 0 {
				rates = append(rates, r)
			}
		case v4l2FrmIvalStepwise, v4l2FrmIvalContinuous:
			// min and max are intervals: the shortest one is the highest rate
			hi, lo := fps(e.Union[0], e.Union[1]), fps(e.Union[2], e.Union[3])
			if hi <= 0 || lo <= 0 {
				return rates, nil, nil
			}
			if lo > hi {
				hi, lo = lo, hi
			}
			return dedupeDescending([]float64{hi, lo}), &VideoFpsRange{Min: lo, Max: hi}, nil
		}
	}
	return dedupeDescending(rates), nil, nil
}

func dedupeDescending(v []float64) []float64 {
	sort.Sort(sort.Reverse(sort.Float64Slice(v)))
	out := v[:0]
	for _, x := range v {
		if len(out) == 0 || x != out[len(out)-1] {
			out = append(out, x)
		}
	}
	return out
}

// queryControl asks for one control; ok = false when the driver does not have it (EINVAL)
func (n *v4l2Node) queryControl(id uint32) (q v4l2QueryCtrl, ok bool, err error) {
	q.ID = id
	if err := n.ioctl(vidiocQueryCtrl, unsafe.Pointer(&q)); err != nil {
		if errors.Is(err, syscall.EINVAL) {
			return q, false, nil
		}
		return q, false, err
	}
	return q, true, nil
}

// menuItems lists the entries of a menu control (an index with no entry is skipped)
func (n *v4l2Node) menuItems(q v4l2QueryCtrl) ([]VideoMenuItem, error) {
	items := []VideoMenuItem{}
	for i, count := int64(q.Minimum), 0; i <= int64(q.Maximum) && count < v4l2MaxMenu; i, count = i+1, count+1 {
		m := v4l2QueryMenu{ID: q.ID, Index: uint32(i)}
		if err := n.ioctl(vidiocQueryMenu, unsafe.Pointer(&m)); err != nil {
			if errors.Is(err, syscall.EINVAL) {
				continue
			}
			return nil, err
		}
		items = append(items, VideoMenuItem{Value: int(i), Name: cString(m.Name[:])})
	}
	return items, nil
}

// getControl reads the value of a control
func (n *v4l2Node) getControl(id uint32) (int, error) {
	c := v4l2Control{ID: id}
	if err := n.ioctl(vidiocGCtrl, unsafe.Pointer(&c)); err != nil {
		return 0, err
	}
	return int(c.Value), nil
}

// setControl writes the value of a control
func (n *v4l2Node) setControl(id uint32, value int32) error {
	c := v4l2Control{ID: id, Value: value}
	return n.ioctl(vidiocSCtrl, unsafe.Pointer(&c))
}

// controlTypeName is the name of a V4L2 control type of the kinds the page handles; ok = false for any other
func controlTypeName(t uint32) (string, bool) {
	switch t {
	case v4l2CtrlTypeInteger:
		return "integer", true
	case v4l2CtrlTypeBoolean:
		return "boolean", true
	case v4l2CtrlTypeMenu:
		return "menu", true
	}
	return "", false
}
