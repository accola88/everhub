package temperatures

// EverHub: two balanced presets next to upstream's Quiet / Normal / Performance (CPU only; in graph mode they reach
// 100 % only at 200 °C):
//
//	balancedAio   the coolant of the AIO on the same device (sensor 2): the pump and the radiator fans of an AIO. Fans
//	              30 % up to 30 °C, then steeper with every point: 40 % at 35, 55 % at 39, 77 % at 43, 100 % from 46 °C;
//	              pump steady at 70 % up to 38 °C, then up to 100 % at 46 °C
//	balancedFans  the higher of CPU and GPU (sensor 5): case fans and the fans of air coolers. Fans 30 % up to 40 °C,
//	              38 % at 55, 52 % at 65, 74 % at 75, 100 % from 84 °C; a pump on it steady at 70 % up to 75 °C, then
//	              up to 100 % at 90 °C
//
// The values follow published guides: a coolant curve at full speed around 42–45 °C (Corsair names 45 °C as the coolant
// maximum to aim for; coolant idles 5–10 °C and runs 10–15 °C above the room under a long load), case fans on the higher
// of CPU and GPU from about 30 % at 40 °C to 100 % at 80–85 °C, and a pump that runs steadily at 70–100 % instead of
// following the load (less wear). Each fan curve gets steeper with every point: quiet while cool, fast when it matters.
// Coolant changes slowly and is the usual control temperature of an AIO; about 10 °C above the room is normal, and the
// curve is at full speed well before the fork's coolant protection (57 °C, devices/lsh/coolant_protection.go).
// Both are Internal like upstream's presets (the API refuses to change or delete them) and exist in memory only:
// Init adds them after upstream's loop that turns unknown Internal profiles into user profiles. A user profile with the
// same name stays. The points (graph mode, graphProfiles) and the steps (step mode) describe the same curve; the steps
// carry the mean of the points over each range. docs/modern-ui/devtools/fork_presets.json mirrors them for the dev
// server (TestForkPresetsMirror).
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/logger"
)

const (
	PresetBalancedAio  = "balancedAio"
	PresetBalancedFans = "balancedFans"
)

func forkPresets() map[string]TemperatureProfileData {
	return map[string]TemperatureProfileData{
		PresetBalancedAio: {
			Sensor: SensorTypeLiquidTemperature,
			Points: map[uint8][]Point{
				0: {{X: 0, Y: 70}, {X: 38, Y: 70}, {X: 40, Y: 74}, {X: 42, Y: 80}, {X: 44, Y: 88}, {X: 46, Y: 100}},
				1: {{X: 0, Y: 30}, {X: 30, Y: 30}, {X: 33, Y: 35}, {X: 35, Y: 40}, {X: 37, Y: 47}, {X: 39, Y: 55}, {X: 41, Y: 65}, {X: 43, Y: 77}, {X: 45, Y: 90}, {X: 46, Y: 100}},
			},
			Profiles: []TemperatureProfile{
				{Id: 1, Min: 0, Max: 30, Fans: 30, Pump: 70},
				{Id: 2, Min: 30, Max: 33, Fans: 32, Pump: 70},
				{Id: 3, Min: 33, Max: 35, Fans: 38, Pump: 70},
				{Id: 4, Min: 35, Max: 37, Fans: 44, Pump: 70},
				{Id: 5, Min: 37, Max: 38, Fans: 49, Pump: 70},
				{Id: 6, Min: 38, Max: 39, Fans: 53, Pump: 71},
				{Id: 7, Min: 39, Max: 40, Fans: 58, Pump: 73},
				{Id: 8, Min: 40, Max: 41, Fans: 62, Pump: 76},
				{Id: 9, Min: 41, Max: 42, Fans: 68, Pump: 78},
				{Id: 10, Min: 42, Max: 43, Fans: 74, Pump: 82},
				{Id: 11, Min: 43, Max: 44, Fans: 80, Pump: 86},
				{Id: 12, Min: 44, Max: 45, Fans: 87, Pump: 91},
				{Id: 13, Min: 45, Max: 46, Fans: 95, Pump: 97},
				{Id: 14, Min: 46, Max: 200, Fans: 100, Pump: 100},
			},
			Internal: true,
		},
		PresetBalancedFans: {
			Sensor: SensorTypeCpuGpu,
			Points: map[uint8][]Point{
				0: {{X: 0, Y: 70}, {X: 75, Y: 70}, {X: 80, Y: 78}, {X: 85, Y: 88}, {X: 90, Y: 100}},
				1: {{X: 0, Y: 30}, {X: 40, Y: 30}, {X: 50, Y: 34}, {X: 55, Y: 38}, {X: 60, Y: 44}, {X: 65, Y: 52}, {X: 70, Y: 62}, {X: 75, Y: 74}, {X: 80, Y: 87}, {X: 84, Y: 100}},
			},
			Profiles: []TemperatureProfile{
				{Id: 1, Min: 0, Max: 40, Fans: 30, Pump: 70},
				{Id: 2, Min: 40, Max: 50, Fans: 32, Pump: 70},
				{Id: 3, Min: 50, Max: 55, Fans: 36, Pump: 70},
				{Id: 4, Min: 55, Max: 60, Fans: 41, Pump: 70},
				{Id: 5, Min: 60, Max: 65, Fans: 48, Pump: 70},
				{Id: 6, Min: 65, Max: 70, Fans: 57, Pump: 70},
				{Id: 7, Min: 70, Max: 75, Fans: 68, Pump: 70},
				{Id: 8, Min: 75, Max: 80, Fans: 80, Pump: 74},
				{Id: 9, Min: 80, Max: 84, Fans: 94, Pump: 82},
				{Id: 10, Min: 84, Max: 85, Fans: 100, Pump: 87},
				{Id: 11, Min: 85, Max: 90, Fans: 100, Pump: 94},
				{Id: 12, Min: 90, Max: 200, Fans: 100, Pump: 100},
			},
			Internal: true,
		},
	}
}

// addForkPresets puts the presets into the profile list (Init, after upstream's own presets and its conversion loop)
func addForkPresets(list map[string]TemperatureProfileData) {
	for name, preset := range forkPresets() {
		if _, taken := list[name]; taken {
			logger.Log(logger.Fields{"profile": name}).Warn("A user profile has the name of an EverHub preset; the user profile stays")
			continue
		}
		list[name] = preset
	}
}
