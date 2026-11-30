package gc553g2

import (
	"OpenLinkHub/src/logger"
	"fmt"
	"math"
	"time"
)

type lightingAnimation struct {
	done       chan struct{}
	effect     string
	color      [3]uint8
	brightness int
	period     time.Duration
}

func IsAnimatedEffect(effect string) bool {
	return effect == "breathing" || effect == "blinking" || effect == "cycle"
}

// stopLightingAnimation is called with rgbMu held.
func (d *Device) stopLightingAnimation() {
	if d.animation != nil {
		close(d.animation.done)
		d.animation = nil
	}
}

// SetRgbAnimation runs an effect through the standard LampArray interface.
func (d *Device) SetRgbAnimation(effect string, red, green, blue, brightness, speed int) uint8 {
	if !IsAnimatedEffect(effect) || brightness < 0 || brightness > 100 || speed < 1 || speed > 100 {
		return ResultInvalid
	}
	for _, c := range []int{red, green, blue} {
		if c < 0 || c > 255 {
			return ResultInvalid
		}
	}
	d.rgbMu.Lock()
	defer d.rgbMu.Unlock()
	if d.lamp == nil || d.stopped() {
		return ResultUnavailable
	}
	a := &lightingAnimation{
		done: make(chan struct{}), effect: effect, color: [3]uint8{uint8(red), uint8(green), uint8(blue)},
		brightness: brightness, period: 600*time.Millisecond + time.Duration(100-speed)*54*time.Millisecond,
	}
	if err := d.lamp.setColor(a.color, a.brightness, true); err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: unable to start lighting effect")
		return ResultFailed
	}
	d.stopLightingAnimation()
	d.animation = a
	d.mutex.Lock()
	d.Rgb.Mode = "animated:" + effect
	d.Rgb.Error = ""
	d.Rgb.Color = fmt.Sprintf("#%02x%02x%02x", red, green, blue)
	d.Rgb.Brightness, d.Rgb.Speed, d.Rgb.UpdatedAt = brightness, speed, now()
	d.mutex.Unlock()
	go d.runLightingAnimation(a, max(50*time.Millisecond, time.Duration(d.lamp.minUpdateUs)*time.Microsecond))
	return ResultOK
}

func (d *Device) runLightingAnimation(a *lightingAnimation, interval time.Duration) {
	start := time.Now()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-d.stopChan:
			return
		case <-a.done:
			return
		case at := <-ticker.C:
			if !d.writeAnimationFrame(a, at.Sub(start)) {
				return
			}
		}
	}
}

func (d *Device) writeAnimationFrame(a *lightingAnimation, elapsed time.Duration) bool {
	d.rgbMu.Lock()
	defer d.rgbMu.Unlock()
	if d.animation != a || d.stopped() {
		return false
	}
	phase := float64(elapsed%a.period) / float64(a.period)
	color, brightness := a.color, a.brightness
	switch a.effect {
	case "breathing":
		brightness = int(math.Round(float64(brightness) * (1 + math.Cos(2*math.Pi*phase)) / 2))
	case "blinking":
		if phase >= .5 {
			brightness = 0
		}
	case "cycle":
		// Rotate smoothly through the RGB channels, starting at the selected colour.
		step := int(phase * 3)
		fraction := phase*3 - float64(step)
		for i := range color {
			from, to := a.color[(i+step)%3], a.color[(i+step+1)%3]
			color[i] = uint8(math.Round(float64(from)*(1-fraction) + float64(to)*fraction))
		}
	}
	if err := d.lamp.setColor(color, brightness, false); err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: lighting effect stopped")
		d.stopLightingAnimation()
		d.mutex.Lock()
		d.Rgb.Mode, d.Rgb.Error = "", err.Error()
		d.mutex.Unlock()
		return false
	}
	return true
}
