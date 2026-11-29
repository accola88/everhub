package sabrev3pro

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"encoding/json"
	"slices"
	"testing"
)

// wirelessMouse is the mouse behind an emulated receiver: its properties live at the radio address 1
func wirelessMouse(t *testing.T) (*Device, *bragiEmu) {
	t.Helper()
	dir := t.TempDir()
	keyStoreDir = func() string { return dir }
	emu := newEmu(true)
	driver, err := New(emu, ReceiverID)
	if err != nil {
		t.Fatal(err)
	}
	r := newReceiver("RX-TEST", driver, func(*common.Device) {})
	r.refresh()
	if r.Mouse == nil || !r.Mouse.Connected {
		t.Fatal("mouse behind the receiver not read")
	}
	emu.writes, emu.fileWrites = nil, nil // reading the buttons switched the operating mode
	return r.Mouse, emu
}

// propertyWrites are the writes of an operation without the operating mode switches
func propertyWrites(emu *bragiEmu) []propWrite {
	var out []propWrite
	for _, w := range emu.writes {
		if w.property != propertyOperatingMode {
			out = append(out, w)
		}
	}
	return out
}

// checkHostBracket: every write happened between "host controlled" and "self operated" at the mouse's address, and the
// mouse is back in self operated mode
func checkHostBracket(t *testing.T, emu *bragiEmu, address byte) {
	t.Helper()
	if len(emu.writes) < 2 {
		t.Fatalf("writes = %v, want a host mode bracket", emu.writes)
	}
	first, last := emu.writes[0], emu.writes[len(emu.writes)-1]
	if first != (propWrite{address, propertyOperatingMode, hostControlled}) || last != (propWrite{address, propertyOperatingMode, selfOperated}) {
		t.Fatalf("writes = %v, want host mode first and self operated last", emu.writes)
	}
	if emu.props[address][propertyOperatingMode] != selfOperated {
		t.Fatalf("operating mode left at %d", emu.props[address][propertyOperatingMode])
	}
}

// refused: the call answered want and nothing at all was written (not even the operating mode)
func refused(t *testing.T, emu *bragiEmu, what string, got, want uint8) {
	t.Helper()
	if got != want || len(emu.writes) != 0 {
		t.Fatalf("%s: result %d (want %d), writes %v", what, got, want, emu.writes)
	}
}

func TestSettingsAreReadWithoutWriting(t *testing.T) {
	d, emu := wiredMouse(t)
	d.loadSettings()
	s := d.Settings
	if s == nil {
		t.Fatal("settings not read")
	}
	if s.LiftHeight == nil || *s.LiftHeight != 3 || s.AngleSnapping == nil || *s.AngleSnapping || s.AngleSnappingAngle == nil || *s.AngleSnappingAngle != 45 ||
		s.SurfacePreset == nil || *s.SurfacePreset != 0 || s.MotionSync == nil || !*s.MotionSync || s.RippleControl == nil || *s.RippleControl ||
		s.Brightness == nil || *s.Brightness != 100 {
		t.Fatalf("settings = %+v", s)
	}
	if s.SleepEnabled != nil || s.SleepMinutes != nil {
		t.Fatalf("a mouse on the cable has no sleep settings: %v %v", s.SleepEnabled, s.SleepMinutes)
	}
	if len(s.DPIColors) != 6 || s.DPIColors[2] != (RGB{Red: 20, Green: 100, Blue: 200}) || s.DPIColors[sniperStage] != (RGB{Red: 50, Green: 100, Blue: 200}) {
		t.Fatalf("colours = %v", s.DPIColors)
	}
	if s.PureVector == nil || s.PureVector.Mask != 0b100 || !slices.Equal(s.PureVector.Stages, []int{2}) {
		t.Fatalf("PureVector = %+v", s.PureVector)
	}
	if !d.DPISniperEnabled || !d.FactoryResetExternal || d.LiftHeights[4] != "High" || d.SurfacePresets[5] != "MM200" || d.SettingRanges["sleepMinutes"].Max != 999 {
		t.Fatalf("fixed fields: sniper %v, external %v, %v %v %v", d.DPISniperEnabled, d.FactoryResetExternal, d.LiftHeights, d.SurfacePresets, d.SettingRanges)
	}
	if len(emu.writes) != 0 {
		t.Fatalf("reading wrote %v", emu.writes)
	}
}

