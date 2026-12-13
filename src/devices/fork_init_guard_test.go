package devices

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/dispatcher"
	"OpenLinkHub/src/logger"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain gives code that logs a configuration and a logger in a temporary directory
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "everhub-devices-test")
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

const (
	guardFailing   = 0xfff1 // logger.Fatal while it starts
	guardFailingEx = 0xfff2 // a receiver: registers a wireless device, then a runtime panic
	guardWorking   = 0xfff3
)

// guardSetup registers the test drivers, records restarts instead of ending the test, and keeps the start record in
// a temporary file; everything is undone after the test
var receiverAdd func(*common.Device) // the callback the failing receiver got, for a wireless device that connects later

func guardSetup(t *testing.T) (restarts func() int, reached func() bool, working *forkGuardDriver, laterAdd func() func(*common.Device)) {
	t.Helper()
	for _, pid := range []uint16{guardFailing, guardFailingEx, guardWorking} {
		if _, taken := deviceRegisterMap[pid]; taken {
			t.Fatalf("test product id %d is a real device", pid)
		}
	}
	var mu sync.Mutex
	count, after := 0, false
	receiverAdd = nil
	working = &forkGuardDriver{}

	deviceRegisterMap[guardFailing] = Product{Name: "failing", DeviceRegister: func(_, _ uint16, serial, _ string) *common.Device {
		logger.Log(logger.Fields{}).Fatal("Unable to write to a device")
		mu.Lock()
		after = true
		mu.Unlock()
		return &common.Device{Serial: serial, Instance: &forkGuardDriver{}}
	}}
	deviceRegisterMap[guardFailingEx] = Product{Name: "failing receiver", DeviceRegisterEx: func(_, _ uint16, serial, _ string, add func(*common.Device)) *common.Device {
		add(&common.Device{Serial: serial + "-wireless", Instance: &forkGuardDriver{}})
		mu.Lock()
		receiverAdd = add
		mu.Unlock()
		var dev *common.Device
		_ = dev.Serial // a nil pointer, a runtime panic
		mu.Lock()
		after = true
		mu.Unlock()
		return &common.Device{Serial: serial, Instance: &forkGuardDriver{}}
	}}
	deviceRegisterMap[guardWorking] = Product{Name: "working", DeviceRegister: func(_, _ uint16, serial, _ string) *common.Device {
		return &common.Device{Serial: serial, Instance: working}
	}}

	oldRestart, oldFile, oldNow, oldDelay := forkRestart, forkStartFailuresFile, forkNow, forkRestartDelay
	file := filepath.Join(t.TempDir(), "start-failures.json")
	forkRestartDelay = 20 * time.Millisecond
	forkRestartLock.Lock()
	forkRestartPending = false
	forkRestartLock.Unlock()
	// the real restart ends the process; this one counts and lets the next run's restart happen
	forkRestart = func(any) {
		mu.Lock()
		count++
		mu.Unlock()
		forkRestartLock.Lock()
		forkRestartPending = false
		forkRestartLock.Unlock()
	}
	forkStartFailuresFile = func() string { return file }
	t.Cleanup(func() {
		forkRestart, forkStartFailuresFile, forkNow, forkRestartDelay = oldRestart, oldFile, oldNow, oldDelay
		delete(deviceRegisterMap, guardFailing)
		delete(deviceRegisterMap, guardFailingEx)
		delete(deviceRegisterMap, guardWorking)
		mutex.Lock()
		for serial := range devices {
			if len(serial) > 11 && serial[:11] == "fork-guard-" {
				delete(devices, serial)
			}
		}
		mutex.Unlock()
	})
	restarts = func() int { mu.Lock(); defer mu.Unlock(); return count }
	laterAdd = func() func(*common.Device) { mu.Lock(); defer mu.Unlock(); return receiverAdd }
	reached = func() bool { mu.Lock(); defer mu.Unlock(); return after }
	return restarts, reached, working, laterAdd
}

func listed(serial string) bool {
	mutex.Lock()
	defer mutex.Unlock()
	_, ok := devices[serial]
	return ok
}

// start runs one device start and waits until a restart it scheduled has happened
func start(pid uint16, serial string) {
	initializeDevice(pid, serial, "/dev/null")
	initWG.Wait()
	time.Sleep(3 * forkRestartDelay)
}

// the first failed start ends the service as upstream does (systemd starts it again, which heals a failure that
// happens once); the device is not listed and the code after the failure does not run
func TestDeviceStartFirstFailureRestarts(t *testing.T) {
	restarts, reached, _, _ := guardSetup(t)
	start(guardFailing, "fork-guard-failing")
	if restarts() != 1 {
		t.Fatalf("%d restarts, want 1", restarts())
	}
	if reached() || listed("fork-guard-failing") {
		t.Fatal("the failed start went on")
	}
	data, err := os.ReadFile(forkStartFailuresFile())
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]int64
	if err = json.Unmarshal(data, &record); err != nil || record[fmt.Sprintf("%d/fork-guard-failing", guardFailing)] == 0 {
		t.Fatalf("start not recorded: %s", data)
	}
}

