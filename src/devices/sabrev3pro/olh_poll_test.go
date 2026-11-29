package sabrev3pro

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/logger"
	"encoding/binary"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The monitor's cost: what a tick sends, when the full read and the settings are read, no traffic to a mouse that is not
// linked, one log line per streak of failures.

// frame is one request on the wire (every request is one exchange: the emulator answers each once)
type frame struct {
	address  byte
	command  byte
	property uint16 // get / set property
	open     bool   // session start (command sessionControl, else a session close)
}

// tap records what is sent to the emulated device
type tap struct {
	Transport
	mu     sync.Mutex
	frames []frame
}

func (c *tap) Write(req []byte) (int, error) {
	f := frame{address: req[1], command: req[4]}
	switch f.command {
	case getProperty, setProperty:
		f.property = binary.LittleEndian.Uint16(req[5:7])
	case sessionControl:
		f.open = req[5] == 1
	}
	c.mu.Lock()
	c.frames = append(c.frames, f)
	c.mu.Unlock()
	return c.Transport.Write(req)
}

// take returns what was sent since the last call
func (c *tap) take() []frame {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.frames
	c.frames = nil
	return out
}

// radio counts the requests that went to the mouse over the radio (address 1 behind a receiver)
func radio(frames []frame) int {
	n := 0
	for _, f := range frames {
		if f.address != 0 {
			n++
		}
	}
	return n
}

// reads lists the properties that were read, in order
func reads(frames []frame) []uint16 {
	var out []uint16
	for _, f := range frames {
		if f.command == getProperty {
			out = append(out, f.property)
		}
	}
	return out
}

func count(frames []frame, property uint16) int {
	n := 0
	for _, p := range reads(frames) {
		if p == property {
			n++
		}
	}
	return n
}

// session is a session start, the reads and the close at one address
func session(address byte, properties ...uint16) []frame {
	out := []frame{{address: address, command: sessionControl, open: true}}
	for _, p := range properties {
		out = append(out, frame{address: address, command: getProperty, property: p})
	}
	return append(out, frame{address: address, command: sessionControl})
}

func checkFrames(t *testing.T, what string, got, want []frame) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s:\ngot  %v\nwant %v", what, got, want)
	}
}

// tappedWired is a wired mouse that was read in full once, the way InitWired starts (settings are read by the caller)
func tappedWired(t *testing.T) (*Device, *bragiEmu, *tap) {
	t.Helper()
	emu := newEmu(false)
	tp := &tap{Transport: emu}
	driver, err := New(tp, MouseID)
	if err != nil {
		t.Fatal(err)
	}
	d := newMouse("SABRE-TEST", true)
	d.driver = driver
	if !d.refresh() || !d.Connected {
		t.Fatal("mouse not read")
	}
	tp.take()
	return d, emu, tp
}

// tappedReceiver is a receiver with a linked mouse, read in full once and registered
func tappedReceiver(t *testing.T, linked bool) (*Receiver, *bragiEmu, *tap) {
	t.Helper()
	dir := t.TempDir()
	keyStoreDir = func() string { return dir }
	emu := newEmu(true)
	if !linked {
		emu.props[0][propertyRadioSlots] = 0
	}
	tp := &tap{Transport: emu}
	driver, err := New(tp, ReceiverID)
	if err != nil {
		t.Fatal(err)
	}
	r := newReceiver("RX-TEST", driver, func(*common.Device) {})
	r.refresh()
	r.takeNewMouse()
	if linked != r.MouseConnected {
		t.Fatalf("mouse linked = %v, want %v", r.MouseConnected, linked)
	}
	tp.take()
	return r, emu, tp
}

type logRecord struct{ level, msg string }

// captureLog records the log lines until the test ends
func captureLog(t *testing.T) func() []logRecord {
	t.Helper()
	var mu sync.Mutex
	var out []logRecord
	previous := logEvent
	logEvent = func(level string, _ logger.Fields, msg string) {
		mu.Lock()
		out = append(out, logRecord{level, msg})
		mu.Unlock()
	}
	t.Cleanup(func() { logEvent = previous })
	return func() []logRecord {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(out)
	}
}

func logged(records []logRecord, level, part string) int {
	n := 0
	for _, r := range records {
		if r.level == level && strings.Contains(r.msg, part) {
			n++
		}
	}
	return n
}

