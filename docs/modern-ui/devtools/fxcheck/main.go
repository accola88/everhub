// fxcheck: runs the repository's Go effect code (copied to ./rgb, see setup.sh) the way the device loops do
// (src/devices/k100 + lsh) for a list of cases and writes r.Raw of every frame as JSON.
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"time"

	"fxcheck/common"
	"fxcheck/rgb"
	"fxcheck/shimrand"
)

type Temps struct {
	Cpu, Gpu, Liquid, Probe float64
}

type ProbeRange struct {
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
}

type Case struct {
	Name             string       `json:"name"`
	ID               string       `json:"id"`
	N                int          `json:"n"`
	Profile          rgb.Profile  `json:"profile"`
	DeviceBrightness *float64     `json:"deviceBrightness"`
	IsAIO            bool         `json:"isAIO"`
	HasLCD           bool         `json:"hasLCD"`
	Times            []float64    `json:"times"`
	Temps            []Temps      `json:"temps"`
	Seed             uint32       `json:"seed"`
	Smooth           bool         `json:"smooth"`
	ProbeRange       *ProbeRange  `json:"probeRange"`
}

type Result struct {
	Name   string       `json:"name"`
	Panic  string       `json:"panic,omitempty"`
	Frames [][][3]int   `json:"frames"`
}

func run(c Case) (res Result) {
	res.Name = c.Name
	defer func() {
		if e := recover(); e != nil {
			res.Panic = fmt.Sprint(e)
		}
	}()

	base := time.Unix(1000000, 0)
	rgb.SetNow(base)
	startTime := rgb.Now()
	shimrand.Seed(c.Seed)

	// d.activeRgb = rgb.Exit() + random colours, once
	activeRgb := rgb.Exit()
	activeRgb.RGBStartColor = rgb.GenerateRandomColor(1)
	activeRgb.RGBEndColor = rgb.GenerateRandomColor(1)

	// lnpro keeps these between frames
	var previousColor *rgb.Color
	var previousTemp float64

	for fi, ms := range c.Times {
		rgb.SetNow(base.Add(time.Duration(math.Round(ms * 1e6))))
		temps := Temps{}
		if fi < len(c.Temps) {
			temps = c.Temps[fi]
		}

		profile := c.Profile // fresh copy per frame, like GetRgbProfile()
		rgbCustomColor := true
		rgbModeSpeed := common.FClamp(profile.Speed, 0.1, 10)
		if (rgb.Color{}) == profile.StartColor || (rgb.Color{}) == profile.EndColor {
			rgbCustomColor = false
		}
		r := rgb.New(
			c.N,
			rgbModeSpeed,
			nil,
			nil,
			profile.Brightness,
			common.Clamp(profile.Smoothness, 1, 100),
			time.Duration(rgbModeSpeed)*time.Second,
			rgbCustomColor,
		)
		r.HasLCD = c.HasLCD
		r.IsAIO = c.IsAIO
		r.ChannelId = 0

		if rgbCustomColor {
			r.RGBStartColor = &profile.StartColor
			r.RGBEndColor = &profile.EndColor
			r.RGBMiddleColor = &profile.MiddleColor
		} else {
			r.RGBStartColor = activeRgb.RGBStartColor
			r.RGBEndColor = activeRgb.RGBEndColor
			r.RGBMiddleColor = activeRgb.RGBMiddleColor
		}
		if r.RGBMiddleColor == nil {
			r.RGBMiddleColor = &rgb.Color{}
		}

		if c.DeviceBrightness != nil {
			r.RGBBrightness = *c.DeviceBrightness
			r.RGBStartColor.Brightness = r.RGBBrightness
			r.RGBEndColor.Brightness = r.RGBBrightness
			r.RGBMiddleColor.Brightness = r.RGBBrightness
		}
		r.MinTemp = profile.MinTemp
		r.MaxTemp = profile.MaxTemp

		switch c.ID {
		case "off":
			r.Raw = map[int][]byte{}
			for i := 0; i < c.N; i++ {
				r.Raw[i] = []byte{0, 0, 0}
			}
		case "rainbow":
			r.Rainbow(startTime)
		case "pastelrainbow":
			r.PastelRainbow(startTime)
		case "spiralrainbow":
			r.SpiralRainbow(startTime)
		case "pastelspiralrainbow":
			r.PastelSpiralRainbow(startTime)
		case "arc":
			r.Arc(startTime)
		case "rain":
			r.Rain(startTime)
		case "watercolor":
			r.Watercolor(startTime)
		case "gradient":
			r.ColorshiftGradient(startTime, profile.Gradients, profile.Speed)
		case "liquid-temperature", "cpu-temperature", "gpu-temperature", "probe-temperature":
			v := temps.Cpu
			switch c.ID {
			case "gpu-temperature":
				v = temps.Gpu
			case "liquid-temperature":
				v = temps.Liquid
			case "probe-temperature":
				v = temps.Probe
				r.MinTemp = profile.MinTemp
				r.MaxTemp = profile.MaxTemp
				r.RGBStartColor.Temperature = r.MinTemp
				r.RGBEndColor.Temperature = r.MaxTemp
				if c.ProbeRange != nil {
					if c.ProbeRange.Min != nil && *c.ProbeRange.Min >= 0 {
						r.MinTemp = *c.ProbeRange.Min
						r.RGBStartColor.Temperature = *c.ProbeRange.Min
					}
					if c.ProbeRange.Max != nil && *c.ProbeRange.Max > 0 {
						r.MaxTemp = *c.ProbeRange.Max
						r.RGBEndColor.Temperature = *c.ProbeRange.Max
					}
				}
			}
			if c.Smooth {
				r.PreviousColor, r.PreviousTemp = previousColor, previousTemp
			}
			r.Temperature(v)
			if c.Smooth {
				previousColor, previousTemp = r.PreviousColor, r.PreviousTemp
			}
		case "colorpulse":
			r.Colorpulse(&startTime)
		case "static":
			r.Static()
		case "rotator":
			r.Rotator(&startTime)
		case "wave":
			r.Wave(&startTime)
		case "storm":
			r.Storm()
		case "flickering":
			r.Flickering(&startTime)
		case "colorshift":
			r.Colorshift(&startTime, activeRgb)
		case "circleshift":
			r.CircleShift(&startTime)
		case "circle":
			r.Circle(&startTime)
		case "spinner":
			r.Spinner(&startTime)
		case "colorwarp":
			r.Colorwarp(&startTime, activeRgb)
		case "nebula":
			r.Nebula(&startTime)
		case "marquee":
			r.Marquee(&startTime)
		case "rotarystack":
			r.RotaryStack(&startTime)
		case "sequential":
			r.Sequential(&startTime)
		case "visor":
			r.Visor(&startTime)
		default:
			panic("unknown effect " + c.ID)
		}

		frame := make([][3]int, c.N)
		for i := 0; i < c.N; i++ {
			if px, ok := r.Raw[i]; ok {
				frame[i] = [3]int{int(px[0]), int(px[1]), int(px[2])}
			}
		}
		res.Frames = append(res.Frames, frame)
	}
	return res
}

func main() {
	in, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var cases []Case
	if err := json.Unmarshal(in, &cases); err != nil {
		panic(err)
	}
	out := make([]Result, 0, len(cases))
	for _, c := range cases {
		out = append(out, run(c))
	}
	b, _ := json.Marshal(out)
	if err := os.WriteFile(os.Args[2], b, 0o644); err != nil {
		panic(err)
	}
}
