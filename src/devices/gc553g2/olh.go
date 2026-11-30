package gc553g2

// OpenLinkHub integration of the AVerMedia Live Gamer Ultra 2.1 (GC553G2).
//
// The device registers through its lighting function (07ca:d553, a HID LampArray): that is what the HID enumeration
// of the devices package sees. The capture function (07ca:2553) is reached through usbfs and is found by the USB serial
// number the two share (see usbfs.go).
//
// What this driver never does:
//   - It does not talk to the card on its own. There is no monitor, no polling: reading the card takes it away from
//     the video driver for a moment, which cuts the picture in a capture program (OBS). Every value in the JSON of the
//     device comes from an explicit read (ReadStatus, ReadEdidTable, ReadEdidLive) or from the verified result of an
//     explicit change; Status.ReadAt tells when.
//   - Every method that talks to the capture function takes interruptOk and refuses without it (ResultInterruptRequired).
//     The two that make the card restart (SetHdmiPreset, SetUsbMode) also take restartOk.
//   - Settings are only written on firmware SupportedWriteFirmware (see card.go). Firmware updates, factory resets and
//     writing EDID tables are not part of this driver: use AVerMedia's software for firmware updates.
//
// The lighting does not interrupt the video and takes no flag. The card keeps its own effect until SetRgbStatic takes
// the lighting over; SetRgbAutonomous gives it back. SetRgbEffect selects one of the card's own presets through the
// second HID interface of the lighting function. The driver does not touch the lighting when it starts or stops. Every
// lighting operation holds the exclusive lock of its hidraw node (see hidlock.go).
//
// Automatic VRR (SetAutoVrr) cannot be read from the card: Capture.AutoVrr is what OpenLinkHub last set, marked as such. It
// is kept per card in database/profiles/gc553g2-<serial>.json and loaded at Init (autovrr_store.go); nothing is sent then.
//
// Exported methods of Device (all return one of the Result codes):
//
//	ReadStatus(interruptOk)                             read the card (Capture)
//	ReadEdidTable(interruptOk, preset)                  read the stored EDID table of a preset (-1: the active one)
//	ReadEdidLive(interruptOk)                           read the EDID the card offers its HDMI source
//	SetEdidMode(interruptOk, mode)                      merge, copy, internal
//	SetHdmiPreset(interruptOk, restartOk, preset)       2.1-144, 2.1-120, 2.0 (the card restarts)
//	SetHdrToSdr(interruptOk, on)
//	SetAudioGain(interruptOk, channel, gain)            hdmi, headphones, microphone, controller
//	SetAudioBitstream(interruptOk, on)                  non-PCM audio on the USB side
//	SetHdcpDetection(interruptOk, on)
//	SetUsbMode(interruptOk, restartOk, mode)            4k60, 4k144 (the card re-enumerates)
//	SetAutoVrr(interruptOk, on)                         Automatic VRR (write only, the card's acknowledgement is checked)
//	ReadRgb(), SetRgbStatic(r, g, b, brightness), SetRgbAutonomous(), SetRgbEffect(name)   the lighting
//	UpdateRgbProfileData("static", profile), UpdateRgbProfile(_, "static")   the global static colour of OpenLinkHub

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/rgb"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/sstallion/go-hid"
)

const (
	templateName = "gc553g2.html"
	productName  = "AVerMedia Live Gamer Ultra 2.1"
)

// Result codes of the methods
const (
	ResultOK                uint8 = iota + 1 // done
	ResultFailed                             // failed (see the log and Last.Detail)
	ResultInterruptRequired                  // refused: interruptOk is missing, the video capture would be interrupted
	ResultRestartRequired                    // refused: restartOk is missing, the card would restart
	ResultInvalid                            // refused: a value is out of range or unknown
	ResultFirmware                           // refused: settings are only written on firmware 1.0.10.2
	ResultBusy                               // refused: another command to the card is still running
	ResultUnavailable                        // the card or its lighting cannot be reached
	ResultStopped                            // the device is stopped
	ResultPartial                            // the card was read, but some values could not be
)

