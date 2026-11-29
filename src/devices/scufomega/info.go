package scufomega

// Touchpad (read and write) and information the controller only reports: headset presence, motion sensor settings,
// battery details, button press counters, radio statistics. Sidetone and microphone levels are read only.

import (
	"errors"
)

const (
	cmdGetHeadsetPresence = uint16(48)
	cmdGetBatteryDetails  = uint16(60)
	cmdGetButtonCounts    = uint16(72)
	cmdGetMotionSensor    = uint16(88)
	cmdGetSidetoneLevel   = uint16(95)
	cmdGetMicLevel        = uint16(97)
	cmdGetSignalStrengths = uint16(105)
	cmdGetLinkQuality     = uint16(106)
	cmdGetResendCounters  = uint16(107)
	cmdGetTouchpadEnabled = uint16(119)
	cmdSetTouchpadEnabled = uint16(120)
)

// ChargeStates are the charge states of the battery statistics
var ChargeStates = map[int]string{0: "Not charging", 1: "Trickle charging", 2: "Fast charging", 3: "Charge complete"}

// BatteryTemperatures are the temperature states of the battery statistics
var BatteryTemperatures = map[int]string{0: "Normal", 2: "Warm", 3: "Cool", 5: "Cold", 6: "Hot"}

// AccelerometerRanges and GyroscopeRanges and ImuSampleRates name the IMU settings
var AccelerometerRanges = map[int]string{0: "±2 g", 1: "±4 g", 2: "±8 g", 3: "±16 g"}
var GyroscopeRanges = map[int]string{0: "±16 °/s", 1: "±32 °/s", 2: "±64 °/s", 3: "±128 °/s", 4: "±256 °/s", 5: "±512 °/s", 6: "±1024 °/s", 7: "±2048 °/s"}
var ImuSampleRates = map[int]string{0: "7174.4 Hz", 1: "3587.2 Hz", 2: "1793.6 Hz", 3: "896.8 Hz", 4: "448.4 Hz", 5: "224.2 Hz", 6: "112.1 Hz", 7: "56.05 Hz", 8: "28.025 Hz"}

// AudioIo tells whether a headset (output) and a microphone (input) are plugged into the controller
type AudioIo struct {
	OutputPresent bool
	InputPresent  bool
}

// AudioLevel is the level and mute state of sidetone or the internal microphone
type AudioLevel struct {
	Level int
	Muted bool
}

// ImuSettings are the ranges and the sample rate of the motion sensor (read only)
type ImuSettings struct {
	AccelerometerRange [3]int // x, y, z: AccelerometerRanges
	GyroscopeRange     [3]int // x, y, z: GyroscopeRanges
	SampleRate         int    // ImuSampleRates
}

// BatteryStats are the battery details
type BatteryStats struct {
	VoltageMv     int
	ChargeLevel   int
	ChargeCurrent int // configured charge current
	ChargeState   int // ChargeStates
	Temperature   int // BatteryTemperatures
}

// RadioStats are the radio link statistics
type RadioStats struct {
	Rssi             []int
	LinkQuality      []int
	ThresholdCounter int
	UndeliveredCount int
}

func parseAudioIo(d []byte) (*AudioIo, error) {
	if len(d) < 2 {
		return nil, errors.New("audio io too short")
	}
	return &AudioIo{OutputPresent: d[0] == 1, InputPresent: d[1] == 1}, nil
}

func parseAudioLevel(d []byte) (*AudioLevel, error) {
	if len(d) < 2 {
		return nil, errors.New("audio level too short")
	}
	return &AudioLevel{Level: int(d[0]), Muted: d[1] == 1}, nil
}

func parseImu(d []byte) (*ImuSettings, error) {
	if len(d) < 7 {
		return nil, errors.New("imu settings too short")
	}
	return &ImuSettings{AccelerometerRange: [3]int{int(d[0]), int(d[1]), int(d[2])},
		GyroscopeRange: [3]int{int(d[3]), int(d[4]), int(d[5])}, SampleRate: int(d[6])}, nil
}

