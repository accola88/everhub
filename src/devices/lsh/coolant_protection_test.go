package lsh

import (
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoolantProtectionAboveStepRangeAndAfterProfileChange(t *testing.T) {
	d := &Device{Devices: map[int]*Devices{
		1: {ChannelId: 1, AIO: true, ContainsPump: true, Temperature: 70},
		2: {ChannelId: 2, HasSpeed: true, Profile: "Normal"},
		3: {ChannelId: 3, LedChannels: 34},
		4: {ChannelId: 4, AIO: true, ContainsPump: true, Temperature: 30},
	}}
	if !d.nextCoolingState(false) {
		t.Fatal("a second, cool AIO must not cancel protection above the old step range")
	}
	d.IsCritical = true
	d.Devices[2].Profile = "Quiet"
	request := map[int]byte{2: 35}
	got, mode := d.speedForWrite(request, 1)
	want := map[int]byte{1: 100, 2: 100, 4: 100}
	if !maps.Equal(got, want) || mode != 0 || request[2] != 35 || d.Devices[2].Profile != "Quiet" {
		t.Fatalf("protected command %v mode %d changed the profile or original request", got, mode)
	}
	for _, temp := range []float32{55, 52, 0} {
		d.Devices[1].Temperature = temp
		if !d.nextCoolingState(true) {
			t.Fatalf("protection released at %v °C", temp)
		}
	}
	d.Devices[1].Temperature = 51
	d.IsCritical = d.nextCoolingState(true)
	if d.IsCritical {
		t.Fatal("protection should release after both AIOs cool down")
	}
	if got, mode := d.speedForWrite(request, 1); !maps.Equal(got, request) || mode != 1 {
		t.Fatalf("normal output not restored: %v mode %d", got, mode)
	}
}

// speedRecorder stands in for the hardware: it decodes every speed packet that
// would reach the hub, in the order it is written.
type speedRecorder struct {
	mutex  sync.Mutex
	writes []speedWrite
}

type speedWrite struct {
	speeds map[int]byte
	mode   byte
}

func (r *speedRecorder) write(buffer []byte) []byte {
	w := speedWrite{speeds: map[int]byte{}}
	for i := 0; i < int(buffer[0]); i++ {
		entry := buffer[1+i*4:]
		w.speeds[int(entry[0])] = entry[2]
		w.mode = entry[1]
	}
	r.mutex.Lock()
	r.writes = append(r.writes, w)
	r.mutex.Unlock()
	return make([]byte, 16) // zero status byte: accepted, no retry
}

func (r *speedRecorder) all() []speedWrite {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return append([]speedWrite(nil), r.writes...)
}

func (r *speedRecorder) last(t *testing.T) speedWrite {
	t.Helper()
	writes := r.all()
	if len(writes) == 0 {
		t.Fatal("nothing was written")
	}
	return writes[len(writes)-1]
}

// A LINK hub with an AIO, a fan, an RGB-only channel and a custom-loop pump
// (not an AIO). Only the first, second and last one take a speed.
func newCoolingDevice(rec *speedRecorder) *Device {
	return &Device{
		speedWriter: rec.write,
		Devices: map[int]*Devices{
			1: {ChannelId: 1, AIO: true, ContainsPump: true, Temperature: 30},
			2: {ChannelId: 2, HasSpeed: true},
			3: {ChannelId: 3, LedChannels: 34},
			4: {ChannelId: 4, ContainsPump: true},
		},
	}
}

var (
	profileSpeeds = map[int]byte{1: 60, 2: 35, 4: 50}
	fullSpeeds    = map[int]byte{1: 100, 2: 100, 4: 100}
)

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestProtectionActivatingDuringProfileWriteEndsWithFullSpeed(t *testing.T) {
	rec := &speedRecorder{}
	d := newCoolingDevice(rec)
	var calls atomic.Int32
	entered, release, overtook := make(chan struct{}), make(chan struct{}), make(chan struct{})
	d.speedWriter = func(buffer []byte) []byte {
		switch calls.Add(1) {
		case 1: // the profile write, already past its protection check
			close(entered)
			<-release
		case 2:
			close(overtook)
		}
		return rec.write(buffer)
	}

	profileDone := make(chan struct{})
	go func() {
		defer close(profileDone)
		d.setSpeed(profileSpeeds, 0)
	}()
	<-entered

	d.Devices[1].Temperature = 60
	protectDone := make(chan struct{})
	go func() {
		defer close(protectDone)
		if active, changed := d.updateCoolingSpeed(); !active || !changed {
			t.Errorf("protection not switched on: active %v changed %v", active, changed)
		}
	}()
	waitFor(t, "the protection flag", d.criticalCooling)
	select {
	case <-overtook:
		t.Fatal("the protected write ran while the profile write was still in flight")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	<-profileDone
	<-protectDone

	writes := rec.all()
	if len(writes) != 2 {
		t.Fatalf("%d speed writes, want the profile write and the protected one", len(writes))
	}
	if !maps.Equal(writes[0].speeds, profileSpeeds) {
		t.Fatalf("in-flight write %v is not the profile write", writes[0].speeds)
	}
	if last := writes[1]; !maps.Equal(last.speeds, fullSpeeds) || last.mode != 0 {
		t.Fatalf("last speed write %v mode %d, want 100 %% on every fan and pump channel", last.speeds, last.mode)
	}
}

func TestProfileWriteAfterActivationIsRaisedToFullSpeed(t *testing.T) {
	rec := &speedRecorder{}
	d := newCoolingDevice(rec)
	d.Devices[1].Temperature = 60
	d.updateCoolingSpeed()
	rec.mutex.Lock()
	rec.writes = nil
	rec.mutex.Unlock()

	d.setSpeed(profileSpeeds, 1)
	if last := rec.last(t); !maps.Equal(last.speeds, fullSpeeds) || last.mode != 0 {
		t.Fatalf("a late profile write got through: %v mode %d", last.speeds, last.mode)
	}
}

func TestSpeedLoopWritesFullSpeedWhileProtectionIsActive(t *testing.T) {
	rec := &speedRecorder{}
	d := newCoolingDevice(rec)
	d.Devices[1].Temperature = 60
	d.updateCoolingSpeed()
	evaluated := map[int]string{1: "Normal-1-40"}
	channelSpeeds := map[int]byte{1: 60, 2: 35, 4: 50}
	var seen uint64
	for tick := 1; tick <= 3; tick++ {
		before := len(rec.all())
		if !d.speedLoopProtection(&seen, evaluated, channelSpeeds) {
			t.Fatalf("tick %d: the loop would evaluate profiles while protected", tick)
		}
		if got := rec.all(); len(got) != before+1 || !maps.Equal(got[before].speeds, fullSpeeds) || got[before].mode != 0 {
			t.Fatalf("tick %d wrote %v", tick, got[before:])
		}
	}
	if len(evaluated) != 1 || channelSpeeds[2] != 35 {
		t.Fatal("the loop's own bookkeeping must stay untouched while protected")
	}
}

func TestProfileSpeedsAreWrittenAgainAfterRelease(t *testing.T) {
	rec := &speedRecorder{}
	d := newCoolingDevice(rec)
	// State of the loop before the alarm: it had written the profile speeds.
	evaluated := map[int]string{1: "Normal-1-a", 2: "Normal-2-b", 4: "Normal-4-c"}
	channelSpeeds := map[int]byte{1: 60, 2: 35, 3: 70, 4: 50}
	var seen uint64
	if d.speedLoopProtection(&seen, evaluated, channelSpeeds) {
		t.Fatal("loop skipped while nothing is wrong")
	}

	d.Devices[1].Temperature = 60
	d.updateCoolingSpeed()
	d.speedLoopProtection(&seen, evaluated, channelSpeeds)
	if !maps.Equal(rec.last(t).speeds, fullSpeeds) {
		t.Fatalf("not at full speed while protected: %v", rec.last(t).speeds)
	}

	d.Devices[1].Temperature = 51
	if active, changed := d.updateCoolingSpeed(); active || !changed {
		t.Fatalf("protection not released at 51 °C: active %v changed %v", active, changed)
	}
	if d.speedLoopProtection(&seen, evaluated, channelSpeeds) {
		t.Fatal("loop still skipped after the release")
	}
	if len(evaluated) != 0 {
		t.Fatalf("profile results not forgotten: %v", evaluated)
	}
	// The loop's profile evaluation (it needs the temperature sources, so it is
	// mirrored here): a changed profile result is written when it differs from the
	// speed the loop believes the hardware has. That belief is 100 now.
	for ch, speed := range profileSpeeds {
		if evaluated[ch] == "" {
			evaluated[ch] = "profile"
			if channelSpeeds[ch] != speed {
				channelSpeeds[ch] = speed
				d.setSpeed(channelSpeeds, 0)
			}
		}
	}
	last := rec.last(t)
	for ch, want := range profileSpeeds {
		if last.speeds[ch] != want {
			t.Fatalf("channel %d at %d after the release, want the profile speed %d (write %v)", ch, last.speeds[ch], want, last.speeds)
		}
	}
	// A second release tick must not rewrite anything.
	before := len(rec.all())
	d.speedLoopProtection(&seen, evaluated, channelSpeeds)
	if len(rec.all()) != before || len(evaluated) != len(profileSpeeds) {
		t.Fatal("the release was processed twice")
	}
}

func TestProtectionStaysActiveOnZeroOrStaleReadings(t *testing.T) {
	aio := func(temp float32) *Devices { return &Devices{AIO: true, Temperature: temp} }
	for name, c := range map[string]struct {
		devices map[int]*Devices
		active  bool
		want    bool
	}{
		"hot starts it":                       {map[int]*Devices{1: aio(58)}, false, true},
		"exactly the limit does not start it": {map[int]*Devices{1: aio(57)}, false, false},
		"hot stays on":                        {map[int]*Devices{1: aio(58)}, true, true},
		"between the limits stays on":         {map[int]*Devices{1: aio(54)}, true, true},
		"just above the release stays on":     {map[int]*Devices{1: aio(52)}, true, true},
		"cool releases":                       {map[int]*Devices{1: aio(51)}, true, false},
		"no reading yet stays on":             {map[int]*Devices{1: aio(0)}, true, true},
		"unread second AIO stays on":          {map[int]*Devices{1: aio(40), 2: aio(0)}, true, true},
		"hot second AIO stays on":             {map[int]*Devices{1: aio(40), 2: aio(60)}, true, true},
		"all cool releases":                   {map[int]*Devices{1: aio(40), 2: aio(45)}, true, false},
		"cool never starts":                   {map[int]*Devices{1: aio(0), 2: aio(40)}, false, false},
		"no AIO never protects":               {map[int]*Devices{1: {ContainsPump: true, Temperature: 80}}, true, false},
	} {
		d := &Device{Devices: c.devices}
		if got := d.nextCoolingState(c.active); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}

	// A reading that is not refreshed keeps its last value (getDeviceData ignores
	// anything <= 1): a stale hot value keeps the alarm on, it never clears it.
	d := &Device{Devices: map[int]*Devices{1: aio(60)}}
	d.IsCritical = true
	for i := 0; i < 3; i++ {
		if active, changed := d.updateCoolingSpeed(); !active || changed {
			t.Fatalf("stale hot reading changed the state: active %v changed %v", active, changed)
		}
	}
}
