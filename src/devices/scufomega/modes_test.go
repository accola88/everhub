package scufomega

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// the connection switch and the platform switch reads: no arguments, target controller; reply data[0]
func TestReadSwitches(t *testing.T) {
	for _, c := range []struct {
		mode, os         byte
		wantMode, wantOs int
		ps, ble          bool
	}{
		{0, 0, ModeWireless, OsPC, false, false},
		{1, 0, ModeWired, OsPC, false, false},
		{2, 0, ModeBluetooth, OsPC, false, true},
		{0, 1, ModeWireless, OsPlayStation, true, false},
		{2, 1, ModeBluetooth, OsPlayStation, true, true},
		{7, 9, -1, -1, false, false}, // positions that are not known
	} {
		d, f := newFakeController(t)
		d.ModeSwitch, d.OsSwitch = -1, -1
		f.answer(addrGamepad, cmdGetConnectionSwitch, 0, c.mode)
		f.answer(addrGamepad, cmdGetPlatformSwitch, 0, c.os)
		d.readSwitches()

		for _, cmd := range []uint16{cmdGetConnectionSwitch, cmdGetPlatformSwitch} {
			sent := f.commands(cmd)
			if len(sent) != 1 || sent[0].target != addrGamepad || len(sent[0].args) != 0 {
				t.Fatalf("command %d sent as %+v", cmd, sent)
			}
		}
		if d.ModeSwitch != c.wantMode || d.OsSwitch != c.wantOs || d.PlayStationMode != c.ps || d.BleMode != c.ble {
			t.Fatalf("mode %d os %d: got mode %d os %d ps %v ble %v", c.mode, c.os, d.ModeSwitch, d.OsSwitch, d.PlayStationMode, d.BleMode)
		}
		if c.ps != (len(d.PlayStationLocked) > 0) || (c.ps && !reflect.DeepEqual(d.PlayStationLocked, PlayStationLockedSettings)) {
			t.Fatalf("locked list %v for ps=%v", d.PlayStationLocked, c.ps)
		}
		if d.PlayStationLocked == nil {
			t.Fatal("the locked list must serialise as [] and not as null")
		}
	}
}

// a switch that does not answer (status 3 or too short) keeps its last value
func TestReadSwitchesKeepsLastValue(t *testing.T) {
	d, f := newFakeController(t)
	f.answer(addrGamepad, cmdGetConnectionSwitch, 0, 1)
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, 1)
	d.readSwitches()
	f.answer(addrGamepad, cmdGetConnectionSwitch, 3)
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0) // no data
	d.readSwitches()
	if d.ModeSwitch != ModeWired || d.OsSwitch != OsPlayStation || !d.PlayStationMode {
		t.Fatalf("mode %d os %d ps %v", d.ModeSwitch, d.OsSwitch, d.PlayStationMode)
	}
	// and the platform switch moved back to PC: the lock goes away
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, 0)
	d.readSwitches()
	if d.PlayStationMode || len(d.PlayStationLocked) != 0 || d.Locked("lighting") != nil {
		t.Fatal("PC mode still locked")
	}
}

// the name maps cover every position the driver accepts
func TestSwitchNames(t *testing.T) {
	if ModeSwitchPositions[0] != "Wireless" || ModeSwitchPositions[1] != "Wired" || ModeSwitchPositions[2] != "Bluetooth" || len(ModeSwitchPositions) != 3 {
		t.Fatalf("mode names %v", ModeSwitchPositions)
	}
	if OsSwitchPositions[0] != "PC" || OsSwitchPositions[1] != "PlayStation" || len(OsSwitchPositions) != 2 {
		t.Fatalf("os names %v", OsSwitchPositions)
	}
}

