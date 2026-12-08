package lsh

// Package: lsh
// Length checks for the answers of the hub. getDevices, getLedDevices and getLedDeviceTypes read as many entries as the
// header of the answer names; a hub that names more than the answer holds (a faulty hub, a short or failed USB read)
// made them read past its end, and the panic ended the whole service with every other device. With payloadHas they stop
// at the end of the answer and keep what they read up to there. Upstream declined this check (PR #543: only a faulty
// hub does that); EverHub keeps it because one device must not stop all others.
// License: GPL-3.0 or later

import "OpenLinkHub/src/logger"

// payloadHas reports whether data holds end bytes and logs a warning when it does not
func (d *Device) payloadHas(data []byte, end int, where string) bool {
	if end <= len(data) {
		return true
	}
	logger.Log(logger.Fields{"serial": d.Serial, "length": len(data), "needed": end}).Warn(where + "() - answer of the hub is shorter than its header says, reading stopped")
	return false
}