// pollUntilSent polls until a tick sends something and returns how many ticks that took
func pollUntilSent(t *testing.T, poll func(), tp *tap, most int) (int, []frame) {
	t.Helper()
	for tick := 1; tick <= most; tick++ {
		poll()
		if frames := tp.take(); len(frames) > 0 {
			return tick, frames
		}
	}
	t.Fatalf("nothing sent in %d ticks", most)
	return 0, nil
}

// --- wired mouse ---

func TestWiredTickSendsOnlyTheActiveStage(t *testing.T) {
	d, emu, tp := tappedWired(t)
	d.refresh()
	if full := tp.take(); len(full) != 13 {
		t.Fatalf("a full read of the wired mouse is %d exchanges, want 13: %v", len(full), full)
	}
	d.poll()
	checkFrames(t, "tick", tp.take(), session(0, propertyActiveDPI)) // 3 exchanges instead of 13

	// the stage button of the mouse: shown with the next tick, DPI values and polling rate wait for the full read
	emu.props[0][propertyActiveDPI] = 4
	emu.props[0][propertyFirstDPI+4] = 7000
	emu.props[0][propertyPollingRate] = 7
	d.poll()
	tp.take()
	if d.ActiveDPI != 4 || d.DeviceProfile.Profile != 4 {
		t.Fatalf("stage button not shown: %d / %d", d.ActiveDPI, d.DeviceProfile.Profile)
	}
	if d.DeviceProfile.Profiles[4].Value != 6400 || d.PollingRate != 1000 {
		t.Fatalf("a tick changed more than the stage: %+v, %d Hz", d.DeviceProfile, d.PollingRate)
	}
	if !d.Connected || d.BatteryLevel != -1 {
		t.Fatalf("connected %v, battery %d", d.Connected, d.BatteryLevel)
	}
}

func TestWiredFullReadEveryMinuteSettingsEveryFiveMinutes(t *testing.T) {
	d, emu, tp := tappedWired(t)
	d.loadSettings() // what InitWired does after the first read
	settingsCost := len(tp.take())
	if settingsCost == 0 {
		t.Fatal("settings not read")
	}
	emu.props[0][propertyPollingRate] = 7
	emu.props[0][propertyLiftHeight] = 4
	fullReads, settingReads := 0, 0
	for tick := 1; tick <= settingsEvery; tick++ {
		d.poll()
		frames := tp.take()
		full, settings := count(frames, propertyFirstDPI) > 0, count(frames, propertyLiftHeight) > 0
		want := 3
		if tick%fullEvery == 0 {
			want = 13
		}
		if tick == settingsEvery {
			want += settingsCost
		}
		if full != (tick%fullEvery == 0) || settings != (tick == settingsEvery) || len(frames) != want {
			t.Fatalf("tick %d: %d exchanges (want %d), full read %v, settings %v", tick, len(frames), want, full, settings)
		}
		if full {
			fullReads++
		}
		if shown := d.PollingRate; shown != 1000 && tick < fullEvery || shown != 8000 && tick >= fullEvery {
			t.Fatalf("tick %d: polling rate %d Hz (only the full read shows the change)", tick, shown)
		}
		if settings {
			settingReads++
		}
	}
	if fullReads != settingsEvery/fullEvery || settingReads != 1 || *d.Settings.LiftHeight != 4 {
		t.Fatalf("%d full reads, %d settings reads, lift height %d", fullReads, settingReads, *d.Settings.LiftHeight)
	}
	if fullEvery != 6 || settingsEvery != 30 {
		t.Fatalf("intervals changed: full read every %d ticks, settings every %d (10 s ticks: 1 and 5 minutes)", fullEvery, settingsEvery)
	}
}

