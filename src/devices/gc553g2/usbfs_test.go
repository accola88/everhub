package gc553g2

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The usbfs layer is tested against a fake kernel: the ioctl function is replaced and reads the structures the
// driver passes, so the byte layout of the structures and the order of the calls are really exercised.

func TestUsbfsStructSizesAndNumbers(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		if got := unsafe.Sizeof(usbfsCtrlTransfer{}); got != 24 {
			t.Errorf("usbdevfs_ctrltransfer is %d bytes, want 24", got)
		}
		if got := unsafe.Sizeof(usbfsIoctl{}); got != 16 {
			t.Errorf("usbdevfs_ioctl is %d bytes, want 16", got)
		}
		for name, c := range map[string][2]uintptr{
			"Timeout":    {unsafe.Offsetof(usbfsCtrlTransfer{}.Timeout), 8},
			"Data":       {unsafe.Offsetof(usbfsCtrlTransfer{}.Data), 16},
			"Length":     {unsafe.Offsetof(usbfsCtrlTransfer{}.Length), 6},
			"Index":      {unsafe.Offsetof(usbfsCtrlTransfer{}.Index), 4},
			"Value":      {unsafe.Offsetof(usbfsCtrlTransfer{}.Value), 2},
			"ioctl.Code": {unsafe.Offsetof(usbfsIoctl{}.Code), 4},
			"ioctl.Data": {unsafe.Offsetof(usbfsIoctl{}.Data), 8},
		} {
			if c[0] != c[1] {
				t.Errorf("offset of %s is %d, want %d", name, c[0], c[1])
			}
		}
		// the numbers of <linux/usbdevice_fs.h> on a 64 bit machine
		for name, c := range map[string][2]uintptr{
			"USBDEVFS_CONTROL":          {usbfsControl, 0xC0185500},
			"USBDEVFS_IOCTL":            {usbfsIoctlNr, 0xC0105512},
			"USBDEVFS_GETDRIVER":        {usbfsGetDriverNr, 0x41045508},
			"USBDEVFS_CLAIMINTERFACE":   {usbfsClaimInterface, 0x8004550F},
			"USBDEVFS_RELEASEINTERFACE": {usbfsReleaseInterface, 0x80045510},
			"USBDEVFS_DISCONNECT":       {uintptr(usbfsDisconnectCode), 0x5516},
			"USBDEVFS_CONNECT":          {uintptr(usbfsConnectCode), 0x5517},
		} {
			if c[0] != c[1] {
				t.Errorf("%s = %#x, want %#x", name, c[0], c[1])
			}
		}
	}
	if got := unsafe.Sizeof(usbfsGetDriver{}); got != 260 {
		t.Errorf("usbdevfs_getdriver is %d bytes, want 260", got)
	}
	if unsafe.Sizeof(uintptr(0)) == 4 {
		if got := unsafe.Sizeof(usbfsCtrlTransfer{}); got != 16 {
			t.Errorf("usbdevfs_ctrltransfer is %d bytes on 32 bit, want 16", got)
		}
		if got := unsafe.Sizeof(usbfsIoctl{}); got != 12 {
			t.Errorf("usbdevfs_ioctl is %d bytes on 32 bit, want 12", got)
		}
	}
}

// fakeKernel is the kernel side of usbfs for one card
type fakeKernel struct {
	t          *testing.T
	log        []string
	bound      [2]bool
	descriptor []byte
	// what a connect of interface 0 binds (uvcvideo binds interface 1 together with interface 0 when it can)
	connectBindsBoth bool
	// what a disconnect of interface 0 unbinds
	disconnectDropsBoth bool
	fail                map[string]error // by operation name, e.g. "CLAIM 0"
	failOnce            map[string]int   // number of times an operation fails with EINTR first
	out                 []byte           // what an IN control transfer returns
	controlResult       int
	sent                [][]byte // data of the OUT control transfers
}

