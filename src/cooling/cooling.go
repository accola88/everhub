// Package cooling (EverHub) keeps what the fan drivers really did, so the modern UI can show it instead of an estimate:
// per device serial and channel the duty last sent (%) and what the channel's curve read at its last evaluation (profile,
// sensor, temperature; 0 °C means the sensor gave nothing and the driver used its fallback). The drivers report it
// through one-line hooks (LINK hub: devices/lsh/lsh.go setSpeed and updateDeviceSpeed); /api/ui/speeds returns it.
// Devices without hooks report nothing; the UI then estimates as before.
// License: GPL-3.0 or later
package cooling

import (
	"sync"
	"time"
)

// Channel is what one fan or pump channel last did; a field is nil while nothing was reported for it
type Channel struct {
	Duty    *int     `json:"duty,omitempty"`    // % last sent to the device
	DutyAt  int64    `json:"dutyAt,omitempty"`  // unix ms of that write
	Profile string   `json:"profile,omitempty"` // speed profile of the last evaluation
	Sensor  *uint8   `json:"sensor,omitempty"`  // its sensor
	Temp    *float32 `json:"temp,omitempty"`    // the temperature it read (°C)
	TempAt  int64    `json:"tempAt,omitempty"`  // unix ms of that evaluation
	Failed  bool     `json:"failed,omitempty"`  // the sensor gave nothing: the driver used its fallback temperature
}

var (
	mu    sync.Mutex
	state = map[string]map[int]Channel{}
	clock = func() time.Time { return time.Now() }
)

func channel(serial string, id int) Channel {
	if state[serial] == nil {
		state[serial] = map[int]Channel{}
	}
	return state[serial][id]
}

// Sent records a speed write: channel id -> duty. Only mode 0 (percent) is a duty.
func Sent(serial string, duties map[int]byte, mode uint8) {
	if mode != 0 || serial == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	at := clock().UnixMilli()
	for id, v := range duties {
		c := channel(serial, id)
		duty := int(v)
		c.Duty, c.DutyAt = &duty, at
		state[serial][id] = c
	}
}

// Read records what a channel's curve read at an evaluation of the speed loop
func Read(serial string, id int, profile string, sensor uint8, temp float32) {
	if serial == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	c := channel(serial, id)
	s, t := sensor, temp
	c.Profile, c.Sensor, c.Temp, c.TempAt, c.Failed = profile, &s, &t, clock().UnixMilli(), temp == 0
	state[serial][id] = c
}

// Forget drops a device (it was removed or stopped)
func Forget(serial string) {
	mu.Lock()
	defer mu.Unlock()
	delete(state, serial)
}

// Snapshot returns a copy of what one device reported (empty when nothing)
func Snapshot(serial string) map[int]Channel {
	mu.Lock()
	defer mu.Unlock()
	out := make(map[int]Channel, len(state[serial]))
	for id, c := range state[serial] {
		out[id] = c
	}
	return out
}
