package lsh

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/sstallion/go-hid"
)

func TestIdentifyColorOnlyChangesSelectedFan(t *testing.T) {
	frame := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	original := append([]byte(nil), frame...)
	cyan := identifyColor(frame, 3, 9, true, 0)
	want := []byte{1, 2, 3, 0, 80, 80, 0, 80, 80, 10, 11, 12}
	if !bytes.Equal(cyan, want) || !bytes.Equal(frame, original) {
		t.Fatalf("selected range or original frame changed incorrectly: %v, original %v", cyan, frame)
	}
	dark := identifyColor(frame, 3, 9, false, 0)
	if !bytes.Equal(dark, []byte{1, 2, 3, 0, 0, 0, 0, 0, 0, 10, 11, 12}) {
		t.Fatalf("dark phase: %v", dark)
	}
	// Retargeting must leave the previous fan's original colour intact.
	if got := identifyColor(frame, 9, 12, true, 0); !bytes.Equal(got[:9], frame[:9]) {
		t.Fatalf("previous fan remained marked: %v", got)
	}
	if got := identifyColor(frame, 3, 9, true, .5); got[4] != 40 {
		t.Fatalf("port brightness protection ignored: %v", got)
	}
}

func TestIdentifyOverlayRestoresLatestEffectAtDeadline(t *testing.T) {
	d := &Device{DeviceProfile: &DeviceProfile{}}
	frame := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	d.identifyStart, d.identifyEnd = 3, 9
	d.identifyUntil = time.Now().Add(time.Minute)
	if got := d.identifyOverlay(frame); bytes.Equal(got, frame) {
		t.Fatal("running marker did not change the frame")
	}
	// Restore the latest effect, not a snapshot from before identification.
	d.identifyUntil = time.Now().Add(-time.Millisecond)
	frame[4] = 99
	if got := d.identifyOverlay(frame); !bytes.Equal(got, frame) || got[4] != 99 {
		t.Fatalf("deadline did not restore latest effect: %v", got)
	}
}

