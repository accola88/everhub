package gc553g2

// The command channel of the card (extension unit 4 on interface 0) is not part of the video chain, so uvcvideo's
// query ioctl does not reach it (the unit is outside the chain: ENOENT). The only way to talk to it is a control
// transfer on interface 0 through usbfs (/dev/bus/usb/BBB/DDD). usbfs needs the interface for itself, so a session
//
//  1. asks which kernel driver is bound to interfaces 0 and 1 (USBDEVFS_GETDRIVER),
//  2. takes interface 0 away from it (USBDEVFS_IOCTL with USBDEVFS_DISCONNECT) - uvcvideo then removes /dev/videoN,
//  3. claims interface 0 (USBDEVFS_CLAIMINTERFACE),
//  4. runs control transfers (USBDEVFS_CONTROL),
//  5. releases it (USBDEVFS_RELEASEINTERFACE) and hands interface 0 and, if it is found unbound, interface 1 back
//     (USBDEVFS_IOCTL with USBDEVFS_CONNECT) - uvcvideo creates /dev/videoN again.
//
// While a session is open the picture in a capture program (OBS) is gone. Steps 5 always run, also after errors. When
// the card re-enumerates (mode switch, restart) the node disappears under the session: ENODEV is expected then and does
// not count as a failure of the cleanup.
//
// The structures and ioctl numbers follow <linux/usbdevice_fs.h> for the architectures with the generic ioctl layout
// (amd64, arm64, 386, arm, riscv64); usbfs_test.go checks the sizes.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// usbfsCtrlTransfer is struct usbdevfs_ctrltransfer
type usbfsCtrlTransfer struct {
	RequestType uint8
	Request     uint8
	Value       uint16
	Index       uint16
	Length      uint16
	Timeout     uint32 // milliseconds
	Data        unsafe.Pointer
}

// usbfsIoctl is struct usbdevfs_ioctl: a request to the driver core about one interface
type usbfsIoctl struct {
	Interface int32
	Code      int32
	Data      unsafe.Pointer
}

// usbfsGetDriver is struct usbdevfs_getdriver
type usbfsGetDriver struct {
	Interface uint32
	Driver    [256]byte
}

// generic ioctl number layout: direction (2 bits) | size (14 bits) | type (8 bits) | number (8 bits)
const (
	iocNone  = 0
	iocWrite = 1
	iocRead  = 2
)

func ioc(dir, typ, nr, size uintptr) uintptr { return dir<<30 | size<<16 | typ<<8 | nr }

const usbfsType = 'U'

var (
	usbfsControl          = ioc(iocRead|iocWrite, usbfsType, 0, unsafe.Sizeof(usbfsCtrlTransfer{}))
	usbfsGetDriverNr      = ioc(iocWrite, usbfsType, 8, unsafe.Sizeof(usbfsGetDriver{}))
	usbfsClaimInterface   = ioc(iocRead, usbfsType, 15, unsafe.Sizeof(uint32(0)))
	usbfsReleaseInterface = ioc(iocRead, usbfsType, 16, unsafe.Sizeof(uint32(0)))
	usbfsIoctlNr          = ioc(iocRead|iocWrite, usbfsType, 18, unsafe.Sizeof(usbfsIoctl{}))
	usbfsDisconnectCode   = int32(ioc(iocNone, usbfsType, 22, 0))
	usbfsConnectCode      = int32(ioc(iocNone, usbfsType, 23, 0))
)

// interrupted retries: how often an ioctl that a signal interrupted (EINTR, Go's runtime sends signals to threads) is
// repeated. Only for calls that can safely be repeated; a control transfer that sends data is not.
const eintrRetries = 5

// usbfsSys is what the transport needs from the operating system. Tests replace it.
type usbfsSys struct {
	open  func(path string) (int, error)
	read  func(fd int, p []byte) (int, error)
	close func(fd int) error
	ioctl func(fd int, req uintptr, arg unsafe.Pointer) (int, error)
}

func realSys() usbfsSys {
	return usbfsSys{
		open: func(path string) (int, error) { return syscall.Open(path, syscall.O_RDWR|syscall.O_CLOEXEC, 0) },
		read: syscall.Read,
		close: func(fd int) error {
			return syscall.Close(fd)
		},
		ioctl: func(fd int, req uintptr, arg unsafe.Pointer) (int, error) {
			r, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg))
			if errno != 0 {
				return int(r), errno
			}
			return int(r), nil
		},
	}
}

// UsbfsTransport opens the card through usbfs. It finds the card in sysfs every time (the USB address changes when the
// card re-enumerates), so one value serves for the whole life of the device.
type UsbfsTransport struct {
	loc *sysfsLocator
	sys usbfsSys
}

