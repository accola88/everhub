package temperatures

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sensorScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sensor")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// a sensor program that answers in time is read as before
func TestExternalSensorReadsValue(t *testing.T) {
	if got := GetExternalBinaryTemperature(sensorScript(t, "echo 41.5")); got != 41.5 {
		t.Errorf("value %v, want 41.5", got)
	}
}

// a program that hangs is stopped after the time limit and counts as missing (0), also when its own child (sleep)
// keeps the output open; before, the speed loop of the device waited as long as the program ran
func TestExternalSensorHangingProgramIsStopped(t *testing.T) {
	for name, body := range map[string]string{
		"sleeps before answering":  "sleep 8\necho 42",
		"child keeps output open":  "sleep 8 &\necho 42\nwait",
		"never ends, never writes": "while :; do sleep 1; done",
	} {
		start := time.Now()
		got := GetExternalBinaryTemperature(sensorScript(t, body))
		took := time.Since(start)
		limit := externalSensorTimeout + externalSensorWaitDelay + time.Second
		if took > limit {
			t.Errorf("%s: returned after %v, want at most %v", name, took.Round(time.Millisecond), limit)
		}
		if name != "child keeps output open" && got != 0 {
			t.Errorf("%s: value %v, want 0 (missing)", name, got)
		}
	}
}
