package temperatures

// EverHub: the temperature source of a user profile, for the modern fan pages (server/modernui_temperatures.go).
// Upstream's UpdateTemperatureProfileGraph saves only the curve points of one type, so the source is saved here: under
// the package lock, on a copy of the profile as it is at that moment, so curve points and steps stay as they are
// (also a curve edited between reading the profile and saving the source).
// License: GPL-3.0 or later

// SetTemperatureSource saves the source fields of src (Sensor, Device, ChannelId, HwmonDevice, TemperatureInputId,
// GPUIndex) into the profile; 1 = saved, 0 = no such profile or not saved
func SetTemperatureSource(profile string, src TemperatureProfileData) uint8 {
	mutex.Lock()
	defer mutex.Unlock()

	pf, ok := profiles[profile]
	if !ok {
		return 0
	}
	pf = cloneTemperatureProfile(pf)
	pf.Sensor, pf.Device, pf.ChannelId = src.Sensor, src.Device, src.ChannelId
	pf.HwmonDevice, pf.TemperatureInputId, pf.GPUIndex = src.HwmonDevice, src.TemperatureInputId, src.GPUIndex
	if saveProfileToDisk(profile, pf) != nil {
		return 0
	}
	return 1
}
