package gc553g2

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/rgb"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func init() {
	// the logger needs the service configuration
	logEvent = func(string, logger.Fields, string) {}
}

type fakeHandle struct {
	mu     sync.Mutex
	closed int
	err    error
}

func (h *fakeHandle) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed++
	return h.err
}

type fakeSerial struct {
	serial string
	err    error
}

func (f fakeSerial) GetSerialNbr() (string, error) { return f.serial, f.err }

// testDevice is a device over an emulated card and an emulated lighting
func testDevice(t *testing.T, e *emuCard, ids ...Identity) (*Device, *fakeLamp, *fakeHandle, *emuLocator) {
	t.Helper()
	c, loc, _ := testCard(t, e, ids...)
	d := newDevice("SN123", c)
	lamp := newFakeLamp(10)
	array, _ := openFake(t, lamp)
	handle := &fakeHandle{}
	d.setLamp(array, handle)
	return d, lamp, handle, loc
}

func jsonOf(t *testing.T, v interface{}) map[string]interface{} {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDeviceIdentityAndJSONBeforeAnyRead(t *testing.T) {
	d, _, _, _ := testDevice(t, healthyCard(t))
	if d.instance.ProductType != common.ProductTypeGC553G2 || d.instance.Serial != "SN123" || d.instance.Instance != d || d.instance.ProductId != RgbProductID {
		t.Fatalf("%+v", d.instance)
	}
	if d.GetDeviceTemplate() != "gc553g2.html" || d.Snapshot() != d {
		t.Fatal("template or snapshot")
	}
	j := jsonOf(t, d)
	for key, want := range map[string]interface{}{
		"Product": "AVerMedia Live Gamer Ultra 2.1", "Serial": "SN123", "Firmware": "", "Template": "gc553g2.html",
		"ProductId": float64(0xd553), "CaptureProductId": float64(0x2553), "WriteFirmware": "1.0.10.2",
		"FirmwareUpdateExternal": true, "InterruptsVideo": true, "Busy": false,
	} {
		if j[key] != want {
			t.Errorf("%s = %v, want %v", key, j[key], want)
		}
	}
	// nothing was read: the values are null, not zero
	if v, ok := j["Capture"]; !ok || v != nil {
		t.Errorf("Capture = %v", v)
	}
	if v, ok := j["Last"]; !ok || v != nil {
		t.Errorf("Last = %v", v)
	}
	rgbState := j["Rgb"].(map[string]interface{})
	if rgbState["Available"] != true || rgbState["Lamps"] != float64(10) || rgbState["Mode"] != "" {
		t.Errorf("Rgb %v", rgbState)
	}
	if got := j["EdidModes"].([]interface{}); len(got) != 3 || got[0] != "merge" {
		t.Errorf("EdidModes %v", got)
	}
	if got := j["HdmiPresets"].([]interface{}); len(got) != 3 || got[0] != "2.1-144" {
		t.Errorf("HdmiPresets %v", got)
	}
	if got := j["UsbModes"].([]interface{}); len(got) != 2 {
		t.Errorf("UsbModes %v", got)
	}
	gains := j["AudioGains"].(map[string]interface{})
	if hdmi := gains["hdmi"].(map[string]interface{}); hdmi["Min"] != float64(-72) || hdmi["Max"] != float64(30) {
		t.Errorf("AudioGains %v", gains)
	}
	// the card was never touched
	if e := d.card.tr.(*emuCard); e.opens != 0 || len(e.log) != 0 {
		t.Fatalf("creating the device talked to the card: %v", e.log)
	}
}

func TestFlagsAreRequired(t *testing.T) {
	e := healthyCard(t)
	d, lamp, _, _ := testDevice(t, e)
	for name, call := range map[string]func() uint8{
		"read":          func() uint8 { return d.ReadStatus(false) },
		"edid table":    func() uint8 { return d.ReadEdidTable(false, -1) },
		"edid live":     func() uint8 { return d.ReadEdidLive(false) },
		"edid mode":     func() uint8 { return d.SetEdidMode(false, "merge") },
		"hdmi preset":   func() uint8 { return d.SetHdmiPreset(false, true, "2.0") },
		"hdr":           func() uint8 { return d.SetHdrToSdr(false, true) },
		"audio gain":    func() uint8 { return d.SetAudioGain(false, "hdmi", 1) },
		"bitstream":     func() uint8 { return d.SetAudioBitstream(false, true) },
		"hdcp":          func() uint8 { return d.SetHdcpDetection(false, true) },
		"usb mode":      func() uint8 { return d.SetUsbMode(false, true, "4k60") },
		"preset no int": func() uint8 { return d.SetHdmiPreset(false, false, "2.0") },
		"auto vrr":      func() uint8 { return d.SetAutoVrr(false, true) },
	} {
		if got := call(); got != ResultInterruptRequired {
			t.Errorf("%s without interruptOk: %d", name, got)
		}
	}
	// the two that restart the card need their own flag
	if got := d.SetHdmiPreset(true, false, "2.0"); got != ResultRestartRequired {
		t.Errorf("preset without restartOk: %d", got)
	}
	if got := d.SetUsbMode(true, false, "4k60"); got != ResultRestartRequired {
		t.Errorf("usb mode without restartOk: %d", got)
	}
	if e.opens != 0 || len(e.log) != 0 {
		t.Fatalf("a refused request reached the card: %v", e.log)
	}
	// the refusal is not an action of the card
	if d.Last != nil {
		t.Fatalf("Last = %+v", d.Last)
	}
	// the lighting needs no flag and does not touch the capture function
	if got := d.SetRgbStatic(1, 2, 3, 50); got != ResultOK {
		t.Fatalf("rgb %d", got)
	}
	if e.opens != 0 || len(lamp.sets) == 0 {
		t.Fatal("the lighting must not open the capture function")
	}
}

func TestInvalidValues(t *testing.T) {
	e := healthyCard(t)
	d, lamp, _, _ := testDevice(t, e)
	for name, call := range map[string]func() uint8{
		"edid table low":  func() uint8 { return d.ReadEdidTable(true, -2) },
		"edid table high": func() uint8 { return d.ReadEdidTable(true, 7) },
		"edid mode":       func() uint8 { return d.SetEdidMode(true, "both") },
		"preset":          func() uint8 { return d.SetHdmiPreset(true, true, "1.4") },
		"gain channel":    func() uint8 { return d.SetAudioGain(true, "speakers", 0) },
		"gain high":       func() uint8 { return d.SetAudioGain(true, "hdmi", 31) },
		"gain low":        func() uint8 { return d.SetAudioGain(true, "headphones", -51) },
		"usb mode":        func() uint8 { return d.SetUsbMode(true, true, "8k") },
		"rgb red":         func() uint8 { return d.SetRgbStatic(256, 0, 0, 50) },
		"rgb green":       func() uint8 { return d.SetRgbStatic(0, -1, 0, 50) },
		"rgb brightness":  func() uint8 { return d.SetRgbStatic(0, 0, 0, 101) },
		"rgb brightness-": func() uint8 { return d.SetRgbStatic(0, 0, 0, -1) },
	} {
		if got := call(); got != ResultInvalid {
			t.Errorf("%s: %d", name, got)
		}
	}
	if e.opens != 0 || len(lamp.sets) != 0 {
		t.Fatal("an invalid value reached a device")
	}
}

func TestReadStatusFillsTheSnapshot(t *testing.T) {
	e := healthyCard(t)
	d, _, _, _ := testDevice(t, e)
	if got := d.ReadStatus(true); got != ResultOK {
		t.Fatalf("code %d, last %+v", got, d.Last)
	}
	if d.Firmware != "1.0.10.2" || d.instance.Firmware != "1.0.10.2" {
		t.Fatalf("firmware %q %q", d.Firmware, d.instance.Firmware)
	}
	if d.Capture == nil || d.Capture.ReadAt == "" || d.Capture.Hdmi == nil {
		t.Fatalf("capture %+v", d.Capture)
	}
	if _, err := time.Parse(time.RFC3339, d.Capture.ReadAt); err != nil {
		t.Fatalf("ReadAt %q: %v", d.Capture.ReadAt, err)
	}
	if d.Last == nil || d.Last.Name != "readStatus" || d.Last.Code != ResultOK || d.Last.Result != "ok" || d.Last.At == "" {
		t.Fatalf("last %+v", d.Last)
	}
	j := jsonOf(t, d)
	capture := j["Capture"].(map[string]interface{})
	if capture["Firmware"] != "1.0.10.2" || capture["WriteSupported"] != true || capture["ReadAt"] == "" {
		t.Fatalf("capture %v", capture)
	}
	hdmi := capture["Hdmi"].(map[string]interface{})
	timing := hdmi["Timing"].(map[string]interface{})
	if hdmi["Stable"] != true || timing["Width"] != float64(3840) || timing["Height"] != float64(2160) || timing["RefreshHz"] != 119.88 {
		t.Fatalf("hdmi %v", hdmi)
	}
	if capture["EdidMode"].(map[string]interface{})["Name"] != "merge" || capture["HdmiPreset"].(map[string]interface{})["Name"] != "2.1-144" {
		t.Fatalf("capture %v", capture)
	}
	if capture["UsbMode"].(map[string]interface{})["Mode"] != "4k144" {
		t.Fatalf("usb mode %v", capture["UsbMode"])
	}
	audio := capture["Audio"].(map[string]interface{})
	if audio["NonPcmUsb"] != false || audio["Gains"].(map[string]interface{})["hdmi"].(map[string]interface{})["Max"] != float64(30) {
		t.Fatalf("audio %v", audio)
	}
	if j["Last"].(map[string]interface{})["Result"] != "ok" {
		t.Fatalf("last %v", j["Last"])
	}
}

func TestReadStatusPartialAndFailing(t *testing.T) {
	e := healthyCard(t)
	e.values[cmdEdidModeGet] = nil
	d, _, _, _ := testDevice(t, e)
	if got := d.ReadStatus(true); got != ResultPartial {
		t.Fatalf("code %d", got)
	}
	if d.Capture == nil || d.Capture.Errors["edidMode"] == "" || d.Capture.Audio == nil {
		t.Fatalf("%+v", d.Capture)
	}
	if d.Last.Code != ResultPartial || d.Last.Result != "partial" {
		t.Fatalf("last %+v", d.Last)
	}

	// the card does not answer at all
	e = healthyCard(t)
	e.failControl[1] = syscall.EIO
	d, _, _, _ = testDevice(t, e)
	if got := d.ReadStatus(true); got != ResultFailed {
		t.Fatalf("code %d", got)
	}
	if d.Last.Code != ResultFailed || d.Last.Detail == "" || d.Firmware != "" {
		t.Fatalf("last %+v firmware %q", d.Last, d.Firmware)
	}

	// no card on the bus
	e = healthyCard(t)
	d, _, _, loc := testDevice(t, e)
	loc.err = ErrNoCard
	e.openErr = ErrNoCard
	if got := d.ReadStatus(true); got != ResultUnavailable {
		t.Fatalf("code %d", got)
	}
}

func TestSettingsUpdateTheSnapshotWithTheVerifiedValue(t *testing.T) {
	e := healthyCard(t)
	mode, hdr, gain, nonPcm, hdcp := byte(0), false, 0, false, true
	e.handlers[cmdEdidModeGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{mode}, false), nil }
	e.handlers[cmdEdidModeSet] = func(d []byte) ([]byte, error) { mode = d[0]; return responsePacket(d, false), nil }
	e.handlers[cmdHdrToSdrGet] = func([]byte) ([]byte, error) {
		if hdr {
			return responsePacket(le(1, 4), false), nil
		}
		return responsePacket(le(0, 4), false), nil
	}
	e.handlers[cmdHdrToSdrSet] = func(d []byte) ([]byte, error) { hdr = d[0] != 0; return responsePacket(d, false), nil }
	e.handlers[cmdAudioHeadphoneGet] = func([]byte) ([]byte, error) { return responsePacket(le(gain, 2), false), nil }
	e.handlers[cmdAudioHeadphoneSet] = func(d []byte) ([]byte, error) { gain = leInt(d[:2], true); return responsePacket(d, false), nil }
	e.handlers[cmdNonPcmGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{b2b(nonPcm)}, false), nil }
	e.handlers[cmdNonPcmSet] = func(d []byte) ([]byte, error) { nonPcm = d[0] != 0; return responsePacket(d, false), nil }
	e.handlers[cmdHdcpDetectionGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{b2b(hdcp)}, false), nil }
	e.handlers[cmdHdcpDetectionSet] = func(d []byte) ([]byte, error) { hdcp = d[0] != 0; return responsePacket(d, false), nil }
	d, _, _, _ := testDevice(t, e)

	// before the first full read: the snapshot only holds what was changed
	if got := d.SetEdidMode(true, "merge"); got != ResultOK {
		t.Fatalf("edid mode %d: %+v", got, d.Last)
	}
	if d.Capture == nil || d.Capture.EdidMode == nil || d.Capture.EdidMode.Name != "merge" || d.Capture.ReadAt != "" || d.Capture.UpdatedAt == "" {
		t.Fatalf("%+v", d.Capture)
	}
	if d.Capture.Hdmi != nil || d.Capture.Audio != nil {
		t.Fatalf("values that were never read are shown: %+v", d.Capture)
	}
	if d.Last.Name != "edidMode" || !d.Last.Changed || d.Last.Detail != "internal -> merge" {
		t.Fatalf("last %+v", d.Last)
	}
	if d.Firmware != "1.0.10.2" {
		t.Fatalf("firmware %q", d.Firmware)
	}

	if got := d.ReadStatus(true); got != ResultOK {
		t.Fatalf("read %d", got)
	}
	before := d.Capture // a published snapshot is never changed in place
	if got := d.SetHdrToSdr(true, true); got != ResultOK || d.Capture.HdrToSdr == nil || !*d.Capture.HdrToSdr {
		t.Fatalf("hdr %d %+v", got, d.Capture)
	}
	if before.HdrToSdr == nil || *before.HdrToSdr {
		t.Fatal("the published snapshot was changed in place")
	}
	if got := d.SetAudioGain(true, "headphones", 9); got != ResultOK || d.Capture.Audio.Gains["headphones"].Value != 9 || d.Capture.Audio.Gains["hdmi"].Max != 30 {
		t.Fatalf("gain %d %+v", got, d.Capture.Audio)
	}
	if before.Audio.Gains["headphones"].Value != 0 || before.Audio.Gains["headphones"].Min != -50 {
		t.Fatalf("the published audio state was changed in place: %+v", before.Audio.Gains)
	}
	if got := d.SetAudioBitstream(true, true); got != ResultOK || !*d.Capture.Audio.NonPcmUsb || *before.Audio.NonPcmUsb {
		t.Fatalf("bitstream %d", got)
	}
	if got := d.SetHdcpDetection(true, false); got != ResultOK || *d.Capture.HdcpDetection {
		t.Fatalf("hdcp %d", got)
	}
	if d.Capture.ReadAt != before.ReadAt {
		t.Fatal("a single change must not look like a new full read")
	}
	// an unchanged value is reported as unchanged
	if got := d.SetHdcpDetection(true, false); got != ResultOK || d.Last.Changed {
		t.Fatalf("hdcp again %d %+v", got, d.Last)
	}
	// a failing change keeps the old snapshot
	snapshot := d.Capture
	e.handlers[cmdHdrToSdrSet] = func(d []byte) ([]byte, error) { return ack(), nil } // accepted but not done
	if got := d.SetHdrToSdr(true, false); got != ResultFailed || d.Last.Detail == "" {
		t.Fatalf("failing change %d %+v", got, d.Last)
	}
	if d.Capture != snapshot {
		t.Fatal("a failed change replaced the snapshot")
	}
}

