package sabrev3pro

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	im "OpenLinkHub/src/inputmanager"
	"testing"
)

// symmetricEmu emulates the symmetrical SABRE v3 PRO PureVector (2b43). It keeps only the properties upstream's driver for
// that model uses as well (polling, battery, firmware, DPI stages, lift height, angle snapping, surface preset, motion
// sync, ripple control, sleep timeouts); what is only known from the ergonomic mouse is missing (brightness, stage
// colours, power saving, the sleep switch, the preset mode, the snapping angle, the PureVector mask). withFiles: the
// button files of the ergonomic mouse are there as well.
func symmetricEmu(receiver, withFiles bool) (*bragiEmu, byte) {
	e := newEmu(receiver)
	var address byte
	if receiver {
		address = 1
	}
	mouse := e.props[address]
	mouse[propertyProductID] = uint32(SymmetricMouseID)
	for _, p := range []uint16{propertyBrightness, propertyPowerSaving, propertySleepEnabled, propertyPresetMode,
		propertyAngleDegrees, propertyPureVector} {
		delete(mouse, p)
	}
	for stage := 0; stage <= sniperStage; stage++ {
		delete(mouse, colorProperty(stage))
	}
	if !withFiles {
		e.files[address] = map[uint16][]byte{}
	}
	return e, address
}

// receiverWithMouse registers the mouse behind an emulated receiver as the initialisation and the monitor do
func receiverWithMouse(t *testing.T, emu *bragiEmu) (*Receiver, *Device) {
	t.Helper()
	driver, err := New(emu, ReceiverID)
	if err != nil {
		t.Fatal(err)
	}
	r := newReceiver("RX-FAMILY", driver, func(*common.Device) {})
	r.refresh()
	if mouse := r.takeNewMouse(); mouse != nil {
		r.register(mouse)
	}
	if r.Mouse == nil || !r.Mouse.Connected {
		t.Fatal("mouse not registered")
	}
	return r, r.Mouse
}

// the driver takes both cables and refuses anything else
func TestFamilyProductIds(t *testing.T) {
	for pid, want := range map[uint16]bool{MouseID: true, SymmetricMouseID: true, ReceiverID: true, 0x2b40: false, 0x2b25: false} {
		_, err := New(newEmu(false), pid)
		if (err == nil) != want {
			t.Errorf("New(%04x): err %v, want accepted %v", pid, err, want)
		}
	}
	if !IsMouse(MouseID) || !IsMouse(SymmetricMouseID) || IsMouse(ReceiverID) {
		t.Fatal("IsMouse")
	}
}

// the symmetrical mouse on its cable: read, model known, DPI written
func TestSymmetricMouseOnItsCable(t *testing.T) {
	emu, _ := symmetricEmu(false, true)
	driver, err := New(emu, SymmetricMouseID)
	if err != nil {
		t.Fatal(err)
	}
	d := newMouse("SABRE-SYM", true)
	d.driver = driver
	if !d.refresh() || !d.Connected {
		t.Fatal("mouse not read")
	}
	if d.model != SymmetricMouseID {
		t.Fatalf("model %04x, want %04x", d.model, SymmetricMouseID)
	}
	if got := d.SaveMouseDPI(map[int]uint16{1: 1200}); got != 1 || emu.props[0][propertyFirstDPI+1] != 1200 {
		t.Fatalf("SaveMouseDPI = %d, stage 2 = %d", got, emu.props[0][propertyFirstDPI+1])
	}
}

// the model is asked once per mouse: not on every full read, again when a mouse was gone from the receiver
func TestModelIsAskedOncePerMouse(t *testing.T) {
	emu, address := symmetricEmu(true, true)
	r, m := receiverWithMouse(t, emu)
	if m.model != SymmetricMouseID {
		t.Fatalf("model %04x", m.model)
	}
	for i := 0; i < 3; i++ {
		r.refresh()
	}
	if n := emu.reads[address][propertyProductID]; n != 1 {
		t.Fatalf("model asked %d times, want 1", n)
	}
	emu.props[0][propertyRadioSlots] = 0 // mouse switched off
	r.refresh()
	emu.props[0][propertyRadioSlots] = 1 << address // a mouse again (another may have been paired)
	r.refresh()
	if mouse := r.takeNewMouse(); mouse != nil {
		r.register(mouse)
	}
	if n := emu.reads[address][propertyProductID]; n != 2 {
		t.Fatalf("model asked %d times after the mouse came back, want 2", n)
	}
}