func newFakeKernel(t *testing.T) *fakeKernel {
	return &fakeKernel{
		t: t, bound: [2]bool{true, true}, connectBindsBoth: true,
		descriptor: []byte{18, 1, 0, 3, 0, 0, 0, 9, 0xca, 0x07, 0x53, 0x25, 0, 1, 1, 2, 3, 1},
		fail:       map[string]error{}, failOnce: map[string]int{},
	}
}

func (k *fakeKernel) sys() usbfsSys {
	return usbfsSys{
		open: func(path string) (int, error) {
			k.log = append(k.log, "open "+path)
			if err := k.fail["open"]; err != nil {
				return -1, err
			}
			return 7, nil
		},
		read: func(fd int, p []byte) (int, error) {
			k.log = append(k.log, "read descriptor")
			if err := k.fail["read"]; err != nil {
				return 0, err
			}
			return copy(p, k.descriptor), nil
		},
		close: func(fd int) error {
			k.log = append(k.log, "close")
			return k.fail["close"]
		},
		ioctl: k.ioctl,
	}
}

func (k *fakeKernel) op(name string) error {
	k.log = append(k.log, name)
	if n := k.failOnce[name]; n > 0 {
		k.failOnce[name] = n - 1
		return syscall.EINTR
	}
	return k.fail[name]
}

func (k *fakeKernel) ioctl(fd int, req uintptr, arg unsafe.Pointer) (int, error) {
	if fd != 7 {
		k.t.Errorf("ioctl on fd %d", fd)
	}
	switch req {
	case usbfsGetDriverNr:
		gd := (*usbfsGetDriver)(arg)
		if err := k.op(fmt.Sprintf("GETDRIVER %d", gd.Interface)); err != nil {
			return -1, err
		}
		if !k.bound[gd.Interface] {
			return -1, syscall.ENODATA
		}
		copy(gd.Driver[:], "uvcvideo")
		return 0, nil
	case usbfsIoctlNr:
		c := (*usbfsIoctl)(arg)
		if c.Data != nil {
			k.t.Errorf("ioctl data pointer set")
		}
		switch c.Code {
		case usbfsDisconnectCode:
			if err := k.op(fmt.Sprintf("DISCONNECT %d", c.Interface)); err != nil {
				return -1, err
			}
			if !k.bound[c.Interface] {
				return -1, syscall.ENODATA
			}
			k.bound[c.Interface] = false
			if c.Interface == 0 && k.disconnectDropsBoth {
				k.bound[1] = false
			}
			return 0, nil
		case usbfsConnectCode:
			if err := k.op(fmt.Sprintf("CONNECT %d", c.Interface)); err != nil {
				return -1, err
			}
			if k.bound[c.Interface] {
				return -1, syscall.EBUSY
			}
			k.bound[c.Interface] = true
			if c.Interface == 0 && k.connectBindsBoth {
				k.bound[1] = true
			}
			return 1, nil // a successful attach returns 1
		}
		k.t.Errorf("unknown ioctl code %#x", c.Code)
	case usbfsClaimInterface:
		n := *(*uint32)(arg)
		if err := k.op(fmt.Sprintf("CLAIM %d", n)); err != nil {
			return -1, err
		}
		if k.bound[n] {
			return -1, syscall.EBUSY
		}
		return 0, nil
	case usbfsReleaseInterface:
		n := *(*uint32)(arg)
		if err := k.op(fmt.Sprintf("RELEASE %d", n)); err != nil {
			return -1, err
		}
		return 0, nil
	case usbfsControl:
		ct := (*usbfsCtrlTransfer)(arg)
		name := fmt.Sprintf("CONTROL %02x %02x %04x %04x %d timeout=%d", ct.RequestType, ct.Request, ct.Value, ct.Index, ct.Length, ct.Timeout)
		if err := k.op(name); err != nil {
			return -1, err
		}
		buf := unsafe.Slice((*byte)(ct.Data), int(ct.Length))
		if ct.RequestType&0x80 == 0 {
			k.sent = append(k.sent, append([]byte(nil), buf...))
			return int(ct.Length), nil
		}
		n := copy(buf, k.out)
		if k.controlResult != 0 {
			return k.controlResult, nil
		}
		return n, nil
	}
	k.t.Errorf("unknown ioctl %#x", req)
	return -1, syscall.ENOTTY
}