// In PlayStation mode lighting, touchpad, polling rate and SOCD are refused and nothing is sent; the
// other settings still go out.
func TestPlayStationModeRefusesWrites(t *testing.T) {
	d, f := newFakeController(t)
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPlayStation))
	d.readSwitches()
	if !d.PlayStationMode {
		t.Fatal("not in PlayStation mode")
	}

	effect := LightingEffect{Type: EffectStatic, Color: RGB{1, 2, 3}, Leds: []int{0, 1}}
	refused := map[string]uint8{
		"lighting":    d.SetLightingEffect(0, effect),
		"brightness":  d.ChangeDeviceBrightnessValue(50),
		"pollingRate": d.SetSetting("pollingRate", 0, 0, []byte("3")),
		"socd":        d.SetSetting("socd", 0, 0, []byte("1")),
		"touchpad":    d.SetSetting("touchpad", 0, 0, []byte("true")),
		"SetTouchpad": d.SetTouchpad(true),
	}
	for name, res := range refused {
		if res != 0 {
			t.Errorf("%s accepted in PlayStation mode", name)
		}
	}
	for _, cmd := range []uint16{cmdSetEffect, cmdSetBrightness, cmdSetPollRate, cmdSetSocdMode, cmdSetTouchpadEnabled} {
		if n := len(f.commands(cmd)); n != 0 {
			t.Errorf("command %d was sent %d times in PlayStation mode", cmd, n)
		}
	}
	for _, kind := range []string{"lighting", "brightness", "touchpad", "pollingRate", "socd", "receiverPollingRate"} {
		if err := d.Locked(kind); err != ErrPlayStationMode {
			t.Errorf("Locked(%q) = %v", kind, err)
		}
	}
	// settings that work there stay open
	for _, kind := range []string{"sleep", "stickSensitivity", "stickSettings", "stickCurve", "triggerSettings", ""} {
		if err := d.Locked(kind); err != nil {
			t.Errorf("Locked(%q) = %v", kind, err)
		}
	}
	f.answer(addrGamepad, cmdGetSleepTimer, 0, 1, 0x58, 0x02)
	if d.SetSetting("sleep", 0, 0, []byte(`{"Enabled":true,"Timeout":600}`)) != 1 || len(f.commands(cmdSetSleepTimer)) != 1 {
		t.Fatal("sleep setting was refused in PlayStation mode")
	}
}

func TestPlayStationModeRemap(t *testing.T) {
	d, f := newFakeController(t)
	d.Remappable = []int{8, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29}
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPlayStation))
	d.readSwitches()

	want := []int{18, 19, 20, 21, 22, 23, 24, 28}
	snapshot, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var state struct{ Remappable []int }
	if err := json.Unmarshal(snapshot, &state); err != nil || !reflect.DeepEqual(state.Remappable, want) {
		t.Fatalf("PlayStation remappable buttons: %v, %v", state.Remappable, err)
	}

	gamepad := KeyAssignment{Type: AssignGamepad, Target: 8}
	for _, button := range []int{8, 25, 26, 27, 29} {
		if d.SetKeyAssignment(0, button, gamepad) != 0 {
			t.Errorf("accepted fixed button %d", button)
		}
	}
	for _, assignment := range []KeyAssignment{
		{Type: AssignGamepad, Target: 15}, {Type: AssignGamepad, Target: 129},
		{Type: AssignKeyboard, Key: 4}, {Type: AssignMacro, Macro: []MacroEvent{{Type: MacroButtonPress, Value: 8}}},
	} {
		if d.RemapRestriction(24, assignment) != ErrPlayStationMode || d.SetKeyAssignment(0, 24, assignment) != 0 {
			t.Errorf("accepted unsupported assignment %+v", assignment)
		}
	}
	if n := len(f.commands(cmdSetKeyMapFirst)); n != 0 {
		t.Fatalf("sent %d unsupported remaps", n)
	}

	f.answer(addrGamepad, cmdGetKeyMapFirst, 0, 4, 0, 1, 4, 0, 1, 24, AssignGamepad, 8)
	if d.SetKeyAssignment(0, 24, gamepad) != 1 || len(f.commands(cmdSetKeyMapFirst)) != 1 {
		t.Fatal("G1 gamepad assignment did not write and read back")
	}
	f.answer(addrGamepad, cmdGetKeyMapFirst, 0, 3, 0, 1, 3, 0, 1, 20, AssignDefault)
	if d.SetKeyAssignment(0, 20, KeyAssignment{Type: AssignDefault}) != 1 || len(f.commands(cmdSetKeyMapFirst)) != 2 {
		t.Fatal("paddle reset did not write and read back")
	}

	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPC))
	d.readSwitches()
	snapshot, err = json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(snapshot, &state); err != nil || !reflect.DeepEqual(state.Remappable, d.Remappable) {
		t.Fatalf("PC remappable buttons: %v, %v", state.Remappable, err)
	}
}

