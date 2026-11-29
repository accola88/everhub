package sabrev3pro

// License: GPL-3.0 or later
//
// What the monitor reads on each tick. The data of the mouse is nearly static, and every exchange costs USB traffic
// (and radio traffic and battery behind the receiver), so a tick reads only what changes on its own:
//
//	tick                     wired mouse        behind a receiver
//	small poll (Driver.ReadLive)
//	                         3 exchanges        3 at the receiver (link check) + 4 over the radio (battery, active stage)
//	                                            3 only while no mouse is linked (nothing goes over the radio)
//	full read (Driver.ReadInfo)
//	                         13 exchanges       6 at the receiver + 12 over the radio
//	mouse does not answer (asleep, out of range), in the streak
//	                         1 exchange         3 at the receiver + 1 over the radio (the start of a session that gets no
//	                                            reply), every retryEvery ticks (30 s); nothing on the ticks between
//
// The full read (firmware, versions, polling rate, DPI values, enable mask) runs at the start, every fullEvery ticks
// (a minute), and right after every write that goes through the API (refreshNow). After a failure there is no full read
// until the mouse answers again: a small poll tries every retryEvery ticks, and the first answer is followed by one full
// read (and then the normal minute). The settings (Driver.ReadSettings) are read at the start, every settingsEvery
// ticks (five minutes) and after every settings write. A DPI stage chosen with the mouse's own button shows up with the
// next tick (10 seconds).

import (
	"OpenLinkHub/src/logger"
	"sync"
	"time"
)

const (
	fullEvery     = int(time.Minute / monitorInterval)      // ticks between two full reads
	settingsEvery = int(5 * time.Minute / monitorInterval)  // ticks between two reads of the settings
	settingsRetry = fullEvery                               // ticks until a failed read of the settings is tried again
	retryEvery    = int(30 * time.Second / monitorInterval) // ticks between two tries while the mouse does not answer
)

// pollAction is what a monitor tick does
type pollAction int

const (
	pollSkip pollAction = iota // nothing: the mouse did not answer lately and is tried again every retryEvery ticks
	pollLive                   // the small read
	pollFull                   // the full read
)

// pollState says which read the next monitor tick does. Guarded by the mutex of its owner. The zero value is a device
// that was not read yet: its first tick is a full read.
type pollState struct {
	sinceFull int  // monitor ticks since the last full read
	sinceTry  int  // monitor ticks since the last failed read (while lost)
	haveFull  bool // a full read worked since the start and since the last failure: until then the next answer is followed by one
	lost      bool // the last read failed: only a small read every retryEvery ticks until the mouse answers
}

// next counts a monitor tick and tells what it does
func (p *pollState) next() pollAction {
	p.sinceFull++
	if p.lost {
		if p.sinceTry++; p.sinceTry < retryEvery {
			return pollSkip
		}
		return pollLive
	}
	if !p.haveFull || p.sinceFull >= fullEvery {
		return pollFull
	}
	return pollLive
}

// read records the result of a full read (the clock for the next one starts again)
func (p *pollState) read(ok bool) {
	if !ok {
		p.failed()
		return
	}
	p.haveFull, p.lost, p.sinceFull = true, false, 0
}

// failed records a read that got no answer: no full read until the mouse answers, the next try in retryEvery ticks
func (p *pollState) failed() {
	p.haveFull, p.lost, p.sinceFull, p.sinceTry = false, true, 0, 0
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

// poll is one tick of the monitor of a wired mouse: the small read, the full read when it is due
func (d *Device) poll() {
	if stopped(d.stopChan) {
		return
	}
	d.mutex.Lock()
	action := d.reads.next()
	d.mutex.Unlock()
	ok := false
	switch action {
	case pollSkip:
		return
	case pollFull:
		ok = d.refresh()
	default:
		ok = d.refreshLive()
	}
	if ok && d.settingsDue() {
		d.loadSettings()
	}
}

// poll is one tick of the monitor of a receiver: the small read, the full read when it is due, and the settings of the
// mouse behind it when they are due
func (r *Receiver) poll() {
	if stopped(r.stopChan) {
		return
	}
	r.mutex.Lock()
	action := r.reads.next()
	r.mutex.Unlock()
	switch action {
	case pollSkip:
		return
	case pollFull:
		r.refresh()
	default:
		r.refreshLive()
	}
	r.mutex.Lock()
	mouse, linked := r.Mouse, r.MouseConnected
	r.mutex.Unlock()
	if mouse != nil && linked && mouse.settingsDue() {
		mouse.loadSettings()
	}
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
