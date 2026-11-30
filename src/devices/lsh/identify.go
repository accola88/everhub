package lsh

import (
	"sort"
	"time"
)

// identifyTicks on or off phases make up one marker: 5 s in total.
const identifyTicks = 10

// identifyStep is the length of one phase. The phase comes from a tick counter,
// so on and off last equally long; the deadline only guards against a stalled ticker.
var identifyStep = 500 * time.Millisecond

// IdentifyChannel briefly marks one directly connected RGB fan. No profile is
// changed or saved. A server-side deadline restores static colours even if the
// browser closes; animated frames continue updating underneath the marker.
func (d *Device) IdentifyChannel(channelId int) uint8 {
	d.deviceLock.Lock()
	defer d.deviceLock.Unlock()
	if !d.identifyAllowed() {
		return 0
	}
	return d.identifyChannelLocked(channelId, -1)
}

// IdentifySubChannel marks one fan on a LINK RGB adapter.
func (d *Device) IdentifySubChannel(channelId, subId int) uint8 {
	d.deviceLock.Lock()
	defer d.deviceLock.Unlock()
	if !d.identifyAllowed() {
		return 0
	}
	return d.identifyChannelLocked(channelId, subId)
}

func (d *Device) identifyChannelLocked(channelId, subId int) uint8 {
	fan := d.Devices[channelId]
	if fan == nil || fan.LedChannels == 0 {
		return 0
	}
	keys := make([]int, 0, len(d.Devices))
	for k := range d.Devices {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	start, total := 0, 0
	for _, k := range keys {
		if k == channelId {
			start = total
		}
		total += int(d.Devices[k].LedChannels) * 3
	}
	// Do not guess offsets if the current frame has a different topology.
	if total == 0 || len(d.identifyFrame) != total {
		return 0
	}
	end := start + int(fan.LedChannels)*3
	if subId >= 0 && fan.IsLinkAdapter {
		part, ok := fan.SubDevices[subId]
		if !ok || part.Total == 0 {
			return 0
		}
		subStart, subTotal := 0, 0
		for id, device := range fan.SubDevices {
			subTotal += int(device.Total) * 3
			if id < subId {
				subStart += int(device.Total) * 3
			}
		}
		if subTotal != end-start {
			return 0
		}
		start += subStart
		end = start + int(part.Total)*3
	} else if subId >= 0 || !fan.HasSpeed || fan.AIO || fan.ContainsPump || fan.IsVrmCooler || fan.IsLinkAdapter || fan.IsPSU {
		return 0
	}
	d.identifyStart, d.identifyEnd = start, end
	d.identifyUntil = time.Now().Add(identifyTicks * identifyStep)
	d.identifyTick = 0
	d.identifyGeneration++
	generation := d.identifyGeneration
	d.identifyFlush()
	go d.runIdentify(generation, identifyStep)
	return 1
}

// identifyFlush writes the cached frame with the marker laid over it. The caller
// holds deviceLock. identifyWrite replaces the hardware write in tests.
func (d *Device) identifyFlush() {
	if d.identifyWrite != nil {
		d.identifyWrite(d.identifyOverlay(d.identifyFrame))
		return
	}
	d.writeColorLocked(d.identifyFrame)
}

// All identification state is guarded by deviceLock.
func (d *Device) identifyAllowed() bool {
	return !d.Exit && !d.IsCritical && d.DeviceProfile != nil
}

// Called by every RGB producer after its LCD masks and brightness protection.
func (d *Device) rememberIdentifyFrame(data []byte) {
	if len(data) != len(d.identifyFrame) {
		d.identifyUntil = time.Time{}
		d.identifyGeneration++
	}
	d.identifyFrame = append(d.identifyFrame[:0], data...)
}

func (d *Device) identifyOverlay(data []byte) []byte {
	if !d.identifyAllowed() {
		d.identifyUntil = time.Time{}
		return data
	}
	if !time.Now().Before(d.identifyUntil) {
		return data
	}
	return identifyColor(data, d.identifyStart, d.identifyEnd, d.identifyTick%2 == 0, d.GlobalBrightness)
}

func (d *Device) runIdentify(generation uint64, step time.Duration) {
	ticker := time.NewTicker(step)
	defer ticker.Stop()
	for range ticker.C {
		d.deviceLock.Lock()
		if generation != d.identifyGeneration {
			d.deviceLock.Unlock()
			return
		}
		if !d.identifyAllowed() {
			d.identifyUntil = time.Time{}
			d.deviceLock.Unlock()
			return
		}
		d.identifyTick++
		done := d.identifyTick >= identifyTicks || !time.Now().Before(d.identifyUntil)
		if done {
			d.identifyUntil = time.Time{}
		}
		d.identifyFlush()
		d.deviceLock.Unlock()
		if done {
			return
		}
	}
}

// identifyColor returns a copy only while marking a fan; the cached frame and
// the caller's buffer always retain the current, unmodified RGB effect. on is
// the blink phase: lit cyan or dark.
func identifyColor(frame []byte, start, end int, on bool, brightness float64) []byte {
	if start < 0 || end > len(frame) || end <= start || (end-start)%3 != 0 {
		return frame
	}
	out := append([]byte(nil), frame...)
	level := byte(80) // deliberately dim cyan, below full-output effects
	if brightness > 0 && brightness < 1 {
		level = byte(float64(level) * brightness)
	}
	if !on {
		level = 0
	}
	for i := start; i < end; i += 3 {
		out[i], out[i+1], out[i+2] = 0, level, level
	}
	return out
}

// StopIdentify restores the original frame immediately.
func (d *Device) StopIdentify() uint8 {
	d.deviceLock.Lock()
	defer d.deviceLock.Unlock()
	if !d.identifyAllowed() || d.dev == nil {
		return 0
	}
	if !d.identifyUntil.IsZero() {
		d.identifyUntil = time.Time{}
		d.identifyGeneration++
		d.identifyFlush()
	}
	return 1
}