// In PC mode, with an unknown position and in Bluetooth mode the same writes go out
func TestWritesOutsidePlayStationMode(t *testing.T) {
	for name, setup := range map[string]func(d *Device, f *fakeHID){
		"unknown": func(d *Device, f *fakeHID) { d.OsSwitch, d.ModeSwitch = -1, -1 },
		"pc": func(d *Device, f *fakeHID) {
			f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPC))
			d.readSwitches()
		},
		"bluetooth": func(d *Device, f *fakeHID) {
			f.answer(addrGamepad, cmdGetConnectionSwitch, 0, byte(ModeBluetooth))
			d.readSwitches()
		},
	} {
		d, f := newFakeController(t)
		d.Remappable = []int{24}
		setup(d, f)
		f.answer(addrGamepad, cmdGetSocdMode, 0, 1)
		f.answer(addrGamepad, cmdGetPollRate, 0, 3)
		f.answer(addrGamepad, cmdGetTouchpadEnabled, 0, 1)
		if d.SetLightingEffect(0, LightingEffect{Type: EffectStatic, Leds: []int{0}}) != 1 ||
			d.ChangeDeviceBrightnessValue(50) != 1 ||
			d.SetSetting("socd", 0, 0, []byte("1")) != 1 ||
			d.SetSetting("pollingRate", 0, 0, []byte("3")) != 1 ||
			d.SetTouchpad(true) != 1 {
			t.Fatalf("%s: a write was refused", name)
		}
		for _, cmd := range []uint16{cmdSetEffect, cmdSetBrightness, cmdSetSocdMode, cmdSetPollRate, cmdSetTouchpadEnabled} {
			if n := len(f.commands(cmd)); n != 1 {
				t.Fatalf("%s: command %d sent %d times", name, cmd, n)
			}
		}
	}
	d, f := newFakeController(t)
	f.answer(addrGamepad, cmdGetConnectionSwitch, 0, byte(ModeBluetooth))
	d.readSwitches()
	if !d.BleMode || d.PlayStationMode {
		t.Fatalf("ble %v ps %v", d.BleMode, d.PlayStationMode)
	}
}

// the controller's polling rate goes to the controller, never to the receiver
func TestControllerPollingRateTarget(t *testing.T) {
	_, d, f := newFakeReceiver(t)
	f.answer(addrGamepad, cmdGetPollRate, 0, 2)
	f.answer(addrReceiver, cmdGetPollRate, 0, 1)
	if d.SetSetting("pollingRate", 0, 0, []byte("2")) != 1 {
		t.Fatal("controller polling rate refused")
	}
	for _, cmd := range []uint16{cmdSetPollRate, cmdGetPollRate} {
		for _, c := range f.commands(cmd) {
			if c.target != addrGamepad {
				t.Fatalf("command %d went to target %d", cmd, c.target)
			}
		}
	}
	w := f.commands(cmdSetPollRate)
	if len(w) != 1 || !bytes.Equal(w[0].args, []byte{2}) {
		t.Fatalf("write %+v", w)
	}
	if d.PollingRate != 2 || d.ReceiverPollingRate != -1 {
		t.Fatalf("controller rate %d, receiver rate %d", d.PollingRate, d.ReceiverPollingRate)
	}
}

// a connectivity notification re-reads the switches in the background (never on the reader goroutine)
func TestConnectivityNotificationRereadsSwitches(t *testing.T) {
	_, d, f := newFakeReceiver(t)
	f.answer(addrGamepad, cmdGetConnectionSwitch, 0, byte(ModeWireless))
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPC))
	d.readSwitches()
	if d.ModeSwitch != ModeWireless || d.PlayStationMode {
		t.Fatal("start state")
	}
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPlayStation))
	f.notify(addrGamepad, evtLinkChanged, 1, 0, 0, 1)
	waitFor(t, "switches re-read", func() bool {
		d.mutex.Lock()
		defer d.mutex.Unlock()
		return d.PlayStationMode
	})
	if err := d.Locked("lighting"); err != ErrPlayStationMode {
		t.Fatalf("Locked = %v", err)
	}
}

