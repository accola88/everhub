package lcd

import (
	"bytes"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// What the display path costs per frame for a 60 frame 480x480 GIF (go test -bench UiLayoutCost -run '^$'):
//   NoLayout   - no layout from the new UI: the original frame goes out unchanged (same as upstream OpenLinkHub)
//   Cached     - layout with a live value: the display loop picks the finished frame, it never renders
//   LoopAfterChange - what the background worker spends on a changed value of a playing animation

func benchUiGif(b *testing.B) {
	setupUiTest(b)
	delays := make([]int, 60)
	for i := range delays {
		delays[i] = 4
	}
	writeGifWithDelays(b, filepath.Join(images, "sixty.gif"), delays)
}

func BenchmarkUiLayoutCostNoLayout(b *testing.B) {
	benchUiGif(b)
	original := []byte("original frame")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ApplyUiLayout("SERIAL1", 0, "sixty", i%60, original, 31)
	}
}

func BenchmarkUiLayoutCostCached(b *testing.B) {
	benchUiGif(b)
	layout := plainLayout("sixty")
	layout.Overlays = []UiOverlay{{Type: UiOverlayValue, Sensor: UiSensorLiquid, X: 0.5, Y: 0.5, Size: 90, Color: "#ffffff"}}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		b.Fatal(err)
	}
	applyReady(b, "SERIAL1", 0, "sixty", 0, nil, 31) // the worker renders the whole set
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ApplyUiLayout("SERIAL1", 0, "sixty", i%60, nil, 31)
	}
}

// For comparison: one frame of upstream's own modes, which the drivers draw again about once a second
// (liquid temperature, arc)
func BenchmarkUiLayoutCostUpstreamLiquid(b *testing.B) {
	setupModeTest(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		GenerateScreenImage(DisplayLiquid, 30+i%20, 0, 0, 0)
	}
}

func BenchmarkUiLayoutCostUpstreamArc(b *testing.B) {
	setupModeTest(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		GenerateArcScreenImage(0, 0, 30+i%20)
	}
}

// Memory a GIF layout keeps (go test -run UiLayoutMemory -v): heap after one full loop with a live value overlay
func TestUiLayoutMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("measurement only")
	}
	setupUiTest(t)
	delays := make([]int, 60)
	writeGifWithDelays(t, filepath.Join(images, "sixty.gif"), delays)
	layout := plainLayout("sixty")
	layout.Overlays = []UiOverlay{{Type: UiOverlayValue, Sensor: UiSensorLiquid, X: 0.5, Y: 0.5, Size: 90, Color: "#ffffff"}}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	applyReady(t, "SERIAL1", 0, "sixty", 0, nil, 31)
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("heap right after the first loop (loaded source still kept for editing): %.1f MB", float64(after.HeapAlloc-before.HeapAlloc)/(1<<20))
	uiSourceMutex.Lock()
	uiSources = make(map[string]*uiSource) // what the idle janitor does after uiSourceIdle
	uiSourceMutex.Unlock()
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("heap kept while it plays (only JPEG frames): %.1f MB", float64(after.HeapAlloc-before.HeapAlloc)/(1<<20))
}

// A playing animation takes a changed value over at most every uiAnimatedTextInterval, and as a whole set: the old
// frames keep playing, from the first to the last one, until the new ones are all finished
func TestAnimationTakesNewValuesAsAWholeSet(t *testing.T) {
	setupUiTest(t)
	writeGifWithDelays(t, filepath.Join(images, "six.gif"), []int{4, 4, 4, 4, 4, 4})
	layout := plainLayout("six")
	layout.Overlays = []UiOverlay{{Type: UiOverlayValue, Sensor: UiSensorLiquid, X: 0.5, Y: 0.5, Size: 90, Color: "#ffffff"}}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	at30 := make([][]byte, 6)
	for f := range at30 {
		at30[f] = applyReady(t, "SERIAL1", 0, "six", f, nil, 30)
	}
	// 40 degrees before the interval is over: still 30, in the middle of a loop and at its start
	for _, f := range []int{3, 0} {
		if got := applyReady(t, "SERIAL1", 0, "six", f, nil, 40); !bytes.Equal(got, at30[f]) {
			t.Fatalf("frame %d: a new value must wait for the interval", f)
		}
	}

	// After the interval the next call starts rendering. While that runs (the test holds the render lock) every
	// frame, also the ones after the first, is still the old one.
	uiNow = func() time.Time { return testClock.Add(uiAnimatedTextInterval) }
	uiRenderMutex.Lock()
	for f := range at30 {
		if got := ApplyUiLayout("SERIAL1", 0, "six", f, nil, 40); !bytes.Equal(got, at30[f]) {
			uiRenderMutex.Unlock()
			t.Fatalf("frame %d: the previous set must keep playing while the new one renders", f)
		}
	}
	uiRenderMutex.Unlock()
	if !waitUiRenderIdle() {
		t.Fatal("not rendered in time")
	}
	for f := range at30 {
		if got := ApplyUiLayout("SERIAL1", 0, "six", f, nil, 40); bytes.Equal(got, at30[f]) {
			t.Fatalf("frame %d: the finished set must show the new value", f)
		}
	}
}

