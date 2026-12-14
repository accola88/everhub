package scufomega

// Package: SCUF OMEGA (wireless receiver 1b1c:3a2a / 3a29, wired controller 1b1c:3a28)
// License: GPL-3.0 or later
//
// Detection, firmware, serial, battery, connection state; the settings live in the other files of the package.

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/stats"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sstallion/go-hid"
)

const (
	productReceiver   = "SCUF OMEGA WIRELESS RECEIVER"
	productController = "SCUF OMEGA"
	templateName      = "scufomega.html"
	batteryDeviceType = 3               // controller, like the other SCUF drivers
	monitorInterval   = 5 * time.Second // reconnect check; keep-alives only after 60 s of silence
	reconnectDelay    = 500 * time.Millisecond
	reconnectWindow   = 15 * time.Second // fast probes after the receiver reported a link change (a waking controller)
	batteryInterval   = 60 * time.Second
	// a controller behind the receiver counts as gone after this many keep-alives in a row without an answer (one
	// lost on the radio is not a lost controller), asked again after missedDelay; "not connected" counts at once
	keepAliveMisses = 3
	missedDelay     = time.Second
)

// DeviceProfile is the profile file of a controller (database/profiles/<identity>.json, see Device.identity): the
// settings as last read from or written to the controller.
// A DeviceProfile that was published as Device.DeviceProfile is never changed in place: saveDeviceProfile swaps in a
// new value.
type DeviceProfile struct {
	Active         bool
	Path           string
	Product        string
	Serial         string
	Label          string
	Brightness     int
	Lighting       map[int]*LightingEffect        // per onboard profile, as last read from / written to the controller
	KeyAssignments map[int]map[int]*KeyAssignment // per onboard profile and button
	// polling rate, sleep, SOCD, sticks and triggers, as last read from / written to the controller
	PollingRate        int
	Sleep              *SleepSettings
	SocdMode           int
	StickSensitivity   map[int]map[int]*Sensitivity
	TriggerSensitivity map[int]map[int]*Sensitivity
	StickSettings      map[int]map[int]*StickSettings
	TriggerSettings    map[int]map[int]*TriggerSettings
	StickCurves        map[int]map[int]*Curve
	TriggerCurves      map[int]map[int]*Curve
}

// Device is one SCUF OMEGA controller, reached through the receiver or directly over the cable
type Device struct {
	Product string
	// Serial is the id of the device in the registry and in every API path: the USB serial of a controller on the
	// cable (what the USB monitor knows it by), the serial the controller reports when it is behind the receiver.
	// Letters, digits and dashes only.
	Serial string
	// ReportedSerial is the serial the controller reports itself (validated, empty when it reported none or an
	// unusable one); it names the profile file and is what the UI shows as the controller's serial.
	ReportedSerial     string
	Firmware           string
	Bootloader         string
	SecondaryFirmware  string
	BluetoothAddress   string
	BatteryLevel       int
	Charging           int
	ActiveProfile      int
	ProfileCount       int
	Brightness         int
	Lighting           map[int]*LightingEffect
	EffectTypes        []int
	Leds               []int
	Buttons            []int
	Remappable         []int
	MaxMacroEvents     int
	KeyAssignments     map[int]map[int]*KeyAssignment // profile -> button -> assignment
	PollingRate        int
	Sleep              *SleepSettings
	SocdMode           int
	StickSensitivity   map[int]map[int]*Sensitivity     // profile -> side (0 left, 1 right)
	TriggerSensitivity map[int]map[int]*Sensitivity     // profile -> side
	StickSettings      map[int]map[int]*StickSettings   // profile -> side
	TriggerSettings    map[int]map[int]*TriggerSettings // profile -> side
	StickCurves        map[int]map[int]*Curve           // profile -> side, only when a custom curve is set
	TriggerCurves      map[int]map[int]*Curve           // profile -> side
	PredefinedStick    []PredefinedCurve
	PredefinedTrigger  []PredefinedCurve
	TouchpadEnabled    *bool
	AudioIo            *AudioIo
	Sidetone           *AudioLevel
	InternalMic        *AudioLevel
	Imu                *ImuSettings
	BatteryStats       *BatteryStats
	ButtonPresses      map[int]int
	Radio              *RadioStats
	Calibration        *CalibrationStatus
	CalibrationHistory string
	// ModeSwitch and OsSwitch are the positions of the connectivity and the platform switch (ModeSwitchPositions,
	// OsSwitchPositions), -1 until the controller reported them (modes.go)
	ModeSwitch int
	OsSwitch   int
	// PlayStationMode: the platform switch is on PlayStation, the controller ignores the settings listed in
	// PlayStationLocked (the setters refuse them); BleMode: the connectivity switch is on Bluetooth (keyboard and audio
	// assignments are not available there, nothing is refused)
	PlayStationMode   bool
	BleMode           bool
	PlayStationLocked []string
	// ReceiverPollingRate is the polling rate of the receiver this controller is connected through (PollingRates), -1
	// when not known or on the cable (receiverpolling.go)
	ReceiverPollingRate int
	// Pairing is the state of the RF pairing (pairing.go); PairingSupported is nil until the controller said whether it
	// takes the pairing command here
	Pairing          *PairingState
	PairingSupported *bool
	// FactoryResetExternal: a reset to factory settings and a firmware update are not done by the driver; ResetHintKey is
	// the language key of the text that says how (reset: the manufacturer's software, or hold X and PS for 5 s;
	// firmware: the manufacturer's software)
	FactoryResetExternal bool
	ResetHintKey         string
	Connected            bool
	StateLoading         bool
	Wired                bool
	IsReceiver           bool
	VibrationMotors      bool
	Template             string
	DeviceProfile        *DeviceProfile
	ProductId            uint16
	t                    *transport
	rx                   *Receiver   // the receiver this controller is reached through (nil on the cable)
	bridge               *padBridge  // DualSense for games of a controller on the cable (padbridge.go)
	padOn                atomic.Bool // a DualSense session of the cable runs
	switchBusy           atomic.Bool
	dev                  hidHandle // nil behind the receiver (the receiver owns the handle)
	handle               handleOwner
	mutex                sync.Mutex
	instance             *common.Device
	stopChan             chan struct{}
	stopOnce             sync.Once
	exit                 atomic.Bool
	lastBattery          time.Time
	reportMu             sync.Mutex                  // serialises the reports to the battery list (reportBattery)
	batteryReported      batteryReport               // what the battery list was last given; guarded by reportMu
	liveMu               sync.Mutex                  // serialises switching the live reports on and off (live.go)
	liveBusy             atomic.Bool                 // a goroutine is switching the live reports on (live.go)
	live                 liveState                   // live button reports for the UI (live.go)
	liveLogHook          func(warn bool, msg string) // tests only: gets the log lines of live.go instead of the logger
	cal                  calState                    // which measuring steps ran in this session (calibration.go)
	// a burst of notifications that ask for a re-read starts one read and one more afterwards, not one goroutine each
	rereadAssignments rereader
	rereadLighting    rereader
	// profileDamaged: the profile file could not be read and could not be moved aside yet; nothing is written over it
	// until that worked (guarded by profileFileMu)
	profileDamaged bool
}

