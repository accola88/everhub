package config

// EverHub: setter of the settings switch "Fans and temperatures in the system monitor" (upstream's src/uhwmon, key
// enableHwmon). The default stays upstream's (off): the integration needs the kernel module uhwmon, which is not part
// of EverHub and has to be installed separately.
// License: GPL-3.0 or later

// SetHwmon switches the uhwmon integration in config.json (settings of the modern UI); the caller starts or stops
// src/uhwmon
func SetHwmon(enabled bool) {
	configuration.EnableHwmon = enabled
	saveConfigSettings(configuration)
}
