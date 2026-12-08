package sabrev3pro

// License: GPL-3.0 or later
//
// OpenLinkHub integration, stage 4: the mouse's device settings and the options of the DPI stages. Every setting is one
// property of the mouse (ids below). Reading needs no host mode (ReadSettings, like ReadInfo); every write goes through
// Driver.configure: host mode, write, read back, and back to self operated mode. Which properties a mouse reports
// differs by firmware: a setting the mouse does not report stays nil in Settings and its setter answers ResultUnsupported.
//
// Exported methods of Device (all return one of the Result codes):
//
//	SetLiftHeight(level)            2 low, 3 medium, 4 high
//	SetAngleSnapping(enabled)       on / off
//	SetAngleSnappingAngle(degrees)  0 to 90
//	SetSurfacePreset(preset)        0 to 5, see SurfacePresets
//	SetMotionSync(enabled)
//	SetRippleControl(enabled)
//	SetSleep(enabled, minutes)      wireless only, 1 to 999 minutes
//	SetBrightness(percent)          0 to 100 in steps of 10; whether the mouse has anything to dim is not verified
//	SetDPIStageEnabled(stage, on)   stages 0 to 4 and 5 = sniper; at least one regular stage stays enabled
//	SetDPIColor(stage, r, g, b)     stages 0 to 4 and 5 = sniper; whether the mouse shows it is not verified
//	ResetDPIDefaults()              the default DPI stages (plain DPI writes, no factory reset)
//
// Factory reset and firmware updates are deliberately not part of this driver (FactoryResetExternal is always true).

