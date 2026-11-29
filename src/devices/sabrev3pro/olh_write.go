package sabrev3pro

// License: GPL-3.0 or later
//
// OpenLinkHub integration, stage 2: DPI stages and the polling rate. The mouse exposes the same shape as the other
// mice (DeviceProfile.Profiles, PollingRates, SaveMouseDPI, UpdatePollingRate), so the existing mouse pages and the
// existing requests (POST /api/mouse/dpi, /api/mouse/pollingRate) work without anything new.
// Every write goes through the Driver: host mode for the write, read back, then back to self operated mode.

import (
	"OpenLinkHub/src/logger"
	"fmt"
	"slices"
	"sort"
	"strconv"
)

const sniperStage = 5 // DPI stage 5 is the sniper stage, 0-4 are regular

// Profile is what the mouse pages read from DeviceProfile
type Profile struct {
	Profile     int              // active DPI stage
	Profiles    map[int]DPIStage // enabled regular stages and the sniper stage
	PollingRate int              // polling code, key of PollingRates
}

// DPIStage is one DPI stage as the mouse pages show it
type DPIStage struct {
	Name   string `json:"name"`
	Value  uint32
	Sniper bool
}

// pollingRateNames lists the polling codes in the format of the other mice ("1000 Hz / 1 msec")
func pollingRateNames() map[int]string {
	out := make(map[int]string, len(pollingRates)-1)
	for code := 1; code < len(pollingRates); code++ {
		hz := pollingRates[code]
		out[code] = fmt.Sprintf("%d Hz / %s msec", hz, strconv.FormatFloat(1000/float64(hz), 'f', -1, 64))
	}
	return out
}

// profileFrom builds the page profile: enabled regular stages plus the sniper stage
func profileFrom(m *MouseInfo, pollingHz int) *Profile {
	p := &Profile{
		Profile:     int(m.ActiveDPI),
		Profiles:    map[int]DPIStage{},
		PollingRate: max(slices.Index(pollingRates[:], pollingHz), 0),
	}
	for stage := 0; stage < sniperStage; stage++ {
		if m.DPIEnableMask&(1<<stage) != 0 {
			p.Profiles[stage] = DPIStage{Name: fmt.Sprintf("Stage %d", stage+1), Value: m.DPI[stage]}
		}
	}
	p.Profiles[sniperStage] = DPIStage{Name: "Sniper", Value: m.DPI[sniperStage], Sniper: true}
	return p
}

// refreshNow reads the mouse again right after a write (behind a receiver through the receiver). It runs inside API
// calls, which hold the devices lock: it must never register a device (that takes the same lock). Receiver.refresh
// does not; a mouse that appears is registered by the receiver's monitor.
func (d *Device) refreshNow() {
	if d.receiver != nil {
		d.receiver.refresh()
		return
	}
	d.refresh()
}

// SaveMouseDPI writes changed DPI stages. 1 = saved, 0 = refused or failed (see the log)
func (d *Device) SaveMouseDPI(stages map[int]uint16) uint8 {
	d.mutex.Lock()
	connected, profile := d.Connected, d.DeviceProfile
	d.mutex.Unlock()
	if !connected || profile == nil || len(stages) == 0 {
		return 0
	}
	keys := make([]int, 0, len(stages))
	for stage, value := range stages {
		if _, ok := profile.Profiles[stage]; !ok || value < uint16(d.MinDPI) || int(value) > d.MaxDPI {
			logEvent("warn", logger.Fields{"serial": d.Serial, "stage": stage, "dpi": value}, "SABRE v3 PRO: DPI stage refused")
			return 0
		}
		keys = append(keys, stage)
	}
	sort.Ints(keys)
	written := false
	for _, stage := range keys {
		value := uint32(stages[stage])
		if profile.Profiles[stage].Value == value {
			continue // unchanged: no host mode switch for nothing
		}
		if err := d.driver.SetDPI(stage, value); err != nil {
			logEvent("error", logger.Fields{"serial": d.Serial, "stage": stage, "dpi": value, "error": err}, "SABRE v3 PRO: unable to save DPI")
			d.refreshNow()
			return 0
		}
		written = true
	}
	if written {
		d.refreshNow()
	}
	return 1
}

// UpdatePollingRate sets the polling code (1-7 = 125-8000 Hz). On the cable this is the USB polling rate, behind
// the receiver the wireless rate of the receiver. 1 = changed, 2 = refused or failed (see the log)
func (d *Device) UpdatePollingRate(code int) uint8 {
	if code < 1 || code >= len(pollingRates) {
		return 2
	}
	d.mutex.Lock()
	connected := d.Connected
	d.mutex.Unlock()
	if !connected {
		return 2
	}
	hz := pollingRates[code]

	// The device that owns the rate reconnects on USB when it changes – the mouse on the cable and the receiver
	// alike (as the SABRE v3 PRO behaves: "device disconnected" right after the write, then a new USB
	// device number) – which can cut the acknowledgement. The handle belongs to OpenLinkHub here (it registers the
	// device again after the reconnect), so a failure after the write was sent is reported as sent; the new device
	// entry reads the real rate again.
	d.driver.mu.Lock()
	_, attempted, err := d.driver.setPollingCode(code)
	d.driver.mu.Unlock()
	switch {
	case err == nil:
		d.refreshNow()
		return 1
	case attempted:
		logEvent("info", logger.Fields{"serial": d.Serial, "hz": hz, "wired": d.Wired, "error": err}, "SABRE v3 PRO: polling rate sent, USB reconnect expected")
		return 1
	default:
		logEvent("error", logger.Fields{"serial": d.Serial, "hz": hz, "error": err}, "SABRE v3 PRO: unable to change the polling rate")
		return 2
	}
}

// UpdateActiveDPI selects the active DPI stage (an enabled regular stage, 0-4). 1 = done, 2 = refused or failed
func (d *Device) UpdateActiveDPI(stage int) uint8 {
	d.mutex.Lock()
	connected, profile := d.Connected, d.DeviceProfile
	d.mutex.Unlock()
	if !connected || profile == nil || stage < 0 || stage >= sniperStage {
		return 2
	}
	if _, ok := profile.Profiles[stage]; !ok {
		return 2 // disabled stage
	}
	if err := d.driver.SetActiveDPI(stage); err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "stage": stage, "error": err}, "SABRE v3 PRO: unable to select the DPI stage")
		d.refreshNow()
		return 2
	}
	d.refreshNow()
	return 1
}
