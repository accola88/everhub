package scufomega

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/logger"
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
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
