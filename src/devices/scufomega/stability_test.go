package scufomega

// Stability: the HID handle is freed once on unplug, the profile file survives a failed save, bursts of notifications do
// not start a goroutine each, and the HTTP path of the live reports never waits for the controller. No hardware is
// involved, everything runs against the fake handle of fake_test.go.

import (
	"OpenLinkHub/src/config"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// countingHandle stands in for *hid.Device on the owner's side: it counts Close and lets the fake notice a use of the
// handle after it was freed
type countingHandle struct {
	closes atomic.Int32
	fake   *fakeHID
}

func (h *countingHandle) Close() error {
	h.closes.Add(1)
	h.fake.Close()
	return nil
}

// newFakeWired returns a controller on the cable: it owns its transport and handle
func newFakeWired(t *testing.T, serial string) (*Device, *fakeHID, *countingHandle) {
	t.Helper()
	f := newFakeHID()
	h := &countingHandle{fake: f}
	tr := newTransport(f, nil)
	tr.start()
	d := &Device{Product: productController, Serial: serial, Wired: true, Connected: true, ProfileCount: 3,
		Template: templateName, t: tr, dev: h, stopChan: make(chan struct{})}
	t.Cleanup(func() { tr.shutdown() })
	return d, f, h
}

// the handle is freed exactly when it has to be and no use of it follows
func requireClosedOnce(t *testing.T, f *fakeHID, h *countingHandle) {
	t.Helper()
	waitFor(t, "handle closed", func() bool { return h.closes.Load() >= 1 })
	time.Sleep(readTimeout + 50*time.Millisecond) // a second close, or a reader that was missed, would show by now
	if n := h.closes.Load(); n != 1 {
		t.Fatalf("handle closed %d times", n)
	}
	if n := f.misuse.Load(); n != 0 {
		t.Fatalf("%d uses of the handle during or after its close", n)
	}
}

func TestWiredStopDirtyClosesHandle(t *testing.T) {
	d, f, h := newFakeWired(t, "wireddirty1")
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil { // the reader and a session are in use
		t.Fatal(err)
	}
	if d.StopDirty() != 2 {
		t.Fatal("StopDirty did not report the device as removed")
	}
	requireClosedOnce(t, f, h)
	d.StopDirty() // a second unplug event
	requireClosedOnce(t, f, h)
}

func TestReceiverStopDirtyClosesHandle(t *testing.T) {
	r, _, f := newFakeReceiver(t)
	h := &countingHandle{fake: f}
	r.dev = h
	t.Cleanup(r.forget)
	if _, err := r.t.command(addrReceiver, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	if r.StopDirty() != 2 {
		t.Fatal("StopDirty did not report the device as removed")
	}
	requireClosedOnce(t, f, h)
	r.StopDirty()
	requireClosedOnce(t, f, h)
}

func TestStopAfterStopDirtyClosesOnce(t *testing.T) {
	d, f, h := newFakeWired(t, "wireddirty2")
	d.StopDirty()
	waitFor(t, "handle closed", func() bool { return h.closes.Load() == 1 })
	d.Stop()
	requireClosedOnce(t, f, h)

	r, _, rf := newFakeReceiver(t)
	rh := &countingHandle{fake: rf}
	r.dev = rh
	t.Cleanup(r.forget)
	r.StopDirty()
	waitFor(t, "receiver handle closed", func() bool { return rh.closes.Load() == 1 })
	r.Stop()
	requireClosedOnce(t, rf, rh)
}

// Stop and StopDirty at the same time (service shutdown while the cable is pulled): one close
func TestStopAndStopDirtyTogetherCloseOnce(t *testing.T) {
	for i := 0; i < 20; i++ {
		d, f, h := newFakeWired(t, "wireddirty3")
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); d.Stop() }()
		go func() { defer wg.Done(); d.StopDirty() }()
		wg.Wait()
		waitFor(t, "handle closed", func() bool { return h.closes.Load() >= 1 })
		time.Sleep(20 * time.Millisecond)
		if n := h.closes.Load(); n != 1 {
			t.Fatalf("round %d: handle closed %d times", i, n)
		}
		if n := f.misuse.Load(); n != 0 {
			t.Fatalf("round %d: %d uses of the handle after its close", i, n)
		}
	}
}