// resultNames are the names of the codes in Last.Result
var resultNames = map[uint8]string{
	ResultOK: "ok", ResultFailed: "failed", ResultInterruptRequired: "interruptRequired", ResultRestartRequired: "restartRequired",
	ResultInvalid: "invalid", ResultFirmware: "firmware", ResultBusy: "busy", ResultUnavailable: "unavailable",
	ResultStopped: "stopped", ResultPartial: "partial",
}

// logEvent writes to the OpenLinkHub log. Tests replace it: the logger needs the service configuration.
var logEvent = func(level string, fields logger.Fields, msg string) {
	entry := logger.Log(fields)
	switch level {
	case "error":
		entry.Error(msg)
	case "warn":
		entry.Warn(msg)
	default:
		entry.Info(msg)
	}
}

// handle is the opened HID device: closing it is all this file needs (tests replace it)
type handle interface{ Close() error }

// serialSource is what deviceSerial reads the USB serial from (*hid.Device)
type serialSource interface{ GetSerialNbr() (string, error) }

// Action is the outcome of the last command that was sent to the card
type Action struct {
	Name    string
	Code    uint8
	Result  string // the name of the code
	Changed bool   // the card's value was different and has been changed
	Detail  string // what changed, or why it failed
	At      string // RFC 3339, UTC
}

// EdidReads are the last EDID reads: the stored table of a preset and the EDID offered to the HDMI source
type EdidReads struct {
	Table  *EdidTable
	Live   *EdidLive
	ReadAt string
}

// RgbState is the lighting of the card
type RgbState struct {
	Available   bool   // the LampArray was found and recognized
	Error       string // why it is not
	Lamps       int
	Kind        uint32
	MinUpdateUs uint32
	Mode        string // static, animated:<effect>, autonomous or native:<preset>
	Color       string // #rrggbb of the last colour set by EverHub
	Brightness  int    // percent
	Speed       int    // 1–100 for animated effects
	UpdatedAt   string
	// the card's own lighting presets (second HID interface of the lighting function)
	NativeAvailable bool     // the preset interface was found and recognized
	NativeError     string   // why it was not
	NativeEffects   []string // the presets SetRgbEffect takes; empty when they are not available
}

// Device is the capture card
type Device struct {
	Product          string
	Serial           string
	Firmware         string // from the last read; empty until the card was read
	ProductId        uint16 // the lighting function, the one the device is registered by
	CaptureProductId uint16 // the capture function
	Template         string
	Capture          *Status   // the last read of the card, nil before the first one
	Edid             EdidReads // the last EDID reads
	Rgb              RgbState  // the lighting
	Last             *Action   // the last command to the card, nil before the first one
	Busy             bool      // a command to the card is running
	WriteFirmware    string    // the only firmware settings are written on
	EdidModes        []string  // the values SetEdidMode takes
	HdmiPresets      []string  // the values SetHdmiPreset takes
	UsbModes         []string  // the values SetUsbMode takes
	AudioGains       map[string]AudioGainRange
	// FirmwareUpdateExternal is always true: firmware updates, factory resets and EDID writes are not done by OpenLinkHub
	FirmwareUpdateExternal bool
	// the capture function is only used after an explicit action; this says what that costs
	InterruptsVideo bool // always true: reading or changing the card cuts the video capture for a moment

	card          *Card
	cmd           sync.Mutex // one command to the card at a time (TryLock: a second one is refused as busy)
	rgbMu         sync.Mutex // the lighting and the HID handle
	lamp          *LampArray
	animation     *lightingAnimation
	dev           handle
	native        *NativeRgb
	nativeDev     handle
	video         VideoSource
	mutex         sync.Mutex // guards the exported state above
	instance      *common.Device
	stopChan      chan struct{}
	stopOnce      sync.Once
	closeOnce     sync.Once
	pendingColor  [3]uint8 // the global static colour OpenLinkHub pushed (UpdateRgbProfileData)
	pendingBright int
	havePending   bool
}

// deviceView is the JSON of the device: the exported fields, read under the lock
type deviceView Device

// MarshalJSON reads the state under the lock: the device is read by the pages while commands run
func (d *Device) MarshalJSON() ([]byte, error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return json.Marshal((*deviceView)(d))
}