func b2b(v bool) byte {
	if v {
		return 1
	}
	return 0
}

func TestFirmwareGateAtDeviceLevel(t *testing.T) {
	e := healthyCard(t)
	e.setLong(cmdFirmware, append([]byte("1.0.9.9"), 0))
	d, _, _, _ := testDevice(t, e)
	if got := d.SetHdrToSdr(true, true); got != ResultFirmware {
		t.Fatalf("code %d", got)
	}
	if got := d.SetUsbMode(true, true, "4k60"); got != ResultFirmware {
		t.Fatalf("code %d", got)
	}
	if d.Last.Result != "firmware" || !strings.Contains(d.Last.Detail, "1.0.9.9") {
		t.Fatalf("last %+v", d.Last)
	}
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("writes %v", w)
	}
}

func TestHdmiPresetAndUsbModeAtDeviceLevel(t *testing.T) {
	e := healthyCard(t)
	code := byte(0)
	e.handlers[cmdHdmiPresetGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{code}, false), nil }
	e.handlers[cmdHdmiPresetSet] = func(d []byte) ([]byte, error) { return responsePacket(d, false), nil }
	e.handlers[cmdRestart] = func([]byte) ([]byte, error) {
		code = e.sent[len(e.sent)-2].data[0]
		return nil, syscall.ENODEV
	}
	index := 1
	e.handlers[cmdUsbDescriptorGet] = func([]byte) ([]byte, error) {
		payload := make([]byte, 132)
		copy(payload, []byte{1, 0, 0, 0})
		payload[4] = byte(index)
		return responsePacket(payload, true), nil
	}
	e.handlers[cmdUsbDescriptorSet] = func(d []byte) ([]byte, error) { index = int(d[4]); return nil, syscall.ENODEV }
	e.closeErr = syscall.ENODEV
	d, _, _, _ := testDevice(t, e, card5(), Identity{Address: 6, VideoDevice: "/dev/video0"}, Identity{Address: 6, VideoDevice: "/dev/video0"},
		Identity{Address: 6, VideoDevice: "/dev/video0"}, Identity{Address: 6, VideoDevice: "/dev/video0"}, Identity{Address: 7, VideoDevice: "/dev/video0"})
	if got := d.SetHdmiPreset(true, true, "2.1-120"); got != ResultOK {
		t.Fatalf("preset %d: %+v", got, d.Last)
	}
	if d.Capture == nil || d.Capture.HdmiPreset == nil || d.Capture.HdmiPreset.Name != "2.1-120" || d.Capture.Usb == nil || d.Capture.Usb.Address != 6 {
		t.Fatalf("%+v", d.Capture)
	}
	if d.Last.Name != "hdmiPreset" || !d.Last.Changed || d.Last.Detail != "2.1-144 -> 2.1-120" {
		t.Fatalf("last %+v", d.Last)
	}
	// the locator moves on: a USB mode switch finds yet another address
	if got := d.SetUsbMode(true, true, "4k60"); got != ResultOK {
		t.Fatalf("usb mode %d: %+v", got, d.Last)
	}
	if d.Capture.UsbMode == nil || d.Capture.UsbMode.Mode != "4k60" || d.Capture.Usb.Address != 7 {
		t.Fatalf("%+v", d.Capture)
	}
}

