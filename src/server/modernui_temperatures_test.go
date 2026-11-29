package server

import (
	"OpenLinkHub/src/temperatures"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func tempRequest(method, target, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	setModernUiTemperatureRoutes(mux)
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func tempStatus(t *testing.T, rec *httptest.ResponseRecorder) int {
	t.Helper()
	var r struct {
		Status int `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("not a JSON response: %v: %s", err, rec.Body.String())
	}
	return r.Status
}

func TestUiTemperatureSources(t *testing.T) {
	rec := tempRequest(http.MethodGet, "/api/ui/temperatures/sources", "")
	var r struct {
		Status int                        `json:"status"`
		Data   map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || r.Status != 1 {
		t.Fatalf("bad response: %v %s", err, rec.Body.String())
	}
	for _, k := range []string{"graphProfiles", "manual", "sensors", "probes", "hwmon", "storage", "gpus", "multiGpus"} {
		if _, ok := r.Data[k]; !ok {
			t.Errorf("missing %q", k)
		}
	}
	var sensors map[string]string
	_ = json.Unmarshal(r.Data["sensors"], &sensors)
	if len(sensors) != 12 {
		t.Errorf("want 12 sensors, got %d", len(sensors))
	}
	var probes []uiTemperatureProbe
	if err := json.Unmarshal(r.Data["probes"], &probes); err != nil {
		t.Errorf("probes not a list: %s", r.Data["probes"])
	}
}

// probes are read by field name from whatever list type a driver returns
func TestUiTemperatureProbesShape(t *testing.T) {
	type probe struct {
		ChannelId int
		Name      string
		Label     string
		Serial    string
		Product   string
	}
	in := []interface{}{
		[]probe{{ChannelId: 3, Name: "Probe 1", Label: "Front", Serial: "HUB", Product: "Hub"}},
		map[int]probe{2: {ChannelId: 2, Serial: "MEM", Name: "DIMM 2"}, 1: {ChannelId: 1, Serial: "MEM", Name: "DIMM 1"}},
		&probe{ChannelId: 5, Serial: "PTR"},
		nil,
		[]probe{{ChannelId: 9}}, // no serial: not a usable probe
	}
	got := flattenTemperatureProbes(in)
	want := []uiTemperatureProbe{
		{Serial: "HUB", ChannelId: 3, Product: "Hub", Name: "Probe 1", Label: "Front"},
		{Serial: "MEM", ChannelId: 1, Name: "DIMM 1"},
		{Serial: "MEM", ChannelId: 2, Name: "DIMM 2"},
		{Serial: "PTR", ChannelId: 5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if p := flattenTemperatureProbes(nil); p == nil || len(p) != 0 {
		t.Fatal("nil input must give an empty list")
	}
}

func TestUiTemperatureSensorChange(t *testing.T) {
	if !temperatures.AddTemperatureProfile(&temperatures.NewTemperatureProfile{Profile: "uiTest", Sensor: temperatures.SensorTypeCPU}) {
		t.Fatal("could not create test profile")
	}
	before := temperatures.GetTemperatureProfile("uiTest")
	if before == nil {
		t.Fatal("test profile missing")
	}
	post := func(body string) int {
		return tempStatus(t, tempRequest(http.MethodPost, "/api/ui/temperatures/sensor", body))
	}

	if post(`{"profile":"uiTest","sensor":1}`) != 1 {
		t.Fatal("GPU source refused")
	}
	after := temperatures.GetTemperatureProfile("uiTest")
	if after.Sensor != temperatures.SensorTypeGPU {
		t.Fatalf("sensor not changed: %d", after.Sensor)
	}
	if !reflect.DeepEqual(before.Points, after.Points) || !reflect.DeepEqual(before.Profiles, after.Profiles) || before.ZeroRpm != after.ZeroRpm {
		t.Fatal("curve or steps changed with the source")
	}

	if post(`{"profile":"uiTest","sensor":3,"hwmonDeviceId":"hwmon2"}`) != 1 || temperatures.GetTemperatureProfile("uiTest").Device != "hwmon2" {
		t.Fatal("storage source not set")
	}
	if post(`{"profile":"uiTest","sensor":4,"deviceId":"ABC123","channelId":2}`) != 1 {
		t.Fatal("probe source refused")
	}
	if p := temperatures.GetTemperatureProfile("uiTest"); p.Device != "ABC123" || p.ChannelId != 2 {
		t.Fatalf("probe fields wrong: %q %d", p.Device, p.ChannelId)
	}
	// probe channel 0 is a valid source (upstream allows it since 0.9.5)
	if post(`{"profile":"uiTest","sensor":4,"deviceId":"ABC123","channelId":0}`) != 1 {
		t.Fatal("probe channel 0 refused")
	}
	// switching back to CPU clears the probe fields
	if post(`{"profile":"uiTest","sensor":0}`) != 1 {
		t.Fatal("CPU source refused")
	}
	if p := temperatures.GetTemperatureProfile("uiTest"); p.Device != "" || p.ChannelId != 0 {
		t.Fatalf("old source fields kept: %q %d", p.Device, p.ChannelId)
	}

	// the modern UI treats upstream's Internal profiles as read-only: the three presets must carry the flag
	for _, name := range []string{"Quiet", "Normal", "Performance"} {
		if p := temperatures.GetTemperatureProfile(name); p == nil || !p.Internal {
			t.Errorf("%s is not marked Internal any more: adapt static/ui/js/pages/curves.js (BUILTIN)", name)
		}
	}

	refused := map[string]string{
		"built-in profile":      `{"profile":"Normal","sensor":1}`,
		"hidden profile":        `{"profile":"aioCriticalTemperature","sensor":1}`,
		"unknown profile":       `{"profile":"noSuchProfile","sensor":1}`,
		"invalid name":          `{"profile":"a b","sensor":1}`,
		"sensor out of range":   `{"profile":"uiTest","sensor":12}`,
		"multi GPUs, one GPU":   `{"profile":"uiTest","sensor":11}`,
		"gpu index":             `{"profile":"uiTest","sensor":8,"gpuIndex":6}`,
		"storage without drive": `{"profile":"uiTest","sensor":3}`,
		"probe without device":  `{"profile":"uiTest","sensor":4,"channelId":2}`,
		"probe channel -1":      `{"profile":"uiTest","sensor":4,"deviceId":"ABC123","channelId":-1}`,
		"hwmon missing file":    `{"profile":"uiTest","sensor":6,"hwmonDeviceId":"hwmon99","temperatureInputId":"temp9_input","hwmonDevice":"nope"}`,
		"hwmon bad characters":  `{"profile":"uiTest","sensor":6,"hwmonDeviceId":"../x","temperatureInputId":"temp1_input","hwmonDevice":"x"}`,
		"binary missing":        `{"profile":"uiTest","sensor":7,"externalExecutable":"/no/such/binary"}`,
		"broken JSON":           `{"profile":`,
	}
	for name, body := range refused {
		if post(body) != 0 {
			t.Errorf("%s: accepted", name)
		}
	}
	if p := temperatures.GetTemperatureProfile("uiTest"); p.Sensor != temperatures.SensorTypeCPU {
		t.Fatalf("a refused request changed the profile: sensor %d", p.Sensor)
	}
	temperatures.DeleteTemperatureProfile("uiTest")
}
