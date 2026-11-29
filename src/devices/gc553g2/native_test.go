package gc553g2

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

// fakeNative is an emulated preset interface: a HID device with its own report descriptor that records the reports
type fakeNative struct {
	descriptor []byte
	sets       [][]byte
	failSet    error
	shortSet   bool
	closed     int
	openErr    error
}

func newFakeNative(descriptor string) *fakeNative { return &fakeNative{descriptor: []byte(descriptor)} }

func (f *fakeNative) trust(t *testing.T) {
	old := nativeDescriptorSHA256
	sum := sha256.Sum256(f.descriptor)
	nativeDescriptorSHA256 = hex.EncodeToString(sum[:])
	t.Cleanup(func() { nativeDescriptorSHA256 = old })
}

func (f *fakeNative) GetReportDescriptor(p []byte) (int, error) { return copy(p, f.descriptor), nil }
func (f *fakeNative) GetFeatureReport(p []byte) (int, error)    { return -1, errors.New("not readable") }
func (f *fakeNative) Close() error                              { f.closed++; return nil }
func (f *fakeNative) SendFeatureReport(p []byte) (int, error) {
	f.sets = append(f.sets, append([]byte(nil), p...))
	if f.failSet != nil {
		return -1, f.failSet
	}
	if f.shortSet {
		return len(p) - 1, nil
	}
	return len(p), nil
}