// readState reads the switches, so the position is known right after a connect
func TestReadStateReadsSwitchesAndPairing(t *testing.T) {
	d, f := newFakeController(t)
	d.ProfileCount = 1 // the manifest is not answered by the fake
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPlayStation))
	f.answer(addrGamepad, cmdGetConnectionSwitch, 0, byte(ModeWired))
	d.readState()
	if len(f.commands(cmdGetConnectionSwitch)) != 1 || len(f.commands(cmdGetPlatformSwitch)) != 1 || len(f.commands(cmdGetPairingState)) != 1 {
		t.Fatal("switches or pairing state not read on connect")
	}
	if !d.PlayStationMode || d.ModeSwitch != ModeWired {
		t.Fatalf("mode %d ps %v", d.ModeSwitch, d.PlayStationMode)
	}
}

// the controller is created with the new fields in a defined state
func TestNewControllerDefaults(t *testing.T) {
	d := newControllerForTest(&deviceInfo{Serial: "DEFAULTS01"}, "DEFAULTS01", false)
	if d.ModeSwitch != -1 || d.OsSwitch != -1 || d.ReceiverPollingRate != -1 || d.PlayStationMode || d.BleMode {
		t.Fatalf("defaults %+v", d)
	}
	if d.PlayStationLocked == nil || d.Pairing == nil || d.Pairing.Type != PairingTypeNone || d.Pairing.State != PairingIdle {
		t.Fatalf("defaults %v %+v", d.PlayStationLocked, d.Pairing)
	}
	if !d.FactoryResetExternal || d.ResetHintKey != "txtOmegaResetExternal" || d.PairingSupported != nil {
		t.Fatalf("reset hint %v %q, pairing supported %v", d.FactoryResetExternal, d.ResetHintKey, d.PairingSupported)
	}
}

// the fields the UI reads are part of the JSON of the controller and of the receiver
func TestJSONFieldsForUI(t *testing.T) {
	d := newControllerForTest(&deviceInfo{Serial: "JSONFIELDS1"}, "JSONFIELDS1", false)
	buf, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(buf, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ModeSwitch", "OsSwitch", "PlayStationMode", "BleMode", "PlayStationLocked", "ReceiverPollingRate",
		"Pairing", "PairingSupported", "FactoryResetExternal", "ResetHintKey"} {
		if _, ok := m[k]; !ok {
			t.Errorf("controller JSON has no %s", k)
		}
	}
	if string(m["PlayStationLocked"]) != "[]" || string(m["ModeSwitch"]) != "-1" || string(m["PairingSupported"]) != "null" {
		t.Errorf("locked %s, mode %s, supported %s", m["PlayStationLocked"], m["ModeSwitch"], m["PairingSupported"])
	}
	var pairing map[string]any
	if err := json.Unmarshal(m["Pairing"], &pairing); err != nil || pairing["Type"] != float64(255) || pairing["State"] != float64(-1) || pairing["Since"] == nil {
		t.Errorf("pairing %s %v", m["Pairing"], err)
	}
	r, _, _ := newFakeReceiver(t)
	buf, err = json.Marshal(r)
	if err != nil || !strings.Contains(string(buf), `"PollingRate":-1`) {
		t.Errorf("receiver JSON %s %v", buf, err)
	}
}

// the controller behind a receiver is reachable through it only while it is connected
func TestControllerDevice(t *testing.T) {
	r, d, _ := newFakeReceiver(t)
	if r.ControllerDevice() != d {
		t.Fatal("connected controller not returned")
	}
	r.mutex.Lock()
	r.ControllerConnected = false
	r.mutex.Unlock()
	if r.ControllerDevice() != nil {
		t.Fatal("controller returned while not connected")
	}
}