func TestStopAloneClosesOnce(t *testing.T) {
	d, f, h := newFakeWired(t, "wiredstop1")
	d.Stop()
	d.Stop()
	requireClosedOnce(t, f, h)
}

// a controller behind the receiver has no handle of its own: neither Stop nor StopDirty closes the receiver's
func TestControllerBehindReceiverClosesNothing(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	h := &countingHandle{fake: f}
	r.dev = h
	t.Cleanup(r.forget)
	d.StopDirty()
	d.Stop()
	time.Sleep(readTimeout + 50*time.Millisecond)
	if n := h.closes.Load(); n != 0 {
		t.Fatalf("the receiver's handle was closed %d times by its controller", n)
	}
}

// a handle whose reader did not end is left open, and a later call tries again
func TestHandleLeftOpenUntilReaderEnds(t *testing.T) {
	f := newFakeHID()
	h := &countingHandle{fake: f}
	tr := newTransport(f, nil) // never started: shutdown has nothing to wait for
	var o handleOwner
	tr.started.Store(true) // but pretend a reader runs that does not end
	if o.release(h, tr, "stuck") {
		t.Fatal("released while the reader did not end")
	}
	if h.closes.Load() != 0 {
		t.Fatal("handle closed under a running reader")
	}
	close(tr.done) // the reader ends
	if !o.release(h, tr, "stuck") || h.closes.Load() != 1 {
		t.Fatalf("not released after the reader ended (%d closes)", h.closes.Load())
	}
}

// ---- profile file ----

func testProfilePath(name string) string {
	return profilePath(config.GetConfig().ConfigPath, name)
}

func TestWriteFileAtomicReplacesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")
	for _, text := range []string{"first", "second, longer than the first"} {
		profileFileMu.Lock()
		err := writeFileAtomic(path, []byte(text))
		profileFileMu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != text {
			t.Fatalf("got %q %v", got, err)
		}
		if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("temporary file left behind: %v", err)
		}
	}
}

// a save that fails halfway leaves the old file as it was and no temporary file
func TestWriteFileAtomicFailureKeepsOldFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")
	if err := os.WriteFile(path, []byte("old content"), 0644); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("disk full")
	profileFileMu.Lock()
	saved := syncFile
	syncFile = func(*os.File) error { return failure }
	profileFileMu.Unlock()
	defer func() {
		profileFileMu.Lock()
		syncFile = saved
		profileFileMu.Unlock()
	}()

	profileFileMu.Lock()
	err := writeFileAtomic(path, []byte("new content that never made it"))
	profileFileMu.Unlock()
	if !errors.Is(err, failure) {
		t.Fatalf("error %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "old content" {
		t.Fatalf("old file is %q %v", got, err)
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary file left behind: %v", err)
	}
}

// the temporary file cannot even be created: the old file stays
func TestWriteFileAtomicCannotCreateTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.json")
	if err := os.WriteFile(path, []byte("old content"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".tmp", 0755); err != nil { // a directory is in the way
		t.Fatal(err)
	}
	profileFileMu.Lock()
	err := writeFileAtomic(path, []byte("new"))
	profileFileMu.Unlock()
	if err == nil {
		t.Fatal("no error")
	}
	if got, _ := os.ReadFile(path); string(got) != "old content" {
		t.Fatalf("old file is %q", got)
	}
}

// saves from many goroutines (HTTP handlers, readState) never leave a half written file
func TestSaveDeviceProfileConcurrent(t *testing.T) {
	d, _ := newFakeController(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "c.json")
	d.DeviceProfile = &DeviceProfile{Active: true, Path: path, Serial: "faketest"}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				d.mutex.Lock()
				d.Brightness = g*100 + i
				d.mutex.Unlock()
				d.saveDeviceProfile()
				if buf, err := os.ReadFile(path); err == nil {
					var p DeviceProfile
					if err := json.Unmarshal(buf, &p); err != nil {
						t.Errorf("reader saw a damaged file: %v", err)
						return
					}
				}
			}
		}(g)
	}
	wg.Wait()
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary file left behind: %v", err)
	}
}