// a second command while one runs is refused, not queued
func TestBusy(t *testing.T) {
	e := healthyCard(t)
	started, release := make(chan struct{}, 1), make(chan struct{})
	e.handlers[cmdFirmware] = func([]byte) ([]byte, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return responsePacket(append([]byte(SupportedWriteFirmware), 0), true), nil
	}
	d, _, _, _ := testDevice(t, e)
	done := make(chan uint8, 1)
	go func() { done <- d.ReadStatus(true) }()
	<-started
	if got := d.ReadStatus(true); got != ResultBusy {
		t.Fatalf("second command: %d", got)
	}
	if got := d.SetHdrToSdr(true, true); got != ResultBusy {
		t.Fatalf("setting during a command: %d", got)
	}
	if !jsonOf(t, d)["Busy"].(bool) {
		t.Fatal("Busy not shown")
	}
	// the lighting does not wait for the capture side
	if got := d.SetRgbStatic(1, 2, 3, 4); got != ResultOK {
		t.Fatalf("rgb during a command: %d", got)
	}
	close(release)
	if got := <-done; got != ResultOK {
		t.Fatalf("first command: %d", got)
	}
	if jsonOf(t, d)["Busy"].(bool) {
		t.Fatal("Busy still shown")
	}
	if got := d.ReadStatus(true); got != ResultOK {
		t.Fatalf("after the first one: %d", got)
	}
	if e.opens != 2 {
		t.Fatalf("sessions %d: the refused commands must not open one", e.opens)
	}
}

