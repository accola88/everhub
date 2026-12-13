package devices

// EverHub: a device that fails every time it starts does not take the whole service down (fork file, hooks in
// initializeDevice, see docs/FORK.md).
//
// Many upstream drivers call logger.Fatal, which panics, when a device does not answer while it starts. The panic ends
// the service; systemd starts it again after 5 s (Restart=always), which heals a failure that happens once (a device
// not ready after a resume, a hub that missed one answer). A failure that happens on every start, though, ends the
// service again and again, and after 5 starts within 60 s systemd gives up: every device stays without control.
//
// So the first failed start of a device ends the service as upstream does (forkRestart), forkRestartDelay later: devices
// that start at the same time and fail too are recorded in the same run, so a single restart covers all of them (one
// restart per failing device would reach systemd's limit with five such devices). When the same device fails
// again within forkStartFailureWindow (the starts are recorded in forkStartFailuresFile, as the process does not
// survive), it is skipped instead and the other devices keep running; the log says why. Devices a receiver registered
// (DeviceRegisterEx callback) before its start failed are taken off the list again, and devices it registers later
// (its goroutines may still run, e.g. when a wireless device wakes up) are not listed. Goroutines a driver started before
// the failure keep running: they are not reachable (the driver's Init did not return); a restart of the service ends them.

import (
	"OpenLinkHub/src/cluster"
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/openrgb"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

var (
	forkStartFailureWindow = 2 * time.Minute
	forkRestart            = func(r any) { panic(r) } // as upstream: the service ends, systemd starts it again
	forkRestartDelay       = 3 * time.Second
	forkRestartLock        sync.Mutex
	forkRestartPending     bool
	forkStartFailuresFile  = func() string { return filepath.Join(config.GetConfig().ConfigPath, "start-failures.json") }
	forkNow                = time.Now
	forkStartFailuresLock  sync.Mutex
)

// deviceStart watches one driver's start
type deviceStart struct {
	productId uint16
	serial    string
	mutex     sync.Mutex
	done      bool
	skipped   bool
	linked    []*common.Device
}

func newDeviceStart(productId uint16, serial string) *deviceStart {
	return &deviceStart{productId: productId, serial: serial}
}

// addDevice is the callback of a receiver's driver: devices registered while the start runs are remembered, devices of
// a skipped receiver are not listed
func (s *deviceStart) addDevice(device *common.Device) {
	s.mutex.Lock()
	if s.skipped {
		s.mutex.Unlock()
		return
	}
	if !s.done && device != nil {
		s.linked = append(s.linked, device)
	}
	s.mutex.Unlock()
	addDevice(device)
}

// finish must be deferred directly in the goroutine that runs the driver's Init
func (s *deviceStart) finish() {
	r := recover()
	s.mutex.Lock()
	s.done = true
	linked := s.linked
	s.linked = nil
	s.mutex.Unlock()
	if r == nil {
		return
	}

	fields := logger.Fields{"productId": s.productId, "serial": s.serial, "error": r, "stack": string(debug.Stack())}
	if !repeatedStartFailure(fmt.Sprintf("%d/%s", s.productId, s.serial)) {
		logger.Log(fields).Error("Device start failed. The service ends in 3 seconds and is started again to retry the device")
		scheduleRestart(r)
		return
	}

	s.mutex.Lock()
	s.skipped = true
	s.mutex.Unlock()
	for _, l := range linked {
		if deleteLinkedDevice(l) {
			if c := cluster.Get(); c != nil {
				c.RemoveDeviceControllerBySerial(l.Serial)
			}
			if config.GetConfig().EnableOpenRGBTargetServer {
				openrgb.RemoveDeviceControllerBySerial(l.Serial)
			}
		}
	}
	logger.Log(fields).Error("Device start failed again within 2 minutes. The device was skipped so the other devices keep running; plug it in again or restart the service to retry")
}

// scheduleRestart ends the service forkRestartDelay from now; failures within that time add no second restart
func scheduleRestart(r any) {
	forkRestartLock.Lock()
	defer forkRestartLock.Unlock()
	if forkRestartPending {
		return
	}
	forkRestartPending = true
	time.AfterFunc(forkRestartDelay, func() { forkRestart(r) })
}

// repeatedStartFailure records a failed start of a device and reports whether it already failed within the window.
// Without a readable and writable record every failure counts as the first one (upstream's behaviour).
func repeatedStartFailure(key string) bool {
	forkStartFailuresLock.Lock()
	defer forkStartFailuresLock.Unlock()

	path := forkStartFailuresFile()
	now := forkNow()
	failures := map[string]int64{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &failures)
	}
	last, seen := failures[key]
	age := now.Sub(time.Unix(last, 0))
	repeated := seen && age >= 0 && age < forkStartFailureWindow

	for k, v := range failures {
		if a := now.Sub(time.Unix(v, 0)); a < 0 || a >= forkStartFailureWindow {
			delete(failures, k)
		}
	}
	failures[key] = now.Unix()
	data, _ := json.Marshal(failures)
	tmp := path + ".tmp"
	err := os.WriteFile(tmp, data, 0o600)
	if err == nil {
		err = os.Rename(tmp, path) // a process that ends while writing leaves the old record, not half a file
	}
	if err != nil {
		_ = os.Remove(tmp)
		logger.Log(logger.Fields{"error": err, "path": path}).Warn("Unable to record a failed device start")
		return false
	}
	return repeated
}
