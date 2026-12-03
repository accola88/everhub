package server

// Development harness only. This file is NOT part of the repository: run.sh injects it into the server package
// with "go build -overlay", so the repository stays untouched.
//
// Sensor values are LIVE: they are polled with read-only GET requests from the OpenLinkHub service that is
// already installed (default http://127.0.0.1:27003), nothing is ever written to it and no device is opened.
// Without an upstream the values are fixed placeholders.

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices/lcd"
	"OpenLinkHub/src/devices/xeneonedge"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	harnessPollInterval = 1500 * time.Millisecond
	harnessTimeout      = 1500 * time.Millisecond
	// iCUE LINK pump / AIO channels report this "type" in the device JSON
	harnessPumpType = 7
)

type harnessChannel struct {
	Temperature float64 `json:"temperature"`
	Rpm         float64 `json:"rpm"`
	Type        int     `json:"type"`
}

type harnessDevice struct {
	Device struct {
		Temperature   float64                   `json:"Temperature"`
		Devices       map[string]harnessChannel `json:"devices"`
		DeviceProfile struct {
			LCDImages map[string]string `json:"LCDImages"`
			LCDImage  string            `json:"LCDImage"`
		} `json:"DeviceProfile"`
	} `json:"device"`
}

type harnessCachedDevice struct {
	at   time.Time
	data harnessDevice
}

// harnessLive holds the latest readings. A failed request keeps the previous value.
type harnessLive struct {
	upstream string
	client   *http.Client

	mutex                              sync.Mutex
	cpuTemp, gpuTemp, cpuLoad, gpuLoad float64
	devices                            map[string]*harnessCachedDevice
	lastError                          map[string]string
}

// get reads a Response and parses its "data" or "device" part with a read-only GET
func (h *harnessLive) get(path string, out interface{}) bool {
	resp, err := h.client.Get(h.upstream + path)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err = http.ErrNotSupported
		} else {
			err = json.NewDecoder(resp.Body).Decode(out)
		}
	}
	h.mutex.Lock()
	defer h.mutex.Unlock()
	if err != nil {
		if h.lastError[path] != err.Error() {
			h.lastError[path] = err.Error()
			log.Printf("live sensors: GET %s%s failed (%v), keeping the previous value", h.upstream, path, err)
		}
		return false
	}
	delete(h.lastError, path)
	return true
}

// number reads {"data": <number>}
func (h *harnessLive) number(path string, previous float64) float64 {
	var response struct {
		Data float64 `json:"data"`
	}
	if h.get(path, &response) {
		return response.Data
	}
	return previous
}

// poll refreshes the host sensors
func (h *harnessLive) poll() {
	h.mutex.Lock()
	cpuTemp, gpuTemp, cpuLoad, gpuLoad := h.cpuTemp, h.gpuTemp, h.cpuLoad, h.gpuLoad
	h.mutex.Unlock()

	cpuTemp = h.number("/api/cpuTemp/clean", cpuTemp)
	gpuTemp = h.number("/api/gpuTemp/clean", gpuTemp)
	cpuLoad = h.number("/api/cpuLoad", cpuLoad)
	gpuLoad = h.number("/api/gpuLoad", gpuLoad)

	h.mutex.Lock()
	h.cpuTemp, h.gpuTemp, h.cpuLoad, h.gpuLoad = cpuTemp, gpuTemp, cpuLoad, gpuLoad
	h.mutex.Unlock()
}

func (h *harnessLive) sensors() (cpuTemp, gpuTemp, cpuLoad, gpuLoad float64) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	return h.cpuTemp, h.gpuTemp, h.cpuLoad, h.gpuLoad
}

// device returns the data of GET /api/devices/<serial>, refreshed at most every poll interval
func (h *harnessLive) device(serial string) harnessDevice {
	h.mutex.Lock()
	cached := h.devices[serial]
	if cached != nil && time.Since(cached.at) < harnessPollInterval {
		defer h.mutex.Unlock()
		return cached.data
	}
	h.mutex.Unlock()

	var fresh harnessDevice
	ok := h.get("/api/devices/"+serial, &fresh)

	h.mutex.Lock()
	defer h.mutex.Unlock()
	if ok {
		h.devices[serial] = &harnessCachedDevice{at: time.Now(), data: fresh}
		return fresh
	}
	if cached != nil {
		cached.at = time.Now() // retry after the interval, keep the previous data
		return cached.data
	}
	return harnessDevice{}
}