func TestSettingsOfTheWirelessMouse(t *testing.T) {
	d, emu := wirelessMouse(t)
	if s := d.Settings; s == nil || s.SleepEnabled == nil || !*s.SleepEnabled || s.SleepMinutes == nil || *s.SleepMinutes != 10 {
		t.Fatalf("sleep settings = %+v", d.Settings)
	}
	emu.props[1][propertyPowerSaving] = 1 // power saving: the timeout lives in the other property (5 minutes)
	d.loadSettings()
	if *d.Settings.SleepMinutes != 5 {
		t.Fatalf("sleep minutes while power saving = %d", *d.Settings.SleepMinutes)
	}
	emu.props[1][propertySleepSaving] = 90000 // 1.5 minutes rounds to 2
	d.loadSettings()
	if *d.Settings.SleepMinutes != 2 {
		t.Fatalf("sleep minutes = %d", *d.Settings.SleepMinutes)
	}
	emu.props[1][propertySleepSaving] = 0 // never below the 1 minute of the page
	d.loadSettings()
	if *d.Settings.SleepMinutes != 1 {
		t.Fatalf("sleep minutes = %d", *d.Settings.SleepMinutes)
	}
	if len(emu.writes) != 0 {
		t.Fatalf("reading wrote %v", emu.writes)
	}
}

func TestSettingsTheMouseDoesNotReportStayNil(t *testing.T) {
	d, emu := wiredMouse(t)
	for _, p := range []uint16{propertyLiftHeight, propertyMotionSync, propertyPureVector, colorProperty(1), propertyBrightness} {
		delete(emu.props[0], p)
	}
	d.loadSettings()
	s := d.Settings
	if s == nil || s.LiftHeight != nil || s.MotionSync != nil || s.PureVector != nil || s.Brightness != nil || len(s.DPIColors) != 5 {
		t.Fatalf("settings = %+v", s)
	}
	if _, ok := s.DPIColors[1]; ok || s.RippleControl == nil {
		t.Fatalf("colours %v, ripple %v", s.DPIColors, s.RippleControl)
	}
	// the setters answer "unsupported" and leave every property alone
	if got := d.SetLiftHeight(4); got != ResultUnsupported {
		t.Fatalf("SetLiftHeight = %d", got)
	}
	if got := d.SetMotionSync(false); got != ResultUnsupported {
		t.Fatalf("SetMotionSync = %d", got)
	}
	if len(propertyWrites(emu)) != 0 {
		t.Fatalf("writes = %v", emu.writes)
	}
	checkHostBracket(t, emu, 0)
}

func TestSettingsReadFailureKeepsWhatWasShown(t *testing.T) {
	d, emu := wiredMouse(t)
	d.loadSettings()
	before := d.Settings
	emu.gone = true // transport failure: nothing answers
	d.loadSettings()
	if d.Settings != before {
		t.Fatal("a failed read replaced the settings")
	}
}

func TestSetLiftHeight(t *testing.T) {
	d, emu := wiredMouse(t)
	for _, level := range []int{-1, 0, 1, 5, 6} {
		refused(t, emu, "lift height", d.SetLiftHeight(level), ResultInvalid)
	}
	if got := d.SetLiftHeight(4); got != ResultOK {
		t.Fatalf("SetLiftHeight(4) = %d", got)
	}
	want := []propWrite{{0, propertyOperatingMode, hostControlled}, {0, propertyLiftHeight, 4}, {0, propertyOperatingMode, selfOperated}}
	if !slices.Equal(emu.writes, want) {
		t.Fatalf("writes = %v\nwant     %v", emu.writes, want)
	}
	if *d.Settings.LiftHeight != 4 {
		t.Fatalf("not read again: %d", *d.Settings.LiftHeight)
	}
	emu.writes = nil
	if got := d.SetLiftHeight(4); got != ResultOK || len(propertyWrites(emu)) != 0 {
		t.Fatalf("unchanged value written again: %d %v", got, emu.writes)
	}
}