func TestWriteReadsEverythingAtOnceAndRestartsTheClock(t *testing.T) {
	d, _, tp := tappedWired(t)
	for i := 0; i < fullEvery-1; i++ { // the next tick would be the full read
		d.poll()
	}
	tp.take()
	if got := d.UpdateActiveDPI(4); got != 1 {
		t.Fatalf("UpdateActiveDPI = %d", got)
	}
	after := tp.take()
	if count(after, propertyFirstDPI) != 1 || count(after, propertyDPIEnabled) != 2 || count(after, propertyPollingRate) != 1 {
		t.Fatalf("no full read after the write: %v", reads(after)) // the enable mask is read twice: by the write, by the read
	}
	if d.DeviceProfile.Profile != 4 {
		t.Fatalf("written stage not shown: %d", d.DeviceProfile.Profile)
	}
	// the next full read is a whole minute away, not the next tick
	for tick := 1; tick < fullEvery; tick++ {
		d.poll()
		if frames := tp.take(); len(frames) != 3 {
			t.Fatalf("tick %d after the write: %d exchanges, want the small read", tick, len(frames))
		}
	}
	d.poll()
	if frames := tp.take(); count(frames, propertyFirstDPI) != 1 {
		t.Fatalf("no full read a minute after the write: %v", frames)
	}
}

// a setting write reads the settings at once, and the five minutes start again
func TestSettingsWriteRestartsTheFiveMinutes(t *testing.T) {
	d, _, tp := tappedWired(t)
	d.loadSettings()
	for i := 0; i < settingsEvery-2; i++ {
		d.poll()
	}
	tp.take()
	if got := d.SetLiftHeight(4); got != ResultOK || *d.Settings.LiftHeight != 4 {
		t.Fatalf("SetLiftHeight = %d", got)
	}
	if count(tp.take(), propertyAngleDegrees) != 1 {
		t.Fatal("settings not read after the write")
	}
	for tick := 1; tick < settingsEvery; tick++ {
		d.poll()
		if count(tp.take(), propertyAngleDegrees) != 0 {
			t.Fatalf("tick %d after the settings write: settings read again", tick)
		}
	}
	d.poll()
	if count(tp.take(), propertyAngleDegrees) != 1 {
		t.Fatal("settings not read five minutes after the write")
	}
}

func TestStoppedMouseIsNotPolled(t *testing.T) {
	d, _, tp := tappedWired(t)
	d.halt()
	d.poll()
	if frames := tp.take(); len(frames) != 0 {
		t.Fatalf("stopped mouse polled: %v", frames)
	}
}

func TestWiredFailureIsLoggedOncePerStreak(t *testing.T) {
	records := captureLog(t)
	d, emu, tp := tappedWired(t)
	emu.gone = true
	for i := 0; i < 8; i++ {
		d.poll()
	}
	if d.Connected {
		t.Fatal("unreadable mouse shown as connected")
	}
	if n := logged(records(), "warn", "not readable"); n != 1 {
		t.Fatalf("%d warnings for one streak of failures: %v", n, records())
	}
	tp.take()
	emu.gone = false
	_, frames := pollUntilSent(t, d.poll, tp, retryEvery) // the first answer is followed by one full read
	if count(frames, propertyFirstDPI) != 1 || !d.Connected {
		t.Fatalf("no full read after the recovery: %v, connected %v", frames, d.Connected)
	}
	d.poll()
	d.poll()
	if n := logged(records(), "info", "readable again"); n != 1 || logged(records(), "warn", "not readable") != 1 {
		t.Fatalf("recovery logged %d times: %v", n, records())
	}
	if frames := tp.take(); len(frames) != 6 {
		t.Fatalf("small ticks after the recovery sent %d exchanges, want 2 x 3", len(frames))
	}
	emu.gone = true // the next streak is logged again
	d.poll()
	d.poll()
	if n := logged(records(), "warn", "not readable"); n != 2 {
		t.Fatalf("%d warnings for two streaks: %v", n, records())
	}
}

func TestSettingsFailureIsLoggedOncePerStreak(t *testing.T) {
	records := captureLog(t)
	d, emu, _ := tappedWired(t)
	d.loadSettings()
	before := d.Settings
	emu.gone = true
	for i := 0; i < 5; i++ {
		d.loadSettings()
	}
	if n := logged(records(), "warn", "unable to read the settings"); n != 1 || d.Settings != before {
		t.Fatalf("%d warnings, settings kept %v: %v", n, d.Settings == before, records())
	}
	if d.settingsTick != settingsEvery-settingsRetry {
		t.Fatalf("a failed read is tried again after %d ticks, not %d", settingsEvery-d.settingsTick, settingsRetry)
	}
	emu.gone = false
	d.loadSettings()
	d.loadSettings()
	if n := logged(records(), "info", "settings readable again"); n != 1 || d.settingsTick != 0 {
		t.Fatalf("recovery logged %d times: %v", n, records())
	}
	emu.gone = true
	d.loadSettings()
	if n := logged(records(), "warn", "unable to read the settings"); n != 2 {
		t.Fatalf("%d warnings for two streaks", n)
	}
}

