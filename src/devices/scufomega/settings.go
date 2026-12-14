package scufomega

// Polling rate, sleep, SOCD, sticks and triggers (sensitivity, settings, custom curves)

import (
	"OpenLinkHub/src/logger"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	cmdGetStickShaping        = uint16(17)
	cmdSetStickShaping        = uint16(18)
	cmdGetStickConfig         = uint16(19)
	cmdSetStickConfig         = uint16(20)
	cmdGetTriggerShaping      = uint16(21)
	cmdSetTriggerShaping      = uint16(22)
	cmdGetTriggerConfig       = uint16(23)
	cmdSetTriggerConfig       = uint16(24)
	cmdGetSleepTimer          = uint16(27)
	cmdSetSleepTimer          = uint16(28)
	cmdGetPollRate            = uint16(32)
	cmdSetPollRate            = uint16(33)
	cmdGetSocdMode            = uint16(86)
	cmdSetSocdMode            = uint16(87)
	cmdGetStickCustomCurve    = uint16(99)
	cmdSetStickCustomCurve    = uint16(100)
	cmdGetTriggerCustomCurve  = uint16(101)
	cmdSetTriggerCustomCurve  = uint16(102)
	cmdGetStickPresetCurves   = uint16(103)
	cmdGetTriggerPresetCurves = uint16(104)

	maxCurvePoints = 11
)

// PollingRates are the polling rates, by value
var PollingRates = map[int]string{0: "125 Hz", 1: "250 Hz", 2: "500 Hz", 3: "1000 Hz", 4: "2000 Hz", 5: "4000 Hz", 6: "8000 Hz"}

// SocdModes are the SOCD modes, by value
var SocdModes = map[int]string{0: "Neutral", 1: "Last priority", 2: "First priority", 3: "Up priority", 4: "Absolute"}

// SensitivityPresets are the curve presets of sticks and triggers (0 = the custom curve)
var SensitivityPresets = map[int]string{0: "Custom", 1: "Linear", 2: "Dynamic", 3: "Exponential", 4: "Aggressive"}

// StickShapes are the stick shapes
var StickShapes = map[int]string{0: "Circle", 1: "Squircle", 2: "Square"}

// SampleRates are the sample rates of sticks and triggers
var SampleRates = map[int]string{0: "500 Hz", 1: "1000 Hz", 2: "2000 Hz", 3: "4000 Hz", 4: "8000 Hz"}

// Resolutions are the resolutions of sticks and triggers
var Resolutions = map[int]string{0: "8 bit", 1: "10 bit", 2: "12 bit"}

// Sensitivity of a stick or trigger
type Sensitivity struct {
	Preset       int // SensitivityPresets
	MinDeadzone  int
	MaxDeadzone  int
	AntiDeadzone int
}

// StickSettings of one stick
type StickSettings struct {
	Shape          int // StickShapes
	SampleRate     int // SampleRates
	Resolution     int // Resolutions
	AntiDrift      bool
	AntiDriftTimer int
	InvertX        bool
	InvertY        bool
}

// TriggerSettings of one trigger
type TriggerSettings struct {
	SampleRate     int
	Resolution     int
	ActuationPoint int
}

// SleepSettings of the controller
type SleepSettings struct {
	Enabled bool
	Timeout int // seconds
}

// Curve is a response curve: points x, y in 0..100
type Curve struct {
	Points [][2]int
}

// PredefinedCurve is one of the controller's built-in curves
type PredefinedCurve struct {
	Preset int
	Curve
}

func inMap(m map[int]string, v int) bool { _, ok := m[v]; return ok }

func b2i(b bool) byte {
	if b {
		return 1
	}
	return 0
}

func encodeSensitivity(s *Sensitivity) ([]byte, error) {
	if !inMap(SensitivityPresets, s.Preset) {
		return nil, fmt.Errorf("unknown preset %d", s.Preset)
	}
	for _, v := range []int{s.MinDeadzone, s.MaxDeadzone, s.AntiDeadzone} {
		if v < 0 || v > 100 {
			return nil, errors.New("deadzones must be 0-100")
		}
	}
	return []byte{byte(s.Preset), byte(s.MinDeadzone), byte(s.MaxDeadzone), byte(s.AntiDeadzone)}, nil
}