func TestSetAngleSnapping(t *testing.T) {
	d, emu := wiredMouse(t)
	if got := d.SetAngleSnapping(true); got != ResultOK {
		t.Fatalf("SetAngleSnapping = %d", got)
	}
	if !slices.Equal(propertyWrites(emu), []propWrite{{0, propertyAngleSnapping, 1}}) || !*d.Settings.AngleSnapping {
		t.Fatalf("writes = %v", emu.writes)
	}
	checkHostBracket(t, emu, 0)
	emu.writes = nil
	for _, degrees := range []int{-1, 91, 360} {
		refused(t, emu, "angle", d.SetAngleSnappingAngle(degrees), ResultInvalid)
	}
	for _, degrees := range []int{0, 90, 30} {
		if got := d.SetAngleSnappingAngle(degrees); got != ResultOK || emu.props[0][propertyAngleDegrees] != uint32(degrees) || *d.Settings.AngleSnappingAngle != degrees {
			t.Fatalf("SetAngleSnappingAngle(%d) = %d, property %d", degrees, got, emu.props[0][propertyAngleDegrees])
		}
	}
	if emu.props[0][propertyAngleSnapping] != 1 {
		t.Fatal("angle changes touched the switch")
	}
}

func TestSetSurfacePreset(t *testing.T) {
	d, emu := wiredMouse(t)
	refused(t, emu, "preset", d.SetSurfacePreset(6), ResultInvalid)
	refused(t, emu, "preset", d.SetSurfacePreset(-1), ResultInvalid)

	// preset mode 0 (the mouse's own calibration): switched to the stored presets first
	if got := d.SetSurfacePreset(3); got != ResultOK {
		t.Fatalf("SetSurfacePreset = %d", got)
	}
	want := []propWrite{{0, propertyPresetMode, 1}, {0, propertySurfacePreset, 3}}
	if !slices.Equal(propertyWrites(emu), want) || *d.Settings.SurfacePreset != 3 {
		t.Fatalf("writes = %v\nwant     %v", emu.writes, want)
	}
	checkHostBracket(t, emu, 0)

	// already in preset mode: only the preset is written
	emu.writes = nil
	if got := d.SetSurfacePreset(5); got != ResultOK || !slices.Equal(propertyWrites(emu), []propWrite{{0, propertySurfacePreset, 5}}) {
		t.Fatalf("second change: %d %v", got, emu.writes)
	}

	// a mouse without presets keeps its preset mode
	delete(emu.props[0], propertySurfacePreset)
	emu.props[0][propertyPresetMode] = 0
	emu.writes = nil
	if got := d.SetSurfacePreset(2); got != ResultUnsupported || len(propertyWrites(emu)) != 0 || emu.props[0][propertyPresetMode] != 0 {
		t.Fatalf("no presets: %d %v", got, emu.writes)
	}

	// a mouse that does not report the preset mode just gets the preset
	emu.props[0][propertySurfacePreset] = 0
	delete(emu.props[0], propertyPresetMode)
	emu.writes = nil
	if got := d.SetSurfacePreset(4); got != ResultOK || !slices.Equal(propertyWrites(emu), []propWrite{{0, propertySurfacePreset, 4}}) {
		t.Fatalf("no preset mode: %d %v", got, emu.writes)
	}
}

func TestSetMotionSyncAndRippleControl(t *testing.T) {
	d, emu := wiredMouse(t)
	if got := d.SetMotionSync(false); got != ResultOK || emu.props[0][propertyMotionSync] != 0 || *d.Settings.MotionSync {
		t.Fatalf("SetMotionSync = %d, property %d", got, emu.props[0][propertyMotionSync])
	}
	if got := d.SetRippleControl(true); got != ResultOK || emu.props[0][propertyRippleControl] != 1 || !*d.Settings.RippleControl {
		t.Fatalf("SetRippleControl = %d, property %d", got, emu.props[0][propertyRippleControl])
	}
	if want := []propWrite{{0, propertyMotionSync, 0}, {0, propertyRippleControl, 1}}; !slices.Equal(propertyWrites(emu), want) {
		t.Fatalf("writes = %v", emu.writes)
	}
}

