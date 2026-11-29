package gc553g2

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// withNative gives a test device the emulated preset interface
func withNative(t *testing.T, d *Device) (*fakeNative, *fakeHandle) {
	t.Helper()
	f := newFakeNative("preset interface")
	n := openFakeNative(t, f)
	h := &fakeHandle{}
	d.setNative(n, h)
	return f, h
}

func presetReport(code string) string {
	return "75 20 00 " + code + " 04 01 05 01" + strings.Repeat(" 00", 24)
}

func TestRgbPresetsInTheJSON(t *testing.T) {
	d, _, _, _ := testDevice(t, healthyCard(t))
	rgbState := jsonOf(t, d)["Rgb"].(map[string]interface{})
	if rgbState["NativeAvailable"] != false || rgbState["NativeError"] != "" {
		t.Fatalf("%v", rgbState)
	}
	// an empty list, not null: the pages can iterate it
	if list, ok := rgbState["NativeEffects"].([]interface{}); !ok || len(list) != 0 {
		t.Fatalf("NativeEffects = %v", rgbState["NativeEffects"])
	}
	// the lighting set up as it was does not forget the presets
	withNative(t, d)
	rgbState = jsonOf(t, d)["Rgb"].(map[string]interface{})
	list := rgbState["NativeEffects"].([]interface{})
	if rgbState["NativeAvailable"] != true || len(list) != 15 || list[0] != "static" || list[14] != "rainbow-wave" {
		t.Fatalf("%v", rgbState)
	}
	if rgbState["Available"] != true || rgbState["Lamps"] != float64(10) {
		t.Fatalf("the LampArray state was lost: %v", rgbState)
	}
	// a reason is shown while they are missing
	c, _, _ := testCard(t, healthyCard(t))
	missing := newDevice("SN9", c)
	missing.Rgb.NativeError = "no recognized GC553G2 lighting preset interface for this USB serial"
	if jsonOf(t, missing)["Rgb"].(map[string]interface{})["NativeError"] == "" {
		t.Fatal("reason not shown")
	}
}

func TestSetRgbEffect(t *testing.T) {
	e := healthyCard(t)
	d, lamp, _, _ := testDevice(t, e)
	// without the interface
	if got := d.SetRgbEffect("wave"); got != ResultUnavailable {
		t.Fatalf("code %d", got)
	}
	native, _ := withNative(t, d)
	for _, name := range []string{"", "Wave", "off", "rainbow wave", "static "} {
		if got := d.SetRgbEffect(name); got != ResultInvalid {
			t.Errorf("%q: %d", name, got)
		}
	}
	if len(native.sets) != 0 {
		t.Fatal("an invalid preset reached the interface")
	}
	if got := d.SetRgbEffect("rainbow-wave"); got != ResultOK {
		t.Fatalf("code %d", got)
	}
	if len(native.sets) != 1 || hexSpaced(native.sets[0]) != presetReport("10") {
		t.Fatalf("%v", native.sets)
	}
	if d.Rgb.Mode != "native:rainbow-wave" || d.Rgb.UpdatedAt == "" {
		t.Fatalf("%+v", d.Rgb)
	}
	// no hand-over when OpenLinkHub did not set a colour, and the LampArray stays untouched
	if len(lamp.sets) != 0 {
		t.Fatalf("the LampArray got %d reports", len(lamp.sets))
	}
	// no flag and no capture session: the presets do not interrupt the video
	if e.opens != 0 || len(e.log) != 0 {
		t.Fatalf("the capture function was used: %v", e.log)
	}
	if d.Last != nil {
		t.Fatalf("Last = %+v: the lighting is not a command to the card", d.Last)
	}
	if got := d.SetRgbEffect("static"); got != ResultOK || d.Rgb.Mode != "native:static" || native.sets[1][3] != 0x01 {
		t.Fatalf("static preset: %d %+v", got, d.Rgb)
	}
}

// a static colour set through the LampArray is handed back to the card first, then the preset follows
func TestSetRgbEffectAfterAStaticColour(t *testing.T) {
	d, lamp, _, _ := testDevice(t, healthyCard(t))
	native, _ := withNative(t, d)
	if got := d.SetRgbStatic(0, 160, 255, 30); got != ResultOK || d.Rgb.Mode != "static" {
		t.Fatalf("static %d", got)
	}
	reports := len(lamp.sets)
	if got := d.SetRgbEffect("comet"); got != ResultOK {
		t.Fatalf("code %d", got)
	}
	if len(lamp.sets) != reports+1 || hexSpaced(lamp.sets[len(lamp.sets)-1]) != "06 01" {
		t.Fatalf("the lighting was not given back first: %v", lamp.sets[reports:])
	}
	if len(native.sets) != 1 || native.sets[0][3] != 0x07 {
		t.Fatalf("%v", native.sets)
	}
	if d.Rgb.Mode != "native:comet" {
		t.Fatalf("%+v", d.Rgb)
	}
	// a second preset needs no hand-over
	reports = len(lamp.sets)
	if got := d.SetRgbEffect("wave"); got != ResultOK || len(lamp.sets) != reports {
		t.Fatalf("second preset: %d, LampArray reports %d", got, len(lamp.sets)-reports)
	}
	// and a colour afterwards takes the lighting again
	if got := d.SetRgbStatic(1, 2, 3, 100); got != ResultOK || d.Rgb.Mode != "static" {
		t.Fatalf("static again %d %+v", got, d.Rgb)
	}
	// autonomous in between: no hand-over needed either
	d.SetRgbAutonomous()
	reports = len(lamp.sets)
	if got := d.SetRgbEffect("cycle"); got != ResultOK || len(lamp.sets) != reports {
		t.Fatalf("after autonomous: %d", got)
	}
}