// with the real restart the first failure really ends the process (exit code and message as upstream's crash)
func TestDeviceStartFirstFailureEndsProcess(t *testing.T) {
	if os.Getenv("EVERHUB_GUARD_HELPER") == "1" {
		real := forkRestart
		guardSetup(t)
		forkRestart = real
		start(guardFailing, "fork-guard-failing")
		time.Sleep(time.Second)
		return // not reached: the restart ends the process
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestDeviceStartFirstFailureEndsProcess$")
	cmd.Env = append(os.Environ(), "EVERHUB_GUARD_HELPER=1", "TMPDIR="+t.TempDir()) // the crashed process leaves its folders in ours
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() == 0 {
		t.Fatalf("the process did not end: %v", err)
	}
	if !strings.Contains(string(out), "panic: Unable to write to a device") {
		t.Fatalf("no panic of the failed start in the output:\n%s", out)
	}
}

// several devices that fail at the same start cost one restart together, and are all skipped at the next start
func TestDeviceStartManyFailuresOneRestart(t *testing.T) {
	restarts, _, working, _ := guardSetup(t)
	var pids []uint16
	for pid := uint16(0xffe0); pid < 0xffe6; pid++ {
		if _, taken := deviceRegisterMap[pid]; taken {
			t.Fatalf("test product id %d is a real device", pid)
		}
		deviceRegisterMap[pid] = deviceRegisterMap[guardFailing]
		pids = append(pids, pid)
	}
	t.Cleanup(func() {
		for _, pid := range pids {
			delete(deviceRegisterMap, pid)
		}
	})
	round := func() {
		for _, pid := range pids {
			initializeDevice(pid, fmt.Sprintf("fork-guard-many-%d", pid), "/dev/null")
		}
		initializeDevice(guardWorking, "fork-guard-working", "/dev/null")
		initWG.Wait()
		time.Sleep(3 * forkRestartDelay)
	}
	round()
	if restarts() != 1 {
		t.Fatalf("first start: %d restarts, want 1 for all six", restarts())
	}
	round()
	if restarts() != 1 {
		t.Fatalf("second start restarted again (%d restarts)", restarts())
	}
	for _, pid := range pids {
		if listed(fmt.Sprintf("fork-guard-many-%d", pid)) {
			t.Fatal("a failed device is listed")
		}
	}
	if !listed("fork-guard-working") || !working.dispatcher {
		t.Fatal("the device next to them did not start")
	}
}

// the same device fails again within the window: it is skipped (no restart loop), the wireless device its receiver
// registered before the failure leaves the list, a device next to it starts as usual
func TestDeviceStartRepeatedFailureIsSkipped(t *testing.T) {
	restarts, _, working, laterAdd := guardSetup(t)
	start(guardFailingEx, "fork-guard-receiver")
	if restarts() != 1 {
		t.Fatalf("first failure: %d restarts, want 1", restarts())
	}
	start(guardFailingEx, "fork-guard-receiver")
	start(guardWorking, "fork-guard-working")
	if restarts() != 1 {
		t.Fatalf("repeated failure restarted the service (%d restarts)", restarts())
	}
	if listed("fork-guard-receiver") || listed("fork-guard-receiver-wireless") {
		t.Fatal("the skipped receiver or its wireless device is still listed")
	}
	if !listed("fork-guard-working") || !working.dispatcher {
		t.Fatal("the device next to it did not start")
	}
	laterAdd()(&common.Device{Serial: "fork-guard-receiver-wakes", Instance: &forkGuardDriver{}})
	if listed("fork-guard-receiver-wakes") {
		t.Fatal("a wireless device of the skipped receiver was listed later")
	}
}

// a failure after the window counts as a first failure again
func TestDeviceStartFailureAfterWindowRestartsAgain(t *testing.T) {
	restarts, _, _, _ := guardSetup(t)
	now := time.Now()
	forkNow = func() time.Time { return now }
	start(guardFailing, "fork-guard-failing")
	now = now.Add(forkStartFailureWindow + time.Second)
	start(guardFailing, "fork-guard-failing")
	if restarts() != 2 {
		t.Fatalf("%d restarts, want 2", restarts())
	}
}

// without a writable record every failure ends the service, as upstream
func TestDeviceStartWithoutRecordRestarts(t *testing.T) {
	restarts, _, _, _ := guardSetup(t)
	forkStartFailuresFile = func() string { return filepath.Join(t.TempDir(), "missing", "start-failures.json") }
	start(guardFailing, "fork-guard-failing")
	start(guardFailing, "fork-guard-failing")
	if restarts() != 2 {
		t.Fatalf("%d restarts, want 2", restarts())
	}
}

// devices a receiver registers after its start (a wireless device that connects later) are not tracked
func TestDeviceStartTracksOnlyWhileStarting(t *testing.T) {
	s := newDeviceStart(1, "fork-guard-tracking")
	s.addDevice(&common.Device{Serial: "fork-guard-a", Instance: &forkGuardDriver{}})
	func() { defer s.finish() }()
	s.addDevice(&common.Device{Serial: "fork-guard-b", Instance: &forkGuardDriver{}})
	if len(s.linked) != 0 {
		t.Fatalf("%d devices tracked after the start", len(s.linked))
	}
	if !listed("fork-guard-a") || !listed("fork-guard-b") {
		t.Fatal("devices not listed")
	}
	mutex.Lock()
	delete(devices, "fork-guard-a")
	delete(devices, "fork-guard-b")
	mutex.Unlock()
}

// forkGuardDriver is a driver whose start works
type forkGuardDriver struct{ dispatcher bool }

func (d *forkGuardDriver) SetDispatcher(_ dispatcher.DeviceDispatcher) { d.dispatcher = true }