func TestJSONIsRaceFree(t *testing.T) {
	e := healthyCard(t)
	hdr := false
	e.handlers[cmdHdrToSdrGet] = func([]byte) ([]byte, error) {
		if hdr {
			return responsePacket(le(1, 4), false), nil
		}
		return responsePacket(le(0, 4), false), nil
	}
	e.handlers[cmdHdrToSdrSet] = func(d []byte) ([]byte, error) { hdr = d[0] != 0; return responsePacket(d, false), nil }
	d, _, _, _ := testDevice(t, e)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					if _, err := json.Marshal(d); err != nil {
						t.Error(err)
						return
					}
				}
			}
		}()
	}
	for i := 0; i < 20; i++ {
		d.ReadStatus(true)
		d.SetHdrToSdr(true, i%2 == 0)
		d.SetRgbStatic(i, 0, 0, 50)
	}
	close(stop)
	wg.Wait()
}

// ---- the lighting -----------------------------------------------------------------------------------------------------

func TestRgbMethods(t *testing.T) {
	d, lamp, _, _ := testDevice(t, healthyCard(t))
	if got := d.SetRgbStatic(0, 160, 255, 30); got != ResultOK {
		t.Fatalf("code %d", got)
	}
	if d.Rgb.Mode != "static" || d.Rgb.Color != "#00a0ff" || d.Rgb.Brightness != 30 || d.Rgb.UpdatedAt == "" {
		t.Fatalf("%+v", d.Rgb)
	}
	if got := d.SetRgbAutonomous(); got != ResultOK || d.Rgb.Mode != "autonomous" {
		t.Fatalf("autonomous %d %+v", got, d.Rgb)
	}
	if last := lamp.sets[len(lamp.sets)-1]; hexSpaced(last) != "06 01" {
		t.Fatalf("last report %s", hexSpaced(last))
	}
	if got := d.ReadRgb(); got != ResultOK || d.Rgb.Lamps != 10 {
		t.Fatalf("read %d %+v", got, d.Rgb)
	}
	// a failing device
	lamp.failSet[len(lamp.sets)] = errors.New("pipe")
	if got := d.SetRgbAutonomous(); got != ResultFailed {
		t.Fatalf("failing report %d", got)
	}
	if d.Rgb.Mode != "autonomous" {
		t.Fatalf("the failed change was recorded: %+v", d.Rgb)
	}
}