func brokenFiles(t *testing.T, path string) []string {
	t.Helper()
	matches, err := filepath.Glob(path + ".broken-*")
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

// a profile file that cannot be decoded is kept under a new name, the defaults are used and written
func TestLoadDamagedProfileIsSetAside(t *testing.T) {
	const name = "DAMAGED0001"
	path := testProfilePath(name)
	damaged := `{"Active": true, "KeyAssignments": {"0": {"24": {"Type": 1, "Tar` // cut off in the middle of a save
	if err := os.WriteFile(path, []byte(damaged), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Remove(path)
		for _, b := range brokenFiles(t, path) {
			_ = os.Remove(b)
		}
	})

	d := newControllerForTest(&deviceInfo{Serial: name}, name, false)
	if d.DeviceProfile == nil || d.DeviceProfile.Path != path || !d.DeviceProfile.Active || d.DeviceProfile.Serial != name {
		t.Fatalf("defaults not used: %+v", d.DeviceProfile)
	}
	broken := brokenFiles(t, path)
	if len(broken) != 1 {
		t.Fatalf("broken files: %v", broken)
	}
	if got, err := os.ReadFile(broken[0]); err != nil || string(got) != damaged {
		t.Fatalf("the damaged file was not kept: %q %v", got, err)
	}
	// the file at the original name now holds the defaults and can be read
	buf, err := os.ReadFile(path)
	var p DeviceProfile
	if err != nil || json.Unmarshal(buf, &p) != nil || p.Serial != name {
		t.Fatalf("profile file after the load: %q %v", buf, err)
	}
	if suffix := strings.TrimPrefix(broken[0], path+".broken-"); suffix == "" || suffix[0] < '0' || suffix[0] > '9' {
		t.Fatalf("unexpected name %s", broken[0])
	}

	// loading the good file again keeps everything
	d2 := newControllerForTest(&deviceInfo{Serial: name}, name, false)
	if d2.DeviceProfile == nil || len(brokenFiles(t, path)) != 1 {
		t.Fatalf("second load: %+v %v", d2.DeviceProfile, brokenFiles(t, path))
	}
}

// two damaged files in the same second do not overwrite each other
func TestSetAsideProfileKeepsEveryCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	var targets []string
	for i := 0; i < 3; i++ {
		if err := os.WriteFile(path, []byte{byte('a' + i)}, 0644); err != nil {
			t.Fatal(err)
		}
		target, err := setAsideProfile(path)
		if err != nil {
			t.Fatal(err)
		}
		targets = append(targets, target)
	}
	for i, target := range targets {
		if got, err := os.ReadFile(target); err != nil || string(got) != string([]byte{byte('a' + i)}) {
			t.Fatalf("%s holds %q %v", target, got, err)
		}
	}
}