func TestReadLiveRefusesWhatReadInfoRefuses(t *testing.T) {
	if _, err := ReadLive(nil, MouseID); err == nil {
		t.Error("nil transport accepted")
	}
	if _, err := ReadLive(newEmu(false), 0x1234); err == nil {
		t.Error("unknown product accepted")
	}
	d, _ := New(newEmu(false), MouseID)
	_ = d.Close()
	if _, err := d.ReadLive(); err == nil {
		t.Error("closed driver read")
	}
}

// --- behind a receiver ---

func TestReceiverTickSendsOnlyLinkStateBatteryAndStage(t *testing.T) {
	r, emu, tp := tappedReceiver(t, true)
	m := r.Mouse
	firmware := m.Firmware
	r.refresh()
	full := tp.take()
	if len(full) != 18 || radio(full) != 12 {
		t.Fatalf("a full read behind the receiver is %d exchanges, %d over the radio; want 18 and 12", len(full), radio(full))
	}
	r.poll()
	// receiver: session + radio slots + close; mouse: session + battery + active stage + close
	want := append(session(0, propertyRadioSlots), session(1, propertyBattery, propertyActiveDPI)...)
	checkFrames(t, "tick", tp.take(), want)

	emu.props[1][propertyBattery] = 640
	emu.props[1][propertyActiveDPI] = 4
	emu.props[1][propertyFirstDPI+4] = 7000
	emu.props[1][propertyFirmware] = 0x00020399
	emu.props[0][propertyPollingRate] = 7
	r.poll()
	tp.take()
	if m.BatteryLevel != 64 || m.ActiveDPI != 4 || m.DeviceProfile.Profile != 4 || !m.Connected || !r.MouseConnected {
		t.Fatalf("battery %d, stage %d/%d, connected %v/%v", m.BatteryLevel, m.ActiveDPI, m.DeviceProfile.Profile, m.Connected, r.MouseConnected)
	}
	if m.DeviceProfile.Profiles[4].Value != 6400 || r.PollingRate != 1000 || m.Firmware != firmware {
		t.Fatalf("a tick changed more than battery and stage: %+v, %d Hz, firmware %s", m.DeviceProfile, r.PollingRate, m.Firmware)
	}
}

func TestReceiverFullReadEveryMinuteSettingsEveryFiveMinutes(t *testing.T) {
	r, emu, tp := tappedReceiver(t, true)
	m := r.Mouse
	emu.props[1][propertyLiftHeight] = 4
	emu.props[1][propertyFirstDPI] = 500
	fullReads, settingReads := 0, 0
	for tick := 1; tick <= settingsEvery; tick++ {
		r.poll()
		frames := tp.take()
		full, settings := count(frames, propertyFirstDPI) > 0, count(frames, propertyLiftHeight) > 0
		if full != (tick%fullEvery == 0) || settings != (tick == settingsEvery) {
			t.Fatalf("tick %d: full read %v, settings %v", tick, full, settings)
		}
		if !full && !settings && (len(frames) != 7 || radio(frames) != 4) {
			t.Fatalf("tick %d: %d exchanges, %d over the radio; want 7 and 4", tick, len(frames), radio(frames))
		}
		if shown := m.DeviceProfile.Profiles[0].Value; shown != 400 && tick < fullEvery || full && shown != 500 {
			t.Fatalf("tick %d: DPI value %d (the full read shows it, a small tick does not)", tick, shown)
		}
		if full {
			fullReads++
		}
		if settings {
			settingReads++
		}
	}
	if fullReads != settingsEvery/fullEvery || settingReads != 1 || *m.Settings.LiftHeight != 4 || m.DeviceProfile.Profiles[0].Value != 500 {
		t.Fatalf("%d full reads, %d settings reads", fullReads, settingReads)
	}
}