func TestRgbGlobalStaticColor(t *testing.T) {
	d, lamp, _, _ := testDevice(t, healthyCard(t))
	// nothing pushed yet
	if d.UpdateRgbProfile(-1, "static") != 0 {
		t.Fatal("applied a colour that was never given")
	}
	profile := rgb.Profile{Brightness: 0.5, StartColor: rgb.Color{Red: 255, Green: 128.4, Blue: 0.2}}
	if d.UpdateRgbProfileData("static", profile) != 1 {
		t.Fatal("static profile refused")
	}
	if len(lamp.sets) != 0 {
		t.Fatal("storing the colour must not write to the lighting")
	}
	if d.UpdateRgbProfile(-1, "static") != 1 {
		t.Fatal("not applied")
	}
	if d.Rgb.Color != "#ff8000" || d.Rgb.Brightness != 50 || d.Rgb.Mode != "static" {
		t.Fatalf("%+v", d.Rgb)
	}
	// effects are not possible on the card's lighting
	for _, name := range []string{"rainbow", "off", "", "Static"} {
		if d.UpdateRgbProfile(-1, name) != 0 || d.UpdateRgbProfileData(name, profile) != 0 {
			t.Errorf("profile %q accepted", name)
		}
	}
	// out of range values are clamped
	d.UpdateRgbProfileData("static", rgb.Profile{Brightness: 3, StartColor: rgb.Color{Red: 999, Green: -5, Blue: 1}})
	if d.UpdateRgbProfile(-1, "static") != 1 || d.Rgb.Color != "#ff0001" || d.Rgb.Brightness != 100 {
		t.Fatalf("%+v", d.Rgb)
	}
}

