package k100

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/logger"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sstallion/go-hid"
)

// TestMain gives code that logs a configuration and a logger in a temporary directory
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "everhub-k100-test")
	if err != nil {
		panic(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if err = os.Chdir(dir); err != nil {
		panic(err)
	}
	config.Init()
	logger.Init()
	if err = os.Chdir(wd); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// forkTestSetup sets short pauses; the old pauses come back after the test
func forkTestSetup(t *testing.T) {
	t.Helper()
	mode, read, retry, settle, drain := forkModePause, forkReadLimit, forkRetryPause, forkLedSettle, forkDrainLimit
	forkModePause, forkReadLimit, forkRetryPause, forkLedSettle, forkDrainLimit = 40*time.Millisecond, 20*time.Millisecond, 10*time.Millisecond, time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() {
		forkModePause, forkReadLimit, forkRetryPause, forkLedSettle, forkDrainLimit = mode, read, retry, settle, drain
	})
}

// fakeKeyboard answers the start commands like a K100; silent commands get no answer in time
type fakeKeyboard struct {
	mu        sync.Mutex
	writes    []string
	firstAt   time.Time
	queue     [][]byte
	silent    map[string]int // command → requests left without an answer in time
	late      []byte         // the answer of a silent request, which arrives after its time limit
	lateOn    bool
	unplug    bool
	closed    bool
	firmware  [3]int
	readErr   map[string]int // command → answers that fail to read (the read itself errors, as when unplugged)
	short     map[string]int // command → answers that are too short
	failNext  bool
	goneOnErr bool              // the failed read is the keyboard being unplugged
	then      map[string][]byte // a report that follows the answer of a command
}

func (k *fakeKeyboard) command(p []byte) string {
	cmd := p[headerSize:]
	for name, c := range map[string][]byte{"software": cmdSoftwareMode, "hardware": cmdHardwareMode, "led": cmdActivateLed, "firmware": cmdGetFirmware} {
		if bytes.HasPrefix(cmd, c) {
			return name
		}
	}
	return "other"
}

func (k *fakeKeyboard) answer(name string, fw [3]int) []byte {
	a := make([]byte, 64)
	a[1] = 0x08
	if name == "firmware" {
		a[3], a[4] = byte(fw[0]), byte(fw[1])
		binary.LittleEndian.PutUint16(a[5:7], uint16(fw[2]))
	}
	return a
}

func (k *fakeKeyboard) Write(p []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.unplug {
		return 0, errors.New("no such device")
	}
	if len(k.writes) == 0 {
		k.firstAt = time.Now()
	}
	name := k.command(p)
	k.writes = append(k.writes, name)
	if k.readErr[name] > 0 {
		k.readErr[name]--
		k.failNext = true
	}
	if k.short[name] > 0 {
		k.short[name]--
		k.queue = append(k.queue, []byte{0, 0x08, 0})
		return len(p), nil
	}
	if k.silent[name] > 0 {
		k.silent[name]--
		if k.lateOn {
			k.late = k.answer(name, [3]int{9, 9, 9})
		}
		return len(p), nil
	}
	k.queue = append(k.queue, k.answer(name, k.firmware))
	if r, ok := k.then[name]; ok {
		k.queue = append(k.queue, r)
	}
	return len(p), nil
}

func (k *fakeKeyboard) ReadWithTimeout(p []byte, timeout time.Duration) (int, error) {
	k.mu.Lock()
	if k.failNext {
		k.failNext = false
		if k.goneOnErr {
			k.unplug = true
		}
		k.mu.Unlock()
		return -1, errors.New("read error")
	}
	if len(k.queue) > 0 {
		a := k.queue[0]
		k.queue = k.queue[1:]
		k.mu.Unlock()
		return copy(p, a), nil
	}
	k.mu.Unlock()
	time.Sleep(timeout)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.late != nil { // arrives just after the time limit
		k.queue = append(k.queue, k.late)
		k.late = nil
	}
	return 0, hid.ErrTimeout
}

func (k *fakeKeyboard) Close() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.closed = true
	return nil
}

func newFakeKeyboard() *fakeKeyboard {
	return &fakeKeyboard{silent: map[string]int{}, readErr: map[string]int{}, short: map[string]int{}, then: map[string][]byte{}, firmware: [3]int{1, 20, 42}}
}

func (k *fakeKeyboard) sent() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return strings.Join(k.writes, ",")
}

// a keyboard that answers starts as upstream starts it, after the pause in hardware mode
func TestForkStartAnswers(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	d := &Device{Serial: "fake-k100", Product: "K100"}
	start := time.Now()
	if !d.forkStart(k) {
		t.Fatal("start failed")
	}
	if got := k.sent(); got != "software,led,firmware" {
		t.Fatalf("sent %s", got)
	}
	if d.Firmware != "1.20.42" {
		t.Fatalf("firmware %q", d.Firmware)
	}
	if k.firstAt.Sub(start) < forkModePause {
		t.Fatalf("software mode after %v, pause is %v", k.firstAt.Sub(start), forkModePause)
	}
	if k.closed {
		t.Fatal("keyboard closed")
	}
}

