package sabrev3pro

// License: GPL-3.0 or later
//
// OpenLinkHub integration, stage 1 (read only): the wired mouse (2b3f) and the receiver (2b42) register as devices;
// the receiver registers the mouse behind it while it is linked. Everything is read through Driver.ReadInfo (Bragi
// sessions, nothing is written): in full (Driver.ReadInfo: firmware, versions, polling rate, DPI values, enable mask)
// at the start, every minute and right after every write, and in small polls (Driver.ReadLive: active DPI stage,
// battery, link state) on every monitor tick (olh_poll.go). Stage 2 (olh_write.go) writes DPI stages and the polling rate, stage 3 (olh_keys.go)
// the buttons, stage 4 (olh_settings.go) the device settings (lift height, angle snapping, sleep, DPI stage options ...).

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/inputmanager"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/stats"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/sstallion/go-hid"
)

const (
	templateName      = "sabrev3pro.html"
	productMouse      = "CORSAIR SABRE v3 PRO"
	productReceiver   = "CORSAIR SABRE v3 PRO WIRELESS USB Receiver"
	monitorInterval   = 10 * time.Second
	wirelessKeySuffix = "-W" // device key of the mouse behind a receiver: receiver serial + suffix
	batteryDeviceType = 1    // the battery list's type of a mouse, like the other mouse drivers
)

// handle is the opened HID device: closing it is all this file needs (tests replace it)
type handle interface{ Close() error }

// serialSource is what deviceSerial reads the USB serial from (*hid.Device)
type serialSource interface{ GetSerialNbr() (string, error) }

// Device is the mouse, on the cable or behind the receiver
type Device struct {
	Product          string
	Serial           string
	Firmware         string
	ReceiverFirmware string
	BatteryLevel     int // percent, -1 when unknown (cable)
	PollingRate      int // Hz
	DPI              [6]uint32
	ActiveDPI        int
	DPIEnableMask    uint32
	DPIStages        []int // enabled regular stages (0-4)
	DPISniperEnabled bool  // bit 31 of the DPI enable mask
	MinDPI           int
	MaxDPI           int
	DPIStep          int
	Connected        bool
	Wired            bool
	Template         string
	ProductId        uint16
	DeviceProfile    *Profile       // the shape the mouse pages read (DPI stages, polling code)
	PollingRates     map[int]string // polling codes the mouse page offers
	// button assignments stored in the mouse (olh_keys.go)
	KeyAssignment        map[int]inputmanager.KeyAssignment
	KeyAssignmentTypes   map[int]string
	KeyAssignmentForeign map[int]string                      // buttons holding something the pages cannot show (set by other software)
	OnboardKeys          bool                                // assignments live in the mouse, not in OpenLinkHub
	InputActions         map[uint16]inputmanager.InputAction // names for the value lists of the button assignments
	IsReceiver           bool                                // always false: the receiver has its own type
	// device settings (olh_settings.go): Settings is replaced as a whole on every read, nil until the first read
	Settings             *Settings
	LiftHeights          map[int]string          // lift height values the mouse takes
	SurfacePresets       map[int]string          // surface preset values the mouse takes
	SettingRanges        map[string]SettingRange // limits of the numeric settings
	FactoryResetExternal bool                    // always true: factory reset and firmware updates are not done by OpenLinkHub
	driver               *Driver
	receiver             *Receiver // set behind a receiver: refreshing goes through it
	dev                  handle    // wired mouse only: behind a receiver the receiver owns the handle
	mutex                sync.Mutex
	reportMu             sync.Mutex    // serialises the reports to the battery list (reportBattery)
	batteryReported      batteryReport // what the battery list was last given; guarded by reportMu
	instance             *common.Device
	interval             time.Duration // how often the monitor reads the mouse
	stopChan             chan struct{}
	stopOnce             sync.Once
	done                 chan struct{} // closed when the monitor goroutine has returned; nil without a monitor
	closeOnce            sync.Once
	settingsTick         int       // monitor ticks since the settings were read (guarded by mutex)
	reads                pollState // which read the next monitor tick does; wired mouse only (guarded by mutex)
	readErrors           errorLog  // failing reads of the wired mouse: logged once per streak
	settingsErrors       errorLog  // failing reads of the settings: logged once per streak
	model                uint16    // the model the mouse reported last (logged when it changes; guarded by mutex)
}