func TestRgbUnavailable(t *testing.T) {
	e := healthyCard(t)
	c, _, _ := testCard(t, e)
	d := newDevice("SN123", c) // no lighting
	d.Rgb.Error = "not recognized"
	for name, got := range map[string]uint8{
		"static": d.SetRgbStatic(1, 2, 3, 4), "autonomous": d.SetRgbAutonomous(), "read": d.ReadRgb(),
	} {
		if got != ResultUnavailable {
			t.Errorf("%s: %d", name, got)
		}
	}
	if d.UpdateRgbProfileData("static", rgb.Profile{}) != 1 || d.UpdateRgbProfile(-1, "static") != 0 {
		t.Fatal("global colour without lighting")
	}
	// the capture side works without the lighting
	if got := d.ReadStatus(true); got != ResultOK {
		t.Fatalf("read %d", got)
	}
	if jsonOf(t, d)["Rgb"].(map[string]interface{})["Error"] != "not recognized" {
		t.Fatal("reason not shown")
	}
}

// ---- stopping ---------------------------------------------------------------------------------------------------------

func TestStopAndStopDirty(t *testing.T) {
	e := healthyCard(t)
	d, _, handle, _ := testDevice(t, e)
	d.ReadStatus(true)
	d.Stop()
	if handle.closed != 1 {
		t.Fatalf("handle closed %d times", handle.closed)
	}
	if got := d.ReadStatus(true); got != ResultStopped {
		t.Fatalf("after Stop: %d", got)
	}
	if got := d.SetRgbStatic(1, 2, 3, 4); got != ResultUnavailable {
		t.Fatalf("lighting after Stop: %d", got)
	}
	if e.opens != 1 {
		t.Fatalf("sessions %d", e.opens)
	}
	if got := d.StopDirty(); got != 2 {
		t.Fatalf("StopDirty returned %d", got)
	}
	d.Stop()
	if handle.closed != 1 {
		t.Fatalf("handle closed %d times after Stop, StopDirty and Stop", handle.closed)
	}

	// StopDirty on its own
	d, _, handle, _ = testDevice(t, healthyCard(t))
	if got := d.StopDirty(); got != 2 || handle.closed != 1 {
		t.Fatalf("StopDirty %d, closed %d", got, handle.closed)
	}
}

