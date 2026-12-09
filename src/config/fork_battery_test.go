package config

// License: GPL-3.0 or later

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// fileValue reads enableBatteryIntegration from config.json of the working directory: value and whether the key is there
func fileValue(t *testing.T) (bool, bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(".", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	v, ok := data["enableBatteryIntegration"]
	b, _ := v.(bool)
	return b, ok
}

// on for a new config.json and for one without the key; a value the person set stays
func TestBatteryIntegrationDefault(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		want       bool
	}{
		{"new config.json", "", true},
		{"config.json of an older version", `{"listenPort": 27003}`, true},
		{"switched off", `{"listenPort": 27003, "enableBatteryIntegration": false}`, false},
		{"switched on", `{"listenPort": 27003, "enableBatteryIntegration": true}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if tc.file != "" {
				if err := os.WriteFile("config.json", []byte(tc.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			Init()
			if got := GetConfig().EnableBatteryIntegration; got != tc.want {
				t.Fatalf("EnableBatteryIntegration = %v, want %v", got, tc.want)
			}
			if v, ok := fileValue(t); !ok || v != tc.want {
				t.Fatalf("config.json: enableBatteryIntegration = %v (present %v), want %v", v, ok, tc.want)
			}
		})
	}
}

// the switch of the settings changes the running value and config.json, the other settings stay
func TestSetBatteryIntegration(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("config.json", []byte(`{"listenPort": 27099, "enableBatteryIntegration": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	Init()
	for _, want := range []bool{false, true, false} {
		SetBatteryIntegration(want)
		if got := GetConfig().EnableBatteryIntegration; got != want {
			t.Fatalf("running value %v, want %v", got, want)
		}
		if v, ok := fileValue(t); !ok || v != want {
			t.Fatalf("config.json: %v (present %v), want %v", v, ok, want)
		}
		if GetConfig().ListenPort != 27099 {
			t.Fatalf("listenPort changed to %d", GetConfig().ListenPort)
		}
	}
}
