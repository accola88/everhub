package scufomega

// Live states for the UI preview, reported by the controller itself:
//   - buttons: cmdButtonReporting 1 -> evtButtonState: u32 LE bit mask, bit = button id (ButtonNames order:
//     PS ... S1, S2, P1-P4, G1-G5, touchpad), independent of the key assignment
//   - sticks: cmdStickReporting 1 -> evtStickPosition: 8 x int16 LE
//     left physical X, Y, left logical X, Y, right physical X, Y, right logical X, Y
//   - triggers: cmdTriggerReporting 1 -> evtTriggerPosition: 4 x u8
//     left physical, left logical, right physical, right logical
// "physical" is the sensor, "logical" what the controller sends after deadzones and curve.
// Every write is command id + 1 byte enabled. The UI renews a short lease while its page is open; the monitor
// switches the reports off when it ran out. Reporting changes nothing that the controller stores.
// liveMu is held across the on and off writes (LiveState, liveTick, liveStop): without it a late "off" of the monitor
// could overtake an "on" of the UI and leave the reports off while the state says on.

import (
	"OpenLinkHub/src/logger"
	"time"
)

const (
	cmdTriggerReporting = uint16(42)
	cmdStickReporting   = uint16(44)
	cmdButtonReporting  = uint16(46)
	evtTriggerPosition  = uint16(7)
	evtStickPosition    = uint16(8)
	evtButtonState      = uint16(9)
	liveLease           = 4 * time.Second
)

type liveState struct {
	on          bool      // button reports switched on
	until       time.Time // lease of the UI for the buttons
	mask        uint32    // pressed buttons
	analogOn    bool      // stick and trigger reports switched on
	analogUntil time.Time // lease of the UI for sticks and triggers
	sticks      [8]int16
	triggers    [4]uint8
}

// LiveSnapshot is what the UI polls: pressed buttons and, when asked for, the stick and trigger positions
type LiveSnapshot struct {
	Buttons  uint32    `json:"buttons"`
	Sticks   *[8]int16 `json:"sticks,omitempty"`   // left phys X, Y, left logical X, Y, right phys X, Y, right logical X, Y
	Triggers *[4]uint8 `json:"triggers,omitempty"` // left phys, left logical, right phys, right logical
}

// parseButtonState reads the data of evtButtonState
func parseButtonState(data []byte) (uint32, bool) {
	if len(data) < 4 {
		return 0, false
	}
	return uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24, true
}

// parseStickPosition reads the data of evtStickPosition
func parseStickPosition(data []byte) ([8]int16, bool) {
	var v [8]int16
	if len(data) < 16 {
		return v, false
	}
	for i := range v {
		v[i] = int16(uint16(data[2*i]) | uint16(data[2*i+1])<<8)
	}
	return v, true
}

// parseTriggerPosition reads the data of evtTriggerPosition
func parseTriggerPosition(data []byte) ([4]uint8, bool) {
	var v [4]uint8
	if len(data) < 4 {
		return v, false
	}
	copy(v[:], data[:4])
	return v, true
}

// LiveState switches the reports on (or renews their lease) and returns the current states. analog adds the stick
// and trigger positions (only while the sticks page is open: these reports are frequent). ok is false when the
// controller is not reachable.
func (d *Device) LiveState(analog bool) (snap *LiveSnapshot, ok bool) {
	if d.exit.Load() || !d.isConnected() {
		return nil, false
	}
	d.liveMu.Lock()
	defer d.liveMu.Unlock()
	now := time.Now()
	d.mutex.Lock()
	on, analogOn := d.live.on, d.live.analogOn
	d.live.until = now.Add(liveLease)
	if analog {
		d.live.analogUntil = now.Add(liveLease)
	}
	d.mutex.Unlock()
	if !on {
		if _, err := d.t.write(addrGamepad, cmdButtonReporting, 1); err != nil {
			logger.Log(logger.Fields{"error": err, "serial": d.Serial}).Warn("SCUF OMEGA button reports not switched on")
			return nil, false
		}
		d.mutex.Lock()
		d.live.on, d.live.mask = true, 0
		d.mutex.Unlock()
	}
	if analog && !analogOn {
		for _, cmd := range []uint16{cmdStickReporting, cmdTriggerReporting} {
			if _, err := d.t.write(addrGamepad, cmd, 1); err != nil {
				logger.Log(logger.Fields{"error": err, "serial": d.Serial, "command": cmd}).Warn("SCUF OMEGA position reports not switched on")
				return nil, false
			}
		}
		d.mutex.Lock()
		d.live.analogOn, d.live.sticks, d.live.triggers = true, [8]int16{}, [4]uint8{}
		d.mutex.Unlock()
	}
	d.mutex.Lock()
	defer d.mutex.Unlock() // released before liveMu (deferred earlier)
	snap = &LiveSnapshot{Buttons: d.live.mask}
	if analog {
		sticks, triggers := d.live.sticks, d.live.triggers
		snap.Sticks, snap.Triggers = &sticks, &triggers
	}
	return snap, true
}

// LiveButtons returns the pressed buttons (bit mask, bit = button id) and keeps the button reports on
func (d *Device) LiveButtons() (uint32, bool) {
	s, ok := d.LiveState(false)
	if !ok {
		return 0, false
	}
	return s.Buttons, true
}

func (d *Device) handleLiveNotification(id uint16, data []byte) {
	switch id {
	case evtButtonState:
		if mask, ok := parseButtonState(data); ok {
			d.mutex.Lock()
			d.live.mask = mask
			d.mutex.Unlock()
		}
	case evtStickPosition:
		if v, ok := parseStickPosition(data); ok {
			d.mutex.Lock()
			d.live.sticks = v
			d.mutex.Unlock()
		}
	case evtTriggerPosition:
		if v, ok := parseTriggerPosition(data); ok {
			d.mutex.Lock()
			d.live.triggers = v
			d.mutex.Unlock()
		}
	}
}

// liveTick switches the reports off when no UI renewed their lease (called by the monitors)
func (d *Device) liveTick() {
	d.liveMu.Lock()
	defer d.liveMu.Unlock()
	now := time.Now()
	d.mutex.Lock()
	buttons := d.live.on && now.After(d.live.until)
	analog := d.live.analogOn && now.After(d.live.analogUntil)
	if buttons {
		d.live.on, d.live.mask = false, 0
	}
	if analog {
		d.live.analogOn = false
	}
	d.mutex.Unlock()
	off := func(cmd uint16) {
		if _, err := d.t.write(addrGamepad, cmd, 0); err != nil {
			logger.Log(logger.Fields{"error": err, "serial": d.Serial, "command": cmd}).Warn("SCUF OMEGA live reports not switched off")
		}
	}
	if buttons {
		off(cmdButtonReporting)
	}
	if analog {
		off(cmdStickReporting)
		off(cmdTriggerReporting)
	}
}

// liveStop switches all live reports off when they are on (service stops)
func (d *Device) liveStop() {
	d.liveMu.Lock()
	defer d.liveMu.Unlock()
	d.mutex.Lock()
	connected := d.Connected
	buttons, analog := d.live.on && connected, d.live.analogOn && connected
	d.live = liveState{}
	d.mutex.Unlock()
	if buttons {
		_, _ = d.t.write(addrGamepad, cmdButtonReporting, 0)
	}
	if analog {
		_, _ = d.t.write(addrGamepad, cmdStickReporting, 0)
		_, _ = d.t.write(addrGamepad, cmdTriggerReporting, 0)
	}
}
