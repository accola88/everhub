package server

// Package: server
// Fan curve helpers of the modern WebUI. Additive only: the classic temperature pages and the
// existing /api/temperatures/* endpoints are untouched.
//   - GET  /api/ui/temperatures/sources: everything the "new curve" form needs and the classic page
//     receives server-side in its template (probes, hwmon sensors, drives, GPUs, curve or step mode).
//   - POST /api/ui/temperatures/sensor: changes the temperature source of an existing user profile.
//     The classic API can only set the source when a profile is created; the rules here are the
//     same as in requests.ProcessNewTemperatureProfile / temperatures.AddTemperatureProfile.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/systeminfo"
	"OpenLinkHub/src/temperatures"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
)

type uiTemperatureProbe struct {
	Serial    string `json:"serial"`
	ChannelId int    `json:"channelId"`
	Product   string `json:"product"`
	Name      string `json:"name"`
	Label     string `json:"label"`
}

type uiTemperatureSensorRequest struct {
	Profile            string `json:"profile"`
	Sensor             uint8  `json:"sensor"`
	DeviceId           string `json:"deviceId"`
	ChannelId          int    `json:"channelId"`
	HwmonDeviceId      string `json:"hwmonDeviceId"`
	TemperatureInputId string `json:"temperatureInputId"`
	HwmonDevice        string `json:"hwmonDevice"`
	ExternalExecutable string `json:"externalExecutable"`
	GpuIndex           uint8  `json:"gpuIndex"`
}

// built-in profiles the classic page does not offer for editing; upstream marks them Internal (the backend refuses
// to change or delete those), the names stay as a fallback for a backend without the flag
var uiBuiltinTemperatureProfiles = map[string]bool{"Normal": true, "Quiet": true, "Performance": true}

func setModernUiTemperatureRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/ui/temperatures/sources", http.MethodGet, getUiTemperatureSources)
	handleFunc(r, "/api/ui/temperatures/sensor", http.MethodPost, setUiTemperatureSensor)
}

// uiTemperatureProbes flattens devices.SnapshotTemperatureProbes() (GetTemperatureProbes over a snapshot of the device
// list): one list per device driver, read by field name
// (the drivers use the same field names but their own struct types)
func uiTemperatureProbes() []uiTemperatureProbe {
	return flattenTemperatureProbes(devices.SnapshotTemperatureProbes())
}

// flattenTemperatureProbes walks slices / maps of probe structs (Serial, ChannelId, Product, Name, Label)
func flattenTemperatureProbes(list interface{}) []uiTemperatureProbe {
	out := make([]uiTemperatureProbe, 0)
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		for v.IsValid() && (v.Kind() == reflect.Interface || v.Kind() == reflect.Ptr) {
			if v.IsNil() {
				return
			}
			v = v.Elem()
		}
		if !v.IsValid() {
			return
		}
		switch v.Kind() {
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		case reflect.Map:
			keys := v.MapKeys()
			sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i].Interface()) < fmt.Sprint(keys[j].Interface()) })
			for _, k := range keys {
				walk(v.MapIndex(k))
			}
		case reflect.Struct:
			str := func(name string) string {
				if f := v.FieldByName(name); f.IsValid() && f.Kind() == reflect.String {
					return f.String()
				}
				return ""
			}
			p := uiTemperatureProbe{Serial: str("Serial"), Product: str("Product"), Name: str("Name"), Label: str("Label")}
			if f := v.FieldByName("ChannelId"); f.IsValid() && f.CanInt() {
				p.ChannelId = int(f.Int())
			}
			if p.Serial != "" {
				out = append(out, p)
			}
		default:
		}
	}
	walk(reflect.ValueOf(list))
	return out
}

// getUiTemperatureSources returns the sources a profile can use
func getUiTemperatureSources(w http.ResponseWriter, _ *http.Request) {
	info := systeminfo.GetInfo()
	gpus := make([]systeminfo.GpuData, 0)
	storage := make([]systeminfo.StorageData, 0)
	if info != nil {
		for _, g := range info.GPU {
			gpus = append(gpus, g)
		}
		sort.Slice(gpus, func(i, j int) bool { return gpus[i].Index < gpus[j].Index })
		if info.Storage != nil {
			storage = append(storage, *info.Storage...)
		}
	}
	resp := &Response{
		Code:   http.StatusOK,
		Status: 1,
		Data: map[string]interface{}{
			"graphProfiles": config.GetConfig().GraphProfiles,
			"manual":        config.GetConfig().Manual,
			"sensors":       temperatures.GetSupportedTemperatureSensors(),
			"probes":        uiTemperatureProbes(),
			"hwmon":         temperatures.GetExternalHwMonSensors(),
			"storage":       storage,
			"gpus":          gpus,
			"multiGpus":     len(config.GetConfig().NvidiaGpuIndex) >= 2,
		},
	}
	resp.Send(w)
}