func openFakeNative(t *testing.T, f *fakeNative) *NativeRgb {
	t.Helper()
	f.trust(t)
	n, err := OpenNativeRgb(f)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNativeReportBytes(t *testing.T) {
	// the report of a preset: 75 20 00 <effect> 04 01 05 01 and 24 zero bytes
	want := "75 20 00 10 04 01 05 01" + strings.Repeat(" 00", 24)
	if got := hexSpaced(nativeReport(0x10)); got != want {
		t.Fatalf("rainbow-wave: %s, want %s", got, want)
	}
	for _, e := range nativeEffects {
		r := nativeReport(e.Code)
		if len(r) != 32 || r[0] != 0x75 || r[1] != 0x20 || r[2] != 0 || r[3] != e.Code || !reflect.DeepEqual(r[4:8], []byte{4, 1, 5, 1}) {
			t.Errorf("%s: % x", e.Name, r)
		}
		for _, b := range r[8:] {
			if b != 0 {
				t.Errorf("%s: padding % x", e.Name, r[8:])
				break
			}
		}
	}
}

func TestNativeEffectTable(t *testing.T) {
	want := map[string]byte{
		"static": 0x01, "breathing": 0x02, "blinking": 0x03, "cycle": 0x04, "rainbow": 0x05, "rainbow-breath": 0x06, "comet": 0x07,
		"rainbow-comet": 0x08, "dancing-flash": 0x09, "rainbow-flash": 0x0A, "wave": 0x0B, "glowing-yoyo": 0x0C, "starry-night": 0x0D,
		"flashing": 0x0F, "rainbow-wave": 0x10,
	}
	names := NativeEffectNames()
	if len(names) != 15 || len(want) != 15 {
		t.Fatalf("%d presets", len(names))
	}
	if strings.Join(names, ",") != "static,breathing,blinking,cycle,rainbow,rainbow-breath,comet,rainbow-comet,dancing-flash,rainbow-flash,wave,glowing-yoyo,starry-night,flashing,rainbow-wave" {
		t.Fatalf("order %v", names)
	}
	for name, code := range want {
		got, ok := nativeEffectCode(name)
		if !ok || got != code {
			t.Errorf("%s: %#x %v, want %#x", name, got, ok, code)
		}
	}
	// 0x0E does not exist
	for _, name := range []string{"", "Static", "rainbow wave", "off", "0x0e", "rainbow-wave "} {
		if _, ok := nativeEffectCode(name); ok {
			t.Errorf("%q accepted", name)
		}
	}
	if nativeDescriptorSHA256 != "6dd103e16388da723b868d3e425b031cfcc777f5e7c3653dc9c6ca0ece6acccd" {
		t.Fatal("the expected descriptor hash changed")
	}
	if lampDescriptorSHA256 == nativeDescriptorSHA256 {
		t.Fatal("the two interfaces must be told apart")
	}
}

func TestNativeSendsOneReport(t *testing.T) {
	f := newFakeNative("preset interface")
	n := openFakeNative(t, f)
	if len(f.sets) != 0 {
		t.Fatal("opening sent a report")
	}
	if err := n.Send("rainbow-wave"); err != nil {
		t.Fatal(err)
	}
	if len(f.sets) != 1 || hexSpaced(f.sets[0]) != "75 20 00 10 04 01 05 01"+strings.Repeat(" 00", 24) {
		t.Fatalf("%v", f.sets)
	}
	// every preset sends its own code and nothing else
	f.sets = nil
	for _, e := range nativeEffects {
		if err := n.Send(e.Name); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.sets) != 15 {
		t.Fatalf("%d reports", len(f.sets))
	}
	for i, e := range nativeEffects {
		if f.sets[i][3] != e.Code {
			t.Errorf("report %d: code %#x for %s", i, f.sets[i][3], e.Name)
		}
	}
}

func TestNativeRefusals(t *testing.T) {
	// another descriptor: never a report
	other := newFakeNative("something else")
	if _, err := OpenNativeRgb(other); !errors.Is(err, ErrNotNativeRgb) {
		t.Fatalf("error %v", err)
	}
	if len(other.sets) != 0 {
		t.Fatal("a device with another descriptor got a report")
	}
	// the lamp array descriptor is not the preset interface
	f := newFakeNative("preset interface")
	n := openFakeNative(t, f)
	if err := n.Send("unknown"); err == nil || len(f.sets) != 0 {
		t.Fatalf("unknown preset: %v, %d reports", err, len(f.sets))
	}
	// a short or failing transfer is an error
	f.shortSet = true
	if err := n.Send("comet"); err == nil || !strings.Contains(err.Error(), "incomplete HID feature report 117: 31/32") {
		t.Fatalf("short transfer: %v", err)
	}
	f.shortSet, f.failSet = false, errors.New("pipe")
	if err := n.Send("comet"); err == nil {
		t.Fatal("failing transfer accepted")
	}
}

func TestNativeTakesTheNodeLock(t *testing.T) {
	f := newFakeNative("preset interface")
	n := openFakeNative(t, f)
	var events []string
	n.lock = func() (func(), error) {
		events = append(events, "lock")
		return func() { events = append(events, "unlock") }, nil
	}
	f.failSet = nil
	if err := n.Send("wave"); err != nil || !reflect.DeepEqual(events, []string{"lock", "unlock"}) {
		t.Fatalf("%v %v", err, events)
	}
	// released after an error too
	events = nil
	f.failSet = errors.New("pipe")
	if err := n.Send("wave"); err == nil || !reflect.DeepEqual(events, []string{"lock", "unlock"}) {
		t.Fatalf("%v %v", err, events)
	}
	// no lock, no report
	f.sets, f.failSet = nil, nil
	n.lock = func() (func(), error) { return nil, syscall.EWOULDBLOCK }
	if err := n.Send("wave"); !errors.Is(err, syscall.EWOULDBLOCK) || len(f.sets) != 0 {
		t.Fatalf("%v, %d reports", err, len(f.sets))
	}
}

// ---- finding the interface ---------------------------------------------------------------------------------------------

type lookupWorld struct {
	paths   []string
	devices map[string]*fakeNative
	enumErr error
	opened  []string
}

func (w *lookupWorld) lookup() nativeLookup {
	return nativeLookup{
		enumerate: func(serial string) ([]string, error) {
			if serial != "SN1" {
				return nil, nil
			}
			return w.paths, w.enumErr
		},
		open: func(path string) (nativeDevice, error) {
			w.opened = append(w.opened, path)
			d := w.devices[path]
			if d == nil || d.openErr != nil {
				if d != nil {
					return nil, d.openErr
				}
				return nil, errors.New("no such node")
			}
			return d, nil
		},
	}
}

func TestNativeLookup(t *testing.T) {
	native := newFakeNative("preset interface")
	native.trust(t)
	w := &lookupWorld{
		paths:   []string{"/dev/hidraw3", "/dev/hidraw4", "/dev/hidraw5"},
		devices: map[string]*fakeNative{"/dev/hidraw3": newFakeNative("lamp"), "/dev/hidraw4": native, "/dev/hidraw5": newFakeNative("other")},
	}
	n, dev, path, err := w.lookup().find("SN1", "/dev/hidraw3")
	if err != nil || n == nil || path != "/dev/hidraw4" || dev != nativeDevice(native) {
		t.Fatalf("%v %v %q", n, err, path)
	}
	// the lamp array interface is not even opened; the other one is closed again
	if !reflect.DeepEqual(w.opened, []string{"/dev/hidraw4", "/dev/hidraw5"}) {
		t.Fatalf("opened %v", w.opened)
	}
	if w.devices["/dev/hidraw5"].closed != 1 || native.closed != 0 {
		t.Fatalf("closed: other %d, found %d", w.devices["/dev/hidraw5"].closed, native.closed)
	}
	// none of them is the interface
	w = &lookupWorld{paths: []string{"/dev/hidraw3", "/dev/hidraw5"}, devices: map[string]*fakeNative{"/dev/hidraw3": newFakeNative("lamp"), "/dev/hidraw5": newFakeNative("other")}}
	if _, _, _, err := w.lookup().find("SN1", "/dev/hidraw3"); err == nil || !strings.Contains(err.Error(), "no recognized") {
		t.Fatalf("error %v", err)
	}
	// no serial number: nothing is matched, nothing is opened
	opened := len(w.opened)
	if _, _, _, err := w.lookup().find("", ""); err == nil || !strings.Contains(err.Error(), "serial number is required") || len(w.opened) != opened {
		t.Fatalf("error %v, opened %v", err, w.opened)
	}
	// another card's interfaces are not listed under this serial number
	if _, _, _, err := w.lookup().find("SN2", ""); err == nil {
		t.Fatal("found an interface of another card")
	}
	// enumeration and open errors
	w = &lookupWorld{enumErr: errors.New("enumerate failed"), paths: []string{"/dev/hidraw4"}}
	if _, _, _, err := w.lookup().find("SN1", ""); err == nil || !strings.Contains(err.Error(), "enumerate failed") {
		t.Fatalf("error %v", err)
	}
	w = &lookupWorld{paths: []string{"/dev/hidraw9"}, devices: map[string]*fakeNative{}}
	if _, _, _, err := w.lookup().find("SN1", ""); err == nil || !strings.Contains(err.Error(), "no such node") {
		t.Fatalf("error %v", err)
	}
}

// two interfaces with the descriptor: ambiguous, neither is used and both are closed
func TestNativeLookupAmbiguous(t *testing.T) {
	a, b := newFakeNative("preset interface"), newFakeNative("preset interface")
	a.trust(t)
	w := &lookupWorld{paths: []string{"/dev/hidraw4", "/dev/hidraw5"}, devices: map[string]*fakeNative{"/dev/hidraw4": a, "/dev/hidraw5": b}}
	if n, _, _, err := w.lookup().find("SN1", ""); err == nil || n != nil || !strings.Contains(err.Error(), "several") {
		t.Fatalf("%v %v", n, err)
	}
	if a.closed != 1 || b.closed != 1 {
		t.Fatalf("closed %d %d", a.closed, b.closed)
	}
}

// ---- the node lock -----------------------------------------------------------------------------------------------------

// fakeNodes is a directory with a "hidraw" node (a regular file, device number 0:0) and its sysfs entry
func fakeNodes(t *testing.T, devno string) (hidNodes, string) {
	t.Helper()
	root := t.TempDir()
	n := hidNodes{devPrefix: filepath.Join(root, "dev") + "/", sysClass: filepath.Join(root, "sys")}
	path := filepath.Join(root, "dev", "hidraw7")
	for _, dir := range []string{filepath.Join(root, "dev"), filepath.Join(n.sysClass, "hidraw7")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(n.sysClass, "hidraw7", "dev"), []byte(devno+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return n, path
}

func TestNodeLockIsExclusiveAndWithoutWaiting(t *testing.T) {
	n, path := fakeNodes(t, "0:0")
	release, err := n.lock(path)
	if err != nil {
		t.Fatal(err)
	}
	// somebody else wants it: refused at once
	if _, err := n.lock(path); !errors.Is(err, syscall.EWOULDBLOCK) || !strings.Contains(err.Error(), "in use by another program") {
		t.Fatalf("second lock: %v", err)
	}
	release()
	release2, err := n.lock(path)
	if err != nil {
		t.Fatalf("after the release: %v", err)
	}
	release2()
	// through lockFor
	lock := n.lockFor(path)
	r, err := lock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock(); err == nil {
		t.Fatal("lockFor did not lock")
	}
	r()
}

func TestNodeLockChecksTheDeviceNumber(t *testing.T) {
	n, path := fakeNodes(t, "247:3") // sysfs says another device than the node is
	if _, err := n.lock(path); err == nil || !strings.Contains(err.Error(), "changed while it was opened") {
		t.Fatalf("error %v", err)
	}
	// the failed attempt did not keep the lock
	if err := os.WriteFile(filepath.Join(n.sysClass, "hidraw7", "dev"), []byte("0:0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	release, err := n.lock(path)
	if err != nil {
		t.Fatalf("lock after a refused node: %v", err)
	}
	release()
	// sysfs does not know the node
	if err := os.RemoveAll(filepath.Join(n.sysClass, "hidraw7")); err != nil {
		t.Fatal(err)
	}
	if _, err := n.lock(path); err == nil || !strings.Contains(err.Error(), "unknown to sysfs") {
		t.Fatalf("error %v", err)
	}
	// the node is gone
	n, path = fakeNodes(t, "0:0")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := n.lock(path); !errors.Is(err, syscall.ENOENT) {
		t.Fatalf("error %v", err)
	}
}

// a path that is no device node (the libusb backend of hidapi names devices differently) is not locked
func TestNodeLockSkipsOtherPaths(t *testing.T) {
	n, _ := fakeNodes(t, "0:0")
	release, err := n.lock("1-2:1.0")
	if err != nil {
		t.Fatal(err)
	}
	release()
	if realHidNodes.devPrefix != "/dev/" || realHidNodes.sysClass != "/sys/class/hidraw" {
		t.Fatalf("%+v", realHidNodes)
	}
	// without a lock function nothing is locked
	release, err = acquireNode(nil)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

// the LampArray holds the lock around every operation too
func TestLampArrayTakesTheNodeLock(t *testing.T) {
	l := newFakeLamp(10)
	a, _ := openFake(t, l)
	var events []string
	var lockErr error
	a.lock = func() (func(), error) {
		if lockErr != nil {
			return nil, lockErr
		}
		events = append(events, "lock")
		return func() { events = append(events, "unlock") }, nil
	}
	for name, op := range map[string]func() error{
		"colour":     func() error { return a.SetColor(1, 2, 3, 50) },
		"autonomous": func() error { return a.Autonomous() },
		"info":       func() error { _, err := a.Info(); return err },
	} {
		events = nil
		if err := op(); err != nil || !reflect.DeepEqual(events, []string{"lock", "unlock"}) {
			t.Errorf("%s: %v %v", name, err, events)
		}
	}
	// a failing report still releases it
	events = nil
	l.failSet[len(l.sets)] = errors.New("pipe")
	if err := a.Autonomous(); err == nil || !reflect.DeepEqual(events, []string{"lock", "unlock"}) {
		t.Fatalf("%v %v", err, events)
	}
	// no lock, no report at all
	before := len(l.sets)
	lockErr = syscall.EWOULDBLOCK
	for name, op := range map[string]func() error{
		"colour":     func() error { return a.SetColor(1, 2, 3, 50) },
		"autonomous": func() error { return a.Autonomous() },
		"info":       func() error { _, err := a.Info(); return err },
	} {
		if err := op(); !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(l.sets) != before {
		t.Fatal("a report was sent without the lock")
	}
}