// Receiver is the SCUF OMEGA wireless receiver
type Receiver struct {
	Product string
	Serial  string // registry id: the USB serial of the receiver (what the USB monitor knows it by)
	// ReportedSerial is the serial the receiver reports itself (validated, empty when unusable)
	ReportedSerial      string
	Firmware            string
	SecondaryFirmware   string
	ControllerConnected bool
	ControllerSerial    string
	// PollingRate is the polling rate of the receiver itself (PollingRates), -1 until it was read
	PollingRate      int
	IsReceiver       bool
	Template         string
	ProductId        uint16
	Controller       *Device `json:"-"`
	t                *transport
	dev              hidHandle
	handle           handleOwner
	mutex            sync.Mutex
	instance         *common.Device
	register         func(device *common.Device)
	lastConnectError string
	linkChanged      chan struct{}
	linkRevision     uint64 // guarded by mutex
	missed           int    // keep-alives in a row the connected controller did not answer; monitor goroutine only
	stateRefresh     sync.Mutex
	stopChan         chan struct{}
	stopOnce         sync.Once
	exit             atomic.Bool
	bridge           *padBridge  // DualSense for games (padbridge.go)
	padOn            atomic.Bool // a DualSense session runs
}

// hidHandle is what an owner needs from its HID handle to free it (*hid.Device; a stand-in in tests)
type hidHandle interface{ Close() error }

// handleOwner frees a HID handle once. Stop and StopDirty may both run, StopDirty on a goroutine of its own, and the
// handle must be closed exactly once: by whichever gets there first, a later call finds it done.
type handleOwner struct {
	mu     sync.Mutex
	closed bool
}

// release closes h once t.shutdown guarantees that neither the reader nor a command is inside the handle (hid_close
// frees it). It reports whether the handle is closed afterwards. When the reader does not end in time the handle stays
// open and a later call tries again; a nil handle (a controller behind the receiver) is nothing to close.
func (o *handleOwner) release(h hidHandle, t *transport, serial string) bool {
	if h == nil {
		return true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return true
	}
	if !t.shutdown() {
		logger.Log(logger.Fields{"serial": serial}).Warn("SCUF OMEGA reader did not stop, HID handle left open")
		return false
	}
	o.closed = true
	if err := h.Close(); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": serial}).Error("Unable to close HID device")
	}
	return true
}

// rereader coalesces the re-reads that notifications ask for: while one runs, further requests are only noted, and
// when it ends one more pass reads whatever was noted (each profile once). A burst of notifications thus costs at most
// one running and one pending read per kind instead of one goroutine each. Reads are commands, which must not run on
// the reader goroutine, so they run on a goroutine of their own.
type rereader struct {
	mu      sync.Mutex
	running bool
	pending map[int]struct{}
}

// request notes that profile has to be read again and makes sure a goroutine will do it. read does one read; stopped
// tells that the device is going away and the rest can be dropped.
func (r *rereader) request(profile int, read func(profile int), stopped func() bool) {
	r.mu.Lock()
	if r.pending == nil {
		r.pending = map[int]struct{}{}
	}
	r.pending[profile] = struct{}{}
	start := !r.running
	r.running = true
	r.mu.Unlock()
	if start {
		go r.run(read, stopped)
	}
}

func (r *rereader) run(read func(profile int), stopped func() bool) {
	for {
		r.mu.Lock()
		if len(r.pending) == 0 || stopped() {
			r.pending, r.running = nil, false
			r.mu.Unlock()
			return
		}
		batch := make([]int, 0, len(r.pending))
		for p := range r.pending {
			batch = append(batch, p)
		}
		r.pending = nil
		r.mu.Unlock()
		sort.Ints(batch)
		for _, p := range batch {
			if stopped() {
				break
			}
			read(p)
		}
	}
}

// usbIdentity returns the registry id of a device on the USB bus. The USB monitor removes an unplugged device with
// devices.StopDirty(<USB serial>, <product id>), which finds the entry under the USB serial or under the product id,
// so the id must be one of the two. key is what the device list passes (the USB serial, the product id when the
// device has no serial, or the HID path); the id also has to pass the API's id check (letters, digits, dashes).
func usbIdentity(key string, productId uint16, dev interface{ GetSerialNbr() (string, error) }) string {
	usable := func(s string) bool {
		return len(s) > 0 && len(s) <= maxSerialLen && common.AlphanumericDashRegex.MatchString(s)
	}
	if usable(key) {
		return key
	}
	if dev != nil {
		if serial, err := dev.GetSerialNbr(); err == nil && usable(serial) {
			return serial
		}
	}
	return strconv.Itoa(int(productId))
}

// controllerId is the registry id of a controller behind the receiver: the serial it reports, or, when it reports
// none that is usable, one derived from the id of the receiver
func controllerId(reported, receiverId string) string {
	if reported != "" {
		return reported
	}
	return receiverId + "-controller"
}

// InitReceiver initialises the receiver (3a2a with a linked controller, 3a29 without) and, when a
// controller answers, registers it as a second device through the callback
func InitReceiver(vendorId, productId uint16, key, path string, callback func(device *common.Device)) *common.Device {
	dev, err := hid.OpenPath(path)
	if err != nil {
		logger.Log(logger.Fields{"error": err, "vendorId": vendorId, "productId": productId}).Error("Unable to open HID device")
		return nil
	}
	r := &Receiver{
		Product:     productReceiver,
		Serial:      usbIdentity(key, productId, dev),
		IsReceiver:  true,
		Template:    templateName,
		ProductId:   productId,
		PollingRate: -1,
		dev:         dev,
		register:    callback,
		stopChan:    make(chan struct{}),
		linkChanged: make(chan struct{}, 1),
	}
	r.t = newReceiverTransport(dev, r.onNotification)
	r.t.start() // after r.t is set: the notification callback reads it

	if data, err := r.t.command(addrReceiver, cmdGetDeviceInfo); err == nil {
		if info, err := parseDeviceInfo(data); err == nil {
			r.Firmware = info.Firmware
			r.SecondaryFirmware = info.SecondaryFirmware
			r.ReportedSerial = info.Serial // display only: the registry id stays the USB serial
		}
	} else {
		logger.Log(logger.Fields{"error": err, "productId": productId}).Warn("SCUF OMEGA receiver did not answer the device info")
	}

	r.readPollingRate()

	r.instance = &common.Device{
		ProductType: common.ProductTypeScufOmegaDongle,
		Product:     r.Product,
		Serial:      r.Serial,
		Firmware:    r.Firmware,
		Image:       "icon-dongle.svg",
		Instance:    r,
		ProductId:   productId,
	}

	receiversMutex.Lock()
	receivers[r] = struct{}{}
	receiversMutex.Unlock()
	r.connectController()
	go r.monitor()
	if productId == productIdLinkedReceiver { // without a linked controller there is nothing for games
		r.bridge = startPadBridge(path, r.Serial, r.padBattery, padOutputWanted, r.padActive)
	}
	logger.Log(logger.Fields{"serial": r.Serial, "product": r.Product}).Info("Device successfully initialized")
	return r.instance
}