// Stop during a command: the command stops at its next wait, the card is given back, the handle is closed
func TestStopAbortsARunningCommand(t *testing.T) {
	e := healthyCard(t)
	e.handlers[cmdHdmiPresetGet] = func([]byte) ([]byte, error) { return responsePacket([]byte{0}, false), nil }
	e.handlers[cmdHdmiPresetSet] = func(d []byte) ([]byte, error) { return responsePacket(d, false), nil }
	e.handlers[cmdRestart] = func([]byte) ([]byte, error) { return ack(), nil }
	loc := &emuLocator{ids: []Identity{card5()}}
	card := NewCard(e, loc) // real waiting
	d := newDevice("SN123", card)
	handle := &fakeHandle{}
	lamp := newFakeLamp(10)
	array, _ := openFake(t, lamp)
	d.setLamp(array, handle)

	before := runtime.NumGoroutine()
	done := make(chan uint8, 1)
	go func() { done <- d.SetHdmiPreset(true, true, "2.0") }()
	deadline := time.Now().Add(5 * time.Second)
	for len(e.sentData(cmdRestart)) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	stopped := make(chan struct{})
	go func() { d.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not return")
	}
	if got := <-done; got != ResultStopped && got != ResultFailed {
		t.Fatalf("the aborted command returned %d", got)
	}
	if e.opens != e.closes {
		t.Fatalf("session left open: %v", e.events)
	}
	if handle.closed != 1 {
		t.Fatalf("handle closed %d", handle.closed)
	}
	// no goroutine is left behind
	deadline = time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("goroutines: %d before, %d after", before, after)
	}
}