// NewUsbfsTransport returns the transport for the card with this USB serial number. An empty serial selects the card
// when there is exactly one in the system.
func NewUsbfsTransport(serial string) *UsbfsTransport {
	return &UsbfsTransport{loc: newSysfsLocator(serial), sys: realSys()}
}

// Find reports where the card is (Locator)
func (t *UsbfsTransport) Find() (Identity, error) { return t.loc.Find() }

// Open takes interface 0 from the video driver and claims it (Transport)
func (t *UsbfsTransport) Open() (Session, error) {
	id, err := t.loc.Find()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(t.loc.devRoot, fmt.Sprintf("%03d", id.Bus), fmt.Sprintf("%03d", id.Address))
	fd, err := t.sys.open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	s := &usbfsSession{sys: t.sys, fd: fd}

	// the node has to be the card: the address may have been given to another device since sysfs was read
	var descriptor [18]byte
	n, err := t.sys.read(fd, descriptor[:])
	if err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("read the USB descriptor: %w", err)
	}
	if n != len(descriptor) || !bytes.Equal(descriptor[8:12], []byte{0xca, 0x07, 0x53, 0x25}) {
		_ = s.Close()
		return nil, errors.New("USB device identity changed")
	}

	for _, ifno := range []int{0, 1} {
		active, err := s.driverActive(ifno)
		if err != nil {
			_ = s.Close()
			return nil, fmt.Errorf("kernel driver of interface %d: %w", ifno, err)
		}
		s.wasActive[ifno] = active
	}
	if s.wasActive[commandInterface] {
		if err := s.ioctlInterface(usbfsDisconnectCode, commandInterface); err != nil {
			_ = s.Close()
			return nil, fmt.Errorf("detach the kernel driver: %w", err)
		}
		s.detached = true
	}
	ifno := uint32(commandInterface)
	if _, err := s.sys.ioctl(fd, usbfsClaimInterface, unsafe.Pointer(&ifno)); err != nil {
		_ = s.Close() // gives the driver back if it was taken
		return nil, fmt.Errorf("claim interface: %w", err)
	}
	s.claimed = true
	return s, nil
}

// usbfsSession is a claimed interface 0
type usbfsSession struct {
	sys       usbfsSys
	fd        int
	wasActive [2]bool
	detached  bool
	claimed   bool
	once      sync.Once
	closeErr  error
}

// Control runs one control transfer. A transfer that sends data is never repeated after EINTR (the card could get it
// twice); one that only reads is.
func (s *usbfsSession) Control(requestType, request uint8, value, index uint16, data []byte, timeout time.Duration) (int, error) {
	if len(data) > 0xffff {
		return 0, errors.New("control transfer too long")
	}
	ms := uint32(timeout / time.Millisecond)
	if ms == 0 {
		ms = 1
	}
	buf := make([]byte, len(data))
	copy(buf, data) // data of an OUT transfer; an IN transfer overwrites it
	ct := usbfsCtrlTransfer{RequestType: requestType, Request: request, Value: value, Index: index, Length: uint16(len(buf)), Timeout: ms}
	if len(buf) > 0 {
		ct.Data = unsafe.Pointer(&buf[0])
	}
	retries := 0
	if requestType&0x80 != 0 {
		retries = eintrRetries
	}
	var n int
	var err error
	for attempt := 0; ; attempt++ {
		n, err = s.sys.ioctl(s.fd, usbfsControl, unsafe.Pointer(&ct))
		if !errors.Is(err, syscall.EINTR) || attempt >= retries {
			break
		}
	}
	if err != nil {
		return 0, err
	}
	if requestType&0x80 != 0 && n > 0 {
		copy(data, buf[:min(n, len(data))])
	}
	return n, nil
}

