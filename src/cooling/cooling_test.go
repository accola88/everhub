package cooling

// License: GPL-3.0 or later

import (
	"sync"
	"testing"
	"time"
)

func reset(t *testing.T) {
	t.Helper()
	mu.Lock()
	state = map[string]map[int]Channel{}
	mu.Unlock()
	old := clock
	clock = func() time.Time { return time.UnixMilli(1000) }
	t.Cleanup(func() { clock = old })
}

func TestSentAndRead(t *testing.T) {
	reset(t)
	Sent("HUB", map[int]byte{1: 45, 14: 70}, 0)
	Read("HUB", 1, "Normal", 0, 59.5)
	Read("HUB", 2, "AIO2", 2, 0)
	got := Snapshot("HUB")
	if c := got[1]; c.Duty == nil || *c.Duty != 45 || c.Profile != "Normal" || *c.Sensor != 0 || *c.Temp != 59.5 || c.Failed || c.DutyAt != 1000 || c.TempAt != 1000 {
		t.Fatalf("channel 1: %+v", c)
	}
	if c := got[14]; c.Duty == nil || *c.Duty != 70 || c.Temp != nil {
		t.Fatalf("channel 14 (only a write): %+v", c)
	}
	if c := got[2]; c.Duty != nil || !c.Failed || *c.Sensor != 2 {
		t.Fatalf("channel 2 (failed sensor, no write yet): %+v", c)
	}
	// a later write keeps the reading, a later reading keeps the write
	Sent("HUB", map[int]byte{1: 50}, 0)
	Read("HUB", 14, "Normal", 0, 60)
	got = Snapshot("HUB")
	if *got[1].Duty != 50 || *got[1].Temp != 59.5 || *got[14].Duty != 70 || *got[14].Temp != 60 {
		t.Fatalf("after updates: %+v %+v", got[1], got[14])
	}
}

// only percent writes are duties; an empty serial records nothing; Forget drops a device; a snapshot is a copy
func TestSentOnlyPercent(t *testing.T) {
	reset(t)
	Sent("HUB", map[int]byte{1: 200}, 1)
	Sent("", map[int]byte{1: 40}, 0)
	Read("", 1, "Normal", 0, 50)
	if len(Snapshot("HUB")) != 0 || len(Snapshot("")) != 0 {
		t.Fatalf("recorded: %+v %+v", Snapshot("HUB"), Snapshot(""))
	}
	Sent("HUB", map[int]byte{1: 40}, 0)
	snap := Snapshot("HUB")
	Sent("HUB", map[int]byte{1: 41}, 0)
	if *snap[1].Duty != 40 {
		t.Fatalf("snapshot changed with a later write: %d", *snap[1].Duty)
	}
	Forget("HUB")
	if len(Snapshot("HUB")) != 0 {
		t.Fatal("Forget kept the device")
	}
}

// the speed loops of several devices and the API read at the same time (go test -race)
func TestConcurrent(t *testing.T) {
	reset(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				Sent("HUB", map[int]byte{i: byte(j % 100)}, 0)
				Read("HUB", i, "Normal", 0, float32(j))
				_ = Snapshot("HUB")
			}
		}(i)
	}
	wg.Wait()
	if len(Snapshot("HUB")) != 8 {
		t.Fatalf("channels: %d", len(Snapshot("HUB")))
	}
}
