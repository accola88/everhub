package lncore

import "OpenLinkHub/src/rgb"

// IdentifyChannel blinks one addressable RGB channel without saving a profile.
func (d *Device) IdentifyChannel(channelId int) uint8 {
	d.identifyLock.Lock()
	defer d.identifyLock.Unlock()

	target := d.Devices[channelId]
	if target == nil || target.LedChannels == 0 || target.ContainsPump {
		return 0
	}
	port := byte(0)
	counts := make(map[int]int, len(d.Devices))
	for key, device := range d.Devices {
		if device.LedChannels > 0 {
			counts[key] = int(device.LedChannels)
		}
	}
	start, end, total := rgb.IdentifyRange(channelId, counts, func(key int) bool { return d.Devices[key].ExternalLed })
	if d.identifyRGB.Start(&d.identifyLock, port, start, end, total, d.writeIdentifyFrame, func() bool { return d.Exit || d.dev == nil }) {
		return 1
	}
	return 0
}

// StopIdentify ends the current marker immediately.
func (d *Device) StopIdentify() uint8 {
	d.identifyLock.Lock()
	defer d.identifyLock.Unlock()
	if d.Exit || d.dev == nil {
		return 0
	}
	d.identifyRGB.Stop(d.writeIdentifyFrame)
	return 1
}
