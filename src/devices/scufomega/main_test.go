package scufomega

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/dualsense"
	"OpenLinkHub/src/logger"
	"errors"
	"os"
	"testing"
)

// TestMain gives the code under test a configuration and a logger that live in a temporary directory, so nothing is
// written next to the sources and code that logs does not fail
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "openlinkhub-omega-test")
	if err != nil {
		panic(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if err = os.Chdir(dir); err != nil {
		panic(err)
	}
	config.Init()
	logger.Init()
	if err = os.MkdirAll(dir+"/database/profiles", 0o755); err != nil {
		panic(err)
	}
	if err = os.Chdir(wd); err != nil {
		panic(err)
	}
	// the DualSense bridge (padbridge.go) never sees the machine's devices in tests: no sysfs, no input nodes, no uhid
	sysRoot, devRoot = dir+"/sys", dir+"/dev"
	openEvdev = func(string, bool) (evdevNode, error) { return nil, errors.New("no real input nodes in tests") }
	createPad = func(dualsense.Config) (virtualPad, error) { return nil, errors.New("no virtual controller in tests") }
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