// connectController looks for the controller behind the receiver and registers it once
func (r *Receiver) connectController() bool {
	if r.exit.Load() {
		return false
	}
	r.mutex.Lock()
	revision := r.linkRevision
	r.mutex.Unlock()
	data, err := r.t.command(addrGamepad, cmdGetDeviceInfo)
	if err == nil {
		var info *deviceInfo
		if info, err = parseDeviceInfo(data); err == nil {
			r.lastConnectError = ""
			return r.controllerFound(info, revision)
		}
	}
	// A probe without answer gives its session up, so the next probe after a wake-up opens a fresh one; the transport
	// ends the old one once the controller answers again.
	r.t.dropFailed(addrGamepad, err)
	// log each new reason once, the monitor retries every few seconds; no answer (or "not connected") is what a
	// controller that is off or asleep gives, anything else is worth a warning
	if msg := err.Error(); msg != r.lastConnectError {
		r.lastConnectError = msg
		entry := logger.Log(logger.Fields{"error": msg, "serial": r.Serial})
		if errors.Is(err, errNoReply) || errors.Is(err, errNotConnected) {
			entry.Info("SCUF OMEGA controller not reachable through the receiver (off or asleep)")
		} else {
			entry.Warn("SCUF OMEGA controller not reachable through the receiver")
		}
	}
	r.setControllerConnected(false)
	return false
}

// controllerFound creates or reuses the controller object, reads its state and registers it
func (r *Receiver) controllerFound(info *deviceInfo, revision uint64) bool {
	if r.exit.Load() {
		return false
	}
	id := controllerId(info.Serial, r.Serial)
	r.mutex.Lock()
	// the link changed during the probe: the next probe decides (the change itself gave up the session of the old link;
	// a session opened after it stays valid)
	if revision != r.linkRevision {
		r.mutex.Unlock()
		return false
	}
	ctrl := r.Controller
	r.mutex.Unlock()
	if ctrl == nil || ctrl.Serial != id {
		ctrl = newController(r.t, nil, info, id, false)
		r.mutex.Lock()
		r.Controller = ctrl
		r.ControllerSerial = ctrl.Serial
		r.mutex.Unlock()
	}
	ctrl.setReceiver(r)
	r.mutex.Lock()
	if revision != r.linkRevision || r.exit.Load() {
		r.mutex.Unlock()
		return false
	}
	ctrl.mutex.Lock()
	ctrl.Connected, ctrl.StateLoading = true, true
	ctrl.mutex.Unlock()
	was := r.ControllerConnected
	r.ControllerConnected = true
	r.mutex.Unlock()
	if !was {
		logger.Log(logger.Fields{"serial": r.Serial, "controller": ctrl.Serial}).Info("SCUF OMEGA controller connected through the receiver")
	}
	ctrl.reportBattery() // the connection goes to the battery list now, not only with the next battery reading
	// (re)register on every connect: the entry may have been replaced or removed by the cable instance
	if r.register != nil {
		r.register(ctrl.instance)
	}
	go r.refreshControllerState(ctrl, revision)
	return true
}

func (r *Receiver) refreshControllerState(ctrl *Device, revision uint64) {
	r.stateRefresh.Lock()
	defer r.stateRefresh.Unlock()
	current := func() bool {
		r.mutex.Lock()
		defer r.mutex.Unlock()
		return r.linkRevision == revision && r.Controller == ctrl && r.ControllerConnected && !r.exit.Load()
	}
	if !current() {
		return
	}
	ctrl.readBattery()
	if current() {
		ctrl.readStateWhile(current)
	}
	if current() {
		r.readPollingRate()
	}
	r.mutex.Lock()
	if r.linkRevision == revision && r.Controller == ctrl && r.ControllerConnected {
		ctrl.mutex.Lock()
		ctrl.StateLoading = false
		ctrl.mutex.Unlock()
	}
	r.mutex.Unlock()
}

// receivers lists the running receivers, so a controller whose cable was pulled can be handed back to them
var (
	receiversMutex sync.Mutex
	receivers      = map[*Receiver]struct{}{}
)

// reRegisterWireless gives the device entry of a controller (named by its identity) back to the receiver that still
// reaches it
func reRegisterWireless(identity string) {
	receiversMutex.Lock()
	list := make([]*Receiver, 0, len(receivers))
	for r := range receivers {
		list = append(list, r)
	}
	receiversMutex.Unlock()
	for _, r := range list {
		r.mutex.Lock()
		ctrl, connected := r.Controller, r.ControllerConnected
		r.mutex.Unlock()
		if !r.exit.Load() && connected && ctrl != nil && ctrl.identity() == identity && r.register != nil {
			r.register(ctrl.instance)
			// the cable instance reported the controller as gone under the same entry of the battery list
			ctrl.reportBatteryAgain()
		}
	}
}

func (r *Receiver) setControllerConnected(v bool) {
	r.mutex.Lock()
	lost := !v && r.ControllerConnected
	if lost {
		r.linkRevision++
	}
	r.ControllerConnected = v
	if r.Controller != nil && !v {
		r.Controller.setConnected(false)
	}
	r.mutex.Unlock()
	if lost {
		r.logDisconnected()
	}
}

func (r *Receiver) logDisconnected() {
	logger.Log(logger.Fields{"serial": r.Serial}).Info("SCUF OMEGA controller disconnected from the receiver")
}

// monitor keeps both sessions alive, notices a controller that went away or came back and polls the battery
func (r *Receiver) monitor() {
	timer := time.NewTimer(monitorInterval)
	defer timer.Stop()
	var retryUntil time.Time
	for {
		select {
		case <-r.stopChan:
			return
		case <-r.linkChanged:
			timer.Stop()
			retryUntil = time.Now().Add(reconnectWindow)
		case <-timer.C:
		}
		if r.exit.Load() {
			return
		}
		timer.Reset(r.check(retryUntil))
	}
}