// deviceSerial is the serial a device is registered with: the USB serial string of the opened HID device. A serial the
// pages would refuse (empty, or with characters outside letters, digits and dashes) is replaced by the product id.
func deviceSerial(src serialSource, productId uint16) string {
	fallback := strconv.Itoa(int(productId))
	serial, err := src.GetSerialNbr()
	if err != nil || serial == "" {
		logEvent("warn", logger.Fields{"error": err, "productId": productId}, "GC553G2: no USB serial, using the product id")
		return fallback
	}
	if !common.AlphanumericDashRegex.MatchString(serial) {
		logEvent("warn", logger.Fields{"serial": serial, "productId": productId}, "GC553G2: USB serial has unsupported characters, using the product id")
		return fallback
	}
	return serial
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func newDevice(serial string, card *Card) *Device {
	d := &Device{
		Product:                productName,
		Serial:                 serial,
		ProductId:              RgbProductID,
		CaptureProductId:       CaptureProductID,
		Template:               templateName,
		WriteFirmware:          SupportedWriteFirmware,
		EdidModes:              EdidModeNames(),
		HdmiPresets:            HdmiPresetNames(),
		UsbModes:               UsbModeNames(),
		AudioGains:             AudioGainRanges(),
		FirmwareUpdateExternal: true,
		InterruptsVideo:        true,
		Rgb:                    RgbState{NativeEffects: []string{}},
		card:                   card,
		stopChan:               make(chan struct{}),
	}
	d.instance = &common.Device{
		ProductType: common.ProductTypeGC553G2,
		Product:     d.Product,
		Serial:      d.Serial,
		Image:       "icon-device.svg",
		Instance:    d,
		ProductId:   RgbProductID,
	}
	return d
}

// Init initialises the card through its lighting function (07ca:d553). The key is the USB serial the devices package
// read; it is used as it comes (deviceSerial checks it) and the capture function is looked up by the same serial.
func Init(vendorId, productId uint16, _, path string) *common.Device {
	dev, err := hid.OpenPath(path)
	if err != nil {
		logEvent("error", logger.Fields{"error": err, "vendorId": vendorId, "productId": productId}, "Unable to open HID device")
		return nil
	}
	usbSerial, _ := dev.GetSerialNbr()
	transport := NewUsbfsTransport(usbSerial)
	d := newDevice(deviceSerial(dev, productId), NewCard(transport, transport))
	// the card's video node, found by the same USB serial; reading it never detaches uvcvideo
	d.video = newV4l2Video(usbSerial)
	d.restoreAutoVrr() // what OpenLinkHub last set for Automatic VRR; nothing is sent to the card
	lookup, lampPath := hidNativeLookup(), ""
	if lamp, err := OpenLampArray(dev); err == nil {
		lamp.lock = realHidNodes.lockFor(path)
		d.setLamp(lamp, dev)
		lampPath = path
	} else {
		_ = dev.Close()
		// the interface the devices package picked is another one of the lighting function: look at all of them
		if errors.Is(err, ErrNotLampArray) {
			var lampDev nativeDevice
			if lamp, lampDev, lampPath, err = lookup.findLamp(usbSerial); err == nil {
				lamp.lock = realHidNodes.lockFor(lampPath)
				d.setLamp(lamp, lampDev)
			}
		}
		if err != nil {
			// the card itself still works without its lighting
			logEvent("warn", logger.Fields{"error": err, "serial": d.Serial}, "GC553G2: the lighting is not available")
			d.Rgb.Error = err.Error()
		}
	}
	// the card's own lighting presets are on another HID interface of the same device (not the LampArray's)
	if native, nativeDev, nativePath, err := lookup.find(usbSerial, lampPath); err != nil {
		logEvent("warn", logger.Fields{"error": err, "serial": d.Serial}, "GC553G2: the lighting presets are not available")
		d.Rgb.NativeError = err.Error()
	} else {
		native.lock = realHidNodes.lockFor(nativePath)
		d.setNative(native, nativeDev)
	}
	logEvent("info", logger.Fields{"serial": d.Serial, "product": d.Product}, "Device successfully initialized")
	return d.instance
}

// setLamp takes over the opened lighting
func (d *Device) setLamp(lamp *LampArray, dev handle) {
	d.rgbMu.Lock()
	d.lamp, d.dev = lamp, dev
	d.rgbMu.Unlock()
	d.mutex.Lock()
	d.Rgb.Available, d.Rgb.Error = true, ""
	d.Rgb.Lamps, d.Rgb.Kind, d.Rgb.MinUpdateUs = lamp.lamps, lamp.kind, lamp.minUpdateUs
	d.mutex.Unlock()
}

// setNative takes over the opened preset interface
func (d *Device) setNative(native *NativeRgb, dev handle) {
	d.rgbMu.Lock()
	d.native, d.nativeDev = native, dev
	d.rgbMu.Unlock()
	d.mutex.Lock()
	d.Rgb.NativeAvailable, d.Rgb.NativeError, d.Rgb.NativeEffects = true, "", NativeEffectNames()
	d.mutex.Unlock()
}

// hidNativeLookup looks for the preset interface through the HID enumeration
func hidNativeLookup() nativeLookup {
	return nativeLookup{
		enumerate: func(serial string) ([]string, error) {
			var paths []string
			err := hid.Enumerate(VendorID, RgbProductID, func(info *hid.DeviceInfo) error {
				if info.SerialNbr == serial {
					paths = append(paths, info.Path)
				}
				return nil
			})
			return paths, err
		},
		open: func(path string) (nativeDevice, error) {
			dev, err := hid.OpenPath(path)
			if err != nil {
				return nil, err
			}
			return dev, nil
		},
	}
}

// Stop ends the device. A command that is running is aborted at its next wait and finishes by handing the card back to
// the video driver; the HID handle of the lighting is closed. Nothing is written to the card.
func (d *Device) Stop() {
	d.halt()
	d.closeHandle()
	logEvent("info", logger.Fields{"serial": d.Serial, "product": d.Product}, "Device stopped")
}

// StopDirty ends the device after it was unplugged
func (d *Device) StopDirty() uint8 {
	d.halt()
	d.closeHandle()
	logEvent("info", logger.Fields{"serial": d.Serial, "product": d.Product}, "Device stopped (dirty)")
	return 2
}

// halt aborts a running command and waits until it has finished: after that nothing uses the card any more
func (d *Device) halt() {
	d.stopOnce.Do(func() {
		close(d.stopChan)
		if d.card != nil {
			d.card.Abort()
		}
	})
	d.cmd.Lock()
	d.cmd.Unlock() //nolint:staticcheck // waiting for a command in flight is the point
}

func (d *Device) stopped() bool {
	select {
	case <-d.stopChan:
		return true
	default:
		return false
	}
}

// closeHandle closes the HID handle of the lighting, once
func (d *Device) closeHandle() {
	d.closeOnce.Do(func() {
		d.rgbMu.Lock()
		defer d.rgbMu.Unlock()
		d.stopLightingAnimation()
		d.lamp, d.native = nil, nil
		for _, h := range []*handle{&d.dev, &d.nativeDev} {
			if *h != nil {
				if err := (*h).Close(); err != nil {
					logEvent("error", logger.Fields{"error": err}, "Unable to close HID device")
				}
				*h = nil
			}
		}
	})
}

// GetDeviceTemplate returns the template name; the modern UI picks the device page by it (there is no template file)
func (d *Device) GetDeviceTemplate() string { return d.Template }

// Snapshot is the state the pages read (the same as the JSON of the device)
func (d *Device) Snapshot() interface{} { return d }

// ---- running commands to the card -------------------------------------------------------------------------------------

// outcome is what a command reports back
type outcome struct {
	changed bool
	detail  string
	partial bool // reading worked, but not everything
}

// codeFor maps an error to a result code
func codeFor(err error) uint8 {
	var fw *FirmwareError
	switch {
	case errors.As(err, &fw):
		return ResultFirmware
	case errors.Is(err, ErrNoCard):
		return ResultUnavailable
	case errors.Is(err, ErrAborted):
		return ResultStopped
	default:
		return ResultFailed
	}
}

// runCard runs one command to the capture function: the flags must be given, only one command runs at a time, and the
// outcome is recorded in Last
func (d *Device) runCard(name string, interruptOk, restartOk, restarts bool, fn func() (outcome, error)) uint8 {
	switch {
	case d.stopped():
		return ResultStopped
	case !interruptOk:
		return ResultInterruptRequired
	case restarts && !restartOk:
		return ResultRestartRequired
	case !d.cmd.TryLock():
		return ResultBusy
	}
	defer d.cmd.Unlock()
	d.setBusy(true)
	defer d.setBusy(false)

	out, err := fn()
	code := ResultOK
	detail := out.detail
	switch {
	case err != nil:
		code = codeFor(err)
		detail = err.Error()
		logEvent("error", logger.Fields{"serial": d.Serial, "action": name, "error": err}, "GC553G2: command failed")
	case out.partial:
		code = ResultPartial
	}
	d.record(Action{Name: name, Code: code, Changed: out.changed, Detail: detail})
	return code
}

func (d *Device) setBusy(v bool) {
	d.mutex.Lock()
	d.Busy = v
	d.mutex.Unlock()
}

func (d *Device) record(a Action) {
	a.Result, a.At = resultNames[a.Code], now()
	d.mutex.Lock()
	d.Last = &a
	d.mutex.Unlock()
}

// update replaces the snapshot of the card by a changed copy. fn changes the copy; it replaces what it changes (the
// published snapshot is read by the pages and is never changed in place).
func (d *Device) update(fn func(st *Status)) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	next := Status{Errors: map[string]string{}}
	if d.Capture != nil {
		next = *d.Capture
	}
	fn(&next)
	next.UpdatedAt = now()
	d.Capture = &next
	if next.Firmware != "" {
		d.Firmware = next.Firmware
		if d.instance != nil {
			d.instance.Firmware = next.Firmware
		}
	}
}

