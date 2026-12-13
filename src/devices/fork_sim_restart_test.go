//go:build everhubsim

package devices

// Simulation of the start guard together with systemd (go test -tags everhubsim -run TestSimRestartPolicy -v ./src/devices/).
// Every start is a process of its own (this test binary in the TestSimService role) with the real guard code, the
// real restart (panic) and the start record on disk; the parent plays systemd with the rules of everhub.service
// (Restart=always, RestartSec=5, StartLimitIntervalSec=60, StartLimitBurst=5), all times divided by 50. "upstream"
// runs the same devices without a usable start record, which is OpenLinkHub's behaviour (every failure ends the service).

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/logger"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	simScale         = 50
	simRestartSec    = 5 * time.Second / simScale
	simLimitInterval = 60 * time.Second / simScale
	simLimitBurst    = 5
	simWindow        = 2 * time.Minute / simScale
)

// TestSimService is one start of the service (only as a child process of TestSimRestartPolicy)
func TestSimService(t *testing.T) {
	if os.Getenv("SIM_SERVICE") != "1" {
		t.Skip("child process of TestSimRestartPolicy")
	}
	forkStartFailuresFile = func() string { return os.Getenv("SIM_FILE") }
	forkStartFailureWindow = simWindow
	forkRestartDelay = 3 * time.Second / simScale
	if off, err := time.ParseDuration(os.Getenv("SIM_CLOCK")); err == nil && off != 0 {
		forkNow = func() time.Time { return time.Now().Add(off) }
	}
	dir := os.Getenv("SIM_DIR")
	var zombie atomic.Int64

	for i, spec := range strings.Split(os.Getenv("SIM_DEVICES"), ",") {
		pid := uint16(0xfe00 + i)
		serial := fmt.Sprintf("sim-%d-%s", i, spec)
		ok := func(_, _ uint16, serial, _ string) *common.Device {
			return &common.Device{Serial: serial, Instance: &forkGuardDriver{}}
		}
		fatal := func() { logger.Log(logger.Fields{}).Fatal("Unable to write to a device") }
		switch spec {
		case "ok":
			deviceRegisterMap[pid] = Product{DeviceRegister: ok}
		case "always": // fails on every start (a damaged file, a device that never answers right)
			deviceRegisterMap[pid] = Product{DeviceRegister: func(v, p uint16, s, path string) *common.Device { fatal(); return ok(v, p, s, path) }}
		case "once": // fails on the first start only (not ready after a resume)
			marker := filepath.Join(dir, serial+".failed-once")
			deviceRegisterMap[pid] = Product{DeviceRegister: func(v, p uint16, s, path string) *common.Device {
				if _, err := os.Stat(marker); err != nil {
					_ = os.WriteFile(marker, nil, 0o600)
					fatal()
				}
				return ok(v, p, s, path)
			}}
		case "receiver": // registers a wireless device, fails, and its goroutine registers one more when it wakes up
			deviceRegisterMap[pid] = Product{DeviceRegisterEx: func(_, _ uint16, s, _ string, add func(*common.Device)) *common.Device {
				add(&common.Device{Serial: s + "-wireless", Instance: &forkGuardDriver{}})
				go func() {
					time.Sleep(100 * time.Millisecond)
					add(&common.Device{Serial: s + "-wakes", Instance: &forkGuardDriver{}})
				}()
				fatal()
				return nil
			}}
		case "late": // starts a background loop, then fails (19 upstream drivers can do this)
			deviceRegisterMap[pid] = Product{DeviceRegister: func(v, p uint16, s, path string) *common.Device {
				go func() {
					for {
						zombie.Add(1)
						time.Sleep(10 * time.Millisecond)
					}
				}()
				fatal()
				return ok(v, p, s, path)
			}}
		}
		initializeDevice(pid, serial, "/dev/null")
	}
	initWG.Wait()
	before := zombie.Load()
	time.Sleep(200 * time.Millisecond) // wireless devices wake up, background loops run

	var listedNow []string
	mutex.Lock()
	for serial := range devices {
		if strings.HasPrefix(serial, "sim-") {
			listedNow = append(listedNow, serial)
		}
	}
	mutex.Unlock()
	sort.Strings(listedNow)
	fmt.Printf("SIMLISTED %s\n", strings.Join(listedNow, " "))
	fmt.Printf("SIMZOMBIE %v\n", zombie.Load() > before)
	time.Sleep(4 * forkRestartDelay) // a pending restart ends the process before it counts as running
}