func TestReceiverWriteReadsEverythingAtOnce(t *testing.T) {
	r, _, tp := tappedReceiver(t, true)
	m := r.Mouse
	for i := 0; i < fullEvery-1; i++ {
		r.poll()
	}
	tp.take()
	if got := m.SaveMouseDPI(map[int]uint16{1: 900}); got != 1 {
		t.Fatalf("SaveMouseDPI = %d", got)
	}
	if after := tp.take(); count(after, propertyFirstDPI) != 1 || count(after, propertyPollingRate) != 1 || m.DeviceProfile.Profiles[1].Value != 900 {
		t.Fatalf("no full read after the write: %v", reads(after))
	}
	for tick := 1; tick < fullEvery; tick++ {
		r.poll()
		if frames := tp.take(); len(frames) != 7 {
			t.Fatalf("tick %d after the write: %d exchanges", tick, len(frames))
		}
	}
	r.poll()
	if count(tp.take(), propertyFirstDPI) != 1 {
		t.Fatal("no full read a minute after the write")
	}
}

func TestNoRadioTrafficWithoutALinkedMouse(t *testing.T) {
	t.Run("mouse switched off", func(t *testing.T) {
		r, emu, tp := tappedReceiver(t, true)
		m := r.Mouse
		emu.props[0][propertyRadioSlots] = 0
		r.poll()
		checkFrames(t, "tick without a mouse", tp.take(), session(0, propertyRadioSlots))
		if r.MouseConnected || m.Connected {
			t.Fatal("unlinked mouse shown as connected")
		}
		// ten minutes, with full reads among them: the receiver is asked, the mouse never
		for tick := 0; tick < 2*settingsEvery; tick++ {
			r.poll()
		}
		if frames := tp.take(); radio(frames) != 0 || count(frames, propertyBattery) != 0 {
			t.Fatalf("traffic to an unlinked mouse: %d over the radio", radio(frames))
		}

		// the mouse is switched on: picked up with the next tick, registered again, everything read
		emu.props[0][propertyRadioSlots] = 1 << 1
		emu.props[1][propertyActiveDPI] = 0
		emu.props[1][propertyBattery] = 500
		m.Settings = nil
		r.poll()
		if !r.MouseConnected || !m.Connected || m.BatteryLevel != 50 || m.DeviceProfile.Profile != 0 || m.Settings == nil {
			t.Fatalf("linked mouse not picked up: link %v/%v, battery %d, settings %v", r.MouseConnected, m.Connected, m.BatteryLevel, m.Settings != nil)
		}
		if r.takeNewMouse() == nil {
			t.Fatal("mouse that came back is not offered for registration")
		}
		tp.take()
		r.poll()
		if frames := tp.take(); len(frames) != 7 {
			t.Fatalf("small tick after the link: %d exchanges", len(frames))
		}
	})
	t.Run("never linked", func(t *testing.T) {
		r, _, tp := tappedReceiver(t, false)
		if r.Mouse != nil || r.takeNewMouse() != nil {
			t.Fatal("mouse without a link")
		}
		r.refresh()
		if frames := tp.take(); len(frames) != 6 || radio(frames) != 0 {
			t.Fatalf("full read of a receiver without a mouse: %d exchanges, %d over the radio", len(frames), radio(frames))
		}
		for tick := 1; tick < fullEvery; tick++ {
			r.poll()
			checkFrames(t, "tick without a mouse", tp.take(), session(0, propertyRadioSlots))
		}
		r.poll() // the full read
		if frames := tp.take(); radio(frames) != 0 || r.Mouse != nil {
			t.Fatalf("full read without a mouse: %d over the radio", radio(frames))
		}
	})
}

func TestReceiverFailureIsLoggedOncePerStreak(t *testing.T) {
	records := captureLog(t)
	r, emu, tp := tappedReceiver(t, true)
	m := r.Mouse
	emu.gone = true
	for i := 0; i < 8; i++ {
		r.poll()
	}
	if r.MouseConnected || m.Connected {
		t.Fatal("unreadable receiver shown with a mouse")
	}
	if n := logged(records(), "warn", "receiver not readable"); n != 1 {
		t.Fatalf("%d warnings for one streak of failures: %v", n, records())
	}
	emu.gone = false
	tp.take()
	_, frames := pollUntilSent(t, r.poll, tp, retryEvery) // everything is read again, the mouse registers again
	if count(frames, propertyFirstDPI) != 1 || !r.MouseConnected || !m.Connected || r.takeNewMouse() == nil {
		t.Fatalf("mouse not picked up after the recovery: %v", frames)
	}
	r.poll()
	if n := logged(records(), "info", "receiver readable again"); n != 1 || logged(records(), "warn", "receiver not readable") != 1 {
		t.Fatalf("recovery logged %d times: %v", n, records())
	}
}