// retry runs a call again while it fails with EINTR
func retry(call func() error) error {
	var err error
	for attempt := 0; attempt <= eintrRetries; attempt++ {
		if err = call(); !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
	return err
}

// driverActive asks whether a kernel driver is bound to the interface (no driver is ENODATA)
func (s *usbfsSession) driverActive(ifno int) (bool, error) {
	var gd usbfsGetDriver
	gd.Interface = uint32(ifno)
	err := retry(func() error {
		_, err := s.sys.ioctl(s.fd, usbfsGetDriverNr, unsafe.Pointer(&gd))
		return err
	})
	if errors.Is(err, syscall.ENODATA) {
		return false, nil
	}
	return err == nil, err
}

// ioctlInterface asks the driver core to disconnect or connect the interface's kernel driver
func (s *usbfsSession) ioctlInterface(code int32, ifno int) error {
	cmd := usbfsIoctl{Interface: int32(ifno), Code: code}
	return retry(func() error {
		_, err := s.sys.ioctl(s.fd, usbfsIoctlNr, unsafe.Pointer(&cmd))
		return err
	})
}

func (s *usbfsSession) release(ifno int) error {
	n := uint32(ifno)
	return retry(func() error {
		_, err := s.sys.ioctl(s.fd, usbfsReleaseInterface, unsafe.Pointer(&n))
		return err
	})
}

// Close releases interface 0, gives the kernel drivers back and closes the node. Once; always safe to call. An error
// because the card is gone (it re-enumerates) is not reported.
func (s *usbfsSession) Close() error {
	s.once.Do(func() {
		var errs []error
		if s.claimed {
			if err := s.release(commandInterface); err != nil && !IsGone(err) {
				errs = append(errs, fmt.Errorf("release interface: %w", err))
			}
		}
		if s.detached {
			// interface 0 first; uvcvideo takes interface 1 along when it binds, so that one is only connected when it
			// is found unbound
			for _, ifno := range []int{0, 1} {
				active, err := s.driverActive(ifno)
				if IsGone(err) {
					break
				}
				if err != nil {
					errs = append(errs, fmt.Errorf("kernel driver of interface %d: %w", ifno, err))
					break
				}
				if s.wasActive[ifno] && !active {
					if err := s.ioctlInterface(usbfsConnectCode, ifno); err != nil {
						if IsGone(err) {
							break
						}
						errs = append(errs, fmt.Errorf("reattach the kernel driver to interface %d: %w", ifno, err))
					}
				}
			}
		}
		if err := s.sys.close(s.fd); err != nil {
			errs = append(errs, fmt.Errorf("close: %w", err))
		}
		s.closeErr = errors.Join(errs...)
	})
	return s.closeErr
}

// ---- sysfs ----------------------------------------------------------------------------------------------------------

// sysfsLocator finds the card through sysfs
type sysfsLocator struct {
	root      string // /sys/bus/usb/devices
	devRoot   string // /dev/bus/usb
	videoRoot string // /sys/class/video4linux
	devNodes  string // /dev
	serial    string
}

func newSysfsLocator(serial string) *sysfsLocator {
	return &sysfsLocator{
		root: "/sys/bus/usb/devices", devRoot: "/dev/bus/usb", videoRoot: "/sys/class/video4linux", devNodes: "/dev",
		serial: serial,
	}
}

func readAttr(dir, name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	return strings.TrimSpace(string(b)), err
}

// Find returns the one card that matches (by serial when there is one)
func (l *sysfsLocator) Find() (Identity, error) {
	entries, err := os.ReadDir(l.root)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrNoCard, err)
	}
	var found []string
	for _, e := range entries {
		dir := filepath.Join(l.root, e.Name())
		vid, err1 := readAttr(dir, "idVendor")
		pid, err2 := readAttr(dir, "idProduct")
		if err1 != nil || err2 != nil || !strings.EqualFold(vid, "07ca") || !strings.EqualFold(pid, "2553") {
			continue
		}
		if l.serial != "" {
			if serial, _ := readAttr(dir, "serial"); serial != l.serial {
				continue
			}
		}
		found = append(found, e.Name())
	}
	if len(found) != 1 {
		return Identity{}, fmt.Errorf("%w: found %d", ErrNoCard, len(found))
	}
	dir := filepath.Join(l.root, found[0])
	id := Identity{Port: found[0]}
	bus, err := strconv.Atoi(mustAttr(dir, "busnum"))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: busnum: %v", ErrNoCard, err)
	}
	addr, err := strconv.Atoi(mustAttr(dir, "devnum"))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: devnum: %v", ErrNoCard, err)
	}
	id.Bus, id.Address = bus, addr
	if speed, err := strconv.ParseFloat(mustAttr(dir, "speed"), 64); err == nil {
		id.SpeedMbps = speed
		id.TenGbps = speed >= 10000
	}
	id.VideoDevice = l.videoNode(dir)
	return id, nil
}

func mustAttr(dir, name string) string {
	v, _ := readAttr(dir, name)
	return v
}

// videoNode is the capture node (index 0) of the video4linux devices below the card, when it exists
func (l *sysfsLocator) videoNode(deviceDir string) string {
	device, err := filepath.EvalSymlinks(deviceDir)
	if err != nil {
		return ""
	}
	nodes, _ := filepath.Glob(filepath.Join(l.videoRoot, "video*"))
	for _, node := range nodes {
		resolved, err := filepath.EvalSymlinks(node)
		if err != nil || !strings.HasPrefix(resolved, device+string(filepath.Separator)) {
			continue
		}
		if index, _ := readAttr(node, "index"); index != "0" {
			continue
		}
		path := filepath.Join(l.devNodes, filepath.Base(node))
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
