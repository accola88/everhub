package sabrev3pro

// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/logger"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
	"time"
)

// bragiEmu answers Bragi 1.5 frames like a SABRE v3 PRO: sessions, property reads and writes per radio address.
type bragiEmu struct {
	props   map[byte]map[uint16]uint32
	writes  []propWrite
	pending []byte
	session byte
	// button files per address: open / describe / read / begin+continue write / close
	files      map[byte]map[uint16][]byte
	open       uint16
	readPos    int
	writeBuf   []byte
	writeSize  int
	fileWrites []uint16
	// goneAfterPolling: the device leaves USB right after a polling rate write (as the receiver does)
	goneAfterPolling, gone bool
	// stuck: properties whose writes are acknowledged but not kept (the read back differs)
	stuck map[uint16]bool
	// muted: addresses that do not answer (an asleep mouse behind the receiver): the request is taken, no reply comes
	muted    map[byte]bool
	timedOut bool
	// reads: property reads per address and property (the model is asked once per mouse)
	reads map[byte]map[uint16]int
}

// factoryFiles: the files of a SABRE v3 PRO in factory state (see docs/devices/sabrev3pro/factory-files.txt): one byte
// per button 0-5 in the key mappings (buttons 0-4 native, button 5 not), one assignment record (button 5 -> action
// file 28005, options 0x0002), empty 10-byte action files
func factoryFiles() map[uint16][]byte {
	files := map[uint16][]byte{
		keyMappingsFile: {1, 1, 1, 1, 1, 0},
		assignmentFile:  {0x3d, 0xac, 0, 0, 5, 1, 0, 0, 0x65, 0x6d, 2, 0},
	}
	for b := uint16(1); b <= 6; b++ {
		files[assignmentFile+b] = make([]byte, 10)
	}
	return files
}

type propWrite struct {
	address  byte
	property uint16
	value    uint32
}

func newEmu(receiver bool) *bragiEmu {
	mouse := map[uint16]uint32{
		propertyVersion: 0x0501, propertyFirmware: 0x00020301, propertyPollingRate: 4, propertyOperatingMode: selfOperated,
		propertyFirstDPI: 400, propertyFirstDPI + 1: 800, propertyFirstDPI + 2: 1600, propertyFirstDPI + 3: 3200,
		propertyFirstDPI + 4: 6400, propertyFirstDPI + 5: 200, propertyActiveDPI: 1, propertyDPIEnabled: 0b10111 | 1<<31,
		propertyBattery: 873, propertyProductID: uint32(MouseID),
		// device settings: medium lift, angle snapping off at 45 degrees, calibrated surface, motion sync on, ripple
		// control off, sleep on after 10 minutes (5 while power saving, which is off), full brightness, stage colours,
		// PureVector calibration on stage 3
		propertyLiftHeight: 3, propertyAngleSnapping: 0, propertyAngleDegrees: 45, propertyPresetMode: 0, propertySurfacePreset: 0,
		propertyMotionSync: 1, propertyRippleControl: 0, propertySleepEnabled: 1, propertySleepTimeout: 10 * 60000,
		propertySleepSaving: 5 * 60000, propertyPowerSaving: 0, propertyBrightness: 1000, propertyPureVector: 0b00100,
	}
	for stage := 0; stage <= sniperStage; stage++ {
		mouse[colorProperty(stage)] = packColor(RGB{Red: 10 * stage, Green: 100, Blue: 200})
	}
	e := &bragiEmu{props: map[byte]map[uint16]uint32{}, session: 7, files: map[byte]map[uint16][]byte{}}
	if !receiver {
		e.props[0] = mouse
		e.files[0] = factoryFiles()
		return e
	}
	e.files[1] = factoryFiles()
	e.props[0] = map[uint16]uint32{
		propertyVersion: 0x0501, propertyFirmware: 0x00010201, propertyPollingRate: 4, propertyOperatingMode: selfOperated,
		propertyRadioSlots: 1 << 1,
	}
	e.props[1] = mouse
	return e
}