// check is one round of the monitor: it looks for a controller that is not connected (every reconnectDelay until
// retryUntil, else every monitorInterval), keeps the sessions of a connected one alive and polls its battery. It returns
// the time until the next round.
func (r *Receiver) check(retryUntil time.Time) time.Duration {
	r.mutex.Lock()
	ctrl, connected := r.Controller, r.ControllerConnected
	r.mutex.Unlock()
	if !connected || ctrl == nil {
		r.missed = 0
		delay := monitorInterval
		if !r.connectController() && time.Now().Before(retryUntil) {
			delay = reconnectDelay
		}
		if delay == monitorInterval {
			_ = r.t.keepAliveIfIdle(addrReceiver)
		}
		return delay
	}
	_ = r.t.keepAliveIfIdle(addrReceiver) // a lost receiver session is renewed by the next command
	err := r.t.keepAliveIfIdle(addrGamepad)
	if err == nil {
		if r.missed > 0 {
			logger.Log(logger.Fields{"serial": r.Serial, "missed": r.missed}).Info("SCUF OMEGA controller answers again")
		}
		r.missed = 0
		ctrl.pollBattery()
		ctrl.liveTick()
		return monitorInterval
	}
	// No answer keeps the session: a reply lost on the radio says nothing about the controller, and a controller that
	// went to sleep is reported by the receiver anyway (link change). Asked again in missedDelay, given up after
	// keepAliveMisses in a row; any other failure ("not connected" and the like) gives it up at once.
	if r.missed++; errors.Is(err, errNoReply) && r.missed < keepAliveMisses {
		if r.missed == 1 {
			logger.Log(logger.Fields{"serial": r.Serial}).Info("SCUF OMEGA controller did not answer a keep-alive, asking again")
		}
		return missedDelay
	}
	r.missed = 0
	r.t.dropFailed(addrGamepad, err)
	r.setControllerConnected(false)
	return reconnectDelay
}

// onNotification handles notifications of the receiver and of the controller behind it
func (r *Receiver) onNotification(f *frame) {
	if len(f.payload) < 2 {
		return
	}
	id := uint16(f.payload[0]) | uint16(f.payload[1])<<8
	data := f.payload[2:]
	if id == evtSessionEnded {
		r.t.sessionEnded(f.source, f.session)
		return
	}
	if f.source == addrReceiver && id == evtLinkChanged {
		// The content (presumably the connection states of USB, BLE HID, BLE config and radio; the layout is not
		// confirmed on hardware) is only logged for now, to be compared with what the controller did before it is used.
		logger.Log(logger.Fields{"serial": r.Serial, "data": fmt.Sprintf("% x", data)}).Info("SCUF OMEGA receiver reports a link change")
		// Wake the monitor instead of sending a command from the HID reader.
		r.t.dropSession(addrGamepad)
		r.mutex.Lock()
		r.linkRevision++
		lost := r.ControllerConnected
		r.ControllerConnected = false
		if r.Controller != nil {
			r.Controller.setConnected(false)
		}
		r.mutex.Unlock()
		if lost {
			r.logDisconnected()
		}
		select {
		case r.linkChanged <- struct{}{}:
		default:
		}
		return
	}
	r.mutex.Lock()
	ctrl := r.Controller
	r.mutex.Unlock()
	if f.source == addrGamepad && ctrl != nil {
		ctrl.handleNotification(id, data)
	}
	if f.source == addrReceiver && id == evtPairingChanged && ctrl != nil {
		ctrl.handlePairingNotification(data) // the receiver reports a pairing too
	}
}

// Stop releases the sessions and closes the receiver
func (r *Receiver) Stop() {
	r.forget()
	r.bridge.close() // the virtual controller goes and the nodes are given back before the handle is closed
	r.exit.Store(true)
	logger.Log(logger.Fields{"serial": r.Serial, "product": r.Product}).Info("Stopping device...")
	r.stopOnce.Do(func() { close(r.stopChan) })
	r.mutex.Lock()
	ctrl := r.Controller
	r.mutex.Unlock()
	if ctrl != nil {
		ctrl.liveStop()
		ctrl.setConnected(false)
		r.t.release(addrGamepad)
	}
	r.t.release(addrReceiver)
	// the reader and every command must be out of the handle before it is freed (a StopDirty may have done it already)
	if r.handle.release(r.dev, r.t, r.Serial) {
		logger.Log(logger.Fields{"serial": r.Serial, "product": r.Product}).Info("Device stopped")
	}
}

// StopDirty stops the receiver after it was unplugged (no more writes)
func (r *Receiver) StopDirty() uint8 {
	r.forget()
	go r.bridge.close() // its nodes are gone with the receiver; the session ends by itself
	r.exit.Store(true)
	r.stopOnce.Do(func() { close(r.stopChan) })
	r.t.close()
	r.mutex.Lock()
	ctrl := r.Controller
	r.mutex.Unlock()
	if ctrl != nil {
		ctrl.setConnected(false)
	}
	if r.dev != nil {
		// the handle is freed as soon as the reader and the running command are out of it; StopDirty itself does not wait
		go r.handle.release(r.dev, r.t, r.Serial)
	}
	logger.Log(logger.Fields{"serial": r.Serial, "product": r.Product}).Info("Device stopped (dirty)")
	return 2
}

func (r *Receiver) forget() {
	receiversMutex.Lock()
	delete(receivers, r)
	receiversMutex.Unlock()
}

// LinkedDevices returns the device entry of the wireless controller behind the receiver, so devices.StopDirty can
// remove it together with the receiver (only while that entry is still the receiver's, not a wired one)
func (r *Receiver) LinkedDevices() []*common.Device {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.Controller == nil || r.Controller.instance == nil {
		return nil
	}
	return []*common.Device{r.Controller.instance}
}

// ControllerDevice returns the controller behind the receiver while it is connected, nil otherwise
func (r *Receiver) ControllerDevice() *Device {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if !r.ControllerConnected {
		return nil
	}
	return r.Controller
}

func (r *Receiver) MarshalJSON() ([]byte, error) {
	type receiverJSON Receiver
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return json.Marshal((*receiverJSON)(r))
}

func (d *Device) MarshalJSON() ([]byte, error) {
	type deviceJSON Device
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if d.PlayStationMode {
		remappable := make([]int, 0, len(d.Remappable))
		for _, button := range d.Remappable {
			if playStationRemappable(button) {
				remappable = append(remappable, button)
			}
		}
		return json.Marshal(struct {
			*deviceJSON
			Remappable []int
		}{deviceJSON: (*deviceJSON)(d), Remappable: remappable})
	}
	return json.Marshal((*deviceJSON)(d))
}