// Receiver is the wireless receiver
type Receiver struct {
	Product        string
	Serial         string
	Firmware       string
	PollingRate    int // Hz, wireless
	MouseConnected bool
	MouseSerial    string
	IsReceiver     bool
	Template       string
	ProductId      uint16
	Mouse          *Device `json:"-"`
	driver         *Driver
	dev            handle
	register       func(device *common.Device)
	mutex          sync.Mutex // guards the fields below and the mouse link
	instance       *common.Device
	interval       time.Duration // how often the monitor reads the receiver
	stopChan       chan struct{}
	stopOnce       sync.Once
	done           chan struct{} // closed when the monitor goroutine has returned; nil without a monitor
	closeOnce      sync.Once
	readErrors     errorLog  // failing reads of the receiver: logged once per streak
	reads          pollState // which read the next monitor tick does (guarded by mutex)
	needRegister   bool      // the mouse appeared and was not handed to register yet; guarded by mutex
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

func newMouse(serial string, wired bool) *Device {
	d := &Device{
		Product:      productMouse,
		Serial:       serial,
		BatteryLevel: -1,
		MinDPI:       100,
		MaxDPI:       42000,
		DPIStep:      10, // the mouse takes single steps; the pages move in tens
		Wired:        wired,
		Template:     templateName,
		ProductId:    MouseID,
		DeviceProfile: &Profile{
			Profiles: map[int]DPIStage{},
		},
		PollingRates:         pollingRateNames(),
		KeyAssignment:        defaultKeys(),
		KeyAssignmentTypes:   keyAssignmentTypes(),
		KeyAssignmentForeign: map[int]string{},
		OnboardKeys:          true,
		InputActions:         inputmanager.GetInputActions(),
		LiftHeights:          liftHeightNames(),
		SurfacePresets:       surfacePresetNames(),
		SettingRanges:        settingRanges(),
		FactoryResetExternal: true,
		interval:             monitorInterval,
		stopChan:             make(chan struct{}),
	}
	productType := uint16(common.ProductTypeSabreV3ProErgoW) // W = wireless, WU = wired (like the other drivers)
	if wired {
		productType = common.ProductTypeSabreV3ProErgoWU
	}
	d.instance = &common.Device{
		ProductType: productType,
		Product:     d.Product,
		Serial:      d.Serial,
		Image:       "icon-mouse.svg",
		Instance:    d,
		ProductId:   MouseID,
	}
	return d
}

// apply copies what ReadInfo returned into the mouse
func (d *Device) apply(m *MouseInfo, pollingHz int, receiverFirmware string) {
	defer d.reportBattery() // after the lock below is released
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if m.ProductID != 0 && m.ProductID != d.model {
		d.model = m.ProductID
		logEvent("info", logger.Fields{"serial": d.Serial, "model": fmt.Sprintf("%04x", m.ProductID)}, "SABRE v3 PRO: mouse model "+modelName(m.ProductID))
	}
	d.Firmware = m.Firmware
	d.ReceiverFirmware = receiverFirmware
	d.PollingRate = pollingHz
	d.DPI = m.DPI
	d.ActiveDPI = int(m.ActiveDPI)
	d.DPIEnableMask = m.DPIEnableMask
	d.DPISniperEnabled = m.DPIEnableMask&sniperBit != 0
	stages := []int{} // a new slice: the JSON of the device may be read meanwhile
	for stage := 0; stage < 5; stage++ {
		if m.DPIEnableMask&(1<<stage) != 0 {
			stages = append(stages, stage)
		}
	}
	d.DPIStages = stages
	d.DeviceProfile = profileFrom(m, pollingHz) // a new value: the JSON of the device may be read meanwhile
	if m.BatteryPermille != nil {
		d.BatteryLevel = int(*m.BatteryPermille / 10)
	}
	d.Connected = true
	if d.instance != nil {
		d.instance.Firmware = d.Firmware
	}
}

func (d *Device) setConnected(v bool) {
	d.mutex.Lock()
	d.Connected = v
	d.mutex.Unlock()
	d.reportBattery()
}

// batteryReport is what the battery list (stats) holds for the mouse: the XENEON EDGE and Nexus battery widgets, the
// tray and the sidebar of the modern UI read it. The mouse has no charge state to give: the driver does not read it.
type batteryReport struct {
	level           int
	connected, sent bool
}

// reportBattery gives the battery level and the connection of a mouse behind a receiver to the battery list when one of
// them changed. On the cable the battery is not read (-1) and nothing is sent; the list knows a device only after its
// first level. reportMu keeps two reports from passing each other (the list would keep the older one).
func (d *Device) reportBattery() {
	d.reportMu.Lock()
	defer d.reportMu.Unlock()
	d.mutex.Lock()
	now := batteryReport{level: d.BatteryLevel, connected: d.Connected, sent: true}
	d.mutex.Unlock()
	if now.level < 0 || now == d.batteryReported {
		return
	}
	d.batteryReported = now
	stats.UpdateBatteryStats(d.Serial, d.Product, uint16(now.level), batteryDeviceType)
	stats.UpdateDeviceConnectionStatus(d.Serial, now.connected)
}

// stopped reports whether a stop channel was closed
func stopped(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// deviceSerial is the serial a device is registered with: the USB serial string of the opened device. The devices
// package hands over the hidraw path as the key for interface 1 devices, which is no serial: it contains slashes
// (the pages and requests refuse such ids, the macro file name is built from it) and it is not what the monitor
// looks a removed device up by (the USB serial, or the product id when the device has none). A serial the pages
// would refuse is replaced by the product id for the same reason.
func deviceSerial(src serialSource, productId uint16) string {
	fallback := strconv.Itoa(int(productId))
	serial, err := src.GetSerialNbr()
	if err != nil || serial == "" {
		logEvent("warn", logger.Fields{"error": err, "productId": productId}, "SABRE v3 PRO: no USB serial, using the product id")
		return fallback
	}
	if !common.AlphanumericDashRegex.MatchString(serial) {
		logEvent("warn", logger.Fields{"serial": serial, "productId": productId}, "SABRE v3 PRO: USB serial has unsupported characters, using the product id")
		return fallback
	}
	return serial
}

// InitWired initialises a mouse on the USB cable (2b3f, or the symmetrical 2b43). The key is the hidraw path (see
// deviceSerial) and not used.
func InitWired(vendorId, productId uint16, _, path string) *common.Device {
	dev, err := hid.OpenPath(path)
	if err != nil {
		logEvent("error", logger.Fields{"error": err, "vendorId": vendorId, "productId": productId}, "Unable to open HID device")
		return nil
	}
	driver, err := New(retryTransport{dev}, productId)
	if err != nil {
		logEvent("error", logger.Fields{"error": err, "vendorId": vendorId, "productId": productId}, "Unable to start the SABRE v3 PRO driver")
		_ = dev.Close()
		return nil
	}
	d := newMouse(deviceSerial(dev, productId), true)
	d.ProductId, d.instance.ProductId = productId, productId
	d.driver, d.dev = driver, dev
	d.refresh()
	d.loadButtons()
	d.loadSettings()
	d.startMonitor()
	logEvent("info", logger.Fields{"serial": d.Serial, "product": d.Product}, "Device successfully initialized")
	return d.instance
}

// refresh reads everything from the wired mouse: the full read (firmware, polling rate, DPI values, enable mask, active
// stage). At the start, after a write (refreshNow) and every minute from the monitor. It tells whether the mouse
// answered.
func (d *Device) refresh() bool {
	if stopped(d.stopChan) {
		return false
	}
	info, err := d.driver.ReadInfo()
	if err == nil && info.Mouse == nil {
		err = errors.New("no mouse data in the reply")
	}
	if err != nil {
		d.readFailed(err)
		return false
	}
	d.readOK()
	d.apply(info.Mouse, info.PollingHz, "")
	d.mutex.Lock()
	d.reads.read(true)
	d.mutex.Unlock()
	return true
}

// refreshLive reads what changes on its own from the wired mouse: the active DPI stage. The first answer after a failure
// (or the first at all) is followed by a full read, with the UI not active only when there is no data to show yet.
func (d *Device) refreshLive(active bool) bool {
	if stopped(d.stopChan) {
		return false
	}
	live, err := d.driver.ReadLive()
	if err != nil {
		d.readFailed(err)
		return false
	}
	d.readOK()
	d.mutex.Lock()
	d.reads.answered()
	needFull := !d.reads.haveFull || active && d.reads.stale
	d.mutex.Unlock()
	if needFull {
		return d.refresh()
	}
	d.applyLive(live)
	return true
}

// readFailed shows the mouse as gone and logs the failure once per streak. Until the mouse answers again the monitor only
// tries a small read every retryEvery ticks; the first answer is followed by a full read.
func (d *Device) readFailed(err error) {
	if d.readErrors.failed(err) {
		logEvent("warn", logger.Fields{"error": err, "serial": d.Serial}, "SABRE v3 PRO not readable")
	}
	d.setConnected(false)
	d.mutex.Lock()
	d.reads.read(false)
	d.mutex.Unlock()
}

func (d *Device) readOK() {
	if d.readErrors.recovered() {
		logEvent("info", logger.Fields{"serial": d.Serial}, "SABRE v3 PRO readable again")
	}
}

// startMonitor reads the wired mouse every few seconds until it is stopped
func (d *Device) startMonitor() {
	d.done = make(chan struct{})
	go d.monitor()
}

func (d *Device) monitor() {
	defer close(d.done)
	ticker := time.NewTicker(d.interval)
	defer ticker.Stop()
	for {
		select {
		case <-d.stopChan:
			return
		case <-ticker.C:
			d.poll() // returns at once when the stop channel was closed in the same moment
		}
	}
}

// halt signals the monitor to stop and waits until it has returned: after that nothing reads the mouse any more
func (d *Device) halt() {
	d.stopOnce.Do(func() { close(d.stopChan) })
	if d.done != nil {
		<-d.done
	}
	d.setConnected(false)
}

// closeHandle releases the driver and the HID handle of a wired mouse, once. Only after halt: the monitor must be gone.
// Behind a receiver the receiver owns the handle.
func (d *Device) closeHandle() {
	if !d.Wired {
		return
	}
	d.closeOnce.Do(func() {
		if d.driver != nil {
			_ = d.driver.Close()
		}
		if d.dev != nil {
			if err := d.dev.Close(); err != nil {
				logEvent("error", logger.Fields{"error": err}, "Unable to close HID device")
			}
		}
	})
}

// Stop closes a wired mouse; behind a receiver the receiver owns the handle
func (d *Device) Stop() {
	d.halt()
	d.closeHandle()
	logEvent("info", logger.Fields{"serial": d.Serial, "product": d.Product}, "Device stopped")
}

// StopDirty stops a mouse after it was unplugged
func (d *Device) StopDirty() uint8 {
	d.halt()
	d.closeHandle() // the device is gone and nothing uses the handle any more: release it
	logEvent("info", logger.Fields{"serial": d.Serial, "product": d.Product}, "Device stopped (dirty)")
	return 2
}

// GetDeviceTemplate returns the template name; the modern UI picks the device page by it (there is no template file)
func (d *Device) GetDeviceTemplate() string {
	return d.Template
}

// InitReceiver initialises the receiver (2b42) and registers the mouse behind it. The key is the hidraw path (see
// deviceSerial) and not used.
func InitReceiver(vendorId, productId uint16, _, path string, callback func(device *common.Device)) *common.Device {
	dev, err := hid.OpenPath(path)
	if err != nil {
		logEvent("error", logger.Fields{"error": err, "vendorId": vendorId, "productId": productId}, "Unable to open HID device")
		return nil
	}
	driver, err := New(retryTransport{dev}, ReceiverID)
	if err != nil {
		logEvent("error", logger.Fields{"error": err, "vendorId": vendorId, "productId": productId}, "Unable to start the SABRE v3 PRO driver")
		_ = dev.Close()
		return nil
	}
	r := newReceiver(deviceSerial(dev, productId), driver, callback)
	r.dev = dev
	r.refresh()
	if mouse := r.takeNewMouse(); mouse != nil {
		r.register(mouse) // not under the devices lock here: the device initialisation runs on its own goroutine
	}
	r.startMonitor()
	logEvent("info", logger.Fields{"serial": r.Serial, "product": r.Product}, "Device successfully initialized")
	return r.instance
}

func newReceiver(key string, driver *Driver, callback func(device *common.Device)) *Receiver {
	r := &Receiver{
		Product:    productReceiver,
		Serial:     key,
		IsReceiver: true,
		Template:   templateName,
		ProductId:  ReceiverID,
		driver:     driver,
		register:   callback,
		interval:   monitorInterval,
		stopChan:   make(chan struct{}),
	}
	r.instance = &common.Device{
		ProductType: common.ProductTypeSabreV3ProErgoDongle,
		Product:     r.Product,
		Serial:      r.Serial,
		Image:       "icon-dongle.svg",
		Instance:    r,
		ProductId:   ReceiverID,
	}
	return r
}

// refresh reads the receiver and the mouse behind it in full. It never registers a mouse that appears (takeNewMouse
// hands it over): refresh also runs inside API calls, and the devices package holds its lock while it calls into a
// device, while registering a device takes that same lock.
func (r *Receiver) refresh() {
	if stopped(r.stopChan) {
		return
	}
	info, err := r.driver.ReadInfo()
	if err != nil {
		r.readFailed(err)
		return
	}
	r.readOK()
	r.mutex.Lock()
	r.reads.read(true)
	r.Firmware, r.PollingRate = info.Firmware, info.PollingHz
	r.instance.Firmware = info.Firmware
	r.mutex.Unlock()
	if info.Mouse == nil {
		r.setMouseConnected(false)
		return
	}
	r.mutex.Lock()
	if r.Mouse == nil { // created under the lock: the monitor and an API call can get here together
		mouse := newMouse(r.Serial+wirelessKeySuffix, false)
		mouse.driver, mouse.receiver = r.driver, r
		r.Mouse, r.MouseSerial = mouse, mouse.Serial
	}
	mouse := r.Mouse
	newlyLinked := !r.MouseConnected
	r.MouseConnected = true
	if newlyLinked {
		r.needRegister = true // (re)register when the mouse comes (back): the entry may have been removed meanwhile
	}
	r.mutex.Unlock()
	mouse.apply(info.Mouse, info.PollingHz, info.Firmware)
	if newlyLinked {
		mouse.loadButtons() // read once per connection; writes read again themselves
		mouse.loadSettings()
	}
}

// refreshLink asks the receiver whether the mouse is linked, nothing more: nothing goes over the radio. A mouse that
// went away is shown as gone; one that came back is picked up by the next full read.
func (r *Receiver) refreshLink() {
	linked, err := r.driver.ReadLink()
	if err != nil {
		r.readFailed(err)
		return
	}
	r.readOK()
	if !linked {
		r.setMouseConnected(false)
	}
}

// refreshLive reads what changes on its own: whether the mouse is linked and, when it is, its battery and active DPI
// stage. A receiver without a linked mouse is not asked for more than that (nothing goes over the radio). A mouse that
// appears is picked up with a full read, and so is the first answer after a failure (and, with the UI active, a
// mouse whose data is stale).
func (r *Receiver) refreshLive(active bool) {
	live, err := r.driver.ReadLive()
	if err != nil {
		r.readFailed(err)
		return
	}
	r.readOK()
	r.mutex.Lock()
	r.reads.answered()
	mouse, known := r.Mouse, r.MouseConnected
	needFull := !r.reads.haveFull || active && r.reads.stale
	r.mutex.Unlock()
	switch {
	case needFull, live.Linked && (mouse == nil || !known):
		r.refresh() // everything is read once
	case !live.Linked:
		r.setMouseConnected(false)
	default:
		mouse.applyLive(live)
	}
}

// readFailed shows the mouse as gone and logs the failure once per streak. Until the mouse answers again the monitor only
// tries a small read every retryEvery ticks; the first answer is followed by a full read.
func (r *Receiver) readFailed(err error) {
	if r.readErrors.failed(err) {
		logEvent("warn", logger.Fields{"error": err.Error(), "serial": r.Serial}, "SABRE v3 PRO receiver not readable")
	}
	r.mutex.Lock()
	r.reads.read(false)
	r.mutex.Unlock()
	r.setMouseConnected(false)
}

func (r *Receiver) readOK() {
	if r.readErrors.recovered() {
		logEvent("info", logger.Fields{"serial": r.Serial}, "SABRE v3 PRO receiver readable again")
	}
}

// takeNewMouse returns the mouse's device entry once after the mouse appeared, for the caller to register; nil when
// there is nothing to register. Only the monitor and the initialisation do that, never an API call.
func (r *Receiver) takeNewMouse() *common.Device {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if !r.needRegister || r.register == nil || r.Mouse == nil {
		return nil
	}
	r.needRegister = false
	return r.Mouse.instance
}

func (r *Receiver) setMouseConnected(v bool) {
	r.mutex.Lock()
	r.MouseConnected = v
	mouse := r.Mouse
	r.mutex.Unlock()
	if mouse != nil && !v {
		mouse.setConnected(false)
	}
}

// startMonitor reads the receiver every few seconds until it is stopped
func (r *Receiver) startMonitor() {
	r.done = make(chan struct{})
	go r.monitor()
}

func (r *Receiver) monitor() {
	defer close(r.done)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.stopChan:
			return
		case <-ticker.C:
			r.refresh() // returns at once when the stop channel was closed in the same moment
			if mouse := r.takeNewMouse(); mouse != nil {
				// The callback takes the devices lock, which Stop can hold while it waits for this goroutine to
				// return: register on a goroutine of its own, so the monitor can always leave.
				go r.registerLate(mouse)
			}
		}
	}
}

