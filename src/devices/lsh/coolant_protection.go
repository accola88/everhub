package lsh

import "OpenLinkHub/src/config"

// coolingState reads the protection flag and its revision under the same lock
// that protects the RGB writer's view of the flag.
func (d *Device) coolingState() (critical bool, revision uint64) {
	d.deviceLock.Lock()
	defer d.deviceLock.Unlock()
	return d.IsCritical && !config.GetConfig().Manual, d.coolingRevision
}

func (d *Device) criticalCooling() bool {
	critical, _ := d.coolingState()
	return critical
}

// Keep the protection active until every attached AIO reports a valid reading
// below the lower threshold. A cool or unreadable AIO cannot clear another's alarm.
func (d *Device) nextCoolingState(active bool) bool {
	hasAIO, allCool := false, true
	for _, device := range d.Devices {
		if !device.AIO {
			continue
		}
		hasAIO = true
		if device.Temperature > float32(criticalAioCoolantTemp) {
			return true
		}
		if !(device.Temperature > 0 && device.Temperature < float32(criticalAioCoolantTemp-5)) {
			allCool = false
		}
	}
	return active && hasAIO && !allCool
}

// speedForWrite applies protection after profile or manual requests have been evaluated.
func (d *Device) speedForWrite(requested map[int]byte, mode uint8) (map[int]byte, uint8) {
	if !d.criticalCooling() {
		return requested, mode
	}
	speeds := make(map[int]byte)
	for _, device := range d.Devices {
		if device.HasSpeed || device.ContainsPump || device.AIO {
			speeds[device.ChannelId] = 100
		}
	}
	return speeds, 0
}

// writeSpeed sends one speed packet. speedWriter replaces the hardware write in tests.
func (d *Device) writeSpeed(buffer []byte) []byte {
	if d.speedWriter != nil {
		return d.speedWriter(buffer)
	}
	return d.write(modeSetSpeed, dataTypeSetSpeed, buffer)
}

// speedLoopProtection is the first step of every tick of the speed loop. While
// the protection is active it keeps every fan and pump at 100 % and reports true
// so the loop skips its profile evaluation. After the release it makes the next
// evaluation send its result even if the profile did not change, because the
// hardware is still at full speed.
func (d *Device) speedLoopProtection(seenRevision *uint64, evaluated map[int]string, channelSpeeds map[int]byte) (skip bool) {
	critical, revision := d.coolingState()
	if critical {
		*seenRevision = revision
		d.setSpeed(nil, 0)
		return true
	}
	if *seenRevision != revision {
		clear(evaluated)
		for channel := range channelSpeeds {
			channelSpeeds[channel] = 100
		}
		*seenRevision = revision
	}
	return false
}

// updateCoolingSpeed evaluates the AIO readings. On a change it flips the flag
// and, when the protection switched on, writes 100 % at once. The write queues
// behind any speed write in flight (speedCommandLock), so the last speed on the
// wire is the protected one.
func (d *Device) updateCoolingSpeed() (active, changed bool) {
	d.deviceLock.Lock()
	active = d.nextCoolingState(d.IsCritical)
	if active == d.IsCritical {
		d.deviceLock.Unlock()
		return active, false
	}
	d.IsCritical = active
	d.coolingRevision++
	d.deviceLock.Unlock()

	if active && !config.GetConfig().Manual {
		d.setSpeed(nil, 0)
	}
	return active, true
}

// protectLiquidCooler changes the warning lighting and LCD as before. Speed
// protection is enforced at the hardware write, independently of saved profiles.
func (d *Device) protectLiquidCooler() {
	active, changed := d.updateCoolingSpeed()
	if !changed {
		return
	}
	if active {
		d.DeviceProfile.LCDMode = 0
	} else {
		d.DeviceProfile.LCDMode = d.OriginalProfile.LCDMode
	}
	for _, device := range d.Devices {
		if device.LedChannels > 0 {
			if active {
				device.RGB = "colorpulse"
			} else {
				device.RGB = d.OriginalProfile.RGBProfiles[device.ChannelId]
			}
		}
	}
	if d.activeRgb != nil {
		d.activeRgb.Exit <- true
		d.activeRgb = nil
	}
	d.setDeviceColor()
}
