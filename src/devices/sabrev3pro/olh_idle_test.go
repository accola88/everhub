package sabrev3pro

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"testing"
	"time"
)

// The cadence while nobody looks at the UI: the radio stays idle so the mouse can go to sleep. The ticks are counted by
// the monitor (one per 10 s), the signal of the UI is a hook: an hour is 360 calls of poll.

const ticksPerHour = int(time.Hour / monitorInterval)

// uiSwitch is the activity signal of the UI in a test
type uiSwitch struct{ active bool }

func watchUI(t *testing.T, active bool) *uiSwitch {
	t.Helper()
	ui := &uiSwitch{active: active}
	previous := uiActive
	uiActive = func() bool { return ui.active }
	t.Cleanup(func() { uiActive = previous })
	return ui
}

// hour runs an hour of ticks and returns what was sent
func hour(poll func(), tp *tap) (total, overRadio int) {
	for tick := 1; tick <= ticksPerHour; tick++ {
		poll()
		frames := tp.take()
		total += len(frames)
		overRadio += radio(frames)
	}
	return total, overRadio
}

func TestTheUiSignalComesFromTheFork(t *testing.T) {
	if uiActiveWindow != 30*time.Second || idleEvery != 30 || ticksPerHour != 360 {
		t.Fatalf("window %v, small poll every %d ticks, %d ticks an hour", uiActiveWindow, idleEvery, ticksPerHour)
	}
	if uiIsActive() {
		t.Skip("another test marked the UI as active a moment ago")
	}
	common.MarkUiActive()
	if !uiIsActive() {
		t.Fatal("a request of the UI is not seen")
	}
}

func TestIdleReceiverAsksTheMouseTwelveTimesAnHour(t *testing.T) {
	ui := watchUI(t, false)
	r, emu, tp := tappedReceiver(t, true)
	m := r.Mouse
	emu.props[1][propertyBattery] = 640
	emu.props[1][propertyActiveDPI] = 4
	emu.props[1][propertyFirstDPI] = 500 // changes the page does not see until it is looked at
	emu.props[1][propertyLiftHeight] = 4
	emu.props[0][propertyPollingRate] = 7
	m.settingsTick = settingsEvery // the settings are due: not while nobody looks

	link := session(0, propertyRadioSlots) // 3 exchanges at the receiver, none over the radio
	small := append(session(0, propertyRadioSlots), session(1, propertyBattery, propertyActiveDPI)...)
	smallPolls, overRadio, total := 0, 0, 0
	for tick := 1; tick <= ticksPerHour; tick++ {
		r.poll()
		frames := tp.take()
		if tick%idleEvery == 0 {
			smallPolls++
			checkFrames(t, "small poll", frames, small)
			if m.BatteryLevel != 64 || m.DeviceProfile.Profile != 4 {
				t.Fatalf("tick %d: small poll not shown: battery %d, stage %d", tick, m.BatteryLevel, m.DeviceProfile.Profile)
			}
		} else {
			checkFrames(t, "link check", frames, link)
		}
		overRadio += radio(frames)
		total += len(frames)
	}
	// the number: 12 small polls an hour (7 exchanges, 4 of them over the radio) and a link check on the 348 other ticks
	if smallPolls != 12 || overRadio != 48 || total != 1128 /* 348*3 + 12*7 */ {
		t.Fatalf("an hour: %d small polls, %d over the radio, %d exchanges; want 12, 48 and 1128", smallPolls, overRadio, total)
	}
	if m.DeviceProfile.Profiles[0].Value != 400 || r.PollingRate != 1000 || *m.Settings.LiftHeight != 3 {
		t.Fatalf("a full read or a settings read while nobody looked: %+v, %d Hz", m.DeviceProfile.Profiles[0], r.PollingRate)
	}
	if !m.Connected || !r.MouseConnected {
		t.Fatal("linked mouse shown as gone")
	}

	// somebody opens the UI: the next tick (10 s) reads everything once, settings included
	ui.active = true
	r.poll()
	frames := tp.take()
	if len(frames) != 18+22 || count(frames, propertyVersion) != 1 || count(frames, propertyFirstDPI) != 1 || count(frames, propertyLiftHeight) != 1 {
		t.Fatalf("first tick with the UI active: %d exchanges, want one full read (18) and one settings read (22): %v", len(frames), reads(frames))
	}
	if m.DeviceProfile.Profiles[0].Value != 500 || r.PollingRate != 8000 || *m.Settings.LiftHeight != 4 {
		t.Fatalf("page not fresh: %+v, %d Hz, lift height %d", m.DeviceProfile.Profiles[0], r.PollingRate, *m.Settings.LiftHeight)
	}
	// then the active cadence: small polls, a full read a minute, settings five minutes after the first
	fullReads, settingsReads := 0, 0
	for tick := 1; tick <= settingsEvery; tick++ {
		r.poll()
		frames := tp.take()
		if count(frames, propertyFirstDPI) > 0 {
			fullReads++
			if tick%fullEvery != 0 {
				t.Fatalf("full read at tick %d", tick)
			}
		} else if len(frames) != 7 {
			t.Fatalf("tick %d: %d exchanges, want the small poll", tick, len(frames))
		}
		if count(frames, propertyLiftHeight) > 0 {
			settingsReads++
		}
	}
	if fullReads != 5 || settingsReads != 1 {
		t.Fatalf("5 minutes after: %d full reads, %d settings reads; want 5 and 1", fullReads, settingsReads)
	}

	// the UI is closed again, even for a moment: nothing is asked over the radio, and it is looked at once more later
	ui.active = false
	for tick := 1; tick < idleEvery; tick++ {
		r.poll()
		checkFrames(t, "link check", tp.take(), link)
	}
	ui.active = true
	r.poll()
	if frames := tp.take(); count(frames, propertyFirstDPI) != 1 || count(frames, propertyLiftHeight) != 1 {
		t.Fatalf("no fresh read when the UI is back: %v", reads(frames))
	}
}

