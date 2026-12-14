package dualsense

// License: GPL-3.0 or later
//
// The feature reports the kernel driver hid-playstation reads while it sets the controller up (dualsense_create):
// pairing info 0x09 (the MAC address), firmware info 0x20 (hardware, firmware and update versions) and calibration
// 0x05 (gyroscope and accelerometer). SDL and Steam read the same three. Each answer must have exactly the size the
// driver expects (ps_get_report refuses any other) and start with its report id; on USB there is no checksum.
// Other feature reports are answered with an error, as a controller that does not have them.

import (
	"encoding/binary"
)

const (
	featureCalibration     = 0x05
	featureCalibrationSize = 41
	featurePairing         = 0x09
	featurePairingSize     = 20
	featureFirmware        = 0x20
	featureFirmwareSize    = 64
)

// calibrationReport: no bias and symmetric ranges. The virtual controller has no motion sensors (it reports 0), but
// the driver computes its scaling from these values, and zero ranges would only make it fall back to defaults.
func calibrationReport() []byte {
	b := make([]byte, featureCalibrationSize)
	b[0] = featureCalibration
	put := func(off int, v int16) { binary.LittleEndian.PutUint16(b[off:], uint16(v)) }
	// gyro bias pitch, yaw, roll (1, 3, 5) stay 0; plus / minus per axis
	for _, off := range []int{7, 11, 15} {
		put(off, 8192)
		put(off+2, -8192)
	}
	put(19, 540) // gyro speed plus (deg/s)
	put(21, 540) // gyro speed minus
	for _, off := range []int{23, 27, 31} {
		put(off, 8192) // accelerometer plus (1 g)
		put(off+2, -8192)
	}
	return b
}

// pairingReport carries the MAC address, low byte first as the controller sends it
func pairingReport(mac [6]byte) []byte {
	b := make([]byte, featurePairingSize)
	b[0] = featurePairing
	for i := 0; i < 6; i++ {
		b[1+i] = mac[5-i]
	}
	return b
}

// firmwareReport: build date and time as text, then the versions the driver and SDL read (hardware version at 24,
// firmware version at 28, update version at 44). Date, hardware and firmware version are those of the DualSense in the
// kernel's own tests (hid-tools, firmware of August 2020); the update version is that of the firmware from 2.24 on,
// with which SDL uses the full rumble strength ("enhanced rumble", update version >= 0x0224) and the kernel driver the
// newer rumble format (>= 2.21).
func firmwareReport() []byte {
	b := make([]byte, featureFirmwareSize)
	b[0] = featureFirmware
	copy(b[1:12], "Aug 18 2020")
	copy(b[12:20], "06:20:29")
	binary.LittleEndian.PutUint16(b[20:], 0x0003)
	binary.LittleEndian.PutUint16(b[22:], 0x0004)
	binary.LittleEndian.PutUint32(b[24:], 0x00000313) // hardware version
	binary.LittleEndian.PutUint32(b[28:], 0x0100001e) // firmware version
	binary.LittleEndian.PutUint16(b[44:], 0x0224)     // update version
	return b
}

// featureReport answers a GET_REPORT for a feature report; nil for one the controller does not have
func featureReport(id uint8, mac [6]byte) []byte {
	switch id {
	case featureCalibration:
		return calibrationReport()
	case featurePairing:
		return pairingReport(mac)
	case featureFirmware:
		return firmwareReport()
	}
	return nil
}