// Once all frames are finished, the loaded source is dropped after it was idle and playing needs no loading
func TestPlayingNeedsNoLoadedSource(t *testing.T) {
	setupUiTest(t)
	old := uiSourceIdle
	uiSourceIdle = 40 * time.Millisecond
	t.Cleanup(func() { uiSourceIdle = old })
	writeGifWithDelays(t, filepath.Join(images, "six.gif"), []int{4, 4, 4, 4, 4, 4})
	layout := plainLayout("six")
	layout.Overlays = []UiOverlay{{Type: UiOverlayTime, X: 0.5, Y: 0.5, Size: 60, Color: "#ffffff"}}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	first := make([][]byte, 6)
	for f := range first {
		first[f] = applyReady(t, "SERIAL1", 0, "six", f, nil, 0)
	}
	time.Sleep(200 * time.Millisecond)
	uiSourceMutex.Lock()
	left := len(uiSources)
	uiSourceMutex.Unlock()
	if left != 0 {
		t.Fatalf("%d loaded sources kept while only playing", left)
	}
	for f := range first {
		if got := applyReady(t, "SERIAL1", 0, "six", f, nil, 0); !bytes.Equal(got, first[f]) {
			t.Fatalf("frame %d changed while playing from the cache", f)
		}
	}
	uiSourceMutex.Lock()
	left = len(uiSources)
	uiSourceMutex.Unlock()
	if left != 0 {
		t.Fatal("playing from the cache loaded the source again")
	}
}

// The cost of one value change on a playing 60 frame GIF: the whole next loop is composed and encoded again
// (per op = one full loop of 60 frames)
func BenchmarkUiLayoutCostLoopAfterChange(b *testing.B) {
	benchUiGif(b)
	layout := plainLayout("sixty")
	layout.Overlays = []UiOverlay{{Type: UiOverlayValue, Sensor: UiSensorLiquid, X: 0.5, Y: 0.5, Size: 90, Color: "#ffffff"}}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		b.Fatal(err)
	}
	applyReady(b, "SERIAL1", 0, "sixty", 0, nil, 30)
	clock := testClock
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clock = clock.Add(uiAnimatedTextInterval)
		uiNow = func() time.Time { return clock }
		applyReady(b, "SERIAL1", 0, "sixty", 0, nil, float64(31+i%20))
	}
}

// The loaded source goes uiSourceIdle after its LAST use, not on the next fixed janitor period (found on the
// hardware: a source used shortly after the first janitor round stayed almost twice as long)
func TestSourceDroppedIdleAfterLastUse(t *testing.T) {
	setupUiTest(t)
	old := uiSourceIdle
	uiSourceIdle = 200 * time.Millisecond
	t.Cleanup(func() { uiSourceIdle = old })
	kept := func() bool { uiSourceMutex.Lock(); defer uiSourceMutex.Unlock(); return uiSources[testGif] != nil }

	start := time.Now()
	if getUiSource(testGif) == nil {
		t.Fatal("setup: source missing")
	}
	time.Sleep(160*time.Millisecond - time.Since(start))
	getUiSource(testGif) // used again shortly before the first janitor round
	time.Sleep(330*time.Millisecond - time.Since(start))
	if !kept() {
		t.Fatal("dropped although it was used less than uiSourceIdle ago")
	}
	time.Sleep(400*time.Millisecond - time.Since(start))
	if kept() {
		t.Fatal("still kept uiSourceIdle after its last use")
	}
}