// a valid file is read, nothing is moved
func TestLoadValidProfileKeepsIt(t *testing.T) {
	const name = "VALIDPROF01"
	path := testProfilePath(name)
	good := `{"Active": true, "Path": "` + path + `", "Serial": "` + name + `", "Label": "Mine", "Brightness": 42}`
	if err := os.WriteFile(path, []byte(good), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	d := newControllerForTest(&deviceInfo{Serial: name}, name, false)
	if d.DeviceProfile == nil || d.DeviceProfile.Label != "Mine" || d.DeviceProfile.Brightness != 42 {
		t.Fatalf("profile %+v", d.DeviceProfile)
	}
	if got, _ := os.ReadFile(path); string(got) != good {
		t.Fatal("a valid file was rewritten on load")
	}
	if len(brokenFiles(t, path)) != 0 {
		t.Fatal("a valid file was moved")
	}
}

// an empty file (an old crash during a truncating write) holds nothing to keep: defaults, no stray copy
func TestLoadEmptyProfileIsReplaced(t *testing.T) {
	const name = "EMPTYPROF01"
	path := testProfilePath(name)
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	d := newControllerForTest(&deviceInfo{Serial: name}, name, false)
	if d.DeviceProfile == nil || d.DeviceProfile.Serial != name {
		t.Fatalf("profile %+v", d.DeviceProfile)
	}
	if len(brokenFiles(t, path)) != 0 {
		t.Fatal("an empty file was kept")
	}
	if buf, _ := os.ReadFile(path); len(buf) == 0 {
		t.Fatal("defaults not written")
	}
}

// when the damaged file cannot be moved away, nothing is written over it until it can
func TestDamagedProfileNotOverwrittenWhenSetAsideFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.json")
	if err := os.WriteFile(path, []byte("{broken"), 0644); err != nil {
		t.Fatal(err)
	}
	d, _ := newFakeController(t)
	d.DeviceProfile = &DeviceProfile{Active: true, Path: path, Serial: "faketest"}
	d.profileDamaged = true

	if os.Geteuid() == 0 {
		t.Skip("permissions do not restrict root")
	}
	if err := os.Chmod(dir, 0o555); err != nil { // nothing can be renamed or created in it
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o755) }()
	d.saveDeviceProfile()
	if got, _ := os.ReadFile(path); string(got) != "{broken" {
		t.Fatalf("the damaged file was overwritten: %q", got)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	d.saveDeviceProfile() // the directory is writable again: aside, then the save
	if len(brokenFiles(t, path)) != 1 {
		t.Fatalf("damaged file not kept: %v", brokenFiles(t, path))
	}
	var p DeviceProfile
	if buf, err := os.ReadFile(path); err != nil || json.Unmarshal(buf, &p) != nil {
		t.Fatalf("saved file: %q %v", buf, err)
	}
}

// ---- coalesced re-reads ----

// the transport is held while the burst arrives, so the first re-read is still running when the rest comes in
func holdTransport(d *Device) (release func()) {
	d.t.writeMu.Lock()
	var once sync.Once
	return func() { once.Do(d.t.writeMu.Unlock) }
}

func rereadIdle(r *rereader) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.running && len(r.pending) == 0
}

func TestNotificationBurstIsCoalesced(t *testing.T) {
	cases := []struct {
		name   string
		event  uint16
		cmd    uint16
		reader func(d *Device) *rereader
	}{
		{"lighting", evtEffectChanged, cmdGetEffect, func(d *Device) *rereader { return &d.rereadLighting }},
		{"assignments", evtKeyMapChanged, cmdGetKeyMapFirst, func(d *Device) *rereader { return &d.rereadAssignments }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, f := newFakeController(t)
			release := holdTransport(d)
			defer release()
			for i := 0; i < 50; i++ {
				d.handleNotification(c.event, []byte{1})
			}
			release()
			waitFor(t, "re-reads finished", func() bool { return rereadIdle(c.reader(d)) })
			n := len(f.commands(c.cmd))
			if n < 1 || n > 2 {
				t.Fatalf("%d reads for a burst of 50 notifications, want 1 or 2", n)
			}
			// nothing is left over: a later notification is served again
			d.handleNotification(c.event, []byte{1})
			waitFor(t, "re-read after the burst", func() bool { return len(f.commands(c.cmd)) > n })
		})
	}
}

// every profile that was named in a burst is read again, each once per pass
func TestBurstRereadsEveryProfile(t *testing.T) {
	d, f := newFakeController(t)
	release := holdTransport(d)
	defer release()
	for i := 0; i < 60; i++ {
		d.handleNotification(evtEffectChanged, []byte{byte(i % 3)})
	}
	release()
	waitFor(t, "re-reads finished", func() bool { return rereadIdle(&d.rereadLighting) })
	seen := map[byte]int{}
	for _, c := range f.commands(cmdGetEffect) {
		seen[c.args[0]]++
	}
	if len(seen) != 3 {
		t.Fatalf("profiles read: %v", seen)
	}
	for p, n := range seen {
		if n > 2 {
			t.Fatalf("profile %d read %d times", p, n)
		}
	}
}