func parseSensitivity(d []byte) (*Sensitivity, error) {
	if len(d) < 4 {
		return nil, errors.New("sensitivity too short")
	}
	return &Sensitivity{Preset: int(d[0]), MinDeadzone: int(d[1]), MaxDeadzone: int(d[2]), AntiDeadzone: int(d[3])}, nil
}

func encodeStickSettings(s *StickSettings) ([]byte, error) {
	if !inMap(StickShapes, s.Shape) || !inMap(SampleRates, s.SampleRate) || !inMap(Resolutions, s.Resolution) {
		return nil, errors.New("unknown shape, sample rate or resolution")
	}
	if s.AntiDriftTimer < 0 || s.AntiDriftTimer > 255 {
		return nil, errors.New("anti drift timer must be 0-255")
	}
	return []byte{byte(s.Shape), byte(s.SampleRate), byte(s.Resolution), b2i(s.AntiDrift), byte(s.AntiDriftTimer), b2i(s.InvertX), b2i(s.InvertY)}, nil
}

func parseStickSettings(d []byte) (*StickSettings, error) {
	if len(d) < 7 {
		return nil, errors.New("stick settings too short")
	}
	return &StickSettings{Shape: int(d[0]), SampleRate: int(d[1]), Resolution: int(d[2]), AntiDrift: d[3] != 0,
		AntiDriftTimer: int(d[4]), InvertX: d[5] != 0, InvertY: d[6] != 0}, nil
}

func encodeTriggerSettings(s *TriggerSettings) ([]byte, error) {
	if !inMap(SampleRates, s.SampleRate) || !inMap(Resolutions, s.Resolution) || s.ActuationPoint < 0 || s.ActuationPoint > 255 {
		return nil, errors.New("invalid trigger settings")
	}
	return []byte{byte(s.SampleRate), byte(s.Resolution), byte(s.ActuationPoint)}, nil
}

func parseTriggerSettings(d []byte) (*TriggerSettings, error) {
	if len(d) < 3 {
		return nil, errors.New("trigger settings too short")
	}
	return &TriggerSettings{SampleRate: int(d[0]), Resolution: int(d[1]), ActuationPoint: int(d[2])}, nil
}

func encodeSleep(s *SleepSettings) ([]byte, error) {
	if s.Timeout < 0 || s.Timeout > 0xffff {
		return nil, errors.New("timeout must be 0-65535 s")
	}
	return []byte{b2i(s.Enabled), byte(s.Timeout), byte(s.Timeout >> 8)}, nil
}

func parseSleep(d []byte) (*SleepSettings, error) {
	if len(d) < 3 {
		return nil, errors.New("sleep settings too short")
	}
	return &SleepSettings{Enabled: d[0] != 0, Timeout: int(d[1]) | int(d[2])<<8}, nil
}

func encodeCurve(c *Curve) ([]byte, error) {
	if len(c.Points) < 2 || len(c.Points) > maxCurvePoints {
		return nil, fmt.Errorf("a curve needs 2-%d points", maxCurvePoints)
	}
	out := []byte{byte(len(c.Points))}
	for i, p := range c.Points {
		if p[0] < 0 || p[0] > 100 || p[1] < 0 || p[1] > 100 || (i > 0 && p[0] <= c.Points[i-1][0]) {
			return nil, errors.New("curve points must be 0-100 with rising x")
		}
		out = append(out, byte(p[0]), byte(p[1]))
	}
	return out, nil
}

// parseCurve reads count + x, y pairs and returns the bytes used
func parseCurve(d []byte) (*Curve, int, error) {
	if len(d) < 1 || len(d) < 1+2*int(d[0]) {
		return nil, 0, errors.New("curve truncated")
	}
	c := &Curve{}
	for i := 0; i < int(d[0]); i++ {
		c.Points = append(c.Points, [2]int{int(d[1+2*i]), int(d[2+2*i])})
	}
	return c, 1 + 2*int(d[0]), nil
}

// parsePredefinedCurves reads count, then per curve: preset, point count, x y pairs
func parsePredefinedCurves(d []byte) ([]PredefinedCurve, error) {
	if len(d) < 1 {
		return nil, errors.New("predefined curves empty")
	}
	var out []PredefinedCurve
	p := d[1:]
	for i := 0; i < int(d[0]); i++ {
		if len(p) < 2 {
			return nil, errors.New("predefined curves truncated")
		}
		c, n, err := parseCurve(p[1:])
		if err != nil {
			return nil, err
		}
		out = append(out, PredefinedCurve{Preset: int(p[0]), Curve: *c})
		p = p[1+n:]
	}
	return out, nil
}