func TestIdleWiredMouseAsksTwelveTimesAnHour(t *testing.T) {
	ui := watchUI(t, false)
	d, emu, tp := tappedWired(t)
	d.loadSettings() // the start
	tp.take()
	emu.props[0][propertyActiveDPI] = 4
	emu.props[0][propertyFirstDPI] = 500
	emu.props[0][propertyLiftHeight] = 4
	d.settingsTick = settingsEvery // the settings are due: not while nobody looks

	smallPolls, total := 0, 0
	for tick := 1; tick <= ticksPerHour; tick++ {
		d.poll()
		frames := tp.take()
		if tick%idleEvery == 0 {
			smallPolls++
			checkFrames(t, "small poll", frames, session(0, propertyActiveDPI))
		} else if len(frames) != 0 {
			t.Fatalf("tick %d sent %v", tick, frames)
		}
		if shown := d.DeviceProfile.Profile; (shown == 4) != (tick >= idleEvery) {
			t.Fatalf("tick %d: stage %d shown (the first small poll is at tick %d)", tick, shown, idleEvery)
		}
		total += len(frames)
	}
	if smallPolls != 12 || total != 36 {
		t.Fatalf("an hour: %d small polls, %d exchanges; want 12 and 36", smallPolls, total)
	}
	if d.DeviceProfile.Profiles[0].Value != 400 || *d.Settings.LiftHeight != 3 {
		t.Fatal("a full read or a settings read while nobody looked")
	}

	ui.active = true
	d.poll()
	frames := tp.take()
	if len(frames) != 13+16 || count(frames, propertyFirstDPI) != 1 || count(frames, propertyLiftHeight) != 1 {
		t.Fatalf("first tick with the UI active: %d exchanges, want one full read (13) and one settings read (16): %v", len(frames), reads(frames))
	}
	if d.DeviceProfile.Profiles[0].Value != 500 || *d.Settings.LiftHeight != 4 {
		t.Fatal("page not fresh")
	}
	for tick := 1; tick < fullEvery; tick++ {
		d.poll()
		checkFrames(t, "small poll", tp.take(), session(0, propertyActiveDPI))
	}
	d.poll()
	if count(tp.take(), propertyFirstDPI) != 1 {
		t.Fatal("no full read a minute after")
	}
}