// ---- reads ------------------------------------------------------------------------------------------------------------

// ReadStatus reads the card: firmware, HDMI input, EDID mode and preset, HDR-to-SDR, audio, HDCP detection, USB mode.
// It takes the card away from the video driver for a moment (interruptOk).
func (d *Device) ReadStatus(interruptOk bool) uint8 {
	return d.runCard("readStatus", interruptOk, false, false, func() (outcome, error) {
		st, err := d.card.ReadStatus()
		if err != nil {
			return outcome{}, err
		}
		st.ReadAt = now()
		if st.Firmware == "" {
			// not even the firmware could be read: the card does not answer
			d.mutex.Lock()
			d.keepAutoVrr(st)
			d.Capture = st
			d.mutex.Unlock()
			return outcome{}, fmt.Errorf("the card did not answer: %v", st.Errors)
		}
		d.mutex.Lock()
		d.keepAutoVrr(st)
		d.Capture = st
		d.Firmware = st.Firmware
		if d.instance != nil {
			d.instance.Firmware = st.Firmware
		}
		d.mutex.Unlock()
		if len(st.Errors) > 0 {
			return outcome{partial: true, detail: fmt.Sprintf("%d values could not be read", len(st.Errors))}, nil
		}
		return outcome{}, nil
	})
}