// The mouse stopped answering: the cost per tick and the recovery. A small read is tried every retryEvery ticks (30 s),
// nothing is sent on the ticks between, and the first answer is followed by exactly one full read.
func TestWiredMouseThatStoppedAnswering(t *testing.T) {
	records := captureLog(t)
	d, emu, tp := tappedWired(t)
	emu.gone = true
	attempts := 0
	for tick := 1; tick <= 60; tick++ { // ten minutes
		d.poll()
		frames := tp.take()
		if tick%retryEvery == 1 {
			attempts++
			checkFrames(t, "try", frames, []frame{{address: 0, command: sessionControl, open: true}}) // the session start that fails
		} else if len(frames) != 0 {
			t.Fatalf("tick %d sent %v between two tries", tick, frames)
		}
	}
	if attempts != 20 || d.Connected {
		t.Fatalf("%d tries in ten minutes (want 20, one per 30 s), connected %v", attempts, d.Connected)
	}
	emu.gone = false
	ticks, frames := pollUntilSent(t, d.poll, tp, retryEvery)
	if ticks != 1 || !d.Connected || count(frames, propertyVersion) != 1 || count(frames, propertyFirstDPI) != 1 || len(frames) != 3+13 {
		t.Fatalf("recovery after %d ticks: %d exchanges, one small read and one full read wanted (3 + 13): %v", ticks, len(frames), frames)
	}
	checkFrames(t, "small read first", frames[:3], session(0, propertyActiveDPI))
	for tick := 1; tick < fullEvery; tick++ { // the normal minute goes on from the full read
		d.poll()
		if frames := tp.take(); len(frames) != 3 {
			t.Fatalf("tick %d after the recovery: %d exchanges", tick, len(frames))
		}
	}
	d.poll()
	if count(tp.take(), propertyFirstDPI) != 1 {
		t.Fatal("no full read a minute after the recovery")
	}
	if n := logged(records(), "warn", "not readable"); n != 1 {
		t.Fatalf("%d warnings for ten minutes of failures: %v", n, records())
	}
	if n := logged(records(), "info", "readable again"); n != 1 {
		t.Fatalf("recovery logged %d times: %v", n, records())
	}
}

func TestAsleepMouseBehindTheReceiver(t *testing.T) {
	records := captureLog(t)
	r, emu, tp := tappedReceiver(t, true)
	m := r.Mouse
	emu.muted = map[byte]bool{1: true} // the receiver still lists the mouse as linked, the mouse does not answer
	// one try: the link check at the receiver (3 exchanges, no radio) and the session start at the mouse, which gets no reply
	try := append(session(0, propertyRadioSlots), frame{address: 1, command: sessionControl, open: true})
	tries, radioTotal, total := 0, 0, 0
	for tick := 1; tick <= 60; tick++ { // ten minutes
		r.poll()
		frames := tp.take()
		if tick%retryEvery == 1 {
			tries++
			checkFrames(t, "try", frames, try)
		} else if len(frames) != 0 {
			t.Fatalf("tick %d sent %v between two tries", tick, frames)
		}
		radioTotal += radio(frames)
		total += len(frames)
	}
	// the number: ONE radio exchange (and 3 at the receiver) per 30 s, 20 and 80 in ten minutes. The full read on every
	// tick sent 6 + 1 per 10 s: 60 over the radio and 420 in all.
	if tries != 20 || radioTotal != 20 || total != 80 {
		t.Fatalf("ten minutes: %d tries, %d over the radio, %d exchanges; want 20, 20 and 80", tries, radioTotal, total)
	}
	if r.MouseConnected || m.Connected {
		t.Fatal("asleep mouse shown as connected")
	}
	if n := logged(records(), "warn", "not readable"); n != 1 || logged(records(), "info", "readable again") != 0 {
		t.Fatalf("%d warnings for ten minutes asleep: %v", n, records())
	}

	// it wakes up: the next try finds it, and the answer is followed by exactly one full read
	emu.muted = nil
	emu.props[1][propertyBattery] = 640
	emu.props[1][propertyActiveDPI] = 4
	ticks, frames := pollUntilSent(t, r.poll, tp, retryEvery)
	if ticks != 1 {
		t.Fatalf("the try after %d ticks, want the next one", ticks)
	}
	checkFrames(t, "small read first", frames[:7], append(session(0, propertyRadioSlots), session(1, propertyBattery, propertyActiveDPI)...))
	if count(frames, propertyVersion) != 1 || count(frames, propertyFirstDPI) != 1 {
		t.Fatalf("one full read wanted after the first answer: %v", reads(frames))
	}
	if !r.MouseConnected || !m.Connected || m.BatteryLevel != 64 || m.DeviceProfile.Profile != 4 || r.takeNewMouse() == nil {
		t.Fatalf("awake mouse not picked up: link %v/%v, battery %d, stage %d", r.MouseConnected, m.Connected, m.BatteryLevel, m.DeviceProfile.Profile)
	}
	// and the normal minute goes on from that full read
	for tick := 1; tick < fullEvery; tick++ {
		r.poll()
		if frames := tp.take(); len(frames) != 7 || radio(frames) != 4 {
			t.Fatalf("tick %d after the recovery: %d exchanges, %d over the radio", tick, len(frames), radio(frames))
		}
	}
	r.poll()
	if count(tp.take(), propertyFirstDPI) != 1 {
		t.Fatal("no full read a minute after the recovery")
	}
	if n := logged(records(), "warn", "not readable"); n != 1 || logged(records(), "info", "receiver readable again") != 1 {
		t.Fatalf("logs: %v", records())
	}
}

