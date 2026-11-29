package gc553g2

// The lighting is written to hidraw nodes. Programs that talk to the same nodes can lock them with flock(2) for the
// time of a write; the driver takes the exclusive lock of the node around every lighting operation, without
// waiting: when another program holds the node, the operation fails at once instead of mixing reports. The node is also
// checked to be the device sysfs says it is, so a node that was re-created for another device is never written to.
//
// go-hid has no locking of its own, so the lock is taken on a second descriptor opened on the same node for the duration
// of the operation. The lock is advisory: it only keeps out programs that lock as well.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// nodeLockFunc takes the exclusive lock of a node; release gives it back. A nil nodeLockFunc locks nothing.
type nodeLockFunc func() (release func(), err error)

func acquireNode(lock nodeLockFunc) (func(), error) {
	if lock == nil {
		return func() {}, nil
	}
	return lock()
}

// hidNodes says where hidraw nodes and their sysfs entries are (tests use other directories)
type hidNodes struct {
	devPrefix string // paths below it are nodes; any other path (the libusb backend of hidapi) is not locked
	sysClass  string // /sys/class/hidraw
}

var realHidNodes = hidNodes{devPrefix: "/dev/", sysClass: "/sys/class/hidraw"}

// lockFor returns the lock of one node
func (n hidNodes) lockFor(path string) nodeLockFunc {
	return func() (func(), error) { return n.lock(path) }
}

func (n hidNodes) lock(path string) (func(), error) {
	if !strings.HasPrefix(path, n.devPrefix) {
		return func() {}, nil
	}
	want, err := os.ReadFile(filepath.Join(n.sysClass, filepath.Base(path), "dev"))
	if err != nil {
		return nil, fmt.Errorf("the HID node %s is unknown to sysfs: %w", path, err)
	}
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("the HID node %s is in use by another program: %w", path, err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	if got := strconv.Itoa(int(unix.Major(uint64(st.Rdev)))) + ":" + strconv.Itoa(int(unix.Minor(uint64(st.Rdev)))); got != strings.TrimSpace(string(want)) {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("the HID node %s changed while it was opened", path)
	}
	return func() {
		_ = unix.Flock(fd, unix.LOCK_UN)
		_ = unix.Close(fd)
	}, nil
}
