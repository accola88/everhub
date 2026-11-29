package lcd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func timeLayout(name string) UiLayout {
	layout := plainLayout(name)
	layout.Overlays = []UiOverlay{
		{Type: UiOverlayTime, X: 0.5, Y: 0.3, Size: 60, Color: "#ffffff"},
		{Type: UiOverlayValue, Sensor: UiSensorLiquid, X: 0.5, Y: 0.7, Size: 60, Color: "#ffffff"},
	}
	return layout
}

func hasUiRenderState(key string) bool {
	uiStateMutex.Lock()
	defer uiStateMutex.Unlock()
	_, found := uiStates[key]
	return found
}

// ApplyUiLayout runs on the device loop: it hands out what is finished and never waits for the rendering
func TestApplyUiLayoutNeverRendersOnTheCaller(t *testing.T) {
	setupUiTest(t)
	if _, err := SetUiLayout("SERIAL1", 0, timeLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	original := []byte("original frame")

	// The worker cannot render while the test holds the render lock. The caller still gets its answer at once.
	uiRenderMutex.Lock()
	asked := make(chan []byte, 3)
	for i := 0; i < cap(asked); i++ {
		go func() { asked <- ApplyUiLayout("SERIAL1", 0, testImage, 0, original, 30) }()
	}
	for i := 0; i < cap(asked); i++ {
		select {
		case got := <-asked:
			if !bytes.Equal(got, original) {
				uiRenderMutex.Unlock()
				t.Fatal("without finished frames the plain frame must go out")
			}
		case <-time.After(10 * time.Second):
			uiRenderMutex.Unlock()
			t.Fatal("ApplyUiLayout waited for the rendering")
		}
	}
	uiRenderMutex.Unlock()

	rendered := applyReady(t, "SERIAL1", 0, testImage, 0, original, 30)
	if bytes.Equal(rendered, original) {
		t.Fatal("the finished frame must replace the plain one")
	}
	if bounds := readJpeg(t, rendered).Bounds(); bounds.Dx() != 480 || bounds.Dy() != 480 {
		t.Fatalf("expected 480x480, got %v", bounds)
	}
}

// A changed layout does not flash the plain image: the previous frames play until the new ones are finished
func TestChangedLayoutKeepsThePreviousFramesUntilReady(t *testing.T) {
	setupUiTest(t)
	original := []byte("original frame")
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	before := applyReady(t, "SERIAL1", 0, testImage, 0, original, 0)

	changed := plainLayout(testImage)
	changed.Zoom = 2
	if _, err := SetUiLayout("SERIAL1", 0, changed); err != nil {
		t.Fatal(err)
	}
	uiRenderMutex.Lock()
	got := ApplyUiLayout("SERIAL1", 0, testImage, 0, original, 0)
	uiRenderMutex.Unlock()
	if !bytes.Equal(got, before) {
		t.Fatal("the previous frames must play while the new layout renders")
	}
	if after := applyReady(t, "SERIAL1", 0, testImage, 0, original, 0); bytes.Equal(after, before) {
		t.Fatal("the new layout must replace the previous frames")
	}

	// A layout that is deleted stops at once, the plain image goes out again
	if err := DeleteUiLayout("SERIAL1", 0); err != nil {
		t.Fatal(err)
	}
	if got = ApplyUiLayout("SERIAL1", 0, testImage, 0, original, 0); !bytes.Equal(got, original) {
		t.Fatal("a deleted layout must not be applied any more")
	}
}

// A replaced job gives up and the newest one wins, also when several are started while one waits for its turn
func TestNewestJobWins(t *testing.T) {
	setupUiTest(t)
	original := []byte("original frame")
	if _, err := SetUiLayout("SERIAL1", 0, timeLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	applyReady(t, "SERIAL1", 0, testImage, 0, original, 30)

	uiRenderMutex.Lock()
	for liquid := 20.0; liquid < 30; liquid++ {
		ApplyUiLayout("SERIAL1", 0, testImage, 0, original, liquid) // a still takes every new value at once
	}
	uiRenderMutex.Unlock()
	if !waitUiRenderIdle() {
		t.Fatal("not rendered in time")
	}
	got := ApplyUiLayout("SERIAL1", 0, testImage, 0, original, 29)

	want, err := RenderUiPreview(timeLayout(testImage), 0, 29)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("the frames must show the last value")
	}
	uiStateMutex.Lock()
	state := uiStates["SERIAL1:0"]
	uiStateMutex.Unlock()
	state.mutex.Lock()
	finished := state.finished
	state.mutex.Unlock()
	if finished != 11 {
		t.Fatalf("expected job 11 (the first and ten replacements) to be the last one that ran, got %d", finished)
	}
}

// Everything that belongs to a channel is freed when the layout stops applying, when the device stops and when
// nobody plays it any more
func TestRenderStateIsFreed(t *testing.T) {
	setupUiTest(t)
	original := []byte("original frame")
	for _, serial := range []string{"AB", "AB:1"} {
		if _, err := SetUiLayout(serial, 0, plainLayout(testImage)); err != nil {
			t.Fatal(err)
		}
		if got := applyReady(t, serial, 0, testImage, 0, original, 0); bytes.Equal(got, original) {
			t.Fatalf("setup: %s should be rendered", serial)
		}
	}

	// the display now plays another image: nothing of the layout is kept
	if got := ApplyUiLayout("AB", 0, testGif, 0, original, 0); !bytes.Equal(got, original) {
		t.Fatal("a layout made for another image must not apply")
	}
	if hasUiRenderState("AB:0") {
		t.Fatal("the frames were kept although the layout does not apply to the playing image")
	}
	// ... and when it plays the right one again, the frames are made again
	if got := applyReady(t, "AB", 0, testImage, 0, original, 0); bytes.Equal(got, original) {
		t.Fatal("the layout should apply again")
	}

	// a device that stops frees its channels, and only its own (serials may contain colons)
	ForgetUiDevice("AB")
	if hasUiRenderState("AB:0") {
		t.Fatal("the device was stopped but its frames are still there")
	}
	if !hasUiRenderState("AB:1:0") {
		t.Fatal("another device lost its frames")
	}
	ForgetUiDevice("AB:1")
	if hasUiRenderState("AB:1:0") {
		t.Fatal("the second device was stopped but its frames are still there")
	}
	if _, ok := GetUiLayout("AB", 0); !ok {
		t.Fatal("stopping a device must keep its saved layout")
	}

	// A render that is still running when its state is forgotten is dropped and does not bring the state back
	uiRenderMutex.Lock()
	ApplyUiLayout("AB", 0, testImage, 0, original, 0)
	ForgetUiDevice("AB")
	uiRenderMutex.Unlock()
	if !waitUiRenderIdle() {
		t.Fatal("the worker did not stop")
	}
	if hasUiRenderState("AB:0") {
		t.Fatal("a forgotten state came back")
	}
}

func TestIdleRenderStateIsFreed(t *testing.T) {
	setupUiTest(t)
	old := uiStateIdle
	t.Cleanup(func() {
		resetUiState()
		uiStateIdle = old
	})
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	if got := applyReady(t, "SERIAL1", 0, testImage, 0, nil, 0); len(got) == 0 {
		t.Fatal("setup: nothing rendered")
	}
	// the device leaves the image mode and never asks again; from now on a channel is idle after 40 ms
	uiStateMutex.Lock()
	if uiStateJanitor != nil {
		uiStateJanitor.Stop()
		uiStateJanitor = nil
	}
	uiStateIdle = 40 * time.Millisecond
	scheduleUiStateJanitorLocked()
	uiStateMutex.Unlock()
	deadline := time.Now().Add(5 * time.Second)
	for hasUiRenderState("SERIAL1:0") {
		if time.Now().After(deadline) {
			t.Fatal("the frames of an idle channel were never freed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A layout whose frames do not fit the budget shows the plain image and is not rendered again and again
func TestTooLargeFramesShowThePlainImage(t *testing.T) {
	setupUiTest(t)
	old := uiStateBudget
	uiStateBudget = 1000
	t.Cleanup(func() {
		waitUiRenderIdle()
		uiStateBudget = old
	})
	original := []byte("original frame")
	if _, err := SetUiLayout("SERIAL1", 0, timeLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	if got := applyReady(t, "SERIAL1", 0, testImage, 0, original, 30); !bytes.Equal(got, original) {
		t.Fatal("frames over the budget must not be played, the plain image goes out")
	}
	for i := 0; i < 5; i++ {
		uiNow = func() time.Time { return testClock.Add(time.Duration(i+1) * uiAnimatedTextInterval) }
		applyReady(t, "SERIAL1", 0, testImage, 0, original, float64(30+i))
	}
	uiStateMutex.Lock()
	state := uiStates["SERIAL1:0"]
	uiStateMutex.Unlock()
	state.mutex.Lock()
	generation := state.generation
	state.mutex.Unlock()
	if generation != 1 {
		t.Fatalf("a layout that does not fit was rendered %d times", generation)
	}

	// a changed layout is tried again
	changed := timeLayout(testImage)
	changed.Zoom = 1.5
	if _, err := SetUiLayout("SERIAL1", 0, changed); err != nil {
		t.Fatal(err)
	}
	applyReady(t, "SERIAL1", 0, testImage, 0, original, 30)
	state.mutex.Lock()
	generation = state.generation
	state.mutex.Unlock()
	if generation != 2 {
		t.Fatalf("a changed layout must be tried again, generation %d", generation)
	}
}

// A render that fails is reported once and tried again later, the plain image goes out meanwhile
func TestFailedRenderIsRetried(t *testing.T) {
	setupUiTest(t)
	original := []byte("original frame")
	broken := filepath.Join(images, "broken.jpg")
	if err := os.WriteFile(broken, []byte("this is not a jpeg"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout("broken")); err != nil {
		t.Fatal(err)
	}
	if got := applyReady(t, "SERIAL1", 0, "broken", 0, original, 0); !bytes.Equal(got, original) {
		t.Fatal("an image that cannot be read must leave the plain frame")
	}

	writeTestPhoto(t, broken, 600, 300)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(broken, later, later); err != nil {
		t.Fatal(err)
	}
	// the new file is another version of the image: tried again at once
	if got := applyReady(t, "SERIAL1", 0, "broken", 0, original, 0); bytes.Equal(got, original) {
		t.Fatal("a repaired image must be picked up")
	}
}

// The preview of the modern UI does not share the render state of the display
func TestPreviewDoesNotUseTheRenderStateOfTheDisplay(t *testing.T) {
	setupUiTest(t)
	layout := timeLayout(testImage)
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	for _, liquid := range []float64{20, 30, 40} {
		if _, err := RenderUiPreview(layout, 0, liquid); err != nil {
			t.Fatal(err)
		}
	}
	if hasUiRenderState("SERIAL1:0") {
		t.Fatal("a preview created a render state")
	}
	first := applyReady(t, "SERIAL1", 0, testImage, 0, nil, 31)
	for _, liquid := range []float64{20, 30, 40} {
		if _, err := RenderUiPreview(layout, 0, liquid); err != nil {
			t.Fatal(err)
		}
	}
	uiStateMutex.Lock()
	state := uiStates["SERIAL1:0"]
	uiStateMutex.Unlock()
	state.mutex.Lock()
	generation := state.generation
	state.mutex.Unlock()
	if generation != 1 {
		t.Fatalf("previews made the display render %d times", generation)
	}
	if got := ApplyUiLayout("SERIAL1", 0, testImage, 0, nil, 31); !bytes.Equal(got, first) {
		t.Fatal("previews changed what the display plays")
	}
}

// Many callers, layout changes, deletes and stopping devices at the same time (run with -race)
func TestRenderWorkerSurvivesConcurrentUse(t *testing.T) {
	setupUiTest(t)
	writeGifWithDelays(t, filepath.Join(images, "six.gif"), []int{4, 4, 4, 4, 4, 4})
	original := []byte("original frame")
	layout := timeLayout("six")
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	if _, err := SetUiLayout("SERIAL1", 1, layout); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 150; i++ {
				ApplyUiLayout("SERIAL1", g%2, "six", i, original, float64(30+i%7))
				time.Sleep(time.Millisecond)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			changed := layout
			changed.Zoom = 1 + float64(i%3)/10
			if _, err := SetUiLayout("SERIAL1", i%2, changed); err != nil {
				t.Error(err)
			}
			if i%7 == 6 {
				_ = DeleteUiLayout("SERIAL1", 1)
			}
			if i%5 == 4 {
				ForgetUiDevice("SERIAL1")
			}
			time.Sleep(3 * time.Millisecond)
		}
	}()
	wg.Wait()

	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	if got := applyReady(t, "SERIAL1", 0, "six", 2, original, 30); bytes.Equal(got, original) {
		t.Fatal("after the dust settled the layout must be applied")
	}
}

// The overlays and the previews read the host sensors through one cache, and never see anything but numbers
func TestHostSensorIsCachedAndFinite(t *testing.T) {
	setupUiTest(t)
	calls := 0
	SetUiSensorReader(func(sensor string) float64 {
		calls++
		return math.NaN()
	})
	for i := 0; i < 50; i++ {
		if got := UiHostSensor(UiSensorGpuLoad); got != 0 {
			t.Fatalf("a reading that is not a number must be 0, got %v", got)
		}
	}
	if calls != 1 {
		t.Fatalf("%d reads of the sensor within one second, expected 1", calls)
	}
	uiNow = func() time.Time { return testClock.Add(2 * uiSensorTtl) }
	UiHostSensor(UiSensorGpuLoad)
	if calls != 2 {
		t.Fatalf("a reading older than the cache time must be read again, %d reads", calls)
	}
}

// The CPU load of the previews has counters of its own, so it does not shorten the window of the displays
func TestCpuLoadHasItsOwnCounters(t *testing.T) {
	setupUiTest(t)
	stat := filepath.Join(t.TempDir(), "stat")
	old := uiProcStat
	uiProcStat = stat
	t.Cleanup(func() { uiProcStat = old })
	write := func(line string) {
		t.Helper()
		if err := os.WriteFile(stat, []byte(line+"\ncpu0 1 2 3 4 5 6 7 0 0 0\nintr 1\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if got := readUiCpuLoad(); got != 0 {
		t.Fatalf("without /proc/stat: %v", got)
	}
	// user nice system idle iowait irq softirq: 200 busy, 800 idle
	write("cpu  100 0 100 700 100 0 0 0 0 0")
	if got := readUiCpuLoad(); math.Abs(got-20) > 0.001 {
		t.Fatalf("first reading is the average since boot: %v", got)
	}
	// 100 more ticks, 50 of them busy
	write("cpu  125 0 125 725 125 0 0 0 0 0")
	if got := readUiCpuLoad(); math.Abs(got-50) > 0.001 {
		t.Fatalf("expected 50, got %v", got)
	}
	// no tick since the last reading: the last value, never NaN
	if got := readUiCpuLoad(); math.Abs(got-50) > 0.001 {
		t.Fatalf("without a tick the last value must stay, got %v", got)
	}
	// garbage keeps the last value
	write("cpu  a b c")
	if got := readUiCpuLoad(); math.Abs(got-50) > 0.001 {
		t.Fatalf("garbage must keep the last value, got %v", got)
	}
}
