package scufomega

// License: GPL-3.0 or later
//
// What the DualSense bridge (padbridge.go) asks the driver: the battery of the controller, whether games should see the
// OMEGA as a DualSense at all, and the note that a session runs (the battery entry then stays out of the desktop's
// battery indicator, which shows the virtual controller's battery instead).

import (
	"OpenLinkHub/src/config"
	"errors"
	"os"
	"path/filepath"
)

const (
	// productIdLinkedReceiver is the receiver while a controller is linked to it in PC mode (3a29 without one)
	productIdLinkedReceiver = 0x3a2a
	// batteryDeviceTypeBridged: while games see the OMEGA as a DualSense the desktop's battery indicator shows that
	// controller's battery; a type outside 1..3 keeps this entry out of it (src/battery, guarded by
	// TestBatteryListSkipsBridgedType), the other readers of the battery list (tray, widgets, sidebar) do not look at it
	batteryDeviceTypeBridged = 4
	// xboxOutputFlag in EverHub's data folder keeps the OMEGA an Xbox controller for games. The udev rule
	// 72-everhub-omega.rules reads the same file (in /var/lib/everhub): with it the Xbox nodes stay the desktop user's.
	xboxOutputFlag = "omega-xbox-output"
)

func xboxOutputFlagPath() string { return filepath.Join(config.GetConfig().ConfigPath, xboxOutputFlag) }

// padOutputWanted: games are to see the OMEGA as a DualSense (no Xbox flag)
func padOutputWanted() bool {
	_, err := os.Stat(xboxOutputFlagPath())
	return errors.Is(err, os.ErrNotExist)
}

// SetXboxOutput keeps the OMEGA an Xbox controller for games (true) or shows it as a DualSense (false, the default).
// A running bridge ends within a tick; the Xbox nodes are given back to the desktop user by udev the next time the
// controller is turned on (the receiver then announces them again).
func SetXboxOutput(xbox bool) uint8 {
	path := xboxOutputFlagPath()
	var err error
	if xbox {
		err = os.WriteFile(path, []byte("SCUF OMEGA: Xbox controller for games (EverHub)\n"), 0o644)
	} else if err = os.Remove(path); errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return 0
	}
	return 1
}

// padBattery: the controller's battery for the bridge; -1 while it is not connected or not read yet
func (d *Device) padBattery() (level, charging int) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if !d.Connected {
		return -1, 0
	}
	return d.BatteryLevel, d.Charging
}

func (d *Device) padActive(on bool) {
	d.padOn.Store(on)
	d.reportBatteryAgain()
}

// padBridged tells whether games see this controller as a DualSense right now (on the cable or behind its receiver)
func (d *Device) padBridged() bool {
	if d.padOn.Load() {
		return true
	}
	d.mutex.Lock()
	rx := d.rx
	d.mutex.Unlock()
	return rx != nil && rx.padOn.Load()
}

func (r *Receiver) controller() *Device {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if !r.ControllerConnected {
		return nil
	}
	return r.Controller
}

func (r *Receiver) padBattery() (level, charging int) {
	if c := r.controller(); c != nil {
		return c.padBattery()
	}
	return -1, 0
}

func (r *Receiver) padActive(on bool) {
	r.padOn.Store(on)
	r.mutex.Lock()
	c := r.Controller
	r.mutex.Unlock()
	if c != nil {
		c.reportBatteryAgain()
	}
}