func TestSetRgbEffectFailures(t *testing.T) {
	// the hand-over fails: the preset is not sent, the colour stays
	d, lamp, _, _ := testDevice(t, healthyCard(t))
	native, _ := withNative(t, d)
	d.SetRgbStatic(1, 2, 3, 4)
	lamp.failSet[len(lamp.sets)] = errors.New("pipe")
	if got := d.SetRgbEffect("wave"); got != ResultFailed || len(native.sets) != 0 || d.Rgb.Mode != "static" {
		t.Fatalf("code %d, %d presets sent, mode %s", got, len(native.sets), d.Rgb.Mode)
	}
	// the preset fails after the hand-over: the card runs its own lighting
	d, _, _, _ = testDevice(t, healthyCard(t))
	native, _ = withNative(t, d)
	d.SetRgbStatic(1, 2, 3, 4)
	native.failSet = errors.New("pipe")
	if got := d.SetRgbEffect("wave"); got != ResultFailed || d.Rgb.Mode != "autonomous" {
		t.Fatalf("code %d, mode %s", got, d.Rgb.Mode)
	}
	// a node in use by another program
	d, _, _, _ = testDevice(t, healthyCard(t))
	native, _ = withNative(t, d)
	d.native.lock = func() (func(), error) { return nil, errors.New("in use") }
	if got := d.SetRgbEffect("wave"); got != ResultFailed || len(native.sets) != 0 || d.Rgb.Mode != "" {
		t.Fatalf("code %d", got)
	}
}

func TestStopClosesBothHidHandles(t *testing.T) {
	d, _, lampHandle, _ := testDevice(t, healthyCard(t))
	native, nativeHandle := withNative(t, d)
	d.Stop()
	if lampHandle.closed != 1 || nativeHandle.closed != 1 {
		t.Fatalf("closed %d and %d times", lampHandle.closed, nativeHandle.closed)
	}
	if got := d.SetRgbEffect("wave"); got != ResultUnavailable || len(native.sets) != 0 {
		t.Fatalf("after Stop: %d", got)
	}
	d.StopDirty()
	d.Stop()
	if lampHandle.closed != 1 || nativeHandle.closed != 1 {
		t.Fatalf("closed again: %d %d", lampHandle.closed, nativeHandle.closed)
	}
	// a device that only has the presets
	c, _, _ := testCard(t, healthyCard(t))
	only := newDevice("SN9", c)
	_, h := withNative(t, only)
	if got := only.StopDirty(); got != 2 || h.closed != 1 {
		t.Fatalf("%d, closed %d", got, h.closed)
	}
}

// ---- Automatic VRR and the HDR flag at device level ---------------------------------------------------------------------

func vrrCard(t *testing.T) (*emuCard, *[]byte) {
	e := healthyCard(t)
	var last []byte
	e.handlers[cmdAutoVrrSet] = func(d []byte) ([]byte, error) {
		last = append([]byte(nil), d...)
		return responsePacket(le(int(d[0]), 4), false), nil
	}
	return e, &last
}