func TestDeviceSerial(t *testing.T) {
	for name, tc := range map[string]struct {
		src  fakeSerial
		want string
	}{
		"plain":      {fakeSerial{serial: "ABC-123"}, "ABC-123"},
		"empty":      {fakeSerial{}, "54611"},
		"error":      {fakeSerial{err: errors.New("no")}, "54611"},
		"slash":      {fakeSerial{serial: "/dev/hidraw3"}, "54611"},
		"whitespace": {fakeSerial{serial: "a b"}, "54611"},
	} {
		if got := deviceSerial(tc.src, RgbProductID); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestResultNamesAreComplete(t *testing.T) {
	for code := ResultOK; code <= ResultPartial; code++ {
		if resultNames[code] == "" {
			t.Errorf("code %d has no name", code)
		}
	}
}

func TestEdidReadsFillTheSnapshot(t *testing.T) {
	e := healthyCard(t)
	table := testEdid(1)
	edidStore(e, map[int][]byte{0: table, 3: testEdid(0)})
	e.handlers[cmdHdmiRxEdidRead] = func(data []byte) ([]byte, error) {
		index := 0
		if data[0] == 1 {
			index = leInt(data[4:6], false)/128 - 1
		}
		return responsePacket(table[index*128:(index+1)*128], true), nil
	}
	d, _, _, _ := testDevice(t, e)
	if got := d.ReadEdidTable(true, -1); got != ResultOK {
		t.Fatalf("table %d: %+v", got, d.Last)
	}
	if d.Edid.Table == nil || d.Edid.Table.PresetName != "2.1-144" || d.Edid.Table.Info.ExtensionBlocks != 1 || d.Edid.ReadAt == "" || d.Edid.Live != nil {
		t.Fatalf("%+v", d.Edid)
	}
	if got := d.ReadEdidLive(true); got != ResultOK {
		t.Fatalf("live %d: %+v", got, d.Last)
	}
	if d.Edid.Live == nil || d.Edid.Live.Mode != "merge" || len(d.Edid.Live.Info.AudioFormats) != 2 || d.Edid.Table == nil {
		t.Fatalf("%+v", d.Edid)
	}
	if got := d.ReadEdidTable(true, 3); got != ResultOK || d.Edid.Table.Preset != 3 || d.Edid.Table.PresetName != "1.4" {
		t.Fatalf("preset 3: %d %+v", got, d.Edid.Table)
	}
	j := jsonOf(t, d)["Edid"].(map[string]interface{})
	if j["Table"] == nil || j["Live"] == nil || j["ReadAt"] == "" {
		t.Fatalf("%v", j)
	}
	// a damaged table is an error and keeps the last good one
	good := d.Edid.Table
	edidStore(e, map[int][]byte{2: func() []byte { b := testEdid(0); b[3] ^= 1; return b }()})
	if got := d.ReadEdidTable(true, 2); got != ResultFailed || d.Edid.Table != good {
		t.Fatalf("damaged table %d", got)
	}
	// the Find of the card is the locator's
	if id, err := d.card.Find(); err != nil || id.Address != 5 {
		t.Fatalf("%+v %v", id, err)
	}
}

// the real system calls, on a regular file: no device is involved
func TestRealSysOnARegularFile(t *testing.T) {
	sys := realSys()
	path := t.TempDir() + "/f"
	if _, err := sys.open(path); err == nil {
		t.Fatal("opened a file that does not exist")
	}
	if err := os.WriteFile(path, []byte("0123456789abcdefgh"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := sys.open(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 18)
	if n, err := sys.read(fd, buf); err != nil || n != 18 || string(buf[:4]) != "0123" {
		t.Fatalf("read %d %v", n, err)
	}
	// a regular file does not know the usbfs ioctls
	ifno := uint32(0)
	if _, err := sys.ioctl(fd, usbfsClaimInterface, unsafe.Pointer(&ifno)); !errors.Is(err, syscall.ENOTTY) {
		t.Fatalf("ioctl on a regular file: %v", err)
	}
	if err := sys.close(fd); err != nil {
		t.Fatal(err)
	}
	if err := sys.close(fd); err == nil {
		t.Fatal("closed twice")
	}
	if tr := NewUsbfsTransport("X"); tr.loc.serial != "X" || tr.loc.root != "/sys/bus/usb/devices" || tr.loc.devRoot != "/dev/bus/usb" {
		t.Fatalf("%+v", tr.loc)
	}
}