// GetDeviceTemplate returns the template name; the modern UI picks the device page by it (there is no template file)
func (r *Receiver) GetDeviceTemplate() string {
	return r.Template
}

// InitWired initialises a controller on the USB cable (3a28)
func InitWired(vendorId, productId uint16, key, path string) *common.Device {
	dev, err := hid.OpenPath(path)
	if err != nil {
		logger.Log(logger.Fields{"error": err, "vendorId": vendorId, "productId": productId}).Error("Unable to open HID device")
		return nil
	}
	id := usbIdentity(key, productId, dev)
	// the reader starts before the Device exists; notifications that arrive until then are dropped
	var current atomic.Pointer[Device]
	t := newTransport(dev, func(f *frame) {
		d := current.Load()
		if d == nil || len(f.payload) < 2 {
			return
		}
		nid := uint16(f.payload[0]) | uint16(f.payload[1])<<8
		if nid == evtSessionEnded {
			d.t.sessionEnded(f.source, f.session)
			return
		}
		d.handleNotification(nid, f.payload[2:])
	})
	t.start()

	info := &deviceInfo{}
	if data, err := t.command(addrGamepad, cmdGetDeviceInfo); err == nil {
		if parsed, err := parseDeviceInfo(data); err == nil {
			info = parsed
		}
	} else {
		logger.Log(logger.Fields{"error": err, "productId": productId}).Warn("SCUF OMEGA did not answer the device info")
	}
	d := newController(t, dev, info, id, true)
	d.ProductId = productId
	current.Store(d)
	d.setConnected(true)
	d.readBattery()
	d.readState()
	go d.monitor()
	d.bridge = startPadBridge(path, d.Serial, d.padBattery, padOutputWanted, d.padActive)
	logger.Log(logger.Fields{"serial": d.Serial, "reportedSerial": d.ReportedSerial, "product": d.Product}).Info("Device successfully initialized")
	return d.instance
}

// newController builds the controller object (shared transport when it sits behind the receiver). id is its registry
// id (Device.Serial); info.Serial, when set, is the serial the controller reports.
func newController(t *transport, dev hidHandle, info *deviceInfo, id string, wired bool) *Device {
	d := &Device{
		Product:              productController,
		Serial:               id,
		ReportedSerial:       info.Serial,
		Firmware:             info.Firmware,
		Bootloader:           info.Bootloader,
		SecondaryFirmware:    info.SecondaryFirmware,
		BluetoothAddress:     info.BluetoothAddress,
		VibrationMotors:      info.LeftMotor || info.RightMotor,
		Wired:                wired,
		Template:             templateName,
		ProductId:            info.ProductId,
		t:                    t,
		dev:                  dev,
		stopChan:             make(chan struct{}),
		BatteryLevel:         -1,
		ModeSwitch:           -1,
		OsSwitch:             -1,
		ReceiverPollingRate:  -1,
		PlayStationLocked:    []string{},
		Pairing:              newPairingState(),
		FactoryResetExternal: true,
		ResetHintKey:         "txtOmegaResetExternal",
	}
	d.loadDeviceProfile()
	productType := uint16(common.ProductTypeScufOmegaW)
	if wired {
		productType = common.ProductTypeScufOmegaWU
	}
	d.instance = &common.Device{
		ProductType: productType,
		Product:     d.Product,
		Serial:      d.Serial,
		Firmware:    d.Firmware,
		Image:       "icon-controller.svg",
		Instance:    d,
		ProductId:   d.ProductId,
	}
	return d
}

// identity names the physical controller: the serial it reports, else its registry id. The profile file is named after
// it, so the same controller keeps its profile on the cable and behind the receiver.
func (d *Device) identity() string {
	if d.ReportedSerial != "" {
		return d.ReportedSerial
	}
	return d.Serial
}

func (d *Device) setConnected(v bool) {
	d.mutex.Lock()
	d.Connected = v
	if !v {
		d.StateLoading = false
		d.live = liveState{} // a controller that comes back starts without button reports
		d.cal.reset()        // and without measured calibration steps
	}
	d.mutex.Unlock()
	d.reportBattery()
}

// handleNotification processes a notification of the controller
func (d *Device) handleNotification(id uint16, data []byte) {
	switch id {
	case evtBatteryChanged:
		if b, err := parseBattery(data); err == nil {
			d.setBattery(b)
		}
	case evtProfileChanged:
		if len(data) > 0 {
			d.mutex.Lock()
			d.ActiveProfile = int(data[0])
			d.mutex.Unlock()
		}
	case evtBrightnessChanged:
		if len(data) > 0 {
			d.mutex.Lock()
			d.Brightness = int(data[0])
			d.mutex.Unlock()
		}
	case evtLinkChanged:
		d.refreshSwitches() // the switch positions may have changed
	case evtPairingChanged:
		d.handlePairingNotification(data)
	case evtCalibrationProgress, evtCalibrationStored:
		d.handleCalibrationNotification(id, data)
	case evtButtonState, evtStickPosition, evtTriggerPosition:
		d.handleLiveNotification(id, data)
	case evtKeyMapChanged:
		if len(data) > 0 {
			d.rereadAssignments.request(int(data[0]), d.readAssignments, d.exit.Load)
		}
	case evtEffectChanged:
		if len(data) > 0 {
			// commands must not run on the reader goroutine
			d.rereadLighting.request(int(data[0]), d.readLighting, d.exit.Load)
		}
	}
}

// readBattery reads the battery state now
func (d *Device) readBattery() {
	data, err := d.t.command(addrGamepad, cmdGetBattery)
	if err != nil {
		return
	}
	if b, err := parseBattery(data); err == nil {
		d.setBattery(b)
	}
}

// pollBattery reads the battery when the last reading is older than the poll interval
func (d *Device) pollBattery() {
	d.mutex.Lock()
	due := !d.StateLoading && time.Since(d.lastBattery) >= batteryInterval
	d.mutex.Unlock()
	if due {
		d.readBattery()
	}
}

func (d *Device) setBattery(b *battery) {
	d.mutex.Lock()
	d.BatteryLevel = b.Level
	d.Charging = b.Charging
	d.lastBattery = time.Now()
	d.mutex.Unlock()
	d.reportBattery()
}

// batteryReport is what the battery list (stats) holds for the controller: the XENEON EDGE and Nexus battery widgets,
// the tray and the sidebar of the modern UI read it
type batteryReport struct {
	level, charging int
	connected, sent bool
	bridged         bool // games see the controller as a DualSense (batteryDeviceTypeBridged)
}