import (
	"OpenLinkHub/src/logger"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// property ids (bragi.go and driver.go hold the ones read and written before)
const (
	propertyBrightness    = 2   // u16, percent x 10
	propertyLiftHeight    = 6   // 2 low, 3 medium, 4 high
	propertyAngleSnapping = 7   // 0 / 1
	propertyAngleDegrees  = 8   // 0 to 90
	propertyPowerSaving   = 11  // 0 / 1, decides which sleep timeout property is used
	propertySleepEnabled  = 13  // 0 / 1
	propertySleepTimeout  = 14  // u32 ms
	propertyFirstColor    = 47  // colour of DPI stage 0, stages 0 to 4 are 47 to 51: bytes B, G, R, 0
	propertySniperColor   = 52  // colour of the sniper stage
	propertySleepSaving   = 55  // u32 ms, the sleep timeout while power saving is on (wireless)
	propertyPresetMode    = 59  // 0 = calibrated surface, 1 = stored preset
	propertySurfacePreset = 60  // 0 to 5
	propertyMotionSync    = 275 // 0 / 1
	propertyRippleControl = 276 // 0 / 1
	propertyPureVector    = 298 // read only: bit mask of the DPI stages that are calibrated (bits 0 to 4)

	sniperBit        = uint32(1) << 31 // bit of the sniper stage in the DPI enable mask (bits 0 to 4 are the regular stages)
	regularStageBits = uint32(1)<<sniperStage - 1
	defaultDPIMask   = sniperBit | regularStageBits // an enable mask of 0 means "everything enabled"
	defaultActiveDPI = 2                            // stage index after a reset to the defaults

	minSleepMinutes = 1
	maxSleepMinutes = 999
	maxAngleDegrees = 90
)

// Result codes of the setting and assignment methods
const (
	ResultOK             uint8 = iota + 1 // done
	ResultFailed                          // failed (see the log)
	ResultNoLeftClick                     // refused: no button would give a left click any more
	ResultNoRegularStage                  // refused: at least one regular DPI stage must stay enabled
	ResultUnsupported                     // the mouse does not report this setting (or: not for this connection)
	ResultInvalid                         // refused: value out of range or not storable
	ResultInvalidText                     // refused: text empty, longer than 900 characters or not printable ASCII
)

var (
	errUnsupported = errors.New("setting not supported by this mouse")
	errNoStage     = errors.New("at least one regular DPI stage must stay enabled")
)

// lift heights and surface presets the mouse takes (names as the pages show them)
var (
	liftHeights    = map[int]string{2: "Low", 3: "Medium", 4: "High"}
	surfacePresets = map[int]string{0: "Default", 1: "MM Glass", 2: "MM PRO", 3: "MM", 4: "MM350 PRO", 5: "MM200"}
)

// default DPI values of the five stages and the sniper (DPI reset)
var (
	defaultDPI = [sniperStage + 1]uint32{400, 800, 1200, 1600, 2000, 400}
)

// copies: the maps are part of the JSON of the device
func liftHeightNames() map[int]string {
	out := make(map[int]string, len(liftHeights))
	for k, v := range liftHeights {
		out[k] = v
	}
	return out
}

func surfacePresetNames() map[int]string {
	out := make(map[int]string, len(surfacePresets))
	for k, v := range surfacePresets {
		out[k] = v
	}
	return out
}

// SettingRange is the limit of a numeric setting
type SettingRange struct {
	Min  int
	Max  int
	Step int
}

func settingRanges() map[string]SettingRange {
	return map[string]SettingRange{
		"angleSnappingAngle": {0, maxAngleDegrees, 1},
		"sleepMinutes":       {minSleepMinutes, maxSleepMinutes, 1},
		"brightness":         {0, 100, 10},
		"textLength":         {1, maxTextLength, 1},
		"dpiColor":           {0, 255, 1},
	}
}

// RGB is a colour of a DPI stage
type RGB struct {
	Red   int
	Green int
	Blue  int
}

// PureVector says which DPI stages carry a calibration (property 298, read only)
type PureVector struct {
	Mask   uint32
	Stages []int
}

// Settings is what the mouse reports besides DPI values, polling rate and buttons. A value the mouse does not report is
// nil (null in the JSON). A new value is built on every read and swapped in whole: the JSON of the device is
// marshalled without a lock.
type Settings struct {
	LiftHeight         *int        // 2 low, 3 medium, 4 high
	AngleSnapping      *bool       // on / off
	AngleSnappingAngle *int        // degrees, 0 to 90
	SurfacePreset      *int        // 0 to 5, see SurfacePresets
	MotionSync         *bool       // on / off
	RippleControl      *bool       // on / off
	SleepEnabled       *bool       // wireless only
	SleepMinutes       *int        // wireless only, 1 to 999
	Brightness         *int        // percent, steps of 10
	DPIColors          map[int]RGB // colour of the DPI stages, 0 to 4 and 5 = sniper (only those the mouse reports)
	PureVector         *PureVector // calibrated DPI stages; nil when the mouse does not report it
}

// isReplyStatus tells a property the mouse answered with an error status (not supported) from a transport failure
func isReplyStatus(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Bragi reply flags")
}

// colorProperty is the property that holds the colour of a DPI stage (0 to 4, 5 = sniper)
func colorProperty(stage int) uint16 {
	if stage == sniperStage {
		return propertySniperColor
	}
	return propertyFirstColor + uint16(stage)
}

// packColor is the 4 bytes of a colour property: B, G, R, 0
func packColor(c RGB) uint32 { return uint32(c.Blue) | uint32(c.Green)<<8 | uint32(c.Red)<<16 }

func unpackColor(v uint32) RGB {
	return RGB{Red: int(v >> 16 & 0xff), Green: int(v >> 8 & 0xff), Blue: int(v & 0xff)}
}

// propReader reads optional properties: a status reply means "not reported", a transport failure ends the reading
type propReader struct {
	driver  *Driver
	address byte
	session byte
	fatal   error
}

func (r *propReader) get(property uint16) (uint32, bool) {
	if r.fatal != nil {
		return 0, false
	}
	value, err := readProperty(r.driver.transport, r.address, r.session, property)
	if err != nil {
		if !isReplyStatus(err) {
			r.fatal = err
		}
		return 0, false
	}
	return binary.LittleEndian.Uint32(value), true
}

// ReadSettings reads the device settings of the mouse (behind a receiver through the radio address). Read only: no
// host mode. wireless selects the sleep settings, which exist for the radio connection only.
func (d *Driver) ReadSettings(wireless bool) (*Settings, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.transport == nil {
		return nil, errors.New("SABRE driver is closed or disconnected")
	}
	var address byte
	if d.productID == ReceiverID {
		err := withSession(d.transport, 0, func(session byte) (err error) {
			address, err = radioAddress(d.transport, session)
			return err
		})
		if err != nil {
			return nil, err
		}
		if address == 0 {
			return nil, errors.New("no SABRE mouse connected to the receiver")
		}
	}
	var out *Settings
	err := withSession(d.transport, address, func(session byte) error {
		r := &propReader{driver: d, address: address, session: session}
		out = r.settings(wireless)
		return r.fatal
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *propReader) settings(wireless bool) *Settings {
	s := &Settings{DPIColors: map[int]RGB{}}
	number := func(property uint16, set func(int)) {
		if v, ok := r.get(property); ok {
			set(int(v))
		}
	}
	flag := func(property uint16, set func(bool)) {
		if v, ok := r.get(property); ok {
			set(v != 0)
		}
	}
	number(propertyLiftHeight, func(v int) { s.LiftHeight = &v })
	flag(propertyAngleSnapping, func(v bool) { s.AngleSnapping = &v })
	number(propertyAngleDegrees, func(v int) { s.AngleSnappingAngle = &v })
	number(propertySurfacePreset, func(v int) { s.SurfacePreset = &v })
	flag(propertyMotionSync, func(v bool) { s.MotionSync = &v })
	flag(propertyRippleControl, func(v bool) { s.RippleControl = &v })
	number(propertyBrightness, func(v int) { v = min(v/10, 100); s.Brightness = &v })
	if wireless {
		flag(propertySleepEnabled, func(v bool) { s.SleepEnabled = &v })
		timeout := uint16(propertySleepTimeout)
		if saving, ok := r.get(propertyPowerSaving); ok && saving != 0 {
			timeout = propertySleepSaving
		}
		number(timeout, func(ms int) { v := min(max((ms+30000)/60000, minSleepMinutes), maxSleepMinutes); s.SleepMinutes = &v })
	}
	for stage := 0; stage <= sniperStage; stage++ {
		if v, ok := r.get(colorProperty(stage)); ok {
			s.DPIColors[stage] = unpackColor(v)
		}
	}
	if v, ok := r.get(propertyPureVector); ok {
		pv := &PureVector{Mask: v, Stages: []int{}}
		for stage := 0; stage < sniperStage; stage++ {
			if v&(1<<stage) != 0 {
				pv.Stages = append(pv.Stages, stage)
			}
		}
		s.PureVector = pv
	}
	return s
}

// loadSettings reads the settings from the mouse and replaces what the pages show. The monitor does this every
// settingsEvery ticks (olh_poll.go); a read here, whoever asked for it, starts that clock again.
func (d *Device) loadSettings() {
	if d.driver == nil {
		return
	}
	settings, err := d.driver.ReadSettings(!d.Wired)
	if err != nil {
		d.logSettingsFailed(err)
		d.mutex.Lock()
		d.settingsTick = settingsEvery - settingsRetry // not again on every tick: try again in a minute
		d.mutex.Unlock()
		return
	}
	if d.settingsErrors.recovered() {
		logEvent("info", logger.Fields{"serial": d.Serial}, "SABRE v3 PRO: settings readable again")
	}
	d.mutex.Lock()
	d.Settings = settings
	d.settingsTick = 0
	d.mutex.Unlock()
}

// settingWriter is what a setting change runs with, inside host mode
type settingWriter struct {
	driver  *Driver
	address byte
	session byte
}

// get reads a property; a status reply means the mouse does not have it (errUnsupported)
func (w *settingWriter) get(property uint16) (uint32, error) {
	value, err := readProperty(w.driver.transport, w.address, w.session, property)
	if err != nil {
		if isReplyStatus(err) {
			return 0, fmt.Errorf("%w: property %d", errUnsupported, property)
		}
		return 0, err
	}
	return binary.LittleEndian.Uint32(value), nil
}

// set writes a property when it differs and reads it back
func (w *settingWriter) set(property uint16, value uint32) error {
	current, err := w.get(property)
	if err != nil {
		return err
	}
	if current == value {
		return nil
	}
	if err := w.driver.writeProperty(w.address, w.session, property, value); err != nil {
		return err
	}
	return w.driver.verifyProperty(w.address, w.session, property, value)
}

func boolValue(on bool) uint32 {
	if on {
		return 1
	}
	return 0
}

// change runs a setting change in host mode and reads the settings again. dpi: the change touches DPI stages, so the
// DPI values are read again as well.
func (d *Device) change(what string, fields logger.Fields, dpi bool, run func(w *settingWriter) error) uint8 {
	d.mutex.Lock()
	connected := d.Connected
	d.mutex.Unlock()
	if !connected || d.driver == nil {
		return ResultFailed
	}
	fields["serial"] = d.Serial
	err := d.driver.configure(true, func(address, session byte) error {
		return run(&settingWriter{driver: d.driver, address: address, session: session})
	})
	result := ResultOK
	switch {
	case err == nil:
	case errors.Is(err, errUnsupported):
		result = ResultUnsupported
		fields["error"] = err
		logEvent("warn", fields, "SABRE v3 PRO: "+what+" not supported by this mouse")
	case errors.Is(err, errNoStage):
		result = ResultNoRegularStage
		logEvent("warn", fields, "SABRE v3 PRO: "+what+" refused, one regular stage must stay enabled")
	default:
		result = ResultFailed
		fields["error"] = err
		logEvent("error", fields, "SABRE v3 PRO: unable to change "+what)
	}
	d.loadSettings()
	if dpi {
		d.refreshNow()
	}
	return result
}

func (d *Device) refuse(what string, value any) uint8 {
	logEvent("warn", logger.Fields{"serial": d.Serial, "value": value}, "SABRE v3 PRO: "+what+" refused")
	return ResultInvalid
}

// SetLiftHeight sets the lift-off height: 2 low, 3 medium, 4 high
func (d *Device) SetLiftHeight(level int) uint8 {
	if _, ok := liftHeights[level]; !ok {
		return d.refuse("lift height", level)
	}
	return d.change("the lift height", logger.Fields{"level": level}, false, func(w *settingWriter) error {
		return w.set(propertyLiftHeight, uint32(level))
	})
}

// SetAngleSnapping switches angle snapping on or off
func (d *Device) SetAngleSnapping(enabled bool) uint8 {
	return d.change("angle snapping", logger.Fields{"enabled": enabled}, false, func(w *settingWriter) error {
		return w.set(propertyAngleSnapping, boolValue(enabled))
	})
}

// SetAngleSnappingAngle sets the snapping angle, 0 to 90 degrees
func (d *Device) SetAngleSnappingAngle(degrees int) uint8 {
	if degrees < 0 || degrees > maxAngleDegrees {
		return d.refuse("angle snapping angle", degrees)
	}
	return d.change("the angle snapping angle", logger.Fields{"degrees": degrees}, false, func(w *settingWriter) error {
		return w.set(propertyAngleDegrees, uint32(degrees))
	})
}

// SetSurfacePreset selects a surface preset (0 default, 1 MM Glass, 2 MM PRO, 3 MM, 4 MM350 PRO, 5 MM200). A mouse that
// uses its own surface calibration (preset mode 0) is switched to the stored presets first.
func (d *Device) SetSurfacePreset(preset int) uint8 {
	if _, ok := surfacePresets[preset]; !ok {
		return d.refuse("surface preset", preset)
	}
	return d.change("the surface preset", logger.Fields{"preset": preset}, false, func(w *settingWriter) error {
		if _, err := w.get(propertySurfacePreset); err != nil {
			return err // before the mode is touched: a mouse without presets stays as it is
		}
		if mode, err := w.get(propertyPresetMode); err == nil && mode == 0 {
			if err := w.set(propertyPresetMode, 1); err != nil {
				return err
			}
		} else if err != nil && !errors.Is(err, errUnsupported) {
			return err
		}
		return w.set(propertySurfacePreset, uint32(preset))
	})
}

// SetMotionSync switches motion sync on or off
func (d *Device) SetMotionSync(enabled bool) uint8 {
	return d.change("motion sync", logger.Fields{"enabled": enabled}, false, func(w *settingWriter) error {
		return w.set(propertyMotionSync, boolValue(enabled))
	})
}

// SetRippleControl switches ripple control on or off
func (d *Device) SetRippleControl(enabled bool) uint8 {
	return d.change("ripple control", logger.Fields{"enabled": enabled}, false, func(w *settingWriter) error {
		return w.set(propertyRippleControl, boolValue(enabled))
	})
}

// SetSleep switches the sleep mode on or off and, when it is on, sets the time until the mouse sleeps (1 to 999
// minutes; ignored when off). Wireless only. While power saving is on (property 11) the mouse keeps the timeout in
// another property (55), which is the one written then. A mouse that has the timeout but no switch (property 13) still
// takes the time; it cannot be switched off then.
func (d *Device) SetSleep(enabled bool, minutes int) uint8 {
	if d.Wired {
		return ResultUnsupported
	}
	if enabled && (minutes < minSleepMinutes || minutes > maxSleepMinutes) {
		return d.refuse("sleep time", minutes)
	}
	return d.change("the sleep mode", logger.Fields{"enabled": enabled, "minutes": minutes}, false, func(w *settingWriter) error {
		if err := w.set(propertySleepEnabled, boolValue(enabled)); err != nil && (!enabled || !errors.Is(err, errUnsupported)) {
			return err
		}
		if !enabled {
			return nil // the timeout is written only while sleep is on
		}
		timeout := uint16(propertySleepTimeout)
		if saving, err := w.get(propertyPowerSaving); err == nil && saving != 0 {
			timeout = propertySleepSaving
		} else if err != nil && !errors.Is(err, errUnsupported) {
			return err
		}
		return w.set(timeout, uint32(minutes)*60000)
	})
}

// SetBrightness sets the brightness in percent, rounded to steps of 10 (the property holds percent x 10). To verify on
// hardware: whether this mouse has any light that it dims.
func (d *Device) SetBrightness(percent int) uint8 {
	if percent < 0 || percent > 100 {
		return d.refuse("brightness", percent)
	}
	return d.change("the brightness", logger.Fields{"percent": percent}, false, func(w *settingWriter) error {
		return w.set(propertyBrightness, uint32((percent+5)/10*100))
	})
}

// stageBit is the bit of a DPI stage in the enable mask: 0 to 4 regular, 5 = sniper
func stageBit(stage int) uint32 {
	if stage == sniperStage {
		return sniperBit
	}
	return 1 << stage
}

// nextEnabledStage is the first enabled regular stage after from (wrapping around), -1 when none is enabled
func nextEnabledStage(mask uint32, from int) int {
	for i := 1; i <= sniperStage; i++ {
		if stage := (from + i) % sniperStage; mask&(1<<stage) != 0 {
			return stage
		}
	}
	return -1
}

// SetDPIStageEnabled enables or disables a DPI stage (0 to 4 regular, 5 = sniper). At least one regular stage stays
// enabled (ResultNoRegularStage otherwise); disabling the active stage first moves the active stage to the next enabled
// one. A mask of 0 is read as everything enabled.
func (d *Device) SetDPIStageEnabled(stage int, enabled bool) uint8 {
	if stage < 0 || stage > sniperStage {
		return d.refuse("DPI stage", stage)
	}
	return d.change("the DPI stage", logger.Fields{"stage": stage, "enabled": enabled}, true, func(w *settingWriter) error {
		raw, err := w.get(propertyDPIEnabled)
		if err != nil {
			return err
		}
		mask := raw
		if mask == 0 {
			mask = defaultDPIMask
		}
		if enabled {
			mask |= stageBit(stage)
		} else {
			mask &^= stageBit(stage)
		}
		if mask&regularStageBits == 0 {
			return errNoStage
		}
		active, err := w.get(propertyActiveDPI)
		if err != nil {
			return err
		}
		if !enabled && stage < sniperStage && int(active) == stage {
			// move the active stage first: it is never a disabled one
			if err := w.set(propertyActiveDPI, uint32(nextEnabledStage(mask, stage))); err != nil {
				return err
			}
		}
		return w.set(propertyDPIEnabled, mask)
	})
}

// SetDPIColor sets the colour of a DPI stage (0 to 4 regular, 5 = sniper), components 0 to 255. To verify on hardware:
// whether the mouse shows the colour.
func (d *Device) SetDPIColor(stage, red, green, blue int) uint8 {
	if stage < 0 || stage > sniperStage {
		return d.refuse("DPI stage", stage)
	}
	for _, c := range []int{red, green, blue} {
		if c < 0 || c > 255 {
			return d.refuse("DPI colour", c)
		}
	}
	color := RGB{Red: red, Green: green, Blue: blue}
	return d.change("the DPI colour", logger.Fields{"stage": stage}, false, func(w *settingWriter) error {
		return w.set(colorProperty(stage), packColor(color))
	})
}

// ResetDPIDefaults writes the default DPI values: 400, 800, 1200, 1600 and 2000 DPI, sniper 400 DPI, and makes stage 3
// (index 2) active – or the first enabled stage when stage 3 is switched off. Stage colours and the enabled stages
// stay as they are. Plain property writes like any DPI change: this is not a factory reset.
func (d *Device) ResetDPIDefaults() uint8 {
	return d.change("the DPI stages (reset)", logger.Fields{}, true, func(w *settingWriter) error {
		for stage := 0; stage <= sniperStage; stage++ {
			if err := w.set(propertyFirstDPI+uint16(stage), defaultDPI[stage]); err != nil {
				return err
			}
		}
		mask, err := w.get(propertyDPIEnabled)
		if err != nil {
			return err
		}
		active := uint32(defaultActiveDPI)
		if mask&(1<<active) == 0 {
			for stage := uint32(0); stage < sniperStage; stage++ {
				if mask&(1<<stage) != 0 {
					active = stage
					break
				}
			}
		}
		return w.set(propertyActiveDPI, active)
	})
}