func TestSetSleep(t *testing.T) {
	d, emu := wirelessMouse(t)
	for _, minutes := range []int{0, -5, 1000} {
		refused(t, emu, "sleep", d.SetSleep(true, minutes), ResultInvalid)
	}

	// on: the switch and the timeout in ms (property 14: power saving is off)
	emu.props[1][propertySleepEnabled] = 0
	if got := d.SetSleep(true, 30); got != ResultOK {
		t.Fatalf("SetSleep = %d", got)
	}
	want := []propWrite{{1, propertySleepEnabled, 1}, {1, propertySleepTimeout, 30 * 60000}}
	if !slices.Equal(propertyWrites(emu), want) {
		t.Fatalf("writes = %v\nwant     %v", emu.writes, want)
	}
	checkHostBracket(t, emu, 1)
	if !*d.Settings.SleepEnabled || *d.Settings.SleepMinutes != 30 {
		t.Fatalf("not read again: %v %v", *d.Settings.SleepEnabled, *d.Settings.SleepMinutes)
	}

	// power saving on and wireless: property 55 instead of 14
	emu.props[1][propertyPowerSaving] = 1
	emu.writes = nil
	if got := d.SetSleep(true, 999); got != ResultOK {
		t.Fatalf("SetSleep = %d", got)
	}
	if want := []propWrite{{1, propertySleepSaving, 999 * 60000}}; !slices.Equal(propertyWrites(emu), want) || emu.props[1][propertySleepTimeout] != 30*60000 {
		t.Fatalf("writes = %v", emu.writes)
	}

	// off: the timeout is not written, whatever minutes say
	emu.writes = nil
	if got := d.SetSleep(false, 0); got != ResultOK {
		t.Fatalf("SetSleep(off) = %d", got)
	}
	if want := []propWrite{{1, propertySleepEnabled, 0}}; !slices.Equal(propertyWrites(emu), want) || *d.Settings.SleepEnabled {
		t.Fatalf("writes = %v", emu.writes)
	}

	// the receiver's own properties stay as they are
	for _, w := range emu.writes {
		if w.address != 1 {
			t.Fatalf("write at address %d: %v", w.address, w)
		}
	}
}

func TestSleepIsWirelessOnly(t *testing.T) {
	d, emu := wiredMouse(t)
	refused(t, emu, "sleep on the cable", d.SetSleep(true, 10), ResultUnsupported)
	refused(t, emu, "sleep on the cable", d.SetSleep(false, 0), ResultUnsupported)
}

func TestSetBrightness(t *testing.T) {
	d, emu := wiredMouse(t)
	refused(t, emu, "brightness", d.SetBrightness(-1), ResultInvalid)
	refused(t, emu, "brightness", d.SetBrightness(101), ResultInvalid)
	for percent, want := range map[int]uint32{0: 0, 4: 0, 5: 100, 55: 600, 60: 600, 94: 900, 95: 1000, 100: 1000} {
		if got := d.SetBrightness(percent); got != ResultOK || emu.props[0][propertyBrightness] != want {
			t.Fatalf("SetBrightness(%d) = %d, property %d, want %d", percent, got, emu.props[0][propertyBrightness], want)
		}
		if shown := *d.Settings.Brightness; shown != int(want)/10 {
			t.Fatalf("SetBrightness(%d): shown %d, want %d", percent, shown, want/10)
		}
	}
	checkHostBracket(t, emu, 0)
}