// setIn stores a value in a profile -> side map. The map is not changed in place: a changed copy replaces it
// (copy on write, see cowPut); the caller holds d.mutex.
func setIn[T any](m *map[int]map[int]*T, profile, side int, v *T) {
	*m = cowPut2(*m, profile, side, v)
}

// readSettings reads polling, sleep, SOCD, the predefined curves and per profile and side the stick / trigger settings
func (d *Device) readSettings(current func() bool) {
	read := func(cmd uint16, args ...byte) []byte {
		if !current() {
			return nil
		}
		data, err := d.t.command(addrGamepad, cmd, args...)
		if err != nil {
			return nil
		}
		return data
	}
	if v := read(cmdGetPollRate); len(v) > 0 {
		d.mutex.Lock()
		d.PollingRate = int(v[0])
		d.mutex.Unlock()
	}
	if s, err := parseSleep(read(cmdGetSleepTimer)); err == nil {
		d.mutex.Lock()
		d.Sleep = s
		d.mutex.Unlock()
	}
	if v := read(cmdGetSocdMode); len(v) > 0 {
		d.mutex.Lock()
		d.SocdMode = int(v[0])
		d.mutex.Unlock()
	}
	ps, _ := parsePredefinedCurves(read(cmdGetStickPresetCurves))
	pt, _ := parsePredefinedCurves(read(cmdGetTriggerPresetCurves))
	if !current() {
		return
	}
	d.mutex.Lock()
	d.PredefinedStick, d.PredefinedTrigger = ps, pt
	count := d.ProfileCount
	d.mutex.Unlock()
	for p := 0; p < count; p++ {
		for side := 0; side < 2; side++ {
			if !current() {
				return
			}
			d.readSideSettings(p, side, current)
		}
	}
}

// readSideSettings reads the stick and trigger settings of one profile and side
func (d *Device) readSideSettings(profile, side int, current func() bool) {
	args := []byte{byte(profile), byte(side)}
	read := func(cmd uint16) []byte {
		if !current() {
			return nil
		}
		data, err := d.t.command(addrGamepad, cmd, args...)
		if err != nil {
			return nil
		}
		return data
	}
	ss, _ := parseSensitivity(read(cmdGetStickShaping))
	ts, _ := parseSensitivity(read(cmdGetTriggerShaping))
	st, _ := parseStickSettings(read(cmdGetStickConfig))
	tt, _ := parseTriggerSettings(read(cmdGetTriggerConfig))
	var sc, tc *Curve
	if v := read(cmdGetStickCustomCurve); v != nil {
		sc, _, _ = parseCurve(v)
	}
	if v := read(cmdGetTriggerCustomCurve); v != nil {
		tc, _, _ = parseCurve(v)
	}
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if ss != nil {
		setIn(&d.StickSensitivity, profile, side, ss)
	}
	if ts != nil {
		setIn(&d.TriggerSensitivity, profile, side, ts)
	}
	if st != nil {
		setIn(&d.StickSettings, profile, side, st)
	}
	if tt != nil {
		setIn(&d.TriggerSettings, profile, side, tt)
	}
	if sc != nil {
		setIn(&d.StickCurves, profile, side, sc)
	}
	if tc != nil {
		setIn(&d.TriggerCurves, profile, side, tc)
	}
}

// writeVerified writes a setting of the controller and reads it back; true when the controller reports exactly what
// was written
func (d *Device) writeVerified(write, read uint16, prefix, value []byte) bool {
	if !d.isConnected() {
		return false
	}
	return writeVerifiedOn(d.t, addrGamepad, d.Serial, write, read, prefix, value)
}

// writeVerifiedOn writes a setting to a target (controller or receiver) and reads it back; true when the target
// reports exactly what was written. serial only names the device in the log.
func writeVerifiedOn(t *transport, target byte, serial string, write, read uint16, prefix, value []byte) bool {
	if _, err := t.write(target, write, append(append([]byte{}, prefix...), value...)...); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": serial, "command": write}).Warn("Unable to change a setting")
		return false
	}
	back, err := t.command(target, read, prefix...)
	if err != nil || len(back) < len(value) || string(back[:len(value)]) != string(value) {
		logger.Log(logger.Fields{"serial": serial, "command": write, "written": fmt.Sprintf("% x", value), "read": fmt.Sprintf("% x", back)}).Warn("Setting read back differs")
		return false
	}
	return true
}

