package systeminfo

// License: GPL-3.0 or later

import (
	"math"
	"sync"
	"testing"
)

func TestCpuShare(t *testing.T) {
	prevTotal, prevIdle, lastCpuShare = 1000, 800, 0
	for _, c := range []struct {
		total, idle int
		want        float64
	}{
		{1100, 875, 25}, // 100 ticks, 75 of them idle
		{1100, 875, 25}, // the same instant: last value, not NaN
		{1200, 875, 100},
		{1210, 890, 0},   // idle grew more than the total: not below 0
		{1220, 880, 100}, // idle went down: not above 100
	} {
		if got := cpuShare(c.total, c.idle); got != c.want {
			t.Fatalf("cpuShare(%d, %d) = %v, want %v", c.total, c.idle, got, c.want)
		}
	}
}

// many callers at the same instant, as pages and displays do
func TestGetCpuUtilizationNeverNaN(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				if v := GetCpuUtilization(); math.IsNaN(v) || v < 0 || v > 100 {
					t.Errorf("invalid load %v", v)
					return
				}
			}
		})
	}
	wg.Wait()
}
