package scufomega

// Mode switches. The controller has two physical switches: the connectivity switch (wireless / wired / Bluetooth) and
// the platform switch (PC / PlayStation). Both are read with commands without arguments (target: controller).
//
// In PlayStation mode the controller ignores a number of writes (lighting, key assignment, touchpad, polling rate,
// SOCD): the driver refuses them there instead of sending something that has no effect, and exposes the list of the
// affected settings for the UI. In Bluetooth mode only a flag is exposed (keyboard and audio assignments are not
// available there); nothing is refused.

import "errors"

const (
	cmdGetConnectionSwitch = uint16(49)
	cmdGetPlatformSwitch   = uint16(50)
)

// positions of the connectivity switch (reply of cmdGetConnectionSwitch)
const (
	ModeWireless  = 0
	ModeWired     = 1
	ModeBluetooth = 2
)

// positions of the platform switch (reply of cmdGetPlatformSwitch)
const (
	OsPC          = 0
	OsPlayStation = 1
)

// ModeSwitchPositions are the positions of the connectivity switch, by value
var ModeSwitchPositions = map[int]string{ModeWireless: "Wireless", ModeWired: "Wired", ModeBluetooth: "Bluetooth"}

// OsSwitchPositions are the positions of the platform switch, by value
var OsSwitchPositions = map[int]string{OsPC: "PC", OsPlayStation: "PlayStation"}

// PlayStationLockedSettings lists the settings the controller ignores in PlayStation mode. The names are the setting names of
// the API (SetSetting kinds) plus "lighting" (effect and brightness), "remap" (key assignment) and
// "receiverPollingRate".
var PlayStationLockedSettings = []string{"lighting", "remap", "touchpad", "pollingRate", "socd", "receiverPollingRate"}

// ErrPlayStationMode: the setting has no effect while the platform switch of the controller is on PlayStation
var ErrPlayStationMode = errors.New("not available in PlayStation mode: the controller ignores this setting there")

// lockedKind maps the names a setter is called with onto the entries of PlayStationLockedSettings
func lockedKind(kind string) string {
	if kind == "brightness" {
		return "lighting"
	}
	return kind
}

// Locked returns ErrPlayStationMode when the controller ignores this kind of write in its current mode (see
// PlayStationLockedSettings), nil otherwise. While the position of the platform switch is not known nothing is locked: the
// write goes out and, where the setting is read back, the read-back tells whether it took effect.
func (d *Device) Locked(kind string) error {
	kind = lockedKind(kind)
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if !d.PlayStationMode {
		return nil
	}
	for _, k := range PlayStationLockedSettings {
		if k == kind {
			return ErrPlayStationMode
		}
	}
	return nil
}

// readSwitch reads one switch position: the value (-1 when the controller reports a position that is not known) and
// whether the controller answered
func (d *Device) readSwitch(cmd uint16, names map[int]string) (int, bool) {
	data, err := d.t.command(addrGamepad, cmd)
	if err != nil || len(data) < 1 {
		return -1, false
	}
	if !inMap(names, int(data[0])) {
		return -1, true
	}
	return int(data[0]), true
}

// readSwitches reads both switch positions (on connect, on a refresh and when the connectivity changed). A switch
// that does not answer keeps its last value.
func (d *Device) readSwitches() {
	mode, okMode := d.readSwitch(cmdGetConnectionSwitch, ModeSwitchPositions)
	osPos, okOs := d.readSwitch(cmdGetPlatformSwitch, OsSwitchPositions)
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if okMode {
		d.ModeSwitch = mode
	}
	if okOs {
		d.OsSwitch = osPos
	}
	d.applySwitchFlags()
}

// applySwitchFlags derives the flags the UI reads from the switch positions; the caller holds d.mutex
func (d *Device) applySwitchFlags() {
	d.PlayStationMode = d.OsSwitch == OsPlayStation
	d.BleMode = d.ModeSwitch == ModeBluetooth
	d.PlayStationLocked = []string{}
	if d.PlayStationMode {
		d.PlayStationLocked = append(d.PlayStationLocked, PlayStationLockedSettings...)
	}
}

// refreshSwitches re-reads the switches in the background, for a notification (commands must not run on the
// reader goroutine); one at a time
func (d *Device) refreshSwitches() {
	if !d.switchBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer d.switchBusy.Store(false)
		if d.exit.Load() || !d.isConnected() {
			return
		}
		d.readSwitches()
	}()
}