// batteryOwners: whether each running instance of a controller reaches it, by its entry in the battery list. The cable
// and the receiver instance of one controller write the same entry (same serial); one that lost the controller must
// not mark it gone while the other still reaches it.
var (
	batteryOwnersMu sync.Mutex
	batteryOwners   = map[string]map[*Device]bool{}
)

// claimBatteryEntry records whether d reaches its controller and tells whether d's report may go to the list: always
// while d reaches it, else only when no other instance of the controller does
func claimBatteryEntry(d *Device, connected bool) bool {
	batteryOwnersMu.Lock()
	defer batteryOwnersMu.Unlock()
	owners := batteryOwners[d.Serial]
	if owners == nil {
		owners = map[*Device]bool{}
		batteryOwners[d.Serial] = owners
	}
	owners[d] = connected
	if connected {
		return true
	}
	for other, reaches := range owners {
		if other != d && reaches {
			return false
		}
	}
	return true
}

// forgetBatteryEntry removes a stopped instance; one that still reached its controller would otherwise keep the entry
func forgetBatteryEntry(d *Device) {
	batteryOwnersMu.Lock()
	defer batteryOwnersMu.Unlock()
	if owners := batteryOwners[d.Serial]; owners != nil {
		delete(owners, d)
		if len(owners) == 0 {
			delete(batteryOwners, d.Serial)
		}
	}
}

// reportBattery gives level, charge state and connection to the battery list when one of them changed. The list knows a
// device only after its first level, so nothing is sent before the battery was read (-1). reportMu keeps two reports
// from passing each other (the list would keep the older one).
func (d *Device) reportBattery() {
	d.reportMu.Lock()
	defer d.reportMu.Unlock()
	d.mutex.Lock()
	now := batteryReport{level: d.BatteryLevel, charging: d.Charging, connected: d.Connected, sent: true}
	d.mutex.Unlock()
	now.bridged = d.padBridged()
	if !claimBatteryEntry(d, now.connected) {
		d.batteryReported = now // the other instance's report stands; reportBatteryAgain sends this one when it is wanted
		return
	}
	if now.level < 0 || now == d.batteryReported {
		return
	}
	d.batteryReported = now
	kind := uint8(batteryDeviceType)
	if now.bridged {
		kind = batteryDeviceTypeBridged
	}
	stats.UpdateBatteryStats(d.Serial, d.Product, uint16(now.level), kind)
	stats.UpdateBatteryChargeStatus(d.Serial, chargeStatus(now.charging))
	stats.UpdateDeviceConnectionStatus(d.Serial, now.connected)
}

// reportBatteryAgain reports the state even when it did not change here: another instance of the same controller (the
// cable one) wrote the same entry of the battery list meanwhile
func (d *Device) reportBatteryAgain() {
	d.reportMu.Lock()
	d.batteryReported = batteryReport{}
	d.reportMu.Unlock()
	d.reportBattery()
}

// chargeStatus turns the controller's charge state (0 not charging, 1 charging, 2 fully charged; protocol.go) into the
// codes of the battery list, which are those of the Corsair devices: 1 charging, 2 discharging, 3 fully charged
func chargeStatus(charging int) uint8 {
	switch charging {
	case 1:
		return 1
	case 2:
		return 3
	}
	return 2
}

// monitor keeps the session of a wired controller alive and polls the battery
func (d *Device) monitor() {
	ticker := time.NewTicker(monitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-d.stopChan:
			return
		case <-ticker.C:
			var err error
			was := d.isConnected()
			if was {
				err = d.t.keepAliveIfIdle(addrGamepad)
			} else {
				err = d.t.keepAlive(addrGamepad) // look for it again every few seconds
			}
			if err != nil {
				d.setConnected(false)
				continue
			}
			d.setConnected(true)
			if !was {
				d.readSwitches() // a switch may have been moved while the controller was away
			}
			d.pollBattery()
			d.liveTick()
		}
	}
}

// readState reads manifest (once), active profile, brightness and the lighting of every profile
func (d *Device) readState() {
	d.readStateWhile(func() bool { return true })
}

func (d *Device) readStateWhile(current func() bool) {
	d.mutex.Lock()
	known := d.ProfileCount > 0
	d.mutex.Unlock()
	if !known {
		if m, err := d.t.readManifest(addrGamepad); err == nil {
			d.mutex.Lock()
			d.ProfileCount, d.EffectTypes, d.Leds, d.Buttons = m.ProfileCount, m.EffectTypes, m.Leds, m.Buttons
			d.MaxMacroEvents = m.MacroEvents
			d.mutex.Unlock()
		} else {
			logger.Log(logger.Fields{"error": err, "serial": d.Serial}).Warn("SCUF OMEGA manifest not readable, using defaults")
			d.mutex.Lock()
			d.ProfileCount, d.EffectTypes = 3, []int{0, 1, 2, 3, 4, 5, 6, 7}
			d.Leds = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
			d.mutex.Unlock()
		}
	}
	for _, read := range []func(){d.readSwitches, d.readPairing} {
		if !current() {
			return
		}
		read()
	}
	if !current() {
		return
	}
	if data, err := d.t.command(addrGamepad, cmdGetActiveProfile); err == nil && len(data) > 0 {
		d.mutex.Lock()
		d.ActiveProfile = int(data[0])
		d.mutex.Unlock()
	}
	if !current() {
		return
	}
	if data, err := d.t.command(addrGamepad, cmdGetBrightness); err == nil && len(data) > 0 {
		d.mutex.Lock()
		d.Brightness = int(data[0])
		d.mutex.Unlock()
	}
	d.mutex.Lock()
	count := d.ProfileCount
	d.mutex.Unlock()
	for p := 0; p < count; p++ {
		if !current() {
			return
		}
		d.readLighting(p)
		if !current() {
			return
		}
		d.readAssignments(p)
	}
	if !current() {
		return
	}
	d.readSettings(current)
	for _, read := range []func(){d.readInfo, d.saveDeviceProfile} {
		if !current() {
			return
		}
		read()
	}
}

// readAssignments reads the key assignments of one profile
func (d *Device) readAssignments(profile int) {
	m, err := d.t.readAssignments(addrGamepad, profile)
	if err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial, "profile": profile}).Warn("SCUF OMEGA key assignments not readable")
		return
	}
	d.mutex.Lock()
	d.KeyAssignments = cowPut(d.KeyAssignments, profile, m)
	if len(d.Remappable) == 0 {
		// built completely before it is stored: a published slice is never changed in place
		var list []int
		for b := range ButtonNames {
			if _, ok := m[b]; ok {
				list = append(list, b)
			}
		}
		sort.Ints(list)
		d.Remappable = list
	}
	d.mutex.Unlock()
}

