package server

// Package: server
// Device introspection for the modern WebUI.
//
// The modern UI must show every device OpenLinkHub supports - including devices added
// in the future - without a hand-maintained per-model table. It therefore derives what a
// device can do from the device implementation itself, the same way the REST layer
// already dispatches requests (devices.CallDeviceMethod uses reflection):
//
//   - methods:  exported methods of the device (e.g. UpdateSpeedProfile, UpdatePollingRate)
//   - flags:    basic fields that are hidden from the regular JSON (json:"-"), e.g. LedChannels
//   - channels: basic fields of every entry in the device's "Devices" map (fans, pumps, LED ports)
//   - rgbChannels: the same for a separate "RgbDevices" map (Commander Core / XT / Duo, Corsair One)
//   - category: a coarse device type used to pick a page layout
//
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
)

type uiChannel struct {
	Key    string                 `json:"key"`
	Fields map[string]interface{} `json:"fields"`
}

type uiDeviceInfo struct {
	Serial   string                 `json:"serial"`
	Product  string                 `json:"product"`
	Hidden   bool                   `json:"hidden"`
	Template string                 `json:"template"`
	Category string                 `json:"category"`
	Methods  []string               `json:"methods"`
	Flags    map[string]interface{} `json:"flags"`
	Channels []uiChannel            `json:"channels"`
	// RGB ports kept apart from the fan channels by some controllers (LED counts are json:"-" there too)
	RgbChannels []uiChannel `json:"rgbChannels,omitempty"`
}

// basicValue returns the value of a field if it is a plain scalar, otherwise ok=false
func basicValue(v reflect.Value) (interface{}, bool) {
	switch v.Kind() {
	case reflect.Bool:
		return v.Bool(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return v.Uint(), true
	case reflect.Float32, reflect.Float64:
		return v.Float(), true
	case reflect.String:
		return v.String(), true
	default:
		return nil, false
	}
}

// scalarFields collects exported scalar fields of a struct. onlyHidden limits the result
// to fields that are not part of the regular JSON output (tagged json:"-").
func scalarFields(v reflect.Value, onlyHidden bool) map[string]interface{} {
	out := make(map[string]interface{})
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return out
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return out
	}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		if onlyHidden && f.Tag.Get("json") != "-" {
			continue
		}
		if val, ok := basicValue(v.Field(i)); ok {
			out[f.Name] = val
		}
	}
	return out
}

// exportedMethods lists the exported methods of a device implementation
func exportedMethods(instance interface{}) []string {
	t := reflect.TypeOf(instance)
	if t == nil {
		return nil
	}
	methods := make([]string, 0, t.NumMethod())
	for i := 0; i < t.NumMethod(); i++ {
		methods = append(methods, t.Method(i).Name)
	}
	sort.Strings(methods)
	return methods
}

// deviceChannels reads the "Devices" map (fans, pumps, LED ports ...) if the device has one
func deviceChannels(instance interface{}) []uiChannel {
	return channelMap(instance, "Devices")
}

// channelMap reads the basic fields of every entry of a map field of the device, sorted by key
func channelMap(instance interface{}, field string) []uiChannel {
	v := reflect.ValueOf(instance)
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	m := v.FieldByName(field)
	if !m.IsValid() || m.Kind() != reflect.Map {
		return nil
	}
	type keyed struct {
		num int64
		ch  uiChannel
	}
	list := make([]keyed, 0, m.Len())
	iter := m.MapRange()
	for iter.Next() {
		fields := scalarFields(iter.Value(), false)
		if len(fields) == 0 {
			continue // e.g. keyboards keep a map[int]string here
		}
		k := iter.Key()
		num := int64(0)
		switch k.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			num = k.Int()
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			num = int64(k.Uint())
		}
		list = append(list, keyed{num: num, ch: uiChannel{Key: fmt.Sprint(k.Interface()), Fields: fields}})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].num != list[j].num {
			return list[i].num < list[j].num
		}
		return list[i].ch.Key < list[j].ch.Key
	})
	channels := make([]uiChannel, len(list))
	for i, k := range list {
		channels[i] = k.ch
	}
	return channels
}

