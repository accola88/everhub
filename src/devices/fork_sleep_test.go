package devices

// License: GPL-3.0 or later

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var (
	sleepModesRe = regexp.MustCompile(`(?s)SleepModes:\s*map\[int\]string\{(.*?)\n\s*\},`)
	sleepOffRe   = regexp.MustCompile(`(?m)^\s*0:\s*"`)
	sleepLostRe  = regexp.MustCompile(`SleepMode == 0 \{\s*deviceProfile\.SleepMode = [1-9]`)
)

// a driver whose sleep timer offers "Off" (0) must not save another value for it
func TestSleepOffIsKept(t *testing.T) {
	files, err := filepath.Glob("*/*.go")
	if err != nil {
		t.Fatal(err)
	}
	withOff := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m := sleepModesRe.FindSubmatch(src)
		if m == nil || !sleepOffRe.Match(m[1]) {
			continue
		}
		withOff++
		if sleepLostRe.Match(src) {
			t.Errorf(`%s offers sleep "Off" but saves another value for it`, f)
		}
	}
	if withOff < 13 {
		t.Fatalf("only %d drivers with sleep \"Off\" found, the patterns no longer fit the sources", withOff)
	}
}
