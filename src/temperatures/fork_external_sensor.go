package temperatures

// Package: temperatures
// Time limit for the program of a curve with the sensor "external executable". The speed loops of the drivers call
// GetExternalBinaryTemperature once per tick and wait for it: a program that hangs would stop the fan control of that
// device, and the fans would stay at their last speed. After externalSensorTimeout the program is stopped and the
// reading counts as missing (0), as when the program fails; the drivers then use their usual fallback temperature.
// License: GPL-3.0 or later

import (
	"context"
	"os/exec"
	"time"
)

const (
	externalSensorTimeout = 2 * time.Second
	// externalSensorWaitDelay: a script's own child (e.g. sleep) can keep the output pipe open after the script was
	// stopped; Wait then gives up on the pipe after this time instead of waiting for the child
	externalSensorWaitDelay = 500 * time.Millisecond
)

// externalSensorCommand returns the command for the sensor program, stopped after externalSensorTimeout.
// The caller defers the cancel function.
func externalSensorCommand(filePath string) (*exec.Cmd, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), externalSensorTimeout)
	cmd := exec.CommandContext(ctx, filePath)
	cmd.WaitDelay = externalSensorWaitDelay
	return cmd, cancel
}