// keepAutoVrr carries what OpenLinkHub set for Automatic VRR over to a new read of the card: the card cannot tell it.
// The caller holds d.mutex.
func (d *Device) keepAutoVrr(st *Status) {
	if d.Capture != nil {
		st.AutoVrr = d.Capture.AutoVrr
	}
}

// ReadEdidTable reads the EDID table stored in the card for a preset 0 to 6, or for the active preset with -1
func (d *Device) ReadEdidTable(interruptOk bool, preset int) uint8 {
	if preset < -1 || preset >= edidPresetSlots {
		return ResultInvalid
	}
	return d.runCard("readEdidTable", interruptOk, false, false, func() (outcome, error) {
		table, err := d.card.ReadEdidTable(preset)
		if err != nil {
			return outcome{}, err
		}
		d.mutex.Lock()
		d.Edid.Table, d.Edid.ReadAt = table, now()
		d.mutex.Unlock()
		return outcome{detail: table.PresetName}, nil
	})
}

// ReadEdidLive reads the EDID the card offers its HDMI source
func (d *Device) ReadEdidLive(interruptOk bool) uint8 {
	return d.runCard("readEdidLive", interruptOk, false, false, func() (outcome, error) {
		live, err := d.card.ReadEdidLive()
		if err != nil {
			return outcome{}, err
		}
		d.mutex.Lock()
		d.Edid.Live, d.Edid.ReadAt = live, now()
		d.mutex.Unlock()
		return outcome{detail: live.Mode}, nil
	})
}