func TestSetDPIStageEnabled(t *testing.T) {
	d, emu := wiredMouse(t) // stages 0, 1, 2, 4 and the sniper enabled, active stage 1
	const sniper = uint32(1) << 31
	for _, stage := range []int{-1, 6} {
		refused(t, emu, "stage", d.SetDPIStageEnabled(stage, false), ResultInvalid)
	}

	// disabling the active stage first moves the active stage to the next enabled one
	if got := d.SetDPIStageEnabled(1, false); got != ResultOK {
		t.Fatalf("disable stage 1 = %d", got)
	}
	want := []propWrite{{0, propertyActiveDPI, 2}, {0, propertyDPIEnabled, 0b10101 | sniper}}
	if !slices.Equal(propertyWrites(emu), want) {
		t.Fatalf("writes = %v\nwant     %v", emu.writes, want)
	}
	checkHostBracket(t, emu, 0)
	if d.ActiveDPI != 2 || !slices.Equal(d.DPIStages, []int{0, 2, 4}) || d.DeviceProfile.Profile != 2 {
		t.Fatalf("not read again: active %d stages %v", d.ActiveDPI, d.DPIStages)
	}

	// the active stage 4 wraps around to stage 0
	if got := d.UpdateActiveDPI(4); got != 1 {
		t.Fatalf("UpdateActiveDPI = %d", got)
	}
	emu.writes = nil
	if got := d.SetDPIStageEnabled(4, false); got != ResultOK {
		t.Fatalf("disable stage 4 = %d", got)
	}
	if want := []propWrite{{0, propertyActiveDPI, 0}, {0, propertyDPIEnabled, 0b00101 | sniper}}; !slices.Equal(propertyWrites(emu), want) {
		t.Fatalf("writes = %v\nwant     %v", emu.writes, want)
	}

	// a stage that is not active leaves the active stage alone; enabling a stage sets its bit
	emu.writes = nil
	if got := d.SetDPIStageEnabled(2, false); got != ResultOK || !slices.Equal(propertyWrites(emu), []propWrite{{0, propertyDPIEnabled, 0b00001 | sniper}}) {
		t.Fatalf("disable stage 2: %d %v", got, emu.writes)
	}
	emu.writes = nil
	if got := d.SetDPIStageEnabled(3, true); got != ResultOK || !slices.Equal(propertyWrites(emu), []propWrite{{0, propertyDPIEnabled, 0b01001 | sniper}}) {
		t.Fatalf("enable stage 3: %d %v", got, emu.writes)
	}

	// the sniper stage is bit 31
	emu.writes = nil
	if got := d.SetDPIStageEnabled(sniperStage, false); got != ResultOK || !slices.Equal(propertyWrites(emu), []propWrite{{0, propertyDPIEnabled, 0b01001}}) || d.DPISniperEnabled {
		t.Fatalf("disable sniper: %d %v", got, emu.writes)
	}
	if got := d.SetDPIStageEnabled(sniperStage, true); got != ResultOK || emu.props[0][propertyDPIEnabled] != 0b01001|sniper || !d.DPISniperEnabled {
		t.Fatalf("enable sniper: %d, mask %#x", got, emu.props[0][propertyDPIEnabled])
	}
}

func TestOneRegularStageStaysEnabled(t *testing.T) {
	d, emu := wiredMouse(t)
	emu.props[0][propertyDPIEnabled] = 0b00100 | 1<<31 // only stage 2 (and the sniper)
	emu.props[0][propertyActiveDPI] = 2
	d.refresh()
	if got := d.SetDPIStageEnabled(2, false); got != ResultNoRegularStage {
		t.Fatalf("disabling the last stage = %d", got)
	}
	if len(propertyWrites(emu)) != 0 || emu.props[0][propertyDPIEnabled] != 0b00100|1<<31 {
		t.Fatalf("writes = %v", emu.writes)
	}
	checkHostBracket(t, emu, 0)
	// the sniper does not count as a regular stage
	emu.writes = nil
	if got := d.SetDPIStageEnabled(sniperStage, false); got != ResultOK {
		t.Fatalf("disabling the sniper = %d", got)
	}
	if got := d.SetDPIStageEnabled(2, false); got != ResultNoRegularStage {
		t.Fatalf("disabling the last stage without sniper = %d", got)
	}
	if emu.props[0][propertyDPIEnabled] != 0b00100 {
		t.Fatalf("mask = %#x", emu.props[0][propertyDPIEnabled])
	}
}

func TestEnableMaskOfZeroMeansEverythingEnabled(t *testing.T) {
	d, emu := wiredMouse(t)
	emu.props[0][propertyDPIEnabled] = 0
	d.refresh()
	if got := d.SetDPIStageEnabled(3, true); got != ResultOK || emu.props[0][propertyDPIEnabled] != defaultDPIMask {
		t.Fatalf("enable stage 3 on a zero mask = %d, mask %#x", got, emu.props[0][propertyDPIEnabled])
	}
	emu.props[0][propertyDPIEnabled] = 0
	emu.props[0][propertyActiveDPI] = 0
	if got := d.SetDPIStageEnabled(0, false); got != ResultOK || emu.props[0][propertyDPIEnabled] != defaultDPIMask&^1 || emu.props[0][propertyActiveDPI] != 1 {
		t.Fatalf("disable stage 0 on a zero mask = %d, mask %#x, active %d", got, emu.props[0][propertyDPIEnabled], emu.props[0][propertyActiveDPI])
	}
}