// the exchanges of an hour, with and without somebody looking (these are the numbers of the comment in olh_poll.go)
func TestExchangesPerHour(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		active                             bool
		wantReceiver, wantRadio, wantWired int
	}{
		{"UI active", true, 3180 + 12*22, 1920 + 12*19, 1680 + 12*16},
		{"UI not active", false, 1128, 48, 36},
	} {
		t.Run(tc.name, func(t *testing.T) {
			watchUI(t, tc.active)
			r, _, tp := tappedReceiver(t, true)
			if total, overRadio := hour(r.poll, tp); total != tc.wantReceiver || overRadio != tc.wantRadio {
				t.Errorf("behind the receiver: %d exchanges, %d over the radio; want %d and %d", total, overRadio, tc.wantReceiver, tc.wantRadio)
			}
			d, _, wired := tappedWired(t)
			d.loadSettings()
			wired.take()
			if total, _ := hour(d.poll, wired); total != tc.wantWired {
				t.Errorf("wired: %d exchanges; want %d", total, tc.wantWired)
			}
		})
	}
}

func TestIdleReceiverDoesNotAskAnUnlinkedMouse(t *testing.T) {
	ui := watchUI(t, false)
	r, emu, tp := tappedReceiver(t, true)
	m := r.Mouse
	emu.props[0][propertyRadioSlots] = 0
	emu.props[1][propertyBattery] = 500
	for tick := 1; tick <= 2*idleEvery; tick++ {
		r.poll()
		checkFrames(t, "link check", tp.take(), session(0, propertyRadioSlots))
	}
	if r.MouseConnected || m.Connected {
		t.Fatal("unlinked mouse shown as connected")
	}
	// it comes back while nobody looks: still nothing over the radio, picked up when the UI is active
	emu.props[0][propertyRadioSlots] = 1 << 1
	for tick := 1; tick <= 2*idleEvery; tick++ {
		r.poll()
		checkFrames(t, "link check", tp.take(), session(0, propertyRadioSlots))
	}
	if r.MouseConnected || m.Connected {
		t.Fatal("mouse picked up while nobody looks")
	}
	ui.active = true
	r.poll()
	frames := tp.take()
	if count(frames, propertyVersion) != 1 || !r.MouseConnected || !m.Connected || m.BatteryLevel != 50 || r.takeNewMouse() == nil {
		t.Fatalf("mouse not picked up when the UI is active: link %v/%v, battery %d, %v", r.MouseConnected, m.Connected, m.BatteryLevel, reads(frames))
	}
	if count(frames, propertyLiftHeight) != 1 {
		t.Fatalf("settings of the mouse that came back read %d times, want once", count(frames, propertyLiftHeight))
	}
}