// a mouse that does not report its model is driven the same way
func TestMouseWithoutModel(t *testing.T) {
	emu := newEmu(false)
	delete(emu.props[0], propertyProductID)
	d, _ := func() (*Device, *bragiEmu) {
		driver, err := New(emu, MouseID)
		if err != nil {
			t.Fatal(err)
		}
		d := newMouse("SABRE-NOMODEL", true)
		d.driver = driver
		d.refresh()
		return d, emu
	}()
	if !d.Connected || d.model != 0 || d.DeviceProfile.Profiles[1].Value != 800 {
		t.Fatalf("connected %v model %04x profile %+v", d.Connected, d.model, d.DeviceProfile.Profiles)
	}
}

// the symmetrical mouse behind the receiver: what it has works, what it lacks is hidden or refused cleanly
func TestSymmetricMouseBehindTheReceiver(t *testing.T) {
	for _, withFiles := range []bool{true, false} {
		dir := t.TempDir()
		keyStoreDir = func() string { return dir }
		emu, address := symmetricEmu(true, withFiles)
		_, m := receiverWithMouse(t, emu)
		if m.BatteryLevel != 87 || len(m.DeviceProfile.Profiles) == 0 {
			t.Fatalf("battery %d, stages %d", m.BatteryLevel, len(m.DeviceProfile.Profiles))
		}
		m.loadSettings()
		s := m.Settings
		if s == nil || s.LiftHeight == nil || s.AngleSnapping == nil || s.SurfacePreset == nil || s.MotionSync == nil ||
			s.RippleControl == nil || s.SleepMinutes == nil {
			t.Fatalf("settings the mouse has are missing: %+v", s)
		}
		if s.Brightness != nil || s.PureVector != nil || len(s.DPIColors) != 0 || s.SleepEnabled != nil {
			t.Fatalf("settings the mouse lacks are shown: %+v", s)
		}
		if got := m.SaveMouseDPI(map[int]uint16{1: 1200}); got != 1 {
			t.Fatalf("SaveMouseDPI = %d", got)
		}
		if got := m.SetLiftHeight(4); got != ResultOK || emu.props[address][propertyLiftHeight] != 4 {
			t.Fatalf("SetLiftHeight = %d", got)
		}
		if got := m.SetBrightness(50); got != ResultUnsupported {
			t.Fatalf("SetBrightness = %d, want unsupported", got)
		}
		if got := m.SetDPIColor(0, 255, 0, 0); got != ResultUnsupported {
			t.Fatalf("SetDPIColor = %d, want unsupported", got)
		}
		// no sleep switch: the time is still written, switching off is refused
		if got := m.SetSleep(true, 15); got != ResultOK || emu.props[address][propertySleepTimeout] != 15*60000 {
			t.Fatalf("SetSleep(on, 15) = %d, timeout %d", got, emu.props[address][propertySleepTimeout])
		}
		if got := m.SetSleep(false, 0); got != ResultUnsupported {
			t.Fatalf("SetSleep(off) = %d, want unsupported", got)
		}
		m.loadButtons()
		before := len(emu.fileWrites)
		got := m.UpdateDeviceKeyAssignment(8, im.KeyAssignment{ActionType: 2})
		switch {
		case withFiles && (got != 1 || len(emu.fileWrites) == before):
			t.Fatalf("with button files: assignment = %d, files written %v", got, emu.fileWrites[before:])
		case !withFiles && (got == 1 || len(emu.fileWrites) != before):
			t.Fatalf("without button files: assignment = %d, files written %v", got, emu.fileWrites[before:])
		}
		if !m.Connected {
			t.Fatal("mouse lost after the refused writes")
		}
	}
}

// a mouse with the sleep switch (the ergonomic one) is unchanged: off writes the switch only
func TestSleepWithSwitchUnchanged(t *testing.T) {
	emu := newEmu(true)
	_, m := receiverWithMouse(t, emu)
	if got := m.SetSleep(false, 0); got != ResultOK || emu.props[1][propertySleepEnabled] != 0 {
		t.Fatalf("SetSleep(off) = %d, switch %d", got, emu.props[1][propertySleepEnabled])
	}
	if got := m.SetSleep(true, 20); got != ResultOK || emu.props[1][propertySleepEnabled] != 1 || emu.props[1][propertySleepTimeout] != 20*60000 {
		t.Fatalf("SetSleep(on, 20) = %d, props %v", got, emu.props[1])
	}
}
