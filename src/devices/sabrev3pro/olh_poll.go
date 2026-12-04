package sabrev3pro

// License: GPL-3.0 or later
//
// What the monitor reads on each tick. The data of the mouse is nearly static, and every exchange costs USB traffic
// (and radio traffic and battery behind the receiver: a mouse that is asked over the radio every ten seconds never goes
// to sleep), so a tick reads only what changes on its own, and nothing at all of what nobody looks at. Whether anybody
// looks is common.UiActive: the modern UI asks the server every few seconds while a browser tab is visible, and every
// request under /api/ui/ counts (src/server/modernui_active.go). "Active" is a request within uiActiveWindow (30 s).
//
//	one tick                 wired mouse        behind a receiver
//	small poll (Driver.ReadLive)
//	                         3 exchanges        3 at the receiver (link check) + 4 over the radio (battery, active stage)
//	link check (Driver.ReadLink)
//	                         nothing            3 at the receiver, nothing over the radio (also all that a receiver without
//	                                            a linked mouse is asked)
//	full read (Driver.ReadInfo)
//	                         13 exchanges       6 at the receiver + 12 over the radio
//	mouse does not answer (asleep, out of range), in the streak
//	                         1 exchange         3 at the receiver + 1 over the radio (the start of a session that gets no
//	                                            reply); nothing on the ticks between the tries
//
// UI active (a request within 30 s):
//   - small poll on every tick (the stage button of the mouse shows up within 10 s), full read (firmware, versions,
//     polling rate, DPI values, enable mask) every fullEvery ticks (a minute), settings (Driver.ReadSettings) every
//     settingsEvery ticks (five minutes);
//   - a mouse that does not answer is tried with a small poll every retryEvery ticks (30 s).
//
// UI not active:
//   - receiver: the link check on every tick, the small poll (the one thing that goes over the radio) every idleEvery
//     ticks (five minutes); wired mouse: nothing on the ticks between, the small poll every idleEvery ticks. No full read
//     and no settings read;
//   - a mouse that does not answer is tried every idleEvery ticks (five minutes);
//   - a mouse that came back while nobody looked (a link that went away and returned) is picked up when the UI is
//     active again: its link is checked, it is not asked over the radio.
//
// The first tick with the UI active again does one full read and reads the settings (the page shows fresh values at
// once). Reads that the API triggers (refreshNow after a write) are full reads at any time. At the start the full read
// does not wait for the UI. After a failure there is no full read until the mouse answers again; the first answer is
// followed by one full read (with the UI not active only a mouse behind a receiver gets it at once: its registration
// needs it; a wired mouse waits for the UI), and then the normal cadence goes on.

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/logger"
	"sync"
	"time"
)

const (
	fullEvery     = int(time.Minute / monitorInterval)      // ticks between two full reads (UI active)
	settingsEvery = int(5 * time.Minute / monitorInterval)  // ticks between two reads of the settings (UI active)
	settingsRetry = fullEvery                               // ticks until a failed read of the settings is tried again
	retryEvery    = int(30 * time.Second / monitorInterval) // ticks between two tries while the mouse does not answer (UI active)
	idleEvery     = int(5 * time.Minute / monitorInterval)  // ticks between two small polls or tries while the UI is not active

	uiActiveWindow = 30 * time.Second // a request of the UI within this time: somebody looks
)

// uiIsActive is the signal of the server: the UI asked for something lately
func uiIsActive() bool { return common.UiActive(uiActiveWindow) }

// uiActive tells whether anybody looks at the UI; tests replace it
var uiActive = uiIsActive

// pollAction is what a monitor tick does
type pollAction int

const (
	pollSkip pollAction = iota // nothing
	pollLink                   // the link check (receiver; nothing for a mouse on the cable)
	pollLive                   // the small read
	pollFull                   // the full read
)

// pollState says which read the next monitor tick does. Guarded by the mutex of its owner. The zero value is a device
// that was not read yet: its first tick is a full read.
type pollState struct {
	sinceFull int  // monitor ticks since the last full read
	sinceLive int  // monitor ticks since the last read of the mouse (small or full)
	sinceTry  int  // monitor ticks since the last failed read (while lost)
	haveFull  bool // a full read has worked: there is data to show
	stale     bool // what is shown may be older than the UI should see: the next tick with the UI active does a full read
	lost      bool // the last read failed: only a small read every retryEvery / idleEvery ticks until the mouse answers
}