// ---- settings ---------------------------------------------------------------------------------------------------------

// SetEdidMode selects merge, copy or internal
func (d *Device) SetEdidMode(interruptOk bool, mode string) uint8 {
	if _, ok := edidModeCode(mode); !ok {
		return ResultInvalid
	}
	return d.runCard("edidMode", interruptOk, false, false, func() (outcome, error) {
		r, err := d.card.SetEdidMode(mode)
		if err != nil {
			return outcome{}, err
		}
		d.update(func(st *Status) {
			if r.Firmware != "" {
				st.Firmware, st.WriteSupported = r.Firmware, r.Firmware == SupportedWriteFirmware
			}
			st.EdidMode = &EdidModeState{Code: r.Code, Name: r.Mode}
		})
		return outcome{changed: r.Changed, detail: r.PreviousMode + " -> " + r.Mode}, nil
	})
}

// SetHdmiPreset selects 2.1-144, 2.1-120 or 2.0. The card restarts (restartOk) and is read again after it is back.
func (d *Device) SetHdmiPreset(interruptOk, restartOk bool, preset string) uint8 {
	if _, ok := hdmiPresetBase(preset); !ok {
		return ResultInvalid
	}
	return d.runCard("hdmiPreset", interruptOk, restartOk, true, func() (outcome, error) {
		r, err := d.card.SetHdmiPreset(preset)
		if err != nil {
			return outcome{}, err
		}
		d.update(func(st *Status) {
			st.Firmware, st.WriteSupported = r.Firmware, r.Firmware == SupportedWriteFirmware
			st.HdmiPreset = &PresetState{Code: r.Code, Name: r.Preset}
			if r.Usb != nil {
				usb := *r.Usb
				st.Usb = &usb
			}
		})
		return outcome{changed: r.Changed, detail: r.PreviousPreset + " -> " + r.Preset}, nil
	})
}

func (d *Device) setSwitchValue(name string, interruptOk, on bool, set func(bool) (*SwitchResult, error), apply func(st *Status, on bool)) uint8 {
	return d.runCard(name, interruptOk, false, false, func() (outcome, error) {
		r, err := set(on)
		if err != nil {
			return outcome{}, err
		}
		d.update(func(st *Status) { apply(st, r.Value) })
		return outcome{changed: r.Changed, detail: strconv.FormatBool(r.Before) + " -> " + strconv.FormatBool(r.Value)}, nil
	})
}

// SetHdrToSdr switches the HDR-to-SDR conversion of the card
func (d *Device) SetHdrToSdr(interruptOk, on bool) uint8 {
	return d.setSwitchValue("hdrToSdr", interruptOk, on, d.card.SetHdrToSdr, func(st *Status, v bool) { st.HdrToSdr = &v })
}

// SetAudioBitstream switches non-PCM audio on the USB side
func (d *Device) SetAudioBitstream(interruptOk, on bool) uint8 {
	return d.setSwitchValue("audioBitstream", interruptOk, on, d.card.SetAudioBitstream, func(st *Status, v bool) {
		audio := copyAudio(st.Audio)
		audio.NonPcmUsb = &v
		st.Audio = audio
	})
}

// SetHdcpDetection switches the HDCP detection of the card
func (d *Device) SetHdcpDetection(interruptOk, on bool) uint8 {
	return d.setSwitchValue("hdcpDetection", interruptOk, on, d.card.SetHdcpDetection, func(st *Status, v bool) { st.HdcpDetection = &v })
}

func copyAudio(a *AudioState) *AudioState {
	out := &AudioState{Gains: map[string]Gain{}}
	if a != nil {
		*out = *a
		out.Gains = make(map[string]Gain, len(a.Gains))
		for k, v := range a.Gains {
			out.Gains[k] = v
		}
	}
	return out
}

