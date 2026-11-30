package temperatures

import (
	"OpenLinkHub/src/config"
	"encoding/xml"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// TemperatureLimits contains thresholds for the same sensor as the reading, in
// Celsius. Headroom is the driver's current margin to the operating limit.
type TemperatureLimits struct {
	Max      float32  `json:"max,omitempty"`
	Critical float32  `json:"critical,omitempty"`
	Headroom *float32 `json:"headroom,omitempty"`
}

type TemperatureReading struct {
	Value  float32
	Limits *TemperatureLimits
	Model  string
}

func validUpperLimit(value float32) bool {
	// Some NVMe drives expose an all-ones value in place of a threshold.
	return value > 0 && value <= 200
}

func upperLimits(max, critical float32) *TemperatureLimits {
	if !validUpperLimit(max) {
		max = 0
	}
	if !validUpperLimit(critical) {
		critical = 0
	}
	if max == 0 && critical == 0 {
		return nil
	}
	return &TemperatureLimits{Max: max, Critical: critical}
}

func readMilliCelsius(path string) float32 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	value, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0
	}
	return float32(value) / 1000
}

// ReadHwmonTemperatureLimits reads the thresholds corresponding to an input
// path, for example temp2_max and temp2_crit for temp2_input.
func ReadHwmonTemperatureLimits(input string) *TemperatureLimits {
	stem, ok := strings.CutSuffix(input, "_input")
	if !ok {
		return nil
	}
	return upperLimits(readMilliCelsius(stem+"_max"), readMilliCelsius(stem+"_crit"))
}

func storageTemperatureLimits(input, model string) *TemperatureLimits {
	limits := ReadHwmonTemperatureLimits(input)
	// Samsung specifies 70 °C for the SMART temperature of the 990 PRO and
	// 9100 PRO. The firmware's overheating threshold can be higher.
	for _, family := range []string{"Samsung SSD 990 PRO", "Samsung SSD 9100 PRO"} {
		if model == family || strings.HasPrefix(model, family+" ") {
			if limits == nil {
				return upperLimits(70, 0)
			}
			if limits.Max == 0 || limits.Max > 70 {
				limits.Max = 70
			}
			break
		}
	}
	return limits
}

// GetCpuTemperatureReading uses the dashboard's CPU sensor selection.
func GetCpuTemperatureReading(model string) TemperatureReading {
	value, input, chip := cpuTemperature()
	limits := ReadHwmonTemperatureLimits(input)
	// AMD publishes a 95 °C Tjmax for the Ryzen 9 9950X3D. Apply it to the
	// default package sensor when k10temp does not expose a thermal limit.
	if limits == nil && chip == "k10temp" && filepath.Base(input) == "temp1_input" &&
		strings.HasPrefix(model+" ", "AMD Ryzen 9 9950X3D ") {
		limits = upperLimits(0, 95)
	}
	return TemperatureReading{Value: value, Limits: limits}
}

// GetGpuTemperatureReading keeps the dashboard's NVIDIA/AMD selection. The
// NVIDIA query returns the model, temperature and limit from the same GPU.
func GetGpuTemperatureReading() TemperatureReading {
	index := config.GetConfig().DefaultNvidiaGPU
	if reading := GetGpuTemperatureReadingForIndex(index, true); reading.Value > 0 {
		return reading
	}
	return GetGpuTemperatureReadingForIndex(0, false)
}

// GetGpuTemperatureReadingForIndex never substitutes a different GPU when a sensor cannot be read.
func GetGpuTemperatureReadingForIndex(index int, nvidia bool) TemperatureReading {
	if nvidia {
		if index == -1 {
			return TemperatureReading{}
		}
		output, err := exec.Command("nvidia-smi", "-i", strconv.Itoa(index), "-q", "-x").Output()
		if err == nil {
			if reading := parseNvidiaTemperature(output); reading.Value > 0 {
				return reading
			}
		}
		return TemperatureReading{Value: GetNVIDIAGpuTemperature(index)}
	}
	value, input := amdGpuTemperature()
	return TemperatureReading{Value: value, Limits: ReadHwmonTemperatureLimits(input)}
}

func parseNvidiaTemperature(data []byte) TemperatureReading {
	var result struct {
		Model       string `xml:"gpu>product_name"`
		Temperature struct {
			Value           string `xml:"gpu_temp"`
			MaxOperating    string `xml:"gpu_temp_max_gpu_threshold"`
			Slowdown        string `xml:"gpu_temp_slow_threshold"`
			Headroom        string `xml:"gpu_temp_tlimit"`
			OperatingMargin string `xml:"gpu_temp_max_gpu_tlimit_threshold"`
		} `xml:"gpu>temperature"`
	}
	if xml.Unmarshal(data, &result) != nil {
		return TemperatureReading{}
	}
	parse := func(raw string) (float32, bool) {
		value, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), " C")), 32)
		return float32(value), err == nil && !math.IsNaN(value) && !math.IsInf(value, 0)
	}
	temp := result.Temperature
	value, ok := parse(temp.Value)
	if !ok || value <= 0 {
		return TemperatureReading{}
	}
	max, _ := parse(temp.MaxOperating)
	if !validUpperLimit(max) {
		max, _ = parse(temp.Slowdown)
	}
	limits := upperLimits(max, 0)
	if margin, ok := parse(temp.Headroom); ok {
		operating, _ := parse(temp.OperatingMargin)
		margin -= operating
		if limits == nil {
			limits = &TemperatureLimits{}
		}
		limits.Headroom = &margin
	}
	return TemperatureReading{Value: value, Limits: limits, Model: result.Model}
}