// SetSetting changes one setting of this group; kind and value (JSON) as the API sends them; 1 = done and read back
func (d *Device) SetSetting(kind string, profile, side int, value []byte) uint8 {
	d.mutex.Lock()
	count := d.ProfileCount
	d.mutex.Unlock()
	if kind == "touchpad" {
		var v bool
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		return d.SetTouchpad(v)
	}
	if kind == "xboxOutput" { // EverHub's own: how games see the OMEGA (padbridge.go); nothing is written to the controller
		var v bool
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		return SetXboxOutput(v)
	}
	perSide := kind != "pollingRate" && kind != "sleep" && kind != "socd"
	if perSide && (profile < 0 || profile >= count || side < 0 || side > 1) {
		return 0
	}
	if d.Locked(kind) != nil {
		return 0 // the controller ignores this setting in PlayStation mode (touchpad: SetTouchpad checks as well)
	}
	prefix := []byte{byte(profile), byte(side)}
	ok := false
	switch kind {
	case "pollingRate", "socd":
		var v int
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		if kind == "pollingRate" && inMap(PollingRates, v) && d.writeVerified(cmdSetPollRate, cmdGetPollRate, nil, []byte{byte(v)}) {
			d.mutex.Lock()
			d.PollingRate = v
			d.mutex.Unlock()
			ok = true
		}
		if kind == "socd" && inMap(SocdModes, v) && d.writeVerified(cmdSetSocdMode, cmdGetSocdMode, nil, []byte{byte(v)}) {
			d.mutex.Lock()
			d.SocdMode = v
			d.mutex.Unlock()
			ok = true
		}
	case "sleep":
		var v SleepSettings
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		if b, err := encodeSleep(&v); err == nil && d.writeVerified(cmdSetSleepTimer, cmdGetSleepTimer, nil, b) {
			d.mutex.Lock()
			d.Sleep = &v
			d.mutex.Unlock()
			ok = true
		}
	case "stickSensitivity", "triggerSensitivity":
		var v Sensitivity
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		b, err := encodeSensitivity(&v)
		write, read, target := cmdSetStickShaping, cmdGetStickShaping, &d.StickSensitivity
		if kind == "triggerSensitivity" {
			write, read, target = cmdSetTriggerShaping, cmdGetTriggerShaping, &d.TriggerSensitivity
		}
		if err == nil && d.writeVerified(write, read, prefix, b) {
			d.mutex.Lock()
			setIn(target, profile, side, &v)
			d.mutex.Unlock()
			ok = true
		}
	case "stickSettings":
		var v StickSettings
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		if b, err := encodeStickSettings(&v); err == nil && d.writeVerified(cmdSetStickConfig, cmdGetStickConfig, prefix, b) {
			d.mutex.Lock()
			setIn(&d.StickSettings, profile, side, &v)
			d.mutex.Unlock()
			ok = true
		}
	case "triggerSettings":
		var v TriggerSettings
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		if b, err := encodeTriggerSettings(&v); err == nil && d.writeVerified(cmdSetTriggerConfig, cmdGetTriggerConfig, prefix, b) {
			d.mutex.Lock()
			setIn(&d.TriggerSettings, profile, side, &v)
			d.mutex.Unlock()
			ok = true
		}
	case "stickCurve", "triggerCurve":
		var v Curve
		if json.Unmarshal(value, &v) != nil {
			return 0
		}
		b, err := encodeCurve(&v)
		write, read, target := cmdSetStickCustomCurve, cmdGetStickCustomCurve, &d.StickCurves
		if kind == "triggerCurve" {
			write, read, target = cmdSetTriggerCustomCurve, cmdGetTriggerCustomCurve, &d.TriggerCurves
		}
		if err == nil && d.writeVerified(write, read, prefix, b) {
			d.mutex.Lock()
			setIn(target, profile, side, &v)
			d.mutex.Unlock()
			ok = true
		}
	}
	if !ok {
		return 0
	}
	d.saveDeviceProfile()
	return 1
}