// the mouse falls asleep again right after the first answer (the full read fails): a new streak, tried every 30 s again
func TestMouseThatFallsAsleepDuringTheFullRead(t *testing.T) {
	r, emu, tp := tappedReceiver(t, true)
	emu.muted = map[byte]bool{1: true}
	pollUntilSent(t, r.poll, tp, 1)
	emu.muted = nil
	for i := 0; i < retryEvery-1; i++ {
		r.poll()
	}
	tp.take()
	// let the mouse answer the small read only: it stops answering after the first session at address 1
	mute := &muteAfter{Transport: tp, emu: emu}
	r.driver.transport = mute
	mute.armAfterSessions = 1
	r.poll()
	if r.MouseConnected {
		t.Fatal("mouse that stopped during the full read shown as connected")
	}
	mute.armAfterSessions, emu.muted = 0, nil
	r.driver.transport = tp
	tp.take()
	for tick := 1; tick < retryEvery; tick++ {
		r.poll()
		if frames := tp.take(); len(frames) != 0 {
			t.Fatalf("tick %d after the failed full read sent %v", tick, frames)
		}
	}
	r.poll()
	if frames := tp.take(); count(frames, propertyFirstDPI) != 1 || !r.MouseConnected {
		t.Fatalf("not picked up 30 s after the failed full read: %v", frames)
	}
}

// muteAfter lets the emulated mouse answer its first session start and mutes it from then on
type muteAfter struct {
	Transport
	emu              *bragiEmu
	armAfterSessions int
	started          int
}

func (m *muteAfter) Write(req []byte) (int, error) {
	if m.armAfterSessions > 0 && req[1] == 1 && req[4] == sessionControl && req[5] == 1 {
		if m.started++; m.started > m.armAfterSessions {
			m.emu.muted = map[byte]bool{1: true}
		}
	}
	return m.Transport.Write(req)
}

// the monitor and API calls read the same device (run with -race)
func TestConcurrentPollAndRefresh(t *testing.T) {
	t.Run("wired", func(t *testing.T) {
		d, _, _ := tappedWired(t)
		var wg sync.WaitGroup
		for _, run := range []func(){d.poll, func() { d.refresh() }, func() { d.UpdateActiveDPI(2) }} {
			wg.Add(1)
			go func(run func()) {
				defer wg.Done()
				for i := 0; i < 30; i++ {
					run()
				}
			}(run)
		}
		wg.Wait()
	})
	t.Run("receiver", func(t *testing.T) {
		r, _, _ := tappedReceiver(t, true)
		m := r.Mouse
		var wg sync.WaitGroup
		for _, run := range []func(){r.poll, r.refresh, func() { m.UpdateActiveDPI(2) }, func() { r.takeNewMouse() }} {
			wg.Add(1)
			go func(run func()) {
				defer wg.Done()
				for i := 0; i < 30; i++ {
					run()
				}
			}(run)
		}
		wg.Wait()
	})
}