// The exported maps of a Device are read by the HTTP handlers (JSON) without the device's lock, so a map that was
// stored in a field is never changed again: a change builds a new map (copy on write) and swaps it in under d.mutex.
// Values (pointers, slices) are replaced the same way, never edited.

// cowPut returns a copy of m with m[key] = v; m may be nil and is not changed
func cowPut[V any](m map[int]V, key int, v V) map[int]V {
	out := make(map[int]V, len(m)+1)
	for k, x := range m {
		out[k] = x
	}
	out[key] = v
	return out
}

// cowPut2 returns a copy of a profile -> side map with [a][b] = v; unchanged inner maps are shared (they are
// immutable too)
func cowPut2[T any](m map[int]map[int]*T, a, b int, v *T) map[int]map[int]*T {
	return cowPut(m, a, cowPut(m[a], b, v))
}

// SetKeyAssignment writes what a button does on an onboard profile and reads it back; 1 = done
func (d *Device) SetKeyAssignment(profile, button int, a KeyAssignment) uint8 {
	d.mutex.Lock()
	count, maxMacro := d.ProfileCount, d.MaxMacroEvents
	modeAllows := !d.PlayStationMode || playStationAssignmentAllowed(button, a)
	remappable := false
	for _, b := range d.Remappable {
		remappable = remappable || b == button
	}
	d.mutex.Unlock()
	if profile < 0 || profile >= count || !remappable || !modeAllows || !d.isConnected() {
		return 0
	}
	if err := d.t.writeAssignment(addrGamepad, profile, button, &a, maxMacro); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial}).Warn("Unable to change the key assignment")
		return 0
	}
	data, err := d.t.readChunked(addrGamepad, cmdGetKeyMapFirst, cmdGetKeyMapNext, byte(profile), 1, byte(button))
	if err != nil {
		return 0
	}
	got, err := parseAssignments(data)
	if err != nil || got[button] == nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial, "data": fmt.Sprintf("% x", data)}).Warn("Key assignment written, read back failed")
		return 0
	}
	d.mutex.Lock()
	d.KeyAssignments = cowPut2(d.KeyAssignments, profile, button, got[button])
	d.mutex.Unlock()
	d.saveDeviceProfile()
	if !sameAssignment(got[button], &a) {
		logger.Log(logger.Fields{"serial": d.Serial, "data": fmt.Sprintf("% x", data)}).Warn("Key assignment read back differs from what was written")
		return 0
	}
	return 1
}

// sameAssignment compares what was written with what the controller reports
func sameAssignment(x, y *KeyAssignment) bool {
	ex, err1 := encodeAssignment(0, x, 0)
	ey, err2 := encodeAssignment(0, y, 0)
	return err1 == nil && err2 == nil && string(ex) == string(ey)
}

// readLighting reads the effect of one profile
func (d *Device) readLighting(profile int) {
	data, err := d.t.command(addrGamepad, cmdGetEffect, byte(profile), 1, 0)
	if err != nil || len(data) < 3 {
		return
	}
	e, err := parseEffect(data[1:]) // data[0] = number of effects in the reply
	if err != nil {
		return
	}
	d.mutex.Lock()
	d.Lighting = cowPut(d.Lighting, profile, e)
	d.mutex.Unlock()
}

// SetActiveProfile switches the onboard profile; 1 = done
func (d *Device) SetActiveProfile(profile int) uint8 {
	d.mutex.Lock()
	count := d.ProfileCount
	d.mutex.Unlock()
	if profile < 0 || profile >= count || !d.isConnected() {
		return 0
	}
	if _, err := d.t.write(addrGamepad, cmdSetActiveProfile, byte(profile)); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial}).Warn("Unable to change the profile")
		return 0
	}
	// read back what the controller reports now
	data, err := d.t.command(addrGamepad, cmdGetActiveProfile)
	if err != nil || len(data) < 1 {
		return 0
	}
	d.mutex.Lock()
	d.ActiveProfile = int(data[0])
	d.mutex.Unlock()
	if int(data[0]) != profile {
		return 0
	}
	return 1
}

// ChangeDeviceBrightnessValue sets the brightness 0-100 (API /api/brightness/gradual); 1 = done
func (d *Device) ChangeDeviceBrightnessValue(value uint8) uint8 {
	if value > 100 || !d.isConnected() || d.Locked("brightness") != nil {
		return 0
	}
	if _, err := d.t.write(addrGamepad, cmdSetBrightness, value); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial}).Warn("Unable to change brightness")
		return 0
	}
	d.mutex.Lock()
	d.Brightness = int(value)
	d.mutex.Unlock()
	d.saveDeviceProfile()
	return 1
}

// SetLightingEffect writes the effect of an onboard profile; 1 = done, 0 = refused / failed
func (d *Device) SetLightingEffect(profile int, effect LightingEffect) uint8 {
	d.mutex.Lock()
	count, types := d.ProfileCount, d.EffectTypes
	d.mutex.Unlock()
	if profile < 0 || profile >= count || !d.isConnected() || d.Locked("lighting") != nil {
		return 0
	}
	supported := false
	for _, t := range types {
		supported = supported || t == effect.Type
	}
	if !supported {
		return 0
	}
	def, err := encodeEffect(&effect)
	if err != nil {
		return 0
	}
	if _, err := d.t.write(addrGamepad, cmdSetEffect, append([]byte{byte(profile)}, def...)...); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial}).Warn("Unable to change lighting")
		return 0
	}
	stored := effect
	stored.Leds = append([]int{}, effect.Leds...)
	d.mutex.Lock()
	d.Lighting = cowPut(d.Lighting, profile, &stored)
	d.mutex.Unlock()
	d.saveDeviceProfile()
	return 1
}

func (d *Device) isConnected() bool {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return d.Connected
}

// profileFileMu serialises everything that writes or moves a profile file: saves of one controller come from several
// goroutines, and the cable object and the receiver object of one controller share its file. It is taken before
// Device.mutex, never the other way round.
var profileFileMu sync.Mutex

// syncFile makes the contents of a file durable before it is renamed over the profile (a variable so a test can fail it)
var syncFile = func(f *os.File) error { return f.Sync() }

// writeFileAtomic writes data to <path>.tmp, syncs it and renames it over path: a crash or a full disk leaves the old
// file as it was, never a truncated one. The caller holds profileFileMu.
func writeFileAtomic(path string, data []byte) (err error) {
	temp := path + ".tmp"
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(temp)
		}
	}()
	_, err = f.Write(data)
	if err == nil {
		err = syncFile(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temp, path); err != nil {
		return err
	}
	// the rename itself is made durable by syncing the directory (best effort)
	if dir, derr := os.Open(filepath.Dir(path)); derr == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

// setAsideProfile moves a profile file that could not be used to <path>.broken-<unix time> (a counter is added when
// that name is taken), so the next save does not overwrite the only copy. It returns the new name.
func setAsideProfile(path string) (string, error) {
	stamp := time.Now().Unix()
	target := fmt.Sprintf("%s.broken-%d", path, stamp)
	for i := 1; ; i++ {
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			break
		}
		target = fmt.Sprintf("%s.broken-%d-%d", path, stamp, i)
	}
	if err := os.Rename(path, target); err != nil {
		return "", err
	}
	return target, nil
}