func TestSetDPIColor(t *testing.T) {
	d, emu := wiredMouse(t)
	refused(t, emu, "stage", d.SetDPIColor(6, 1, 2, 3), ResultInvalid)
	refused(t, emu, "stage", d.SetDPIColor(-1, 1, 2, 3), ResultInvalid)
	for _, c := range [][3]int{{256, 0, 0}, {0, -1, 0}, {0, 0, 300}} {
		refused(t, emu, "colour", d.SetDPIColor(0, c[0], c[1], c[2]), ResultInvalid)
	}
	// 4 bytes in the property: B, G, R, 0
	if got := d.SetDPIColor(0, 255, 128, 1); got != ResultOK {
		t.Fatalf("SetDPIColor = %d", got)
	}
	if want := []propWrite{{0, 47, 0x00ff8001}}; !slices.Equal(propertyWrites(emu), want) {
		t.Fatalf("writes = %v\nwant     %v", emu.writes, want)
	}
	if bytes := []byte{byte(emu.props[0][47]), byte(emu.props[0][47] >> 8), byte(emu.props[0][47] >> 16), byte(emu.props[0][47] >> 24)}; !slices.Equal(bytes, []byte{1, 128, 255, 0}) {
		t.Fatalf("bytes % x", bytes)
	}
	if d.Settings.DPIColors[0] != (RGB{Red: 255, Green: 128, Blue: 1}) {
		t.Fatalf("not read again: %v", d.Settings.DPIColors[0])
	}
	checkHostBracket(t, emu, 0)
	// stage 4 is property 51, the sniper stage 52
	emu.writes = nil
	d.SetDPIColor(4, 1, 2, 3)
	d.SetDPIColor(sniperStage, 4, 5, 6)
	if want := []propWrite{{0, 51, 0x00010203}, {0, 52, 0x00040506}}; !slices.Equal(propertyWrites(emu), want) {
		t.Fatalf("writes = %v", emu.writes)
	}
}

func TestResetDPIDefaults(t *testing.T) {
	d, emu := wiredMouse(t)
	mask := emu.props[0][propertyDPIEnabled]
	if got := d.ResetDPIDefaults(); got != ResultOK {
		t.Fatalf("ResetDPIDefaults = %d", got)
	}
	checkHostBracket(t, emu, 0)
	props := emu.props[0]
	for stage, dpi := range []uint32{400, 800, 1200, 1600, 2000, 400} {
		if props[propertyFirstDPI+uint16(stage)] != dpi {
			t.Fatalf("stage %d = %d DPI, want %d", stage, props[propertyFirstDPI+uint16(stage)], dpi)
		}
	}
	if props[propertyActiveDPI] != 2 || props[propertyDPIEnabled] != mask {
		t.Fatalf("active %d, enabled stages %#x (want unchanged %#x)", props[propertyActiveDPI], props[propertyDPIEnabled], mask)
	}
	if d.ActiveDPI != 2 || d.DeviceProfile.Profiles[4].Value != 2000 || d.DeviceProfile.Profiles[sniperStage].Value != 400 {
		t.Fatalf("not read again: %+v", d.DeviceProfile)
	}
	// only DPI values and the active stage were written: no colours, no enabled stages, no polling rate, no files
	for _, w := range propertyWrites(emu) {
		dpi := w.property >= propertyFirstDPI && w.property <= propertyFirstDPI+sniperStage
		if !dpi && w.property != propertyActiveDPI {
			t.Fatalf("unexpected write %v", w)
		}
	}
	if len(emu.fileWrites) != 0 {
		t.Fatalf("files written: %v", emu.fileWrites)
	}
	// a second reset has nothing left to write
	emu.writes = nil
	if got := d.ResetDPIDefaults(); got != ResultOK || len(propertyWrites(emu)) != 0 {
		t.Fatalf("second reset: %d %v", got, emu.writes)
	}
}

func TestResetDPIDefaultsWithoutStageColours(t *testing.T) {
	d, emu := wiredMouse(t)
	for stage := 0; stage <= sniperStage; stage++ {
		delete(emu.props[0], colorProperty(stage))
	}
	if got := d.ResetDPIDefaults(); got != ResultOK || emu.props[0][propertyFirstDPI+2] != 1200 {
		t.Fatalf("ResetDPIDefaults = %d", got)
	}
	for _, w := range propertyWrites(emu) {
		if w.property >= propertyFirstColor && w.property <= propertySniperColor {
			t.Fatalf("colour written to a mouse without colours: %v", w)
		}
	}
}

