package ccxt

import "OpenLinkHub/src/rgb"

// IdentifyChannel blinks one addressable RGB channel without saving a profile.
func (d *Device) IdentifyChannel(channelId int) uint8 {
	d.deviceLock.Lock()
	defer d.deviceLock.Unlock()

	target := d.RgbDevices[channelId]
	if target == nil || target.LedChannels == 0 || target.ContainsPump {
		return 0
	}
	port := byte(0)
	counts := make(map[int]int, len(d.RgbDevices))
	for key, device := range d.RgbDevices {
		if device.LedChannels > 0 {
			counts[key] = int(device.LedChannels)
		}
	}
	start, end, total := rgb.IdentifyRange(channelId, counts, func(key int) bool { return d.RgbDevices[key].ExternalLed })
	if d.identifyRGB.Start(&d.deviceLock, port, start, end, total, d.writeIdentifyFrame, func() bool { return d.Exit || d.dev == nil }) {
		return 1
	}
	return 0
}

// StopIdentify ends the current marker immediately.
func (d *Device) StopIdentify() uint8 {
	d.deviceLock.Lock()
	defer d.deviceLock.Unlock()
	if d.Exit || d.dev == nil {
		return 0
	}
	d.identifyRGB.Stop(d.writeIdentifyFrame)
	return 1
}