// next counts a monitor tick and tells what it does. known: the mouse is shown as connected (there is something to ask
// over the radio). woke: the full read is the first with the UI active again, the settings are read as well.
func (p *pollState) next(active, known bool) (action pollAction, woke bool) {
	p.sinceFull++
	p.sinceLive++
	if !active {
		p.stale = true
	}
	switch {
	case p.lost:
		every := retryEvery
		if !active {
			every = idleEvery
		}
		if p.sinceTry++; p.sinceTry < every {
			return pollSkip, false
		}
		p.sinceLive = 0
		return pollLive, false
	case !p.haveFull:
		p.sinceLive = 0
		return pollFull, false // nothing read yet: the first read does not wait for the UI
	case !active:
		if known && p.sinceLive >= idleEvery {
			p.sinceLive = 0
			return pollLive, false
		}
		return pollLink, false
	case p.stale:
		p.sinceLive = 0
		return pollFull, true
	case p.sinceFull >= fullEvery:
		p.sinceLive = 0
		return pollFull, false
	}
	p.sinceLive = 0
	return pollLive, false
}

// read records the result of a full read (the clocks for the next reads start again)
func (p *pollState) read(ok bool) {
	if !ok {
		p.failed()
		return
	}
	p.haveFull, p.lost, p.stale, p.sinceFull, p.sinceLive = true, false, false, 0, 0
}

// failed records a read that got no answer: nothing but a small read now and then until the mouse answers
func (p *pollState) failed() {
	p.lost, p.stale, p.sinceFull, p.sinceTry = true, true, 0, 0
}

// answered records that the mouse answered a small read after a failure
func (p *pollState) answered() {
	p.lost = false
}

// errorLog makes a failure that repeats show up once in the log: the first failure of a streak is logged, the same
// failure again is not, a different message is (it is new information), and the end of the streak is logged once.
type errorLog struct {
	mu   sync.Mutex
	last string
}

// failed tells whether this failure is to be logged
func (e *errorLog) failed(err error) bool {
	msg := "unknown error"
	if err != nil {
		msg = err.Error()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	changed := msg != e.last
	e.last = msg
	return changed
}

// recovered tells whether a streak of failures has just ended
func (e *errorLog) recovered() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	was := e.last != ""
	e.last = ""
	return was
}

// applyLive copies what ReadLive returned into the mouse: the active DPI stage and the battery
func (d *Device) applyLive(l Live) {
	defer d.reportBattery() // after the lock below is released
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.ActiveDPI = int(l.ActiveDPI)
	if p := d.DeviceProfile; p != nil && p.Profile != d.ActiveDPI {
		next := *p // a new value: the JSON of the device may be read meanwhile (the stage map is never changed in place)
		next.Profile = d.ActiveDPI
		d.DeviceProfile = &next
	}
	if l.BatteryPermille != nil {
		d.BatteryLevel = int(*l.BatteryPermille / 10)
	}
	d.Connected = true
}

// poll is one tick of the monitor of a wired mouse: nothing, the small read or the full read (see the top of this file)
func (d *Device) poll() {
	if stopped(d.stopChan) {
		return
	}
	active := uiActive()
	d.mutex.Lock()
	action, woke := d.reads.next(active, true)
	d.mutex.Unlock()
	if woke {
		d.settingsStale()
	}
	ok := false
	switch action {
	case pollSkip, pollLink: // a mouse on the cable has no link to check
		return
	case pollFull:
		ok = d.refresh()
	default:
		ok = d.refreshLive(active)
	}
	if ok && active && d.settingsDue() {
		d.loadSettings()
	}
}

// poll is one tick of the monitor of a receiver: nothing, the link check, the small read or the full read (see the top
// of this file), and the settings of the mouse behind it when they are due
func (r *Receiver) poll() {
	if stopped(r.stopChan) {
		return
	}
	active := uiActive()
	r.mutex.Lock()
	action, woke := r.reads.next(active, r.Mouse != nil && r.MouseConnected)
	mouse := r.Mouse
	r.mutex.Unlock()
	if woke && mouse != nil {
		mouse.settingsStale()
	}
	switch action {
	case pollSkip:
		return
	case pollLink:
		r.refreshLink()
		return
	case pollFull:
		r.refresh()
	default:
		r.refreshLive(active)
	}
	r.mutex.Lock()
	mouse, linked := r.Mouse, r.MouseConnected
	r.mutex.Unlock()
	if active && mouse != nil && linked && mouse.settingsDue() {
		mouse.loadSettings()
	}
}

// settingsStale makes the settings due at the next read of the mouse: the UI is back and shows them
func (d *Device) settingsStale() {
	d.mutex.Lock()
	d.settingsTick = settingsEvery
	d.mutex.Unlock()
}

// settingsDue counts a monitor tick and tells when the settings are to be read again
func (d *Device) settingsDue() bool {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.settingsTick++
	return d.settingsTick >= settingsEvery
}

// logSettingsFailed logs a failing read of the settings once per streak
func (d *Device) logSettingsFailed(err error) {
	if d.settingsErrors.failed(err) {
		logEvent("warn", logger.Fields{"serial": d.Serial, "error": err}, "SABRE v3 PRO: unable to read the settings")
	}
}