// the firmware answer comes too late (the hang after a restart): the second attempt drops it and starts the keyboard,
// with the right firmware (without the drop every answer would belong to the request before it)
func TestForkStartRetriesAfterLateAnswer(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.silent["firmware"] = 1
	k.lateOn = true
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if !d.forkStart(k) {
		t.Fatal("start failed")
	}
	if got := k.sent(); got != "software,led,firmware,software,led,firmware" {
		t.Fatalf("sent %s", got)
	}
	if d.Firmware != "1.20.42" {
		t.Fatalf("firmware %q (a late answer was read as the next one)", d.Firmware)
	}
}

// a keyboard that never answers is put back into hardware mode, closed and skipped, within a bounded time
func TestForkStartGivesUp(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.silent["software"] = 99
	k.silent["hardware"] = 99
	d := &Device{Serial: "fake-k100", Product: "K100"}
	start := time.Now()
	if d.forkStart(k) {
		t.Fatal("start of a silent keyboard succeeded")
	}
	if got := k.sent(); got != "software,software,hardware" {
		t.Fatalf("sent %s", got)
	}
	if !k.closed {
		t.Fatal("keyboard not closed")
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("gave up after %v", took)
	}
}

// an unplugged keyboard (write fails) is skipped without a panic
func TestForkStartUnplugged(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.unplug = true
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if d.forkStart(k) {
		t.Fatal("start of an unplugged keyboard succeeded")
	}
	if !k.closed {
		t.Fatal("keyboard not closed")
	}
}

// the keyboard is unplugged while the start waits for an answer (the read fails): skipped without a panic
func TestForkStartUnpluggedWhileReading(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.readErr["firmware"] = 1
	k.goneOnErr = true
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if d.forkStart(k) {
		t.Fatal("start of an unplugged keyboard succeeded")
	}
	if !k.closed {
		t.Fatal("keyboard not closed")
	}
}

// one read fails, the second attempt starts the keyboard (the answer left behind by the failed read is dropped)
func TestForkStartReadErrorOnce(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.readErr["led"] = 1
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if !d.forkStart(k) {
		t.Fatal("start failed")
	}
	if got := k.sent(); got != "software,led,software,led,firmware" {
		t.Fatalf("sent %s", got)
	}
	if d.Firmware != "1.20.42" {
		t.Fatalf("firmware %q", d.Firmware)
	}
}

// an answer too short for a firmware version is a failed attempt (not a version read from an empty buffer)
func TestForkStartShortAnswer(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.short["firmware"] = 1
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if !d.forkStart(k) {
		t.Fatal("start failed")
	}
	if got := k.sent(); got != "software,led,firmware,software,led,firmware" {
		t.Fatalf("sent %s", got)
	}
	if d.Firmware != "1.20.42" {
		t.Fatalf("firmware %q", d.Firmware)
	}
}

// a report already waiting when the start begins is dropped, so every answer belongs to its request
func TestForkStartDropsWaitingReport(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.queue = append(k.queue, k.answer("firmware", [3]int{9, 9, 9}))
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if !d.forkStart(k) {
		t.Fatal("start failed")
	}
	if d.Firmware != "1.20.42" {
		t.Fatalf("firmware %q (a waiting report was read as an answer)", d.Firmware)
	}
}

// a firmware answer without a version (an earlier answer read in its place) waits for the next one
func TestForkStartFirmwareWithoutVersionReadsNext(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.firmware = [3]int{0, 0, 0}
	k.then["firmware"] = k.answer("firmware", [3]int{1, 20, 42})
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if !d.forkStart(k) {
		t.Fatal("start failed")
	}
	if d.Firmware != "1.20.42" || k.sent() != "software,led,firmware" {
		t.Fatalf("firmware %q, sent %s", d.Firmware, k.sent())
	}
}

// no answer with a version: the attempt failed (no start with an invented firmware)
func TestForkStartNoFirmwareVersionFails(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.firmware = [3]int{0, 0, 0}
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if d.forkStart(k) {
		t.Fatalf("started with firmware %q", d.Firmware)
	}
	if got := k.sent(); got != "software,led,firmware,software,led,firmware,hardware" {
		t.Fatalf("sent %s", got)
	}
}

// a report that arrives after the last answer is dropped, so upstream's first transfer reads its own answer
func TestForkStartLeavesNoAnswerBehind(t *testing.T) {
	forkTestSetup(t)
	k := newFakeKeyboard()
	k.then["firmware"] = k.answer("led", [3]int{})
	d := &Device{Serial: "fake-k100", Product: "K100"}
	if !d.forkStart(k) {
		t.Fatal("start failed")
	}
	k.mu.Lock()
	left := len(k.queue)
	k.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d reports left for upstream's transfers", left)
	}
}

// Init uses the fork's start, not upstream's blocking calls (an upstream merge must keep the hook)
func TestInitUsesForkStart(t *testing.T) {
	src, err := os.ReadFile("k100.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	begin := strings.Index(s, "\nfunc Init(")
	end := strings.Index(s[begin:], "\n}\n")
	if begin < 0 || end < 0 {
		t.Fatal("Init not found")
	}
	body := s[begin : begin+end]
	if !strings.Contains(body, "if !d.forkStart(dev) {") {
		t.Fatal("Init does not call forkStart")
	}
	for _, call := range []string{"d.setSoftwareMode()", "d.initLeds()", "d.getDeviceFirmware()"} {
		if strings.Contains(body, call) {
			t.Fatalf("Init calls upstream's %s again (blocking read, Fatal): keep the fork's start", call)
		}
	}
}