// a write the mouse does not keep: failed, and the mouse is back in self operated mode
func TestFailedSettingWriteRestoresTheOperatingMode(t *testing.T) {
	d, emu := wiredMouse(t)
	emu.stuck = map[uint16]bool{propertyLiftHeight: true}
	if got := d.SetLiftHeight(4); got != ResultFailed {
		t.Fatalf("SetLiftHeight = %d, want failed", got)
	}
	checkHostBracket(t, emu, 0)
	if *d.Settings.LiftHeight != 3 {
		t.Fatalf("shown %d, the mouse still has 3", *d.Settings.LiftHeight)
	}
}

func TestSettingsOfTheWirelessMouseGoThroughTheReceiver(t *testing.T) {
	d, emu := wirelessMouse(t)
	for name, got := range map[string]uint8{
		"lift": d.SetLiftHeight(2), "snapping": d.SetAngleSnapping(true), "angle": d.SetAngleSnappingAngle(10), "surface": d.SetSurfacePreset(1),
		"motion": d.SetMotionSync(false), "ripple": d.SetRippleControl(true), "brightness": d.SetBrightness(50), "colour": d.SetDPIColor(0, 1, 2, 3),
		"stage": d.SetDPIStageEnabled(0, false), "reset": d.ResetDPIDefaults(),
	} {
		if got != ResultOK {
			t.Errorf("%s = %d", name, got)
		}
	}
	for _, w := range emu.writes {
		if w.address != 1 {
			t.Errorf("write at address %d (the receiver): %v", w.address, w)
		}
	}
	if emu.props[1][propertyLiftHeight] != 2 || emu.props[1][propertyOperatingMode] != selfOperated || emu.props[0][propertyOperatingMode] != selfOperated {
		t.Fatalf("mouse props %v", emu.props[1])
	}
}

func TestDeviceJSONCarriesTheSettings(t *testing.T) {
	d, _ := wiredMouse(t)
	d.loadSettings()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	settings, _ := out["Settings"].(map[string]any)
	if settings["LiftHeight"] != float64(3) || settings["SleepEnabled"] != nil || settings["AngleSnapping"] != false {
		t.Fatalf("Settings = %v", settings)
	}
	if colors, _ := settings["DPIColors"].(map[string]any); len(colors) != 6 {
		t.Fatalf("DPIColors = %v", settings["DPIColors"])
	}
	if pv, _ := settings["PureVector"].(map[string]any); pv["Mask"] != float64(4) {
		t.Fatalf("PureVector = %v", settings["PureVector"])
	}
	for _, key := range []string{"LiftHeights", "SurfacePresets", "SettingRanges", "DPISniperEnabled", "FactoryResetExternal"} {
		if _, ok := out[key]; !ok {
			t.Errorf("%s missing from the JSON", key)
		}
	}
	if out["FactoryResetExternal"] != true {
		t.Fatalf("FactoryResetExternal = %v", out["FactoryResetExternal"])
	}
}

// the monitor reads the settings again now and then (an outside change shows up), and a write reads them at once
func TestSettingsAreReadAgainByTheMonitor(t *testing.T) {
	d, emu := wiredMouse(t)
	d.loadSettings()
	d.settingsTick = 0
	emu.props[0][propertyLiftHeight] = 4 // changed by another tool
	for i := 0; i < settingsEvery-1; i++ {
		d.refresh()
	}
	if *d.Settings.LiftHeight != 3 {
		t.Fatal("settings read on every refresh")
	}
	d.refresh()
	if *d.Settings.LiftHeight != 4 {
		t.Fatalf("settings not read again after %d refreshes", settingsEvery)
	}
}

// a reset with stage 3 switched off makes the first enabled stage active instead of a disabled one
func TestResetDPIDefaultsKeepsTheActiveStageEnabled(t *testing.T) {
	d, emu := wiredMouse(t)
	emu.props[0][propertyDPIEnabled] = sniperBit | 0b11010 // stages 2, 4 and 5 on, stage 3 off
	if got := d.ResetDPIDefaults(); got != ResultOK {
		t.Fatalf("ResetDPIDefaults = %d", got)
	}
	if active := emu.props[0][propertyActiveDPI]; active != 1 {
		t.Fatalf("active stage index %d, want 1 (the first enabled one)", active)
	}
	if emu.props[0][propertyDPIEnabled] != sniperBit|0b11010 {
		t.Fatalf("enabled stages changed: %#x", emu.props[0][propertyDPIEnabled])
	}
}