// SetAudioGain sets one mixer gain (hdmi, headphones, microphone, controller) in the range of that channel
func (d *Device) SetAudioGain(interruptOk bool, channel string, gain int) uint8 {
	ch, ok := audioChannelByName(channel)
	if !ok || gain < ch.Min || gain > ch.Max {
		return ResultInvalid
	}
	return d.runCard("audioGain", interruptOk, false, false, func() (outcome, error) {
		r, err := d.card.SetAudioGain(channel, gain)
		if err != nil {
			return outcome{}, err
		}
		d.update(func(st *Status) {
			audio := copyAudio(st.Audio)
			audio.Gains[channel] = Gain{Value: r.Value, Min: r.Min, Max: r.Max}
			st.Audio = audio
		})
		return outcome{changed: r.Changed, detail: fmt.Sprintf("%s %d -> %d", channel, r.Before, r.Value)}, nil
	})
}

// SetAutoVrr switches Automatic VRR. The card has no command to read the setting: only its acknowledgement is checked, and
// Capture.AutoVrr then holds the value OpenLinkHub set (Source "set"), which a later read of the card does not replace.
func (d *Device) SetAutoVrr(interruptOk, on bool) uint8 {
	return d.runCard("autoVrr", interruptOk, false, false, func() (outcome, error) {
		r, err := d.card.SetAutoVrr(on)
		if err != nil {
			return outcome{}, err
		}
		vrr := AutoVrrState{Value: r.Value, Source: "set", At: now()}
		d.update(func(st *Status) {
			st.Firmware, st.WriteSupported = r.Firmware, r.Firmware == SupportedWriteFirmware
			st.AutoVrr = &vrr
		})
		d.saveAutoVrr(vrr) // kept across a restart of OpenLinkHub (autovrr_store.go)
		state := "off"
		if r.Value {
			state = "on"
		}
		return outcome{detail: state + " (acknowledged by the card, it cannot be read back)"}, nil
	})
}

// SetUsbMode switches the USB descriptor: 4k60 or 4k144 (the 4K120/144 modes). The card re-enumerates on the bus
// (restartOk) and the mode is read back after it is back.
func (d *Device) SetUsbMode(interruptOk, restartOk bool, mode string) uint8 {
	valid := false
	for _, name := range UsbModeNames() {
		valid = valid || name == mode
	}
	if !valid {
		return ResultInvalid
	}
	return d.runCard("usbMode", interruptOk, restartOk, true, func() (outcome, error) {
		r, err := d.card.SetUsbMode(mode)
		if err != nil {
			return outcome{}, err
		}
		d.update(func(st *Status) {
			st.Firmware, st.WriteSupported = r.Firmware, r.Firmware == SupportedWriteFirmware
			st.UsbMode = &UsbModeState{Index: r.Index, Mode: r.Mode}
			if r.Usb != nil {
				usb := *r.Usb
				st.Usb = &usb
			}
		})
		return outcome{changed: r.Changed, detail: UsbModeName(r.IndexBefore) + " -> " + r.Mode}, nil
	})
}

// ---- lighting ---------------------------------------------------------------------------------------------------------

// ReadRgb reads the attributes of the LampArray again
func (d *Device) ReadRgb() uint8 {
	d.rgbMu.Lock()
	defer d.rgbMu.Unlock()
	if d.lamp == nil {
		return ResultUnavailable
	}
	info, err := d.lamp.Info()
	if err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: unable to read the lighting")
		return ResultFailed
	}
	d.mutex.Lock()
	d.Rgb.Lamps, d.Rgb.Kind, d.Rgb.MinUpdateUs = info.Lamps, info.Kind, info.MinUpdateUs
	d.mutex.Unlock()
	return ResultOK
}

// SetRgbStatic gives every LED one colour (0-255 per channel) at a brightness of 0 to 100 percent and takes the
// lighting over from the card
func (d *Device) SetRgbStatic(red, green, blue, brightness int) uint8 {
	for _, c := range []int{red, green, blue} {
		if c < 0 || c > 255 {
			return ResultInvalid
		}
	}
	if brightness < 0 || brightness > 100 {
		return ResultInvalid
	}
	d.rgbMu.Lock()
	defer d.rgbMu.Unlock()
	if d.lamp == nil {
		return ResultUnavailable
	}
	if err := d.lamp.SetColor(uint8(red), uint8(green), uint8(blue), brightness); err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: unable to set the lighting")
		return ResultFailed
	}
	d.stopLightingAnimation()
	d.mutex.Lock()
	d.Rgb.Mode, d.Rgb.Color, d.Rgb.Brightness, d.Rgb.UpdatedAt = "static", fmt.Sprintf("#%02x%02x%02x", red, green, blue), brightness, now()
	d.Rgb.Error = ""
	d.mutex.Unlock()
	return ResultOK
}

