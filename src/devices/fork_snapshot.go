package devices

// Safe access to the device list for the fork's HTTP handlers. License: GPL-3.0 or later
//
// Upstream's GetDevice, GetDevices and GetDevicesEx read the device map without the package lock. The lock is only
// taken by the writers (addDevice, deleteDevice, deleteLinkedDevice) and by CallDeviceMethod, which holds it while
// the driver method runs. Go aborts the whole process on "concurrent map iteration and map write" (it cannot be
// recovered), and the fork's drivers add and remove devices at run time (the wireless device behind a receiver
// registers late and leaves with its receiver). The handlers of the modern UI therefore use the functions below,
// never the upstream readers. They live in their own file so devices.go stays as upstream ships it; GetDevice is not
// changed because CallDeviceMethod calls it with the lock held (the lock is not reentrant).

import "OpenLinkHub/src/common"

// SnapshotDevices returns a copy of the device list, taken under the lock. The map is the caller's own; the entries
// are the shared *common.Device values, which are not changed after a device was registered.
func SnapshotDevices() map[string]*common.Device {
	mutex.Lock()
	defer mutex.Unlock()
	out := make(map[string]*common.Device, len(devices))
	for serial, device := range devices {
		out[serial] = device
	}
	return out
}

// LookupDevice returns the implementation of the device with this serial, read under the lock, or nil when there is
// none. Use it instead of GetDevice. Calling methods of the instance is as safe as before (the driver methods that
// the REST layer reaches through CallDeviceMethod hold the lock; the ones called directly bring their own locks).
func LookupDevice(deviceId string) interface{} {
	mutex.Lock()
	defer mutex.Unlock()
	return GetDevice(deviceId)
}

// WithDevice runs read with the implementation of the device while the package lock is held, and reports whether
// there is such a device. It is meant for reading the device's own maps and strings by reflection (the "Devices" map
// with the channels, DeviceProfile.LCDImages, ...). The drivers change those only from their API methods, which run
// under this same lock through CallDeviceMethod, and while they initialise, before the device is registered:
//   - lsh: getDevices at start; getLedDevices (overwrites an existing channel) and UpdateDeviceLcd / the image change
//     request from the API;
//   - cc, ccxt, cduo, cone, cpro, elite, hydro, lncore, lnpro, memory, ...: "Devices" is assigned in getDevices at
//     start, lncore, lnpro and cpro build a new map again from API methods (ResetRgb, external hub changes).
//
// No driver adds or removes channels of a registered device from a goroutine of its own, so nothing writes those maps
// while read runs. What the driver goroutines still write without this lock are plain numbers and strings of the
// channels (temperature, speed): a read of those can see an older or newer value. Only a torn string is theoretically
// possible, as with upstream's own handlers, which marshal the whole device.
//
// read must be short and must not call into this package (CallDeviceMethod, LookupDevice, ...): the lock is not
// reentrant, and read must not call driver methods that take driver locks (a driver method can wait for this lock
// while it holds its own).
func WithDevice(deviceId string, read func(instance interface{})) bool {
	mutex.Lock()
	defer mutex.Unlock()
	instance := GetDevice(deviceId)
	if instance == nil {
		return false
	}
	read(instance)
	return true
}

// temperatureProbeTypes are the product types GetTemperatureProbes asks for their probes
var temperatureProbeTypes = map[uint16]bool{
	common.ProductTypeLinkHub:    true,
	common.ProductTypeCC:         true,
	common.ProductTypeCCXT:       true,
	common.ProductTypeMemory:     true,
	common.ProductTypeCPro:       true,
	common.ProductTypeElite:      true,
	common.ProductTypeXC7:        true,
	common.ProductTypeHydro:      true,
	common.ProductTypeCorsairOne: true,
	common.ProductTypePlatinum:   true,
}

// SnapshotTemperatureProbes is GetTemperatureProbes over a snapshot of the device list: the same devices, the same
// answer (TestSnapshotTemperatureProbesMatchesUpstream compares them for every product type), without ranging over
// the live map. The drivers are called through CallDeviceMethod one device at a time, like upstream does.
func SnapshotTemperatureProbes() interface{} {
	var probes []interface{}
	for _, device := range SnapshotDevices() {
		if !temperatureProbeTypes[device.ProductType] {
			continue
		}
		res := CallDeviceMethod(device.Serial, "GetTemperatureProbes")
		if len(res) > 0 {
			probes = append(probes, res[0].Interface())
		}
	}
	return probes
}