func TestAsleepMouseIsTriedEveryFiveMinutesWhileNobodyLooks(t *testing.T) {
	records := captureLog(t)
	ui := watchUI(t, false)
	r, emu, tp := tappedReceiver(t, true)
	m := r.Mouse
	emu.muted = map[byte]bool{1: true}
	try := append(session(0, propertyRadioSlots), frame{address: 1, command: sessionControl, open: true})
	tries, overRadio, total := 0, 0, 0
	for tick := 1; tick <= ticksPerHour; tick++ {
		r.poll()
		frames := tp.take()
		switch {
		case tick%idleEvery == 0:
			tries++
			checkFrames(t, "try", frames, try)
		case tick < idleEvery: // before the first try the link is checked as usual
			checkFrames(t, "link check", frames, session(0, propertyRadioSlots))
		case len(frames) != 0:
			t.Fatalf("tick %d sent %v between two tries", tick, frames)
		}
		overRadio += radio(frames)
		total += len(frames)
	}
	// the number: 12 tries an hour, one radio exchange each (3 more at the receiver), after 29 link checks
	if tries != 12 || overRadio != 12 || total != 135 /* 29*3 + 12*4 */ {
		t.Fatalf("an hour asleep: %d tries, %d over the radio, %d exchanges; want 12, 12 and 135", tries, overRadio, total)
	}
	if r.MouseConnected || m.Connected {
		t.Fatal("asleep mouse shown as connected")
	}
	if n := logged(records(), "warn", "not readable"); n != 1 {
		t.Fatalf("%d warnings for an hour asleep: %v", n, records())
	}

	// it wakes up before the next try: the answer is followed by one full read, then the link checks go on
	emu.muted = nil
	ticks, frames := pollUntilSent(t, r.poll, tp, idleEvery)
	if ticks != idleEvery || count(frames, propertyVersion) != 1 || !r.MouseConnected || !m.Connected || r.takeNewMouse() == nil {
		t.Fatalf("recovery after %d ticks: link %v/%v, %v", ticks, r.MouseConnected, m.Connected, reads(frames))
	}
	checkFrames(t, "small poll first", frames[:7], append(session(0, propertyRadioSlots), session(1, propertyBattery, propertyActiveDPI)...))
	for tick := 1; tick < idleEvery; tick++ {
		r.poll()
		checkFrames(t, "link check", tp.take(), session(0, propertyRadioSlots))
	}
	if n := logged(records(), "info", "receiver readable again"); n != 1 || logged(records(), "warn", "not readable") != 1 {
		t.Fatalf("logs: %v", records())
	}
	ui.active = true
	r.poll() // somebody looks: the page gets a full read
	if count(tp.take(), propertyFirstDPI) != 1 {
		t.Fatal("no full read when the UI is back")
	}
}

// a mouse that does not answer is tried at once when the UI becomes active, then every 30 s
func TestAsleepMouseIsTriedAtOnceWhenTheUiOpens(t *testing.T) {
	ui := watchUI(t, false)
	r, emu, tp := tappedReceiver(t, true)
	emu.muted = map[byte]bool{1: true}
	for tick := 1; tick <= idleEvery+10; tick++ { // the first try at tick 30, then ten quiet ticks
		r.poll()
	}
	tp.take()
	ui.active = true
	r.poll()
	frames := tp.take()
	if radio(frames) != 1 || len(frames) != 4 {
		t.Fatalf("no try when the UI opened: %v", frames)
	}
	for tick := 1; tick < retryEvery; tick++ {
		r.poll()
		if frames := tp.take(); len(frames) != 0 {
			t.Fatalf("tick %d sent %v between two tries", tick, frames)
		}
	}
	r.poll()
	if frames := tp.take(); radio(frames) != 1 {
		t.Fatalf("no try after 30 s: %v", frames)
	}
}

// the first read does not wait for the UI, and a mouse that never answered is read in full as soon as it does
func TestTheFirstReadDoesNotWaitForTheUi(t *testing.T) {
	watchUI(t, false)
	emu := newEmu(false)
	tp := &tap{Transport: emu}
	driver, _ := New(tp, MouseID)
	d := newMouse("SABRE-TEST", true)
	d.driver = driver
	d.poll()
	if !d.Connected || count(tp.take(), propertyFirstDPI) != 1 {
		t.Fatal("first tick without UI did not read the mouse")
	}
	d.poll()
	if frames := tp.take(); len(frames) != 0 {
		t.Fatalf("second tick without UI sent %v", frames)
	}

	// never answered at the start (the read at the start failed): tried every 5 minutes, one full read on the first answer
	d2 := newMouse("SABRE-TEST2", true)
	d2.driver = driver
	emu.gone = true
	d2.refresh()
	emu.gone = false
	tp.take()
	ticks, frames := pollUntilSent(t, d2.poll, tp, idleEvery)
	if ticks != idleEvery || count(frames, propertyFirstDPI) != 1 || !d2.Connected {
		t.Fatalf("after %d ticks: %v", ticks, reads(frames))
	}
}