type simResult struct {
	starts int
	gaveUp bool
	listed string
	zombie bool
}

func (r simResult) String() string {
	if r.gaveUp {
		return fmt.Sprintf("%d starts, systemd GAVE UP: no device controlled", r.starts)
	}
	z := ""
	if r.zombie {
		z = ", a background loop of the skipped driver still runs"
	}
	return fmt.Sprintf("%d starts, running, listed: [%s]%s", r.starts, r.listed, z)
}

func simSystemd(t *testing.T, devicesSpec string, upstream bool, prepare func(dir, file string), clock func(start int) time.Duration) simResult {
	dir := t.TempDir()
	file := filepath.Join(dir, "start-failures.json")
	if upstream {
		file = filepath.Join(dir, "missing", "start-failures.json") // no record: every failure ends the service
	}
	if prepare != nil {
		prepare(dir, file)
	}
	var starts []time.Time
	for {
		recent := 0
		for _, s := range starts {
			if time.Since(s) < simLimitInterval {
				recent++
			}
		}
		if recent >= simLimitBurst {
			return simResult{starts: len(starts), gaveUp: true}
		}
		starts = append(starts, time.Now())
		off := time.Duration(0)
		if clock != nil {
			off = clock(len(starts))
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestSimService$", "-test.v")
		cmd.Env = append(os.Environ(), "SIM_SERVICE=1", "SIM_FILE="+file, "SIM_DIR="+dir, "SIM_DEVICES="+devicesSpec,
			"SIM_CLOCK="+off.String(), "TMPDIR="+dir)
		out, err := cmd.CombinedOutput()
		if err == nil {
			r := simResult{starts: len(starts)}
			if strings.Contains(string(out), "panic: ") {
				t.Fatalf("start %d panicked but exited 0:\n%s", len(starts), out)
			}
			for _, line := range strings.Split(string(out), "\n") {
				if v, found := strings.CutPrefix(line, "SIMLISTED "); found {
					r.listed = v
				}
				if v, found := strings.CutPrefix(line, "SIMZOMBIE "); found {
					r.zombie = v == "true"
				}
			}
			return r
		}
		if !strings.Contains(string(out), "panic: ") {
			t.Fatalf("start %d ended without a panic: %v\n%s", len(starts), err, out)
		}
		time.Sleep(simRestartSec)
	}
}

func TestSimRestartPolicy(t *testing.T) {
	scenarios := []struct {
		name    string
		devices string
		prepare func(dir, file string)
		clock   func(start int) time.Duration
	}{
		{name: "one device fails on every start, two others fine", devices: "ok,always,ok"},
		{name: "one device fails once (after a resume)", devices: "ok,once,ok"},
		{name: "receiver with wireless devices fails on every start", devices: "ok,receiver"},
		{name: "driver fails after it started a background loop", devices: "ok,late"},
		{name: "three devices fail on every start", devices: "ok,always,always,always"},
		{name: "six devices fail on every start", devices: "ok,always,always,always,always,always,always"},
		{name: "fails once and another fails always", devices: "once,always,ok"},
		{name: "start record cut off (power loss while writing)", devices: "ok,always",
			prepare: func(_, file string) { _ = os.WriteFile(file, []byte(`{"65025/sim-1-alw`), 0o600) }},
		{name: "start record not writable (read-only config folder)", devices: "ok,always",
			prepare: func(dir, file string) {
				_ = os.MkdirAll(filepath.Dir(file), 0o755)
				_ = os.Chmod(filepath.Dir(file), 0o500)
				t.Cleanup(func() { _ = os.Chmod(filepath.Dir(file), 0o755) })
			}},
		{name: "clock jumps back an hour between the starts", devices: "ok,always",
			clock: func(start int) time.Duration {
				if start >= 2 {
					return -time.Hour
				}
				return 0
			}},
		{name: "clock jumps ahead a day between the starts", devices: "ok,always",
			clock: func(start int) time.Duration {
				if start >= 2 {
					return 24 * time.Hour
				}
				return 0
			}},
	}
	for _, sc := range scenarios {
		fork := simSystemd(t, sc.devices, false, sc.prepare, sc.clock)
		up := simSystemd(t, sc.devices, true, nil, sc.clock)
		t.Logf("\n%s (%s)\n  EverHub:  %s\n  upstream: %s", sc.name, sc.devices, fork, up)
	}
}