func TestIdentifyRejectsInvalidRangesAndDevices(t *testing.T) {
	frame := []byte{1, 2, 3, 4, 5, 6}
	for _, r := range [][2]int{{-1, 3}, {0, 7}, {3, 3}, {0, 4}} {
		if got := identifyColor(frame, r[0], r[1], true, 0); !bytes.Equal(got, frame) {
			t.Fatalf("invalid range %v modified frame: %v", r, got)
		}
	}
	// Every case starts from a usable fan 1 with a matching frame and breaks one
	// thing, so each one is refused for the reason it names. The control is accepted.
	withIdentifyStep(t, time.Hour)
	frame12 := bytes.Repeat([]byte{7}, 12)
	build := func(change func(*Device, *Devices)) *Device {
		fan := &Devices{ChannelId: 1, HasSpeed: true, LedChannels: 4}
		d := &Device{
			dev:           &hid.Device{},
			DeviceProfile: &DeviceProfile{},
			Devices:       map[int]*Devices{1: fan},
			identifyFrame: append([]byte(nil), frame12...),
			identifyWrite: func([]byte) {},
		}
		change(d, fan)
		return d
	}
	for name, c := range map[string]struct {
		change func(*Device, *Devices)
		want   uint8
	}{
		"control":        {func(*Device, *Devices) {}, 1},
		"no profile":     {func(d *Device, _ *Devices) { d.DeviceProfile = nil }, 0},
		"exiting":        {func(d *Device, _ *Devices) { d.Exit = true }, 0},
		"AIO protection": {func(d *Device, _ *Devices) { d.IsCritical = true }, 0},
		"AIO":            {func(_ *Device, f *Devices) { f.AIO = true }, 0},
		"pump":           {func(_ *Device, f *Devices) { f.ContainsPump = true }, 0},
		"vrm cooler":     {func(_ *Device, f *Devices) { f.IsVrmCooler = true }, 0},
		"psu":            {func(_ *Device, f *Devices) { f.IsPSU = true }, 0},
		"no speed":       {func(_ *Device, f *Devices) { f.HasSpeed = false }, 0},
		"no RGB leds":    {func(_ *Device, f *Devices) { f.LedChannels = 0 }, 0},
		"no frame yet":   {func(d *Device, _ *Devices) { d.identifyFrame = nil }, 0},
		"other topology": {func(d *Device, _ *Devices) { d.identifyFrame = frame }, 0},
		"unknown fan":    {func(d *Device, f *Devices) { d.Devices = map[int]*Devices{2: f} }, 0},
	} {
		d := build(c.change)
		if got := d.IdentifyChannel(1); got != c.want {
			t.Fatalf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

// identifyRecorder collects the frames the marker would send to the hardware.
type identifyRecorder struct {
	mutex  sync.Mutex
	frames [][]byte
	final  []byte
	done   chan struct{}
	once   sync.Once
}

func newIdentifyDevice(profile *DeviceProfile) (*Device, *identifyRecorder, []byte) {
	original := bytes.Repeat([]byte{7}, 15) // fan 0: two LEDs, fan 1: three LEDs
	rec := &identifyRecorder{final: original, done: make(chan struct{})}
	d := &Device{
		dev:           &hid.Device{}, // never used, writes go to the recorder
		DeviceProfile: profile,
		Devices: map[int]*Devices{
			0: {ChannelId: 0, HasSpeed: true, LedChannels: 2},
			1: {ChannelId: 1, HasSpeed: true, LedChannels: 3},
		},
		identifyFrame: append([]byte(nil), original...),
	}
	d.identifyWrite = func(frame []byte) {
		rec.mutex.Lock()
		defer rec.mutex.Unlock()
		rec.frames = append(rec.frames, append([]byte(nil), frame...))
		if bytes.Equal(frame, rec.final) {
			rec.once.Do(func() { close(rec.done) })
		}
	}
	return d, rec, original
}

func (r *identifyRecorder) snapshot() [][]byte {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return append([][]byte(nil), r.frames...)
}

func withIdentifyStep(t *testing.T, step time.Duration) {
	old := identifyStep
	identifyStep = step
	t.Cleanup(func() { identifyStep = old })
}

func TestIdentifyIsAcceptedForEveryRGBProducer(t *testing.T) {
	// The marker lies over the cached frame, so the OpenRGB and cluster producers
	// use it like the built-in effects.
	withIdentifyStep(t, time.Hour)
	for name, profile := range map[string]*DeviceProfile{
		"plain":   {},
		"OpenRGB": {OpenRGBIntegration: true},
		"cluster": {RGBCluster: true},
		"both":    {OpenRGBIntegration: true, RGBCluster: true},
	} {
		d, rec, original := newIdentifyDevice(profile)
		if d.IdentifyChannel(1) != 1 {
			t.Fatalf("%s: identify refused", name)
		}
		frames := rec.snapshot()
		if len(frames) != 1 || bytes.Equal(frames[0], original) {
			t.Fatalf("%s: first frame carries no marker: %v", name, frames)
		}
		first := frames[0]
		// fan 1 follows fan 0's six bytes; the marker starts lit.
		if !bytes.Equal(first[:6], original[:6]) || !bytes.Equal(first[6:9], []byte{0, 80, 80}) {
			t.Fatalf("%s: marker on the wrong LEDs: %v", name, first)
		}
		if d.StopIdentify() != 1 || !bytes.Equal(rec.snapshot()[1], original) {
			t.Fatalf("%s: release did not restore the frame", name)
		}
	}
}

func TestIdentifyBlinksRegularlyAndRestores(t *testing.T) {
	withIdentifyStep(t, 20*time.Millisecond)
	d, rec, original := newIdentifyDevice(&DeviceProfile{})
	if d.IdentifyChannel(0) != 1 {
		t.Fatal("identify refused")
	}
	select {
	case <-rec.done:
	case <-time.After(10 * time.Second):
		t.Fatal("marker never ended")
	}
	frames := rec.snapshot()
	if len(frames) < 3 || len(frames) > identifyTicks+1 {
		t.Fatalf("%d frames, want between 3 and %d", len(frames), identifyTicks+1)
	}
	// Phase n is lit for even n and dark for odd n, whatever the timing was.
	for n, frame := range frames[:len(frames)-1] {
		lit := frame[1] == 80
		if lit != (n%2 == 0) || (!lit && frame[1] != 0) {
			t.Fatalf("frame %d: second byte %d breaks the regular on/off pattern", n, frame[1])
		}
		if !bytes.Equal(frame[6:], original[6:]) {
			t.Fatalf("frame %d changes the other fan: %v", n, frame)
		}
	}
	if !bytes.Equal(frames[len(frames)-1], original) {
		t.Fatalf("the last frame is not the original: %v", frames[len(frames)-1])
	}
	d.deviceLock.Lock()
	active := !d.identifyUntil.IsZero()
	d.deviceLock.Unlock()
	if active {
		t.Fatal("marker still active after it ended")
	}
}

func TestIdentifyStopEndsTheMarkerAtOnce(t *testing.T) {
	withIdentifyStep(t, 20*time.Millisecond)
	d, rec, original := newIdentifyDevice(&DeviceProfile{})
	if d.IdentifyChannel(1) != 1 || d.StopIdentify() != 1 {
		t.Fatal("start or stop refused")
	}
	count := len(rec.snapshot())
	if last := rec.snapshot()[count-1]; !bytes.Equal(last, original) {
		t.Fatalf("stop did not restore the frame: %v", last)
	}
	time.Sleep(5 * identifyStep)
	if got := len(rec.snapshot()); got != count {
		t.Fatalf("%d frames written after the stop", got-count)
	}
}

func TestIdentifyCachesLatestFrameAndCancelsOnTopologyOrProtection(t *testing.T) {
	d := &Device{DeviceProfile: &DeviceProfile{RGBCluster: true}}
	first := []byte{1, 2, 3, 4, 5, 6}
	d.rememberIdentifyFrame(first)
	d.identifyStart, d.identifyEnd = 0, 3
	d.identifyUntil = time.Now().Add(4500 * time.Millisecond)
	marked := d.identifyOverlay(first)
	if bytes.Equal(marked, first) || !bytes.Equal(d.identifyFrame, first) {
		t.Fatal("cluster frame was not marked independently of cached original")
	}
	latest := []byte{10, 20, 30, 40, 50, 60}
	d.rememberIdentifyFrame(latest)
	latest[0] = 99
	if d.identifyFrame[0] != 10 {
		t.Fatal("cached frame aliases producer buffer")
	}
	d.identifyUntil = time.Now().Add(-time.Second)
	if !bytes.Equal(d.identifyOverlay(d.identifyFrame), []byte{10, 20, 30, 40, 50, 60}) {
		t.Fatal("latest original frame not restored")
	}
	d.identifyUntil = time.Now().Add(time.Second)
	generation := d.identifyGeneration
	d.rememberIdentifyFrame([]byte{1, 2, 3})
	if !d.identifyUntil.IsZero() || d.identifyGeneration == generation {
		t.Fatal("topology change failed to cancel stale LED range")
	}
	d.identifyUntil = time.Now().Add(time.Second)
	d.IsCritical = true
	if !bytes.Equal(d.identifyOverlay(first), first) || !d.identifyUntil.IsZero() {
		t.Fatal("AIO protection did not cancel identification")
	}
	d.IsCritical = false
	d.DeviceProfile = &DeviceProfile{OpenRGBIntegration: true}
	if !d.identifyAllowed() {
		t.Fatal("external producer should use the same identification overlay")
	}
}