// SetRgbAutonomous gives the lighting back to the card's own effect
func (d *Device) SetRgbAutonomous() uint8 {
	d.rgbMu.Lock()
	defer d.rgbMu.Unlock()
	if d.lamp == nil {
		return ResultUnavailable
	}
	if err := d.lamp.Autonomous(); err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: unable to give the lighting back to the card")
		return ResultFailed
	}
	d.stopLightingAnimation()
	d.mutex.Lock()
	d.Rgb.Mode, d.Rgb.UpdatedAt = "autonomous", now()
	d.Rgb.Error = ""
	d.mutex.Unlock()
	return ResultOK
}

// SetRgbEffect selects one of the card's own lighting presets (NativeEffectNames) through the second HID interface of the
// lighting function. When OpenLinkHub had set a static colour through the LampArray, the lighting is first given back to
// the card, because the presets only show while the card runs its own lighting.
func (d *Device) SetRgbEffect(effect string) uint8 {
	if _, ok := nativeEffectCode(effect); !ok {
		return ResultInvalid
	}
	d.rgbMu.Lock()
	defer d.rgbMu.Unlock()
	if d.native == nil {
		return ResultUnavailable
	}
	d.mutex.Lock()
	handOver := d.Rgb.Mode == "static" || d.animation != nil
	d.mutex.Unlock()
	if handOver && d.lamp != nil {
		if err := d.lamp.Autonomous(); err != nil {
			logEvent("error", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: unable to give the lighting back to the card")
			return ResultFailed
		}
		d.stopLightingAnimation()
		d.mutex.Lock()
		d.Rgb.Mode, d.Rgb.UpdatedAt = "autonomous", now()
		d.mutex.Unlock()
	}
	if err := d.native.Send(effect); err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "effect": effect, "error": err}, "GC553G2: unable to select the lighting preset")
		return ResultFailed
	}
	d.mutex.Lock()
	d.Rgb.Mode, d.Rgb.UpdatedAt = "native:"+effect, now()
	if d.lamp != nil {
		d.Rgb.Error = ""
	}
	d.mutex.Unlock()
	return ResultOK
}

// UpdateRgbProfileData takes the colour of OpenLinkHub's global static colour ("static" is the only profile the
// lighting of the card has). It is applied by UpdateRgbProfile. 1 = taken, 0 = refused.
func (d *Device) UpdateRgbProfileData(profileName string, profile rgb.Profile) uint8 {
	if profileName != "static" {
		return 0
	}
	clamp := func(v float64) uint8 {
		switch {
		case v < 0:
			return 0
		case v > 255:
			return 255
		}
		return uint8(v + 0.5)
	}
	brightness := int(profile.Brightness*100 + 0.5)
	if brightness < 0 {
		brightness = 0
	}
	if brightness > 100 {
		brightness = 100
	}
	d.mutex.Lock()
	d.pendingColor = [3]uint8{clamp(profile.StartColor.Red), clamp(profile.StartColor.Green), clamp(profile.StartColor.Blue)}
	d.pendingBright, d.havePending = brightness, true
	d.mutex.Unlock()
	return 1
}

// UpdateRgbProfile applies the global static colour. Other profiles (effects) are not possible on the card's lighting:
// 0 = refused, 1 = applied.
func (d *Device) UpdateRgbProfile(_ int, profile string) uint8 {
	if profile != "static" {
		return 0
	}
	d.mutex.Lock()
	c, b, ok := d.pendingColor, d.pendingBright, d.havePending
	d.mutex.Unlock()
	if !ok {
		return 0
	}
	if d.SetRgbStatic(int(c[0]), int(c[1]), int(c[2]), b) != ResultOK {
		return 0
	}
	return 1
}
