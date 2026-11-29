package scufomega

import (
	"bytes"
	"reflect"
	"testing"
)

// sample settings of a controller, profile 1
func TestParseSettingsSample(t *testing.T) {
	st, err := parseStickSettings(hx(t, "01 01 02 00 0a 00 00"))
	if err != nil || !reflect.DeepEqual(*st, StickSettings{Shape: 1, SampleRate: 1, Resolution: 2, AntiDriftTimer: 10}) {
		t.Fatalf("stick settings %+v %v", st, err)
	}
	ss, _ := parseSensitivity(hx(t, "01 05 05 00"))
	ts, _ := parseSensitivity(hx(t, "04 05 05 00"))
	if *ss != (Sensitivity{Preset: 1, MinDeadzone: 5, MaxDeadzone: 5}) || ts.Preset != 4 {
		t.Fatalf("sensitivity %+v %+v", ss, ts)
	}
	tt, _ := parseTriggerSettings(hx(t, "01 02 01"))
	if *tt != (TriggerSettings{SampleRate: 1, Resolution: 2, ActuationPoint: 1}) {
		t.Fatalf("trigger settings %+v", tt)
	}
	sl, _ := parseSleep(hx(t, "01 58 02"))
	if *sl != (SleepSettings{Enabled: true, Timeout: 600}) {
		t.Fatalf("sleep %+v", sl)
	}
}

// sample preset curves of a controller
func TestParsePresetCurvesSample(t *testing.T) {
	d := hx(t, "04 01 0b 00 00 0a 0a 14 14 1e 1e 28 28 32 32 3c 3c 46 46 50 50 5a 5a 64 64 02 0b 00 00 0a 1b 14 27 1e 2e 28 31"+
		" 32 32 3c 33 46 36 50 3d 5a 49 64 64 03 0b 00 00 0a 02 14 05 1e 09 28 0e 32 15 3c 1d 46 27 50 33 5a 43 64 64 04 0b 00 00"+
		" 0a 21 14 31 1e 3d 28 47 32 4f 3c 56 46 5b 50 5f 5a 62 64 64")
	c, err := parsePredefinedCurves(d)
	if err != nil || len(c) != 4 {
		t.Fatalf("%d curves, %v", len(c), err)
	}
	if c[0].Preset != 1 || len(c[0].Points) != 11 || c[0].Points[5] != [2]int{50, 50} || c[3].Points[1] != [2]int{10, 33} {
		t.Fatalf("unexpected curves %+v", c)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	st := StickSettings{Shape: 2, SampleRate: 4, Resolution: 1, AntiDrift: true, AntiDriftTimer: 20, InvertX: true}
	b, err := encodeStickSettings(&st)
	if err != nil || !bytes.Equal(b, hx(t, "02 04 01 01 14 01 00")) {
		t.Fatalf("% x %v", b, err)
	}
	if back, _ := parseStickSettings(b); *back != st {
		t.Fatalf("round trip %+v", back)
	}
	c := Curve{Points: [][2]int{{0, 0}, {50, 30}, {100, 100}}}
	b, err = encodeCurve(&c)
	if err != nil || !bytes.Equal(b, hx(t, "03 00 00 32 1e 64 64")) {
		t.Fatalf("curve % x %v", b, err)
	}
	if back, n, _ := parseCurve(b); n != 7 || !reflect.DeepEqual(*back, c) {
		t.Fatalf("curve round trip %+v", back)
	}
	b, _ = encodeSleep(&SleepSettings{Enabled: true, Timeout: 900})
	if !bytes.Equal(b, hx(t, "01 84 03")) {
		t.Fatalf("sleep % x", b)
	}
}

func TestSettingsValidation(t *testing.T) {
	if _, err := encodeSensitivity(&Sensitivity{Preset: 9}); err == nil {
		t.Fatal("unknown preset accepted")
	}
	if _, err := encodeSensitivity(&Sensitivity{Preset: 1, MinDeadzone: 101}); err == nil {
		t.Fatal("deadzone > 100 accepted")
	}
	if _, err := encodeStickSettings(&StickSettings{Shape: 3}); err == nil {
		t.Fatal("unknown shape accepted")
	}
	if _, err := encodeTriggerSettings(&TriggerSettings{SampleRate: 7}); err == nil {
		t.Fatal("unknown sample rate accepted")
	}
	for _, c := range []Curve{{}, {Points: [][2]int{{0, 0}}}, {Points: [][2]int{{0, 0}, {0, 10}}}, {Points: [][2]int{{0, 0}, {101, 0}}}} {
		if _, err := encodeCurve(&c); err == nil {
			t.Fatalf("bad curve accepted %+v", c)
		}
	}
	long := Curve{}
	for i := 0; i <= maxCurvePoints; i++ {
		long.Points = append(long.Points, [2]int{i * 9, i * 9})
	}
	if _, err := encodeCurve(&long); err == nil {
		t.Fatal("curve with too many points accepted")
	}
}

// sample reported values of a controller
func TestParseInfoSample(t *testing.T) {
	b, err := parseBatteryStats(hx(t, "b4 0f 5a 64 05 00 00"))
	if err != nil || *b != (BatteryStats{VoltageMv: 4020, ChargeLevel: 90, ChargeCurrent: 1380}) {
		t.Fatalf("battery stats %+v %v", b, err)
	}
	a, _ := parseAudioIo(hx(t, "00 00"))
	if a.OutputPresent || a.InputPresent {
		t.Fatalf("audio io %+v", a)
	}
	presses, err := parsePressCount(hx(t, "02 82 00 00 00 3b 01 00 00"))
	if err != nil || presses[0] != 130 || presses[1] != 315 {
		t.Fatalf("press count %v %v", presses, err)
	}
	if _, err := parsePressCount(hx(t, "02 82 00 00")); err == nil {
		t.Fatal("truncated press count accepted")
	}
}

func TestCalibrationNotifications(t *testing.T) {
	d := &Device{}
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{2, 1, 0})
	if d.Calibration.Step != 2 || d.Calibration.Status != 1 {
		t.Fatalf("status %+v", d.Calibration)
	}
	d.handleCalibrationNotification(evtCalibrationStored, []byte{1, 0})
	if len(d.Calibration.Applied) != 1 || d.Calibration.Applied[0] != 0 {
		t.Fatalf("applied %+v", d.Calibration)
	}
	if d.CalibrationControl(false, 9) != 0 || d.ApplyCalibration([]int{7}) == nil || d.ApplyCalibration(nil) == nil {
		t.Fatal("invalid calibration request accepted")
	}
}