// lookup reports the coolant temperature, pump speed and selected image of a device channel
func (h *harnessLive) lookup(serial string, channel int) uiLcdDeviceInfo {
	if len(serial) == 0 {
		return uiLcdDeviceInfo{}
	}
	device := h.device(serial).Device
	info := uiLcdDeviceInfo{}

	entry, ok := device.Devices[strconv.Itoa(channel)]
	if !ok {
		for _, candidate := range device.Devices {
			if candidate.Type == harnessPumpType {
				entry, ok = candidate, true
				break
			}
		}
	}
	if ok {
		info.liquid, info.pump = float32(entry.Temperature), float32(entry.Rpm)
	} else {
		info.liquid = float32(device.Temperature)
	}

	if image := device.DeviceProfile.LCDImages[strconv.Itoa(channel)]; len(image) > 0 {
		info.image = image
	} else {
		info.image = device.DeviceProfile.LCDImage
	}
	return info
}

// HarnessLcdHandler returns a handler for the LCD endpoints. upstream is the base URL of an installed OpenLinkHub
// the live values are read from with GET requests, empty for fixed placeholder values.
func HarnessLcdHandler(upstream string) http.Handler {
	if len(upstream) > 0 {
		live := &harnessLive{
			upstream:  strings.TrimRight(upstream, "/"),
			client:    &http.Client{Timeout: harnessTimeout},
			devices:   make(map[string]*harnessCachedDevice),
			lastError: make(map[string]string),
		}
		live.poll()
		go func() {
			for range time.Tick(harnessPollInterval) {
				live.poll()
			}
		}()

		uiLcdHost = uiLcdHostSensors{
			cpuTemp: func() float32 { v, _, _, _ := live.sensors(); return float32(v) },
			gpuTemp: func() float32 { _, v, _, _ := live.sensors(); return float32(v) },
			cpuLoad: func() int { _, _, v, _ := live.sensors(); return int(v) },
			gpuLoad: func() int { _, _, _, v := live.sensors(); return int(v) },
		}
		lcd.SetUiSensorReader(func(sensor string) float64 {
			cpuTemp, gpuTemp, cpuLoad, gpuLoad := live.sensors()
			switch sensor {
			case lcd.UiSensorCpu:
				return cpuTemp
			case lcd.UiSensorGpu:
				return gpuTemp
			case lcd.UiSensorCpuLoad:
				return cpuLoad
			case lcd.UiSensorGpuLoad:
				return gpuLoad
			}
			return 0
		})
		uiLcdDeviceLookup = live.lookup
		cpuTemp, gpuTemp, cpuLoad, gpuLoad := live.sensors()
		log.Printf("live sensors from %s: CPU %.1f C, GPU %.1f C, CPU load %.1f %%, GPU load %.0f %%", upstream, cpuTemp, gpuTemp, cpuLoad, gpuLoad)
	} else {
		// Fixed values: CPU 52.4 C, GPU 61.2 C, CPU load 18 %, GPU load 27 %, and any serial is an AIO with a
		// 33.4 C coolant and a 2150 RPM pump
		uiLcdHost = uiLcdHostSensors{
			cpuTemp: func() float32 { return 52.4 },
			gpuTemp: func() float32 { return 61.2 },
			cpuLoad: func() int { return 18 },
			gpuLoad: func() int { return 27 },
		}
		lcd.SetUiSensorReader(func(sensor string) float64 {
			switch sensor {
			case lcd.UiSensorCpu:
				return 52.4
			case lcd.UiSensorGpu:
				return 61.2
			case lcd.UiSensorCpuLoad:
				return 18
			case lcd.UiSensorGpuLoad:
				return 27
			}
			return 0
		})
		uiLcdDeviceLookup = func(serial string, channel int) uiLcdDeviceInfo {
			if len(serial) == 0 {
				return uiLcdDeviceInfo{}
			}
			return uiLcdDeviceInfo{liquid: 33.4, pump: 2150}
		}
	}

	mux := http.NewServeMux()
	setModernUiLcdRoutes(mux)
	handleFunc(mux, "/api/lcd/upload", http.MethodPost, lcd.PerformImageUpload)
	// saving a mode profile (Arc, Dots ...) writes into the harness copy of database/lcd, never the installed service
	handleFunc(mux, "/api/lcd/modes", http.MethodPut, updateLcdProfile)
	mux.HandleFunc("POST /__xeneon/preview", func(w http.ResponseWriter, r *http.Request) {
		var data struct {
			Serial string
			Areas  map[int]xeneonedge.WidgetArea
		}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			http.Error(w, "Invalid widget layout", http.StatusBadRequest)
			return
		}
		// a stand-in XENEON EDGE with the dev server's widget areas: web/xeneon.html reads them from the device profile
		profile := &xeneonedge.DeviceProfile{WidgetAreas: data.Areas}
		renderXeneonPreview(w, &common.Device{Serial: data.Serial, ProductType: common.ProductTypeXeneonEdge,
			Instance: &xeneonedge.Device{DeviceProfile: profile}})
	})
	return mux
}