// validateUiTemperatureSensor checks a source with the rules of the classic "new profile" request and
// returns the profile with the new source applied (same field mapping as temperatures.AddTemperatureProfile)
func validateUiTemperatureSensor(req *uiTemperatureSensorRequest, pf temperatures.TemperatureProfileData) (temperatures.TemperatureProfileData, string, bool) {
	invalid := language.GetValue("txtInvalidSensorValue")
	if req.Sensor > temperatures.SensorTypeMultiGPUs {
		return pf, invalid, false
	}
	if req.Sensor == temperatures.SensorTypeMultiGPUs && len(config.GetConfig().NvidiaGpuIndex) < 2 {
		return pf, invalid, false
	}
	if req.GpuIndex > 5 {
		return pf, language.GetValue("txtInvalidGpuIndex"), false
	}

	pf.Device, pf.ChannelId, pf.HwmonDevice, pf.TemperatureInputId = "", 0, "", ""
	switch req.Sensor {
	case temperatures.SensorTypeStorage:
		if len(req.HwmonDeviceId) < 1 {
			return pf, invalid, false
		}
		pf.Device = req.HwmonDeviceId
	case temperatures.SensorTypeTemperatureProbe, temperatures.SensorTypeGlobalTemperature:
		// probe channel 0 is valid (AddTemperatureProfile accepts it since upstream 0.9.5)
		if len(req.DeviceId) < 1 || req.ChannelId < 0 {
			return pf, invalid, false
		}
		pf.Device, pf.ChannelId = req.DeviceId, req.ChannelId
	case temperatures.SensorTypeExternalHwMon:
		hw := language.GetValue("txtInvalidHwMon")
		if !common.AlphanumericUnderscore.MatchString(req.HwmonDeviceId) ||
			!common.AlphanumericUnderscore.MatchString(req.TemperatureInputId) ||
			!common.AlphanumericUnderColon.MatchString(req.HwmonDevice) {
			return pf, hw, false
		}
		path := fmt.Sprintf("/sys/class/hwmon/%s/%s", req.HwmonDeviceId, req.TemperatureInputId)
		if !common.FileExists(path) {
			return pf, hw, false
		}
		pf.Device, pf.HwmonDevice, pf.TemperatureInputId = path, req.HwmonDevice, req.TemperatureInputId
	case temperatures.SensorTypeExternalExecutable:
		bad := language.GetValue("txtInvalidExternalFile")
		if !common.AlphanumericUnderDashPath.MatchString(req.ExternalExecutable) || !common.FileExists(req.ExternalExecutable) {
			return pf, bad, false
		}
		pf.Device = req.ExternalExecutable
	}
	pf.Sensor = req.Sensor
	pf.GPUIndex = req.GpuIndex
	return pf, "", true
}

// setUiTemperatureSensor changes the temperature source of a user profile; curve points and steps stay as they are
func setUiTemperatureSensor(w http.ResponseWriter, r *http.Request) {
	fail := func(msg string) {
		(&Response{Code: http.StatusOK, Status: 0, Message: msg}).Send(w)
	}
	req := &uiTemperatureSensorRequest{}
	if err := json.NewDecoder(r.Body).Decode(req); err != nil {
		fail(language.GetValue("txtUnableToValidateRequest"))
		return
	}
	if !common.AlphanumericRegex.MatchString(req.Profile) {
		fail(language.GetValue("txtProfileInvalidName"))
		return
	}
	current := temperatures.GetTemperatureProfile(req.Profile)
	if current == nil || current.Hidden || current.Internal || current.Linear || uiBuiltinTemperatureProfiles[req.Profile] {
		fail(language.GetValue("txtNonExistingSpeedProfile"))
		return
	}
	pf, msg, ok := validateUiTemperatureSensor(req, *current)
	if !ok {
		fail(msg)
		return
	}
	if temperatures.UpdateTemperatureProfileGraph(req.Profile, pf) != 1 {
		fail(language.GetValue("txtSpeedProfileNotUpdated"))
		return
	}
	(&Response{Code: http.StatusOK, Status: 1, Message: language.GetValue("txtSpeedProfileUpdated")}).Send(w)
}