func parseBatteryStats(d []byte) (*BatteryStats, error) {
	if len(d) < 7 {
		return nil, errors.New("battery stats too short")
	}
	return &BatteryStats{VoltageMv: int(d[0]) | int(d[1])<<8, ChargeLevel: int(d[2]), ChargeCurrent: int(d[3]) | int(d[4])<<8,
		ChargeState: int(d[5]), Temperature: int(d[6])}, nil
}

// parsePressCount reads count, then a u32 LE per button id
func parsePressCount(d []byte) (map[int]int, error) {
	if len(d) < 1 || len(d) < 1+4*int(d[0]) {
		return nil, errors.New("press count truncated")
	}
	out := map[int]int{}
	for i := 0; i < int(d[0]); i++ {
		p := d[1+4*i:]
		out[i] = int(p[0]) | int(p[1])<<8 | int(p[2])<<16 | int(p[3])<<24
	}
	return out, nil
}

// parseByteList reads count + one byte per value (RSSI, link quality)
func parseByteList(d []byte) []int {
	if len(d) < 1 || len(d) < 1+int(d[0]) {
		return nil
	}
	out := make([]int, int(d[0]))
	for i := range out {
		out[i] = int(int8(d[1+i]))
	}
	return out
}

// readInfo reads the reported values (touchpad, audio, motion sensor, battery, counters, radio)
func (d *Device) readInfo() {
	read := func(cmd uint16) []byte {
		data, err := d.t.command(addrGamepad, cmd)
		if err != nil {
			return nil
		}
		return data
	}
	audio, _ := parseAudioIo(read(cmdGetHeadsetPresence))
	sidetone, _ := parseAudioLevel(read(cmdGetSidetoneLevel))
	mic, _ := parseAudioLevel(read(cmdGetMicLevel))
	imu, _ := parseImu(read(cmdGetMotionSensor))
	battery, _ := parseBatteryStats(read(cmdGetBatteryDetails))
	presses, _ := parsePressCount(read(cmdGetButtonCounts))
	radio := &RadioStats{Rssi: parseByteList(read(cmdGetSignalStrengths)), LinkQuality: parseByteList(read(cmdGetLinkQuality))}
	if r := read(cmdGetResendCounters); len(r) >= 8 {
		radio.ThresholdCounter = int(r[0]) | int(r[1])<<8 | int(r[2])<<16 | int(r[3])<<24
		radio.UndeliveredCount = int(r[4]) | int(r[5])<<8 | int(r[6])<<16 | int(r[7])<<24
	}
	touchpad := read(cmdGetTouchpadEnabled)
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.AudioIo, d.Sidetone, d.InternalMic, d.Imu, d.BatteryStats, d.ButtonPresses, d.Radio = audio, sidetone, mic, imu, battery, presses, radio
	if len(touchpad) > 0 {
		v := touchpad[0] == 1
		d.TouchpadEnabled = &v
	}
}

// RefreshInfo reads the reported values again (for a UI refresh button); 1 = done
func (d *Device) RefreshInfo() uint8 {
	if !d.isConnected() {
		return 0
	}
	d.readSwitches()
	d.readPairing()
	d.readInfo()
	d.readReceiverPolling()
	return 1
}

// SetTouchpad switches the touchpad on or off and reads it back; 1 = done
func (d *Device) SetTouchpad(enabled bool) uint8 {
	if d.Locked("touchpad") != nil {
		return 0
	}
	if !d.writeVerified(cmdSetTouchpadEnabled, cmdGetTouchpadEnabled, nil, []byte{b2i(enabled)}) {
		return 0
	}
	d.mutex.Lock()
	d.TouchpadEnabled = &enabled
	d.mutex.Unlock()
	return 1
}