// a device that is stopping drops the re-reads that are still pending
func TestRereadDroppedWhenStopping(t *testing.T) {
	d, f := newFakeController(t)
	release := holdTransport(d)
	defer release()
	for i := 0; i < 10; i++ {
		d.handleNotification(evtEffectChanged, []byte{byte(i % 3)})
	}
	d.exit.Store(true)
	release()
	waitFor(t, "re-reads finished", func() bool { return rereadIdle(&d.rereadLighting) })
	if n := len(f.commands(cmdGetEffect)); n > 1 { // the one that was already running may finish
		t.Fatalf("%d reads after stop", n)
	}
}

// ---- live reports ----

func setSilent(f *fakeHID, cmd uint16, v bool) {
	f.mu.Lock()
	f.silent[cmd] = v
	f.mu.Unlock()
}

func setRefused(f *fakeHID, cmd uint16, v bool) {
	f.mu.Lock()
	f.refuse[cmd] = v
	f.mu.Unlock()
}

// a controller that does not answer the enable command must not stall the HTTP handler, and only one write is out
func TestLiveStateDoesNotWaitForTheController(t *testing.T) {
	d, f := newFakeController(t)
	setSilent(f, cmdButtonReporting, true)

	start := time.Now()
	snap, ok := d.LiveState(true)
	if !ok || snap == nil || snap.Buttons != 0 || snap.Sticks == nil || snap.Triggers == nil {
		t.Fatalf("first call: %+v %v", snap, ok)
	}
	waitFor(t, "enable write out", func() bool { return len(f.commands(cmdButtonReporting)) == 1 })

	// the page polls every 60 ms, from several tabs: nobody waits, nobody starts a second write
	var wg sync.WaitGroup
	for g := 0; g < 10; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if s, ok := d.LiveState(i%2 == 0); !ok || s == nil {
					t.Errorf("call refused while the write hangs")
					return
				}
				time.Sleep(2 * time.Millisecond)
			}
		}()
	}
	wg.Wait()
	if took := time.Since(start); took > replyTimeout/2 {
		t.Fatalf("LiveState waited for the controller (%v)", took)
	}
	if n := len(f.commands(cmdButtonReporting)); n != 1 {
		t.Fatalf("%d enable writes while the first one is out", n)
	}
	if !d.liveBusy.Load() {
		t.Fatal("no write in flight although the controller never answered")
	}
	if n := len(f.commands(cmdStickReporting)); n != 0 {
		t.Fatalf("%d analog writes before the button write returned", n)
	}

	// let the hanging write end: the transport closes (what a stopping device does), the goroutine leaves
	d.t.close()
	waitFor(t, "enable goroutine ended", func() bool { return !d.liveBusy.Load() })
}

// the reports are switched on in the background and the later polls see the states
func TestLiveStateSwitchesOnInTheBackground(t *testing.T) {
	d, f := newFakeController(t)
	if snap, ok := d.LiveState(true); !ok || snap == nil {
		t.Fatalf("first call: %+v %v", snap, ok)
	}
	waitFor(t, "reports on", func() bool {
		d.mutex.Lock()
		defer d.mutex.Unlock()
		return d.live.on && d.live.analogOn && !d.liveBusy.Load()
	})
	for _, cmd := range []uint16{cmdButtonReporting, cmdStickReporting, cmdTriggerReporting} {
		got := f.commands(cmd)
		if len(got) != 1 || got[0].args[0] != 1 {
			t.Fatalf("command %d: %+v", cmd, got)
		}
	}
	d.handleLiveNotification(evtButtonState, []byte{0x00, 0x10, 0x00, 0x00})
	d.handleLiveNotification(evtTriggerPosition, []byte{0, 12, 255, 200})
	snap, ok := d.LiveState(true)
	if !ok || snap.Buttons != 1<<12 || snap.Triggers == nil || *snap.Triggers != [4]uint8{0, 12, 255, 200} {
		t.Fatalf("snapshot %+v %v", snap, ok)
	}
	// renewing the lease needs no further write
	waitFor(t, "idle", func() bool { return !d.liveBusy.Load() })
	if n := len(f.commands(cmdButtonReporting)); n != 1 {
		t.Fatalf("%d button writes", n)
	}
}