func (e *bragiEmu) Write(req []byte) (int, error) {
	if e.gone {
		return -1, errors.New("hid_write: No such device")
	}
	address, session, command := req[1], req[3], req[4]
	if e.muted[address] {
		e.pending, e.timedOut = nil, true
		return len(req), nil
	}
	resp := make([]byte, reportSize)
	resp[0], resp[2], resp[3] = address, session, command
	props := e.props[address]
	switch command {
	case sessionControl:
		if req[5] == 1 {
			copy(resp[5:9], req[6:10])
			resp[9] = e.session
		}
	case getProperty:
		if e.reads == nil {
			e.reads = map[byte]map[uint16]int{}
		}
		if e.reads[address] == nil {
			e.reads[address] = map[uint16]int{}
		}
		e.reads[address][binary.LittleEndian.Uint16(req[5:7])]++
		value, ok := props[binary.LittleEndian.Uint16(req[5:7])]
		if !ok {
			resp[4] = 5 // unknown property
		}
		binary.LittleEndian.PutUint32(resp[5:9], value)
	case setProperty:
		property, value := binary.LittleEndian.Uint16(req[5:7]), binary.LittleEndian.Uint32(req[7:11])
		if !e.stuck[property] {
			props[property] = value
		}
		e.writes = append(e.writes, propWrite{address, property, value})
		if property == propertyPollingRate && e.goneAfterPolling {
			e.gone, e.pending = true, nil // no acknowledgement: the read fails like a disconnected device
			return len(req), nil
		}
	case btnOpenFile:
		e.open, e.readPos, e.writeBuf = binary.LittleEndian.Uint16(req[6:8]), 0, nil
		if _, ok := e.files[address][e.open]; !ok {
			resp[4] = 3 // no such file
		}
	case btnDescribe:
		binary.LittleEndian.PutUint32(resp[7:11], uint32(len(e.files[address][e.open])))
	case btnReadBuffer:
		data := e.files[address][e.open]
		e.readPos += copy(resp[5:], data[min(e.readPos, len(data)):])
	case btnBeginWrite:
		e.writeSize = int(binary.LittleEndian.Uint32(req[6:10]))
		e.writeBuf = append([]byte{}, req[10:10+min(e.writeSize, reportSize-9)]...)
	case btnContinueWrite:
		e.writeBuf = append(e.writeBuf, req[6:6+min(e.writeSize-len(e.writeBuf), reportSize-5)]...)
	case btnUnbind:
		if e.writeBuf != nil && len(e.writeBuf) == e.writeSize {
			e.files[address][e.open] = e.writeBuf
			e.fileWrites = append(e.fileWrites, e.open)
		}
		e.writeBuf = nil
	}
	e.pending = resp
	return len(req), nil
}

func (e *bragiEmu) ReadWithTimeout(data []byte, _ time.Duration) (int, error) {
	if e.timedOut {
		e.timedOut = false
		return 0, nil // no report within the time
	}
	if e.pending == nil {
		return 0, errors.New("no request")
	}
	n := copy(data, e.pending)
	e.pending = nil
	return n, nil
}

func wiredMouse(t *testing.T) (*Device, *bragiEmu) {
	t.Helper()
	emu := newEmu(false)
	driver, err := New(emu, MouseID)
	if err != nil {
		t.Fatal(err)
	}
	d := newMouse("SABRE-TEST", true)
	d.driver = driver
	d.refresh()
	if !d.Connected {
		t.Fatal("mouse not read")
	}
	return d, emu
}

func TestPollingRateNames(t *testing.T) {
	names := pollingRateNames()
	if len(names) != 7 || names[1] != "125 Hz / 8 msec" || names[4] != "1000 Hz / 1 msec" || names[7] != "8000 Hz / 0.125 msec" {
		t.Fatalf("names = %v", names)
	}
}

func TestProfileShowsEnabledStagesAndSniper(t *testing.T) {
	d, _ := wiredMouse(t)
	p := d.DeviceProfile
	keys := make([]int, 0)
	for k := range p.Profiles {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []int{0, 1, 2, 4, 5}) {
		t.Fatalf("stages = %v, want enabled 0,1,2,4 and sniper 5", keys)
	}
	if p.Profile != 1 || p.PollingRate != 4 || p.Profiles[4].Value != 6400 || !p.Profiles[5].Sniper || p.Profiles[0].Name != "Stage 1" {
		t.Fatalf("profile = %+v", p)
	}
	if d.BatteryLevel != -1 {
		t.Fatalf("wired battery = %d, want unknown", d.BatteryLevel)
	}
}

