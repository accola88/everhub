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
	_, supported := nativeEffectCode(effect)
	return supported && effect != "static"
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
	if effect == "flashing" {
		a.period = a.period * 2 / 3
	}
	if err := a.write(d.lamp, 0, true); err != nil {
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
	if err := a.write(d.lamp, elapsed, false); err != nil {
		logEvent("error", logger.Fields{"serial": d.Serial, "error": err}, "GC553G2: lighting effect stopped")
		d.stopLightingAnimation()
		d.mutex.Lock()
		d.Rgb.Mode, d.Rgb.Error = "", err.Error()
		d.mutex.Unlock()
		return false
	}
	return true
}

func (a *lightingAnimation) write(lamp *LampArray, elapsed time.Duration, takeControl bool) error {
	phase := float64(elapsed%a.period) / float64(a.period)
	return lamp.setFrame(func(x float64) [3]uint8 {
		return animationColor(a.effect, a.color, phase, x)
	}, a.brightness, takeControl)
}

// Keep these frames in sync with capture-effects.js, which previews them before Save.
func animationColor(effect string, base [3]uint8, phase, x float64) [3]uint8 {
	color, level := base, 1.0
	pulse := func(p float64) float64 { return (1 + math.Cos(2*math.Pi*p)) / 2 }
	wrap := func(p float64) float64 { return p - math.Floor(p) }
	tail := func(distance, length float64) float64 {
		if distance < 0 {
			return 0
		}
		return max(0, 1-distance/length)
	}
	rainbow := func(hue float64) [3]uint8 {
		h := wrap(hue) * 6
		var rgb [3]uint8
		for i, offset := range [...]float64{5, 3, 1} {
			k := math.Mod(h+offset, 6)
			rgb[i] = uint8(math.Round(255 * (1 - max(0, min(k, 4-k, 1)))))
		}
		return rgb
	}
	switch effect {
	case "breathing":
		level = pulse(phase)
	case "blinking":
		if phase >= .5 {
			level = 0
		}
	case "cycle":
		step := int(phase * 3)
		fraction := phase*3 - float64(step)
		for i := range color {
			from, to := base[(i+step)%3], base[(i+step+1)%3]
			color[i] = uint8(math.Round(float64(from)*(1-fraction) + float64(to)*fraction))
		}
	case "rainbow":
		color = rainbow(x + phase)
	case "rainbow-breath":
		color, level = rainbow(x), pulse(phase)
	case "comet", "rainbow-comet":
		distance := phase*1.35 - x
		level = tail(distance, .35)
		if effect == "rainbow-comet" {
			color = rainbow(distance/.35 + phase)
		}
	case "dancing-flash":
		level = tail(math.Abs(x-pulse(phase)), .27) * (.25 + .75*pulse(phase))
	case "rainbow-flash":
		color = rainbow(x + phase)
		if phase >= .28 {
			level = 0
		}
	case "wave":
		level = .12 + .88*math.Pow(pulse(x-phase), 3)
	case "glowing-yoyo":
		level = tail(math.Abs(x-pulse(phase)), .44)
	case "starry-night":
		level = math.Pow(pulse(phase+x*3.71), 7)
	case "flashing":
		if phase >= .18 {
			level = 0
		}
	case "rainbow-wave":
		color, level = rainbow(x-phase), .35+.65*pulse(x-phase)
	}
	for i, channel := range color {
		color[i] = uint8(math.Round(float64(channel) * level))
	}
	return color
}