// sysfsFor makes a fake sysfs and /dev tree with one card at bus 1, address 7
func sysfsFor(t *testing.T, serial string) (*sysfsLocator, string) {
	t.Helper()
	root := t.TempDir()
	devs := filepath.Join(root, "sys/bus/usb/devices")
	card := filepath.Join(devs, "1-4")
	mustWrite := func(dir, name, value string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, v := range map[string]string{"idVendor": "07ca", "idProduct": "2553", "serial": serial, "busnum": "1", "devnum": "7", "speed": "10000"} {
		mustWrite(card, name, v)
	}
	// a hub, an interface and a device of another vendor, which have to be ignored
	mustWrite(filepath.Join(devs, "usb1"), "idVendor", "1d6b")
	mustWrite(filepath.Join(devs, "usb1"), "idProduct", "0002")
	if err := os.MkdirAll(filepath.Join(devs, "1-4:1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(filepath.Join(devs, "1-5"), "idVendor", "07ca")
	mustWrite(filepath.Join(devs, "1-5"), "idProduct", "d553")
	return &sysfsLocator{
		root: devs, devRoot: filepath.Join(root, "dev/bus/usb"), videoRoot: filepath.Join(root, "sys/class/video4linux"),
		devNodes: filepath.Join(root, "dev"), serial: serial,
	}, root
}

func openTransport(t *testing.T, k *fakeKernel) *UsbfsTransport {
	loc, _ := sysfsFor(t, "SN123")
	return &UsbfsTransport{loc: loc, sys: k.sys()}
}

func TestUsbfsSessionSequence(t *testing.T) {
	k := newFakeKernel(t)
	k.out = []byte{0xaa, 0xbb}
	tr := openTransport(t, k)
	s, err := tr.Open()
	if err != nil {
		t.Fatal(err)
	}
	// an OUT transfer carries its data to the kernel, an IN transfer brings data back
	if n, err := s.Control(0x21, 0x01, 0x0200, 0x0400, []byte{9, 0}, time.Second); err != nil || n != 2 {
		t.Fatalf("OUT: %d %v", n, err)
	}
	in := make([]byte, 2)
	if n, err := s.Control(0xA1, 0x85, 0x0100, 0x0400, in, time.Second); err != nil || n != 2 || in[0] != 0xaa || in[1] != 0xbb {
		t.Fatalf("IN: %d %v % x", n, err, in)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	dev := strings.TrimPrefix(k.log[0], "open ")
	if !strings.HasSuffix(dev, "/dev/bus/usb/001/007") {
		t.Fatalf("node %s", dev)
	}
	want := []string{
		"read descriptor", "GETDRIVER 0", "GETDRIVER 1",
		"DISCONNECT 0", "CLAIM 0",
		"CONTROL 21 01 0200 0400 2 timeout=1000", "CONTROL a1 85 0100 0400 2 timeout=1000",
		"RELEASE 0", "GETDRIVER 0", "CONNECT 0", "GETDRIVER 1", "close",
	}
	if !reflect.DeepEqual(k.log[1:], want) {
		t.Fatalf("sequence:\n%s\nwant:\n%s", strings.Join(k.log[1:], "\n"), strings.Join(want, "\n"))
	}
	if !reflect.DeepEqual(k.sent, [][]byte{{9, 0}}) {
		t.Fatalf("data sent to the card: %v", k.sent)
	}
	if !k.bound[0] || !k.bound[1] {
		t.Fatalf("drivers not bound again: %v", k.bound)
	}
}

// interface 1 is connected too when it is found without a driver after interface 0 was connected
func TestUsbfsReattachesInterfaceOne(t *testing.T) {
	k := newFakeKernel(t)
	k.disconnectDropsBoth, k.connectBindsBoth = true, false
	s, err := openTransport(t, k).Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	tail := strings.Join(k.log[len(k.log)-6:], ",")
	if tail != "RELEASE 0,GETDRIVER 0,CONNECT 0,GETDRIVER 1,CONNECT 1,close" {
		t.Fatalf("tail %s", tail)
	}
	if !k.bound[0] || !k.bound[1] {
		t.Fatalf("drivers not bound again: %v", k.bound)
	}
}

// no driver bound: nothing to detach and nothing to attach
func TestUsbfsWithoutKernelDriver(t *testing.T) {
	k := newFakeKernel(t)
	k.bound = [2]bool{false, false}
	s, err := openTransport(t, k).Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(k.log[1:], ",")
	if got != "read descriptor,GETDRIVER 0,GETDRIVER 1,CLAIM 0,RELEASE 0,close" {
		t.Fatalf("sequence %s", got)
	}
}

// a failing claim still gives the driver back
func TestUsbfsClaimFailureReattaches(t *testing.T) {
	k := newFakeKernel(t)
	k.fail["CLAIM 0"] = syscall.EBUSY
	if _, err := openTransport(t, k).Open(); err == nil || !errors.Is(err, syscall.EBUSY) {
		t.Fatalf("error %v", err)
	}
	got := strings.Join(k.log[1:], ",")
	if got != "read descriptor,GETDRIVER 0,GETDRIVER 1,DISCONNECT 0,CLAIM 0,GETDRIVER 0,CONNECT 0,GETDRIVER 1,close" {
		t.Fatalf("sequence %s", got)
	}
	if !k.bound[0] {
		t.Fatal("the video driver was not given back")
	}
}

// a failing detach changes nothing: no attach afterwards
func TestUsbfsDetachFailure(t *testing.T) {
	k := newFakeKernel(t)
	k.fail["DISCONNECT 0"] = syscall.EPERM
	if _, err := openTransport(t, k).Open(); err == nil || !errors.Is(err, syscall.EPERM) {
		t.Fatalf("error %v", err)
	}
	if got := strings.Join(k.log[1:], ","); got != "read descriptor,GETDRIVER 0,GETDRIVER 1,DISCONNECT 0,close" {
		t.Fatalf("sequence %s", got)
	}
}

// the node of another device: nothing is touched
func TestUsbfsIdentityChanged(t *testing.T) {
	k := newFakeKernel(t)
	k.descriptor = []byte{18, 1, 0, 3, 0, 0, 0, 9, 0x1c, 0x1b, 0x2a, 0x0c, 0, 1, 1, 2, 3, 1}
	if _, err := openTransport(t, k).Open(); err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("error %v", err)
	}
	if got := strings.Join(k.log[1:], ","); got != "read descriptor,close" {
		t.Fatalf("sequence %s", got)
	}
	// a short descriptor read is the same
	k = newFakeKernel(t)
	k.descriptor = k.descriptor[:10]
	if _, err := openTransport(t, k).Open(); err == nil {
		t.Fatal("short descriptor accepted")
	}
}

func TestUsbfsOpenErrors(t *testing.T) {
	k := newFakeKernel(t)
	k.fail["open"] = syscall.EACCES
	if _, err := openTransport(t, k).Open(); !errors.Is(err, syscall.EACCES) {
		t.Fatalf("open error %v", err)
	}
	k = newFakeKernel(t)
	k.fail["GETDRIVER 1"] = syscall.EIO
	if _, err := openTransport(t, k).Open(); !errors.Is(err, syscall.EIO) {
		t.Fatalf("getdriver error %v", err)
	}
	if got := strings.Join(k.log[1:], ","); got != "read descriptor,GETDRIVER 0,GETDRIVER 1,close" {
		t.Fatalf("sequence %s", got)
	}
}

// the card re-enumerates under an open session: release and the driver queries say ENODEV and Close is not an error
func TestUsbfsCloseAfterCardLeft(t *testing.T) {
	k := newFakeKernel(t)
	s, err := openTransport(t, k).Open()
	if err != nil {
		t.Fatal(err)
	}
	k.fail["RELEASE 0"] = syscall.ENODEV
	k.fail["GETDRIVER 0"] = syscall.ENODEV
	if err := s.Close(); err != nil {
		t.Fatalf("Close after the card left: %v", err)
	}
	tail := strings.Join(k.log[len(k.log)-3:], ",")
	if tail != "RELEASE 0,GETDRIVER 0,close" {
		t.Fatalf("after ENODEV the cleanup stops at the driver query: %s", tail)
	}
}

func TestUsbfsCloseReportsRealErrors(t *testing.T) {
	k := newFakeKernel(t)
	s, err := openTransport(t, k).Open()
	if err != nil {
		t.Fatal(err)
	}
	k.fail["CONNECT 0"] = syscall.EIO
	k.bound[0] = false
	err = s.Close()
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("a failing reattach is reported: %v", err)
	}
}

func TestUsbfsControlErrors(t *testing.T) {
	k := newFakeKernel(t)
	s, err := openTransport(t, k).Open()
	if err != nil {
		t.Fatal(err)
	}
	// a stalled or vanished card: the error reaches the caller untouched
	k.fail["CONTROL a1 81 0100 0400 4 timeout=1000"] = syscall.ENODEV
	if _, err := s.Control(0xA1, 0x81, 0x0100, 0x0400, make([]byte, 4), time.Second); !errors.Is(err, syscall.ENODEV) || !IsGone(err) {
		t.Fatalf("error %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := k.log[len(k.log)-1]; got != "close" {
		t.Fatalf("not closed: %s", got)
	}
	if !k.bound[0] {
		t.Fatal("driver not given back after a failing transfer")
	}
}

// EINTR: a read is repeated, a write is not (the card could receive it twice)
func TestUsbfsEintr(t *testing.T) {
	k := newFakeKernel(t)
	s, err := openTransport(t, k).Open()
	if err != nil {
		t.Fatal(err)
	}
	k.out = []byte{1, 2}
	k.failOnce["CONTROL a1 81 0100 0400 2 timeout=1000"] = 2
	buf := make([]byte, 2)
	if n, err := s.Control(0xA1, 0x81, 0x0100, 0x0400, buf, time.Second); err != nil || n != 2 || buf[1] != 2 {
		t.Fatalf("read after EINTR: %d %v", n, err)
	}
	k.failOnce["CONTROL 21 01 0100 0400 3 timeout=1000"] = 1
	before := len(k.sent)
	if _, err := s.Control(0x21, 0x01, 0x0100, 0x0400, []byte{1, 2, 3}, time.Second); !errors.Is(err, syscall.EINTR) {
		t.Fatalf("a write is not repeated: %v", err)
	}
	if len(k.sent) != before {
		t.Fatal("the data of an interrupted write was sent")
	}
	// the setup calls retry
	k.failOnce["RELEASE 0"] = 1
	k.failOnce["GETDRIVER 0"] = 1
	if err := s.Close(); err != nil {
		t.Fatalf("Close with EINTR: %v", err)
	}
}

func TestUsbfsControlBounds(t *testing.T) {
	k := newFakeKernel(t)
	s, err := openTransport(t, k).Open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Control(0xA1, 0x81, 0, 0, make([]byte, 0x10000), time.Second); err == nil {
		t.Fatal("a transfer longer than 65535 bytes accepted")
	}
	// zero length and a timeout below a millisecond still make a valid request
	k.out = nil
	if _, err := s.Control(0x21, 0x01, 0, 0, nil, time.Microsecond); err != nil {
		t.Fatal(err)
	}
	if got := k.log[len(k.log)-1]; got != "CONTROL 21 01 0000 0000 0 timeout=1" {
		t.Fatalf("%s", got)
	}
}

func TestUsbfsNoCard(t *testing.T) {
	loc, _ := sysfsFor(t, "SN123")
	loc.serial = "OTHER"
	tr := &UsbfsTransport{loc: loc, sys: newFakeKernel(t).sys()}
	if _, err := tr.Open(); !errors.Is(err, ErrNoCard) {
		t.Fatalf("error %v", err)
	}
}

// ---- the locator ------------------------------------------------------------------------------------------------------

func TestLocatorFindsTheCard(t *testing.T) {
	loc, root := sysfsFor(t, "SN123")
	id, err := loc.Find()
	if err != nil {
		t.Fatal(err)
	}
	if id.Port != "1-4" || id.Bus != 1 || id.Address != 7 || id.SpeedMbps != 10000 || !id.TenGbps || id.VideoDevice != "" {
		t.Fatalf("identity %+v", id)
	}
	// a capture node appears below the card
	realDev := filepath.Join(root, "sys/devices/pci/usb1/1-4")
	if err := os.MkdirAll(filepath.Dir(realDev), 0o755); err != nil {
		t.Fatal(err)
	}
	// make 1-4 a symlink to a directory that contains the video node
	cardDir := filepath.Join(loc.root, "1-4")
	if err := os.Rename(cardDir, realDev); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDev, cardDir); err != nil {
		t.Fatal(err)
	}
	node := filepath.Join(realDev, "1-4:1.1/video4linux/video2")
	if err := os.MkdirAll(node, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(node, "index"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(loc.videoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(node, filepath.Join(loc.videoRoot, "video2")); err != nil {
		t.Fatal(err)
	}
	// the node file is missing in /dev: not ready yet
	if id, _ = loc.Find(); id.VideoDevice != "" {
		t.Fatalf("video device %q before /dev has it", id.VideoDevice)
	}
	if err := os.MkdirAll(loc.devNodes, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(loc.devNodes, "video2"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if id, _ = loc.Find(); id.VideoDevice != filepath.Join(loc.devNodes, "video2") {
		t.Fatalf("video device %q", id.VideoDevice)
	}
	// the metadata node (index 1) is not the capture node
	if err := os.WriteFile(filepath.Join(node, "index"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if id, _ = loc.Find(); id.VideoDevice != "" {
		t.Fatalf("index 1 taken as the capture node: %q", id.VideoDevice)
	}
}

func TestLocatorSelection(t *testing.T) {
	loc, _ := sysfsFor(t, "SN123")
	loc.serial = ""
	if _, err := loc.Find(); err != nil {
		t.Fatalf("one card without a serial filter: %v", err)
	}
	// a second card: ambiguous without a serial, found by serial
	second := filepath.Join(loc.root, "1-6")
	if err := os.MkdirAll(second, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{"idVendor": "07CA", "idProduct": "2553", "serial": "SN999", "busnum": "1", "devnum": "9", "speed": "5000"} {
		if err := os.WriteFile(filepath.Join(second, name), []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := loc.Find(); !errors.Is(err, ErrNoCard) {
		t.Fatalf("two cards without a serial: %v", err)
	}
	loc.serial = "SN999"
	id, err := loc.Find()
	if err != nil || id.Address != 9 || id.TenGbps {
		t.Fatalf("by serial: %+v %v", id, err)
	}
	loc.serial = "SN123"
	if id, err = loc.Find(); err != nil || id.Address != 7 {
		t.Fatalf("by serial: %+v %v", id, err)
	}
	loc.serial = "NOPE"
	if _, err = loc.Find(); !errors.Is(err, ErrNoCard) {
		t.Fatalf("unknown serial: %v", err)
	}
	loc.root = filepath.Join(loc.root, "missing")
	if _, err = loc.Find(); !errors.Is(err, ErrNoCard) {
		t.Fatalf("no sysfs: %v", err)
	}
}
