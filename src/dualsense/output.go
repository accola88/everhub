package dualsense

// License: GPL-3.0 or later
//
// The output report of the DualSense on USB (report 0x02; struct dualsense_output_report_usb in hid-playstation.c,
// DS5EffectsState_t in SDL's SDL_hidapi_ps5.c). Games, SDL, Steam and the kernel driver send it for rumble, lightbar,
// player lights, the mute light and audio routing. Only the rumble matters for the virtual controller:
//
//	 0  report id 0x02
//	 1  valid_flag0: bit 0 compatible vibration (motor values valid)
//	 2  valid_flag1
//	 3  right motor (weak, high frequency), 4 left motor (strong, low frequency), 0..255
//	39  valid_flag2: bit 2 compatible vibration v2 (the newer form of bit 0 of valid_flag0)
//
// A report with neither vibration bit ends the emulated rumble: that is how the controller works (without the bits it
// goes back to its audio haptics) and how SDL stops a rumble ("Leaving emulated rumble bits off will restore audio
// haptics"). The kernel driver sends reports for lights without the bits as well; a real controller stops its rumble
// then too.

const (
	outputReportID   = 0x02
	outputReportSize = 63 // what the kernel driver sends; SDL sends 48 (the size the descriptor declares)
	flag0Vibration   = 0x01
	flag2VibrationV2 = 0x04
	offsetValidFlag2 = 39
	offsetMotorRight = 3
	offsetMotorLeft  = 4
)

// Rumble is the strength of the two motors, 0..255
type Rumble struct {
	Left, Right uint8 // left = strong (low frequency), right = weak (high frequency)
}

// parseOutput returns the rumble an output report leaves running (zero when it ends it); ok is false for a report that
// is not the DualSense's output report
func parseOutput(data []byte) (r Rumble, ok bool) {
	if len(data) < offsetValidFlag2+1 || data[0] != outputReportID {
		return Rumble{}, false
	}
	if data[1]&flag0Vibration == 0 && data[offsetValidFlag2]&flag2VibrationV2 == 0 {
		return Rumble{}, true
	}
	return Rumble{Left: data[offsetMotorLeft], Right: data[offsetMotorRight]}, true
}