func TestSetAutoVrr(t *testing.T) {
	e, last := vrrCard(t)
	d, _, _, _ := testDevice(t, e)
	// refused without the flag
	if got := d.SetAutoVrr(false, true); got != ResultInterruptRequired || e.opens != 0 {
		t.Fatalf("code %d, opens %d", got, e.opens)
	}
	// nothing is known before it was set: null, not "off"
	if v, ok := jsonOf(t, d)["Capture"]; !ok || v != nil {
		t.Fatalf("Capture = %v", v)
	}
	if got := d.SetAutoVrr(true, true); got != ResultOK {
		t.Fatalf("code %d: %+v", got, d.Last)
	}
	if !reflect.DeepEqual(*last, []byte{1}) {
		t.Fatalf("data %v", *last)
	}
	if d.Capture == nil || d.Capture.AutoVrr == nil || !d.Capture.AutoVrr.Value || d.Capture.AutoVrr.Source != "set" || d.Capture.AutoVrr.At == "" {
		t.Fatalf("%+v", d.Capture)
	}
	if d.Capture.ReadAt != "" || d.Capture.Hdmi != nil {
		t.Fatalf("a value that was set must not look like a read: %+v", d.Capture)
	}
	if d.Last.Name != "autoVrr" || d.Last.Result != "ok" || !strings.Contains(d.Last.Detail, "on") || d.Firmware != "1.0.10.2" {
		t.Fatalf("last %+v", d.Last)
	}
	autoVrr := jsonOf(t, d)["Capture"].(map[string]interface{})["AutoVrr"].(map[string]interface{})
	if autoVrr["Value"] != true || autoVrr["Source"] != "set" {
		t.Fatalf("%v", autoVrr)
	}
	// reading the card does not know it and does not forget it
	if got := d.ReadStatus(true); got != ResultOK {
		t.Fatalf("read %d", got)
	}
	if d.Capture.AutoVrr == nil || !d.Capture.AutoVrr.Value || d.Capture.ReadAt == "" {
		t.Fatalf("%+v", d.Capture)
	}
	// and off again
	if got := d.SetAutoVrr(true, false); got != ResultOK || d.Capture.AutoVrr.Value || !reflect.DeepEqual(*last, []byte{0}) {
		t.Fatalf("off: %d %+v", got, d.Capture.AutoVrr)
	}
	// the value set before survives a read that only partly works, and one that fails
	e.values[cmdEdidModeGet] = nil
	if got := d.ReadStatus(true); got != ResultPartial || d.Capture.AutoVrr == nil {
		t.Fatalf("partial read %d %+v", got, d.Capture.AutoVrr)
	}
	e.failControl[e.controls+1] = errors.New("pipe")
	if got := d.ReadStatus(true); got != ResultFailed || d.Capture == nil || d.Capture.AutoVrr == nil {
		t.Fatalf("failing read %d", got)
	}
}

func TestSetAutoVrrRefusals(t *testing.T) {
	// a wrong acknowledgement: failed, and nothing is claimed
	e := healthyCard(t)
	e.handlers[cmdAutoVrrSet] = func([]byte) ([]byte, error) { return ack(), nil }
	d, _, _, _ := testDevice(t, e)
	if got := d.SetAutoVrr(true, true); got != ResultFailed || d.Capture != nil && d.Capture.AutoVrr != nil {
		t.Fatalf("code %d, %+v", got, d.Capture)
	}
	if d.Last.Result != "failed" || !strings.Contains(d.Last.Detail, "echo") {
		t.Fatalf("last %+v", d.Last)
	}
	// a failed set keeps the earlier value
	e, _ = vrrCard(t)
	d, _, _, _ = testDevice(t, e)
	d.SetAutoVrr(true, true)
	e.handlers[cmdAutoVrrSet] = func([]byte) ([]byte, error) { return responsePacket(le(1, 4), false), nil }
	if got := d.SetAutoVrr(true, false); got != ResultFailed || !d.Capture.AutoVrr.Value {
		t.Fatalf("code %d, %+v", got, d.Capture.AutoVrr)
	}
	// another firmware
	e, _ = vrrCard(t)
	e.setLong(cmdFirmware, append([]byte("1.0.9.9"), 0))
	d, _, _, _ = testDevice(t, e)
	if got := d.SetAutoVrr(true, true); got != ResultFirmware || len(e.writes()) != 0 || d.Capture != nil {
		t.Fatalf("code %d, writes %v", got, e.writes())
	}
	if d.Last.Result != "firmware" {
		t.Fatalf("last %+v", d.Last)
	}
	// busy
	e, _ = vrrCard(t)
	d, _, _, _ = testDevice(t, e)
	d.cmd.Lock()
	if got := d.SetAutoVrr(true, true); got != ResultBusy {
		t.Fatalf("code %d", got)
	}
	d.cmd.Unlock()
}

func TestHdrDetectedInTheDeviceJSON(t *testing.T) {
	for _, tc := range []struct {
		raw string
		hdr bool
	}{{timingSDR, false}, {timingHDR, true}} {
		e := healthyCard(t)
		raw := fromHex(t, spaced(tc.raw))
		e.handlers[cmdHdmiTiming] = func([]byte) ([]byte, error) { return raw, nil }
		d, _, _, _ := testDevice(t, e)
		if got := d.ReadStatus(true); got != ResultOK {
			t.Fatalf("code %d", got)
		}
		hdmi := jsonOf(t, d)["Capture"].(map[string]interface{})["Hdmi"].(map[string]interface{})
		if hdmi["HdrDetected"] != tc.hdr || hdmi["Stable"] != true || hdmi["Timing"].(map[string]interface{})["RefreshHz"] != 59.93 {
			t.Fatalf("%v", hdmi)
		}
	}
	// no signal: null
	e := healthyCard(t)
	e.set(cmdHdmiStable, le(0, 4))
	d, _, _, _ := testDevice(t, e)
	d.ReadStatus(true)
	hdmi := jsonOf(t, d)["Capture"].(map[string]interface{})["Hdmi"].(map[string]interface{})
	if v, ok := hdmi["HdrDetected"]; !ok || v != nil {
		t.Fatalf("HdrDetected = %v", v)
	}
}