// a lease that ran out before the goroutine got to it is not switched on (the monitor would switch it off again)
func TestLiveEnableSkipsExpiredLease(t *testing.T) {
	d, f := newFakeController(t)
	d.mutex.Lock()
	d.live.until = time.Now().Add(-time.Second)
	d.live.analogUntil = time.Now().Add(-time.Second)
	d.mutex.Unlock()
	if !d.enableLive() {
		t.Fatal("enableLive failed")
	}
	if n := len(f.commands(cmdButtonReporting)); n != 0 {
		t.Fatalf("%d writes for an expired lease", n)
	}
}

// a failing controller is logged once per streak, and once when it works again; the page is told "not available"
func TestLiveStateLogsOncePerStreak(t *testing.T) {
	d, f := newFakeController(t)
	var mu sync.Mutex
	var warns, infos int
	d.liveLogHook = func(warn bool, msg string) {
		mu.Lock()
		defer mu.Unlock()
		if warn {
			warns++
		} else {
			infos++
		}
	}
	counts := func() (int, int) {
		mu.Lock()
		defer mu.Unlock()
		return warns, infos
	}
	idle := func() { waitFor(t, "enable goroutine ended", func() bool { return !d.liveBusy.Load() }) }

	setRefused(f, cmdButtonReporting, true)
	if _, ok := d.LiveState(false); !ok { // the first call cannot know yet
		t.Fatal("first call refused")
	}
	idle()
	for i := 0; i < 8; i++ {
		if snap, ok := d.LiveState(false); ok || snap != nil {
			t.Fatalf("call %d: served while the reports cannot be switched on", i)
		}
		idle()
	}
	if w, i := counts(); w != 1 || i != 0 {
		t.Fatalf("%d warnings and %d infos for one streak of 9 failures", w, i)
	}
	if n := len(f.commands(cmdButtonReporting)); n < 9 {
		t.Fatalf("only %d attempts, the page should keep trying", n)
	}

	// it works again: one line, and the page is served
	setRefused(f, cmdButtonReporting, false)
	d.LiveState(false)
	idle()
	if snap, ok := d.LiveState(false); !ok || snap == nil {
		t.Fatal("not served after recovery")
	}
	idle()
	if w, i := counts(); w != 1 || i != 1 {
		t.Fatalf("%d warnings and %d infos after the recovery", w, i)
	}

	// a new streak (the controller came back after a disconnect and fails again) is logged again, once
	d.setConnected(false)
	d.setConnected(true)
	setRefused(f, cmdButtonReporting, true)
	d.LiveState(false)
	idle()
	d.LiveState(false)
	idle()
	if w, i := counts(); w != 2 || i != 1 {
		t.Fatalf("%d warnings and %d infos after the second streak", w, i)
	}
}

// a failure that is older than a lease is not held against a page that comes back
func TestLiveStateRetriesAfterStaleFailure(t *testing.T) {
	d, f := newFakeController(t)
	d.mutex.Lock()
	d.live.failing, d.live.failedAt = true, time.Now().Add(-2*liveLease)
	d.mutex.Unlock()
	snap, ok := d.LiveState(false)
	if !ok || snap == nil {
		t.Fatal("a stale failure refused the page")
	}
	waitFor(t, "retry", func() bool { return len(f.commands(cmdButtonReporting)) == 1 && !d.liveBusy.Load() })
	if snap, ok := d.LiveState(false); !ok || snap == nil {
		t.Fatal("not served after the retry worked")
	}
}
