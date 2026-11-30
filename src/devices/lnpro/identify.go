package lnpro

import "OpenLinkHub/src/rgb"

// writeColor passes every frame through the identify overlay and then hands the
// whole buffer to the upstream writer, so its error handling stays unchanged.
func (d *Device) writeColor(buffer map[byte][]byte) {
	d.identifyLock.Lock()
	defer d.identifyLock.Unlock()
	if d.Exit {
		return
	}

	frames := make(map[byte][]byte, len(buffer))
	for portId, data := range buffer {
		frames[portId] = d.identifyRGB.Frame(portId, data)
	}
	d.writeColorFrames(frames)
}

// writeIdentifyFrame writes one already prepared frame; the caller holds identifyLock.
func (d *Device) writeIdentifyFrame(portId byte, data []byte) {
	d.writeColorFrames(map[byte][]byte{portId: data})
}

// IdentifyChannel blinks one addressable RGB channel without saving a profile.
func (d *Device) IdentifyChannel(channelId int) uint8 {
	d.identifyLock.Lock()
	defer d.identifyLock.Unlock()

	target := d.Devices[channelId]
	if target == nil || target.LedChannels == 0 || target.ContainsPump {
		return 0
	}
	port := target.PortId
	counts := make(map[int]int, len(d.Devices))
	for key, device := range d.Devices {
		if device.LedChannels > 0 && device.PortId == port {
			counts[key] = int(device.LedChannels)
		}
	}
	start, end, total := rgb.IdentifyRange(channelId, counts, nil)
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
