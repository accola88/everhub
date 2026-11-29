package lcd

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// sensorRig is a host sensor reader that can be made to hang, and counts how often it was started
type sensorRig struct {
	mutex   sync.Mutex
	hang    bool
	value   float64
	panics  bool
	gate    chan struct{} // closed to let hanging readers return
	started atomic.Int32
	running atomic.Int32
	maxRun  atomic.Int32
}

func newSensorRig(t *testing.T, value float64) *sensorRig {
	t.Helper()
	rig := &sensorRig{value: value, gate: make(chan struct{})}
	oldWait, oldNow := uiSensorWait, uiNow
	uiSensorWait = 150 * time.Millisecond
	uiNow = func() time.Time { return testClock }
	SetUiSensorReader(rig.read)
	t.Cleanup(func() {
		rig.release()
		waitSensorReaders(t)
		SetUiSensorReader(nil)
		uiSensorWait, uiNow = oldWait, oldNow
	})
	return rig
}

func (r *sensorRig) read(string) float64 {
	r.started.Add(1)
	now := r.running.Add(1)
	for {
		if max := r.maxRun.Load(); now <= max || r.maxRun.CompareAndSwap(max, now) {
			break
		}
	}
	defer r.running.Add(-1)
	r.mutex.Lock()
	hang, value, panics := r.hang, r.value, r.panics
	r.mutex.Unlock()
	if panics {
		panic("reader failed")
	}
	if hang {
		<-r.gate
	}
	return value
}

func (r *sensorRig) set(hang bool, value float64) {
	r.mutex.Lock()
	r.hang, r.value = hang, value
	r.mutex.Unlock()
}

func (r *sensorRig) release() {
	select {
	case <-r.gate:
	default:
		close(r.gate)
	}
}

// waitSensorReaders waits until no reader goroutine runs any more
func waitSensorReaders(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for uiSensorReaders.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("a sensor reader goroutine did not return")
		}
		time.Sleep(time.Millisecond)
	}
}

// A hanging reader (nvidia-smi without a timeout) must not freeze the callers: they get the last value within the
// wait, only one reader runs per sensor however many callers there are, and the sensors do not block each other
func TestUiSensorHangDoesNotFreezeCallers(t *testing.T) {
	rig := newSensorRig(t, 42)
	if got := uiSensorValue(UiSensorGpuLoad); got != 42 {
		t.Fatalf("first reading: %v", got)
	}
	if got := uiSensorValue(UiSensorCpu); got != 42 {
		t.Fatalf("reading of another sensor: %v", got)
	}

	// the cache time is over and the reader hangs
	uiNow = func() time.Time { return testClock.Add(2 * uiSensorTtl) }
	rig.set(true, 77)
	started := rig.started.Load()

	var wg sync.WaitGroup
	slowest := make([]time.Duration, 16)
	got := make([]float64, 16)
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			begin := time.Now()
			got[i] = uiSensorValue(UiSensorGpuLoad)
			slowest[i] = time.Since(begin)
		}(i)
	}
	wg.Wait()
	for i := range got {
		if got[i] != 42 {
			t.Errorf("caller %d got %v while the reading hangs, expected the last value 42", i, got[i])
		}
		if slowest[i] > uiSensorWait+time.Second {
			t.Errorf("caller %d waited %v, the bound is %v", i, slowest[i], uiSensorWait)
		}
	}
	if n := rig.started.Load() - started; n != 1 {
		t.Fatalf("%d readers started for 16 callers of one sensor, expected 1", n)
	}

	// the reading has run longer than the wait: callers do not wait any more and no further reader starts
	begin := time.Now()
	for i := 0; i < 200; i++ {
		if v := uiSensorValue(UiSensorGpuLoad); v != 42 {
			t.Fatalf("value while hanging: %v", v)
		}
	}
	if took := time.Since(begin); took > uiSensorWait {
		t.Fatalf("200 calls took %v while the reading hangs", took)
	}
	if n := rig.started.Load() - started; n != 1 {
		t.Fatalf("%d readers started while one hangs, expected 1", n)
	}

	// another sensor has its own reading (it hangs too, the reader is the same) and is not blocked by the first
	if v := uiSensorValue(UiSensorCpu); v != 42 {
		t.Fatalf("other sensor while hanging: %v", v)
	}
	if n := rig.started.Load() - started; n != 2 {
		t.Fatalf("%d readers started for two sensors, expected 2", n)
	}
	if n := uiSensorReaders.Load(); n != 2 {
		t.Fatalf("%d reader goroutines for two hanging sensors, expected 2", n)
	}

	// the reader returns: its value is stored and served from the cache, no further reader
	rig.release()
	waitSensorReaders(t)
	started = rig.started.Load()
	if v := uiSensorValue(UiSensorGpuLoad); v != 77 {
		t.Fatalf("the value of the reader that returned late: %v", v)
	}
	if rig.started.Load() != started {
		t.Fatal("a fresh reading must not be read again")
	}
	if rig.maxRun.Load() > 2 {
		t.Fatalf("up to %d readers ran at the same time, expected one per sensor", rig.maxRun.Load())
	}
}

// Without any earlier reading a hanging reader gives 0, within the wait
func TestUiSensorHangWithoutLastValue(t *testing.T) {
	rig := newSensorRig(t, 5)
	rig.set(true, 5)
	begin := time.Now()
	if got := uiSensorValue(UiSensorGpu); got != 0 {
		t.Fatalf("expected 0, got %v", got)
	}
	if took := time.Since(begin); took > uiSensorWait+time.Second {
		t.Fatalf("waited %v", took)
	}
}

// A reader that panics must not end the process, the last value stays
func TestUiSensorReaderPanicKeepsLastValue(t *testing.T) {
	rig := newSensorRig(t, 31)
	if got := uiSensorValue(UiSensorGpu); got != 31 {
		t.Fatalf("first reading: %v", got)
	}
	rig.mutex.Lock()
	rig.panics = true
	rig.mutex.Unlock()
	uiNow = func() time.Time { return testClock.Add(2 * uiSensorTtl) }
	if got := uiSensorValue(UiSensorGpu); got != 31 {
		t.Fatalf("after a failed reading: %v", got)
	}
	started := rig.started.Load()
	for i := 0; i < 20; i++ { // the failed reading is not tried again within the cache time
		if got := uiSensorValue(UiSensorGpu); got != 31 {
			t.Fatalf("value after the failed reading: %v", got)
		}
	}
	if rig.started.Load() != started {
		t.Fatal("a failed reading must not be repeated for every call")
	}
}

// Replacing the reader while one hangs: the hanging one is forgotten, its late value is dropped
func TestUiSensorReplacedReaderDropsLateValue(t *testing.T) {
	rig := newSensorRig(t, 99)
	rig.set(true, 99)
	if got := uiSensorValue(UiSensorCpuLoad); got != 0 {
		t.Fatalf("hanging reader: %v", got)
	}
	SetUiSensorReader(func(string) float64 { return 5 })
	if got := uiSensorValue(UiSensorCpuLoad); got != 5 {
		t.Fatalf("new reader: %v", got)
	}
	rig.release()
	waitSensorReaders(t)
	if got := uiSensorValue(UiSensorCpuLoad); got != 5 {
		t.Fatalf("the late value of the replaced reader must be dropped, got %v", got)
	}
}