// structType unwraps pointers/maps/slices of a type down to the struct type
func structType(t reflect.Type) reflect.Type {
	for t != nil && (t.Kind() == reflect.Ptr || t.Kind() == reflect.Map || t.Kind() == reflect.Slice) {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	return t
}

// hasField reports whether the device type has a (nested) field, e.g. hasField(d, "DeviceProfile", "Equalizers").
// It inspects the type, not the value, so it works before a device has loaded its profile.
func hasField(instance interface{}, path ...string) bool {
	t := reflect.TypeOf(instance)
	for _, name := range path {
		st := structType(t)
		if st == nil {
			return false
		}
		f, ok := st.FieldByName(name)
		if !ok {
			return false
		}
		t = f.Type
	}
	return true
}

// channelHasField reports whether entries of the device's "Devices" map have a field (fans, pumps, LED ports)
func channelHasField(instance interface{}, name string) bool {
	st := structType(reflect.TypeOf(instance))
	if st == nil {
		return false
	}
	f, ok := st.FieldByName("Devices")
	if !ok || f.Type.Kind() != reflect.Map {
		return false
	}
	ct := structType(f.Type.Elem())
	if ct == nil {
		return false
	}
	_, ok = ct.FieldByName(name)
	return ok
}

// deviceCategory picks a coarse page layout. It only relies on the device implementation
// itself, so newly added devices are categorised automatically.
func deviceCategory(instance interface{}, template string, methods []string, _ []uiChannel) string {
	has := func(m string) bool {
		i := sort.SearchStrings(methods, m)
		return i < len(methods) && methods[i] == m
	}
	switch {
	case hasField(instance, "CaptureProductId"): // capture card (AVerMedia Live Gamer Ultra 2.1)
		return "capture"
	case hasField(instance, "UIKeyboard") || hasField(instance, "DeviceProfile", "Keyboards"):
		return "keyboard"
	case hasField(instance, "ThumbStickModes") || hasField(instance, "DeviceProfile", "AnalogData") || hasField(instance, "StickSensitivity"):
		return "controller"
	case hasField(instance, "MinDPI") || hasField(instance, "MaxDPI"):
		return "mouse"
	case hasField(instance, "DeviceProfile", "Stand") || hasField(instance, "DeviceProfile", "Mousepad"):
		return "accessory"
	case hasField(instance, "DeviceProfile", "Equalizers"):
		return "headset"
	case hasField(instance, "FanModes") && !has("UpdateSpeedProfile"):
		return "psu"
	case hasField(instance, "SkuLine") || strings.HasPrefix(template, "memory"):
		return "memory"
	case hasField(instance, "PairedDevices") || hasField(instance, "ControllerConnected") || hasField(instance, "MouseConnected"): // SCUF OMEGA / SABRE v3 receivers
		return "dongle"
	case channelHasField(instance, "Rpm") || channelHasField(instance, "LedChannels") || has("UpdateSpeedProfile"):
		return "cooling"
	case hasField(instance, "DeviceProfile", "WidgetAreas") || hasField(instance, "LCDModes") || has("UpdateDeviceLcd"):
		return "display"
	default:
		return "generic"
	}
}

// buildUiDeviceInfo introspects one device. It reflects over the device's own maps (the channels), so the caller holds
// the lock of the devices package (devices.WithDevice).
func buildUiDeviceInfo(serial string, d *common.Device, instance interface{}) uiDeviceInfo {
	methods := exportedMethods(instance)
	channels := deviceChannels(instance)
	template := ""
	if t, ok := scalarFields(reflect.ValueOf(instance), false)["Template"].(string); ok {
		template = t
	}
	return uiDeviceInfo{
		Serial:      serial,
		Product:     d.Product,
		Hidden:      d.Hidden,
		Template:    template,
		Category:    deviceCategory(instance, template, methods, channels),
		Methods:     methods,
		Flags:       scalarFields(reflect.ValueOf(instance), true),
		Channels:    channels,
		RgbChannels: channelMap(instance, "RgbDevices"),
	}
}

// getUiDevices returns introspection data for all devices (GET /api/ui/devices). The device list is a snapshot and
// each device is read under the lock of the devices package: the drivers register and remove devices at run time,
// and ranging over the live map while that happens aborts the process.
func getUiDevices(w http.ResponseWriter, _ *http.Request) {
	list := devices.SnapshotDevices()
	out := make([]uiDeviceInfo, 0, len(list))
	for serial, d := range list {
		devices.WithDevice(serial, func(instance interface{}) {
			out = append(out, buildUiDeviceInfo(serial, d, instance))
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Product < out[j].Product })
	resp := &Response{Code: http.StatusOK, Status: 1, Data: out}
	resp.Send(w)
}
