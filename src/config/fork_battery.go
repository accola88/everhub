package config

// EverHub: the desktop battery list (src/battery, upstream's uhid integration: wireless devices appear with their
// battery in the battery list of the desktop) is on by default. The rules of the package and of the download
// installation give the service /dev/uhid (99-openlinkhub.rules, 72-everhub-battery.rules). config.go takes this as the
// value of a new config.json and of one without the key; a config.json that has the key keeps its value.
// License: GPL-3.0 or later

const forkBatteryIntegrationDefault = true

// SetBatteryIntegration switches the desktop battery list in config.json (settings of the modern UI); the caller starts
// or stops src/battery
func SetBatteryIntegration(enabled bool) {
	configuration.EnableBatteryIntegration = enabled
	saveConfigSettings(configuration)
}