func TestSaveDPIWritesOnlyChangedStagesInHostMode(t *testing.T) {
	d, emu := wiredMouse(t)
	if got := d.SaveMouseDPI(map[int]uint16{0: 400, 2: 1750, 5: 250}); got != 1 {
		t.Fatalf("SaveMouseDPI = %d", got)
	}
	want := []propWrite{
		{0, propertyOperatingMode, hostControlled}, {0, propertyFirstDPI + 2, 1750}, {0, propertyOperatingMode, selfOperated},
		{0, propertyOperatingMode, hostControlled}, {0, propertyFirstDPI + 5, 250}, {0, propertyOperatingMode, selfOperated},
	}
	if !slices.Equal(emu.writes, want) {
		t.Fatalf("writes = %v\nwant     %v", emu.writes, want)
	}
	if d.DeviceProfile.Profiles[2].Value != 1750 || d.DeviceProfile.Profiles[5].Value != 250 {
		t.Fatalf("not read again: %+v", d.DeviceProfile.Profiles)
	}
}

func TestSaveDPIRefusesWithoutWriting(t *testing.T) {
	d, emu := wiredMouse(t)
	for _, stages := range []map[int]uint16{
		{3: 800},         // disabled stage
		{0: 50},          // below 100
		{0: 42050},       // above the maximum
		{6: 800},         // no such stage
		{0: 800, 3: 800}, // one bad stage refuses everything
		{},
	} {
		if got := d.SaveMouseDPI(stages); got != 0 {
			t.Errorf("SaveMouseDPI(%v) = %d, want refused", stages, got)
		}
	}
	if len(emu.writes) != 0 {
		t.Fatalf("writes = %v, want none", emu.writes)
	}
	d.setConnected(false)
	if got := d.SaveMouseDPI(map[int]uint16{0: 800}); got != 0 || len(emu.writes) != 0 {
		t.Fatal("disconnected mouse written")
	}
}

func TestWiredPollingRate(t *testing.T) {
	d, emu := wiredMouse(t)
	for _, code := range []int{0, -1, 8} {
		if got := d.UpdatePollingRate(code); got != 2 {
			t.Errorf("UpdatePollingRate(%d) = %d, want refused", code, got)
		}
	}
	if len(emu.writes) != 0 {
		t.Fatalf("writes = %v, want none", emu.writes)
	}
	if got := d.UpdatePollingRate(7); got != 1 {
		t.Fatalf("UpdatePollingRate(7) = %d", got)
	}
	if emu.props[0][propertyPollingRate] != 7 || emu.props[0][propertyOperatingMode] != selfOperated {
		t.Fatalf("props = %v", emu.props[0])
	}
	if d.PollingRate != 8000 || d.DeviceProfile.PollingRate != 7 {
		t.Fatalf("not read again: %d Hz, code %d", d.PollingRate, d.DeviceProfile.PollingRate)
	}
}