// saveDeviceProfile writes brightness, lighting, key assignments and settings into the profile file on the PC
func (d *Device) saveDeviceProfile() {
	profileFileMu.Lock()
	defer profileFileMu.Unlock()
	d.mutex.Lock()
	if d.DeviceProfile == nil {
		d.mutex.Unlock()
		return
	}
	// a new value instead of changes to the published one (the HTTP handlers read it without the lock); the maps are
	// shared, they are never changed in place (see cowPut)
	dp := *d.DeviceProfile
	dp.Brightness = d.Brightness
	dp.Lighting, dp.KeyAssignments = d.Lighting, d.KeyAssignments
	if dp.Lighting == nil {
		dp.Lighting = map[int]*LightingEffect{}
	}
	if dp.KeyAssignments == nil {
		dp.KeyAssignments = map[int]map[int]*KeyAssignment{}
	}
	dp.PollingRate, dp.Sleep, dp.SocdMode = d.PollingRate, d.Sleep, d.SocdMode
	dp.StickSensitivity, dp.TriggerSensitivity = d.StickSensitivity, d.TriggerSensitivity
	dp.StickSettings, dp.TriggerSettings = d.StickSettings, d.TriggerSettings
	dp.StickCurves, dp.TriggerCurves = d.StickCurves, d.TriggerCurves
	d.DeviceProfile = &dp
	buf, err := json.MarshalIndent(&dp, "", "    ")
	path := dp.Path
	d.mutex.Unlock()
	if err != nil || path == "" {
		return
	}
	if d.profileDamaged {
		// the file at hand could not be moved aside when it was loaded: try again, and write nothing over it until it is
		if _, err := setAsideProfile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Log(logger.Fields{"error": err, "location": path}).Warn("Unable to set the damaged device profile aside, not saving")
			return
		}
		d.profileDamaged = false
	}
	if err := writeFileAtomic(path, buf); err != nil {
		logger.Log(logger.Fields{"error": err, "location": path}).Warn("Unable to save device profile")
	}
}

// Stop releases the session; a wired controller also closes its HID handle
func (d *Device) Stop() {
	d.exit.Store(true)
	d.stopOnce.Do(func() { close(d.stopChan) })
	d.liveStop()
	if !d.Wired {
		forgetBatteryEntry(d)
		return // the receiver owns the transport
	}
	logger.Log(logger.Fields{"serial": d.Serial, "product": d.Product}).Info("Stopping device...")
	d.bridge.close() // the virtual controller goes and the nodes are given back before the handle is closed
	d.setConnected(false)
	forgetBatteryEntry(d)
	d.t.release(addrGamepad)
	// the reader and every command must be out of the handle before it is freed (a StopDirty may have done it already)
	if d.handle.release(d.dev, d.t, d.Serial) {
		logger.Log(logger.Fields{"serial": d.Serial, "product": d.Product}).Info("Device stopped")
	}
}

// StopDirty stops a controller after its cable was pulled
func (d *Device) StopDirty() uint8 {
	d.exit.Store(true)
	d.stopOnce.Do(func() { close(d.stopChan) })
	d.setConnected(false)
	forgetBatteryEntry(d)
	if d.Wired {
		go d.bridge.close() // its nodes are gone with the cable; the session ends by itself
		d.t.close()
		if d.dev != nil {
			// the handle is freed as soon as the reader and the running command are out of it; StopDirty itself does not
			// wait. The re-registration below hands the entry to a receiver, whose transport and handle are its own.
			go d.handle.release(d.dev, d.t, d.Serial)
		}
		// the entry is deleted after this returns; a receiver that still reaches the controller takes it back
		identity := d.identity()
		go func() {
			time.Sleep(2 * time.Second)
			reRegisterWireless(identity)
		}()
	}
	return 2
}

// GetDeviceTemplate returns the template name; the modern UI picks the device page by it (there is no template file)
func (d *Device) GetDeviceTemplate() string {
	return d.Template
}

// profilePath is the profile file of a controller under the config directory; empty when the name is not safe
func profilePath(configPath, name string) string {
	if name == "" || len(name) > maxSerialLen || !common.AlphanumericDashRegex.MatchString(name) {
		return ""
	}
	return configPath + "/database/profiles/" + name + ".json"
}

// loadDeviceProfile loads database/profiles/<identity>.json or creates it. The file is named after the serial the
// controller reports (as before the registry id and the serial were told apart), so existing files stay in use.
// A file that cannot be decoded is not overwritten: it is moved to <file>.broken-<unix time> (and said so in the log)
// before the defaults are written.
func (d *Device) loadDeviceProfile() {
	name := d.identity()
	path := profilePath(config.GetConfig().ConfigPath, name)
	if path == "" {
		return
	}
	profileFileMu.Lock()
	defer profileFileMu.Unlock()
	var problem error
	file, err := os.Open(path)
	if err == nil {
		profile := &DeviceProfile{}
		err = json.NewDecoder(file).Decode(profile)
		_ = file.Close()
		if err == nil {
			d.DeviceProfile = profile
			return
		}
	}
	// a missing file is the normal first start, an empty one (io.EOF) holds nothing worth keeping
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, io.EOF) {
		problem = err
	}
	if problem != nil {
		target, aerr := setAsideProfile(path)
		if aerr != nil {
			logger.Log(logger.Fields{"error": problem, "setAsideError": aerr, "location": path}).Error("Device profile is damaged and could not be set aside, it is not overwritten")
			d.profileDamaged = true
			d.DeviceProfile = &DeviceProfile{Active: true, Path: path, Product: d.Product, Serial: name, Label: "Controller"}
			return
		}
		logger.Log(logger.Fields{"error": problem, "location": path, "backup": target}).Warn("Device profile could not be read, moved aside, starting with defaults")
	}
	d.DeviceProfile = &DeviceProfile{Active: true, Path: path, Product: d.Product, Serial: name, Label: "Controller"}
	buf, err := json.MarshalIndent(d.DeviceProfile, "", "    ")
	if err != nil {
		return
	}
	if err := writeFileAtomic(path, buf); err != nil {
		logger.Log(logger.Fields{"error": err, "location": path}).Warn("Unable to save device profile")
	}
}