// registerLate registers the mouse unless the receiver was stopped meanwhile
func (r *Receiver) registerLate(mouse *common.Device) {
	if !stopped(r.stopChan) {
		r.register(mouse)
	}
}

// halt signals the monitor to stop, waits until it has returned (nothing reads the receiver after that) and stops the
// mouse behind it: without the receiver there is no mouse
func (r *Receiver) halt() {
	r.stopOnce.Do(func() { close(r.stopChan) })
	if r.done != nil {
		<-r.done
	}
	r.mutex.Lock()
	r.MouseConnected = false
	mouse := r.Mouse
	r.mutex.Unlock()
	if mouse != nil {
		mouse.halt()
	}
}

// closeHandle releases the driver and the HID handle, once. Only after halt: the monitor must be gone.
func (r *Receiver) closeHandle() {
	r.closeOnce.Do(func() {
		_ = r.driver.Close()
		if r.dev != nil {
			if err := r.dev.Close(); err != nil {
				logEvent("error", logger.Fields{"error": err}, "Unable to close HID device")
			}
		}
	})
}

// Stop closes the receiver
func (r *Receiver) Stop() {
	logEvent("info", logger.Fields{"serial": r.Serial, "product": r.Product}, "Stopping device...")
	r.halt()
	r.closeHandle()
	logEvent("info", logger.Fields{"serial": r.Serial, "product": r.Product}, "Device stopped")
}

// StopDirty stops the receiver after it was unplugged
func (r *Receiver) StopDirty() uint8 {
	r.halt()
	r.closeHandle() // the device is gone and nothing uses the handle any more: release it
	logEvent("info", logger.Fields{"serial": r.Serial, "product": r.Product}, "Device stopped (dirty)")
	return 2
}

// LinkedDevices returns the device entry of the wireless mouse behind the receiver, so devices.StopDirty can remove
// it together with the receiver
func (r *Receiver) LinkedDevices() []*common.Device {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.Mouse == nil || r.Mouse.instance == nil {
		return nil
	}
	return []*common.Device{r.Mouse.instance}
}

// GetDeviceTemplate returns the template name; the modern UI picks the device page by it (there is no template file)
func (r *Receiver) GetDeviceTemplate() string {
	return r.Template
}