func TestReceiverRegistersMouseAndWritesThroughIt(t *testing.T) {
	emu := newEmu(true)
	driver, err := New(emu, ReceiverID)
	if err != nil {
		t.Fatal(err)
	}
	var registered []*common.Device
	r := newReceiver("RX-TEST", driver, func(dev *common.Device) { registered = append(registered, dev) })
	// what the initialisation and the monitor do: read, then register the mouse that appeared (refresh never does)
	refreshAndRegister := func() {
		r.refresh()
		if mouse := r.takeNewMouse(); mouse != nil {
			r.register(mouse)
		}
	}
	refreshAndRegister()
	if !r.MouseConnected || len(registered) != 1 || r.Mouse == nil {
		t.Fatalf("mouse not registered: connected=%v registered=%d", r.MouseConnected, len(registered))
	}
	m := r.Mouse
	if m.Serial != "RX-TEST-W" || m.Wired || m.BatteryLevel != 87 || m.ReceiverFirmware == "" {
		t.Fatalf("mouse = %+v", m)
	}
	refreshAndRegister()
	if len(registered) != 1 {
		t.Fatal("mouse registered twice")
	}

	if got := m.SaveMouseDPI(map[int]uint16{1: 900}); got != 1 {
		t.Fatalf("SaveMouseDPI = %d", got)
	}
	if emu.props[1][propertyFirstDPI+1] != 900 || emu.props[1][propertyOperatingMode] != selfOperated {
		t.Fatalf("mouse props = %v", emu.props[1])
	}
	if got := m.UpdatePollingRate(6); got != 1 {
		t.Fatalf("UpdatePollingRate = %d", got)
	}
	if emu.props[0][propertyPollingRate] != 6 || emu.props[0][propertyOperatingMode] != selfOperated {
		t.Fatalf("receiver props = %v", emu.props[0])
	}
	if m.DeviceProfile.Profiles[1].Value != 900 || m.DeviceProfile.PollingRate != 6 || r.PollingRate != 4000 {
		t.Fatalf("not read again: %+v, receiver %d Hz", m.DeviceProfile, r.PollingRate)
	}
	for _, w := range emu.writes {
		if w.property != propertyOperatingMode && w.property != propertyPollingRate && w.property != propertyFirstDPI+1 {
			t.Fatalf("unexpected write %+v", w)
		}
	}

	emu.props[0][propertyRadioSlots] = 0 // mouse switched off
	r.refresh()
	if r.MouseConnected || m.Connected {
		t.Fatal("mouse still shown as connected")
	}
	if got := m.SaveMouseDPI(map[int]uint16{1: 1000}); got != 0 {
		t.Fatal("written to a mouse that is gone")
	}

	emu.props[0][propertyRadioSlots] = 1 << 1 // switched on again
	refreshAndRegister()
	if len(registered) != 2 || !r.MouseConnected || !m.Connected {
		t.Fatalf("mouse that came back: registered %d times, connected %v/%v", len(registered), r.MouseConnected, m.Connected)
	}
}

func TestMain(m *testing.M) {
	logEvent = func(string, logger.Fields, string) {} // the service logger is not set up in tests
	uiActive = func() bool { return true }            // the monitor tests run with somebody looking at the UI (see olh_idle_test.go)
	m.Run()
}

func TestActiveDPIStage(t *testing.T) {
	d, emu := wiredMouse(t)
	for _, stage := range []int{-1, 3, 5, 9} { // 3 is disabled, 5 is the sniper stage
		if got := d.UpdateActiveDPI(stage); got != 2 {
			t.Errorf("UpdateActiveDPI(%d) = %d, want refused", stage, got)
		}
	}
	if len(emu.writes) != 0 {
		t.Fatalf("refused stages wrote %v", emu.writes)
	}
	if got := d.UpdateActiveDPI(4); got != 1 {
		t.Fatalf("UpdateActiveDPI(4) = %d", got)
	}
	if emu.props[0][propertyActiveDPI] != 4 || d.DeviceProfile.Profile != 4 || emu.props[0][propertyOperatingMode] != selfOperated {
		t.Fatalf("active %d, page %d, mode %d", emu.props[0][propertyActiveDPI], d.DeviceProfile.Profile, emu.props[0][propertyOperatingMode])
	}
}

// the receiver reconnects on USB when its wireless rate changes (as the SABRE v3 PRO behaves): the rate is sent, the
// acknowledgement is lost, and the change is reported as sent instead of failed
func TestReceiverPollingRateSurvivesTheUSBReconnect(t *testing.T) {
	emu := newEmu(true)
	driver, err := New(emu, ReceiverID)
	if err != nil {
		t.Fatal(err)
	}
	r := newReceiver("RX-TEST", driver, func(*common.Device) {})
	r.refresh()
	if mouse := r.takeNewMouse(); mouse != nil {
		r.register(mouse)
	}
	m := r.Mouse
	if m == nil {
		t.Fatal("no mouse")
	}
	emu.goneAfterPolling = true
	if got := m.UpdatePollingRate(3); got != 1 {
		t.Fatalf("UpdatePollingRate across the reconnect = %d, want 1 (sent)", got)
	}
	if emu.props[0][propertyPollingRate] != 3 {
		t.Fatalf("rate not written: %v", emu.props[0])
	}
}
