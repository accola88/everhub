package lcd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"
)

const (
	testImage = "testphoto"
	testGif   = "testanim"
)

var testClock = time.Date(2026, time.November, 15, 14, 5, 9, 0, time.UTC)

// setupUiTest points the layout code at a temporary image folder and layout file and resets every cache
func setupUiTest(t testing.TB) {
	t.Helper()

	dir := t.TempDir()
	imageDir := filepath.Join(dir, "images") + "/"
	if err := os.MkdirAll(imageDir, 0755); err != nil {
		t.Fatal(err)
	}

	oldImages, oldFont, oldPath, oldNow, oldCelsius, oldStatTtl := images, fontLocation, uiLayoutsPath, uiNow, uiIsCelsius, uiStatTtl
	uiStatTtl = 0 // tests replace files and expect the change at once
	images = imageDir
	fontLocation = filepath.Join("..", "..", "..", "static", "fonts", "teko.ttf")
	uiLayoutsPath = filepath.Join(dir, "ui-layouts.json")
	uiNow = func() time.Time { return testClock }
	uiIsCelsius = func() bool { return true }
	resetUiState()
	SetUiSensorReader(func(sensor string) float64 {
		switch sensor {
		case UiSensorCpu:
			return 52.4
		case UiSensorGpu:
			return 61.2
		case UiSensorCpuLoad:
			return 18.2
		case UiSensorGpuLoad:
			return 27.6
		}
		return 0
	})

	t.Cleanup(func() {
		images, fontLocation, uiLayoutsPath, uiNow, uiIsCelsius, uiStatTtl = oldImages, oldFont, oldPath, oldNow, oldCelsius, oldStatTtl
		SetUiSensorReader(nil)
		resetUiState()
	})

	writeTestPhoto(t, imageDir+testImage+".jpg", 600, 300)
	writeTestGif(t, imageDir+testGif+".gif")
}

// waitUiRenderIdle waits until no background worker is running any more. It reports whether that happened in time.
func waitUiRenderIdle() bool {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if uiWorkers.Load() == 0 {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// applyReady is ApplyUiLayout for tests: it lets the background worker finish what the call asked for and returns
// the finished frame (ApplyUiLayout itself returns the previous frame or the original while a render is running)
func applyReady(t testing.TB, serial string, channelId int, imageName string, frame int, original []byte, liquid float64) []byte {
	t.Helper()
	ApplyUiLayout(serial, channelId, imageName, frame, original, liquid)
	if !waitUiRenderIdle() {
		t.Fatal("the layout was not rendered in time")
	}
	return ApplyUiLayout(serial, channelId, imageName, frame, original, liquid)
}

// resetUiState forgets everything that is cached in memory
func resetUiState() {
	waitUiRenderIdle()

	uiLayoutMutex.Lock()
	uiLayouts = make(map[string]uiLayoutEntry)
	uiLayoutsRaw = make(map[string]json.RawMessage)
	uiLayoutsLoaded, uiLayoutsDamaged = false, false
	uiLayoutMutex.Unlock()

	uiSourceMutex.Lock()
	uiSources = make(map[string]*uiSource)
	if uiSourceJanitor != nil {
		uiSourceJanitor.Stop()
		uiSourceJanitor = nil
	}
	uiSourceMutex.Unlock()

	uiStatMutex.Lock()
	uiStats = make(map[string]uiStatEntry)
	uiStatMutex.Unlock()

	uiBaseMutex.Lock()
	uiBases = make(map[string]*uiBaseEntry)
	uiBaseCachedFrames, uiBaseBytes = 0, 0
	uiBaseMutex.Unlock()

	uiStateMutex.Lock()
	uiStates = make(map[string]*uiRenderState)
	if uiStateJanitor != nil {
		uiStateJanitor.Stop()
		uiStateJanitor = nil
	}
	uiStateMutex.Unlock()

	uiSensorMutex.Lock()
	uiCpuPrevious, uiCpuLast = uiCpuCounters{}, 0
	uiSensorMutex.Unlock()

	uiFontMutex.Lock()
	uiFontLoaded, uiFontError, uiFontData, uiFontParsed = false, nil, nil, nil
	uiFaces = make(map[float64]font.Face)
	uiFontMutex.Unlock()
}

// writeTestPhoto writes a JPEG whose left half is red and right half blue
func writeTestPhoto(t testing.TB, path string, width, height int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if x < width/2 {
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

// writeTestGif writes a three frame animation: red, green, blue
func writeTestGif(t testing.TB, path string) {
	t.Helper()
	palette := color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}}
	animation := &gif.GIF{Config: image.Config{Width: 120, Height: 120, ColorModel: palette}}
	for i := 0; i < 3; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 120, 120), palette)
		for p := range frame.Pix {
			frame.Pix[p] = uint8(i)
		}
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 5)
		animation.Disposal = append(animation.Disposal, gif.DisposalNone)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err = gif.EncodeAll(file, animation); err != nil {
		t.Fatal(err)
	}
}

func readJpeg(t testing.TB, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("result is not a JPEG: %v", err)
	}
	return img
}

// near reports whether the pixel is within tolerance of the wanted color
func near(img image.Image, x, y int, want color.RGBA, tolerance int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	diff := func(got uint32, want uint8) int {
		d := int(got>>8) - int(want)
		if d < 0 {
			d = -d
		}
		return d
	}
	return diff(r, want.R) <= tolerance && diff(g, want.G) <= tolerance && diff(b, want.B) <= tolerance
}

var (
	red   = color.RGBA{R: 255, A: 255}
	green = color.RGBA{G: 255, A: 255}
	blue  = color.RGBA{B: 255, A: 255}
	black = color.RGBA{A: 255}
)

func plainLayout(name string) UiLayout {
	return UiLayout{Image: name, Zoom: 1, Background: "#00ff00", Overlays: []UiOverlay{}}
}

func TestApplyUiLayoutWithoutLayoutReturnsOriginal(t *testing.T) {
	setupUiTest(t)
	original := []byte("jpeg frame as the device loaded it")

	if got := applyReady(t, "SERIAL1", 0, testImage, 0, original, 30); !bytes.Equal(got, original) {
		t.Fatal("a device without a layout must get its frame unchanged")
	}

	// A layout for another image must not touch this one either
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testGif)); err != nil {
		t.Fatal(err)
	}
	if got := applyReady(t, "SERIAL1", 0, testImage, 0, original, 30); !bytes.Equal(got, original) {
		t.Fatal("a layout made for another image must not be applied")
	}
	// ... nor another channel or device
	if got := applyReady(t, "SERIAL1", 1, testGif, 0, original, 30); !bytes.Equal(got, original) {
		t.Fatal("a layout must only apply to its own channel")
	}
	if got := applyReady(t, "SERIAL2", 0, testGif, 0, original, 30); !bytes.Equal(got, original) {
		t.Fatal("a layout must only apply to its own device")
	}
}

func TestApplyUiLayoutMissingSourceReturnsOriginal(t *testing.T) {
	setupUiTest(t)
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout("doesnotexist")); err != nil {
		t.Fatal(err)
	}
	original := []byte("original")
	if got := applyReady(t, "SERIAL1", 0, "doesnotexist", 0, original, 0); !bytes.Equal(got, original) {
		t.Fatal("a layout without its source image must fall back to the original frame")
	}
}

func TestZoomAndPanProduceDisplaySizedJpeg(t *testing.T) {
	setupUiTest(t)
	original := []byte("original")

	layout := plainLayout(testImage)
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}

	// Zoom 1 covers the display: the 600x300 photo becomes 960x480 and its centre is shown, so the
	// red / blue edge is in the middle of the display
	img := readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, original, 0))
	if bounds := img.Bounds(); bounds.Dx() != 480 || bounds.Dy() != 480 {
		t.Fatalf("expected 480x480, got %dx%d", bounds.Dx(), bounds.Dy())
	}
	if !near(img, 60, 240, red, 40) || !near(img, 420, 240, blue, 40) {
		t.Fatal("zoom 1 should show the red / blue edge in the middle of the display")
	}

	// Panning right by half a display moves the edge off the display, only red is left
	layout.OffsetX = 0.5
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	img = readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, original, 0))
	if !near(img, 60, 240, red, 40) || !near(img, 420, 240, red, 40) {
		t.Fatal("panning right should show only the red half")
	}

	// Zooming out leaves bands of the background color above and below the photo
	layout.OffsetX, layout.Zoom = 0, 0.5
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	img = readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, original, 0))
	if !near(img, 240, 10, green, 40) || !near(img, 240, 470, green, 40) {
		t.Fatal("zoom 0.5 should show the background above and below the photo")
	}
	if !near(img, 100, 240, red, 40) || !near(img, 380, 240, blue, 40) {
		t.Fatal("zoom 0.5 should keep the photo in the middle")
	}

	// Zoom 4 and a pan to every corner must not fail
	for _, offset := range []float64{-1, 1} {
		layout.Zoom, layout.OffsetX, layout.OffsetY = 4, offset, -offset
		if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
			t.Fatal(err)
		}
		img = readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, original, 0))
		if bounds := img.Bounds(); bounds.Dx() != 480 || bounds.Dy() != 480 {
			t.Fatalf("expected 480x480, got %dx%d", bounds.Dx(), bounds.Dy())
		}
	}
}

func TestGifFramesFollowTheFrameIndex(t *testing.T) {
	setupUiTest(t)
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testGif)); err != nil {
		t.Fatal(err)
	}
	want := []color.RGBA{red, green, blue, red}
	for frame, expected := range want { // frame 3 wraps around to frame 0
		img := readJpeg(t, applyReady(t, "SERIAL1", 0, testGif, frame, []byte("x"), 0))
		if !near(img, 240, 240, expected, 40) {
			t.Fatalf("frame %d has the wrong color", frame)
		}
	}
}

// inkBounds returns the bounding box of pixels that are clearly brighter than the black background
func inkBounds(img image.Image) image.Rectangle {
	bounds := image.Rectangle{Min: image.Point{X: 1 << 20, Y: 1 << 20}}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 > 128 && g>>8 > 128 && b>>8 > 128 {
				bounds.Min.X, bounds.Min.Y = min(bounds.Min.X, x), min(bounds.Min.Y, y)
				bounds.Max.X, bounds.Max.Y = max(bounds.Max.X, x+1), max(bounds.Max.Y, y+1)
			}
		}
	}
	return bounds
}

func TestTextOverlayChangesPixelsAndIsCentred(t *testing.T) {
	setupUiTest(t)
	original := []byte("original")

	// A tiny zoom keeps the photo out of the way: the display is black apart from the overlay
	layout := plainLayout(testImage)
	layout.Zoom, layout.Background = 0.2, "#000000"
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	before := readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, original, 0))

	layout.Overlays = []UiOverlay{{Type: UiOverlayText, Text: "HELLO", X: 0.25, Y: 0.75, Size: 80, Color: "#ffffff"}}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	after := readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, original, 0))

	changed := 0
	for y := 0; y < 480; y++ {
		for x := 0; x < 480; x++ {
			if before.At(x, y) != after.At(x, y) {
				changed++
			}
		}
	}
	if changed < 200 {
		t.Fatalf("the overlay should change pixels, only %d did", changed)
	}

	// The text is centred on (0.25, 0.75) of the display = pixel (120, 360)
	bounds := inkBounds(after)
	if bounds.Dx() < 40 {
		t.Fatalf("overlay text is too small: %v", bounds)
	}
	centerX, centerY := float64(bounds.Min.X+bounds.Max.X)/2, float64(bounds.Min.Y+bounds.Max.Y)/2
	if math.Abs(centerX-120) > 3 || math.Abs(centerY-360) > 3 {
		t.Fatalf("text should be centred on (120, 360), centre is (%.1f, %.1f)", centerX, centerY)
	}
	// Capital letters stay inside the em box
	if bounds.Dy() > 80 {
		t.Fatalf("text is taller than its font size: %v", bounds)
	}
}

func TestOverlayTexts(t *testing.T) {
	setupUiTest(t)
	cases := []struct {
		overlay UiOverlay
		liquid  float64
		want    string
	}{
		{UiOverlay{Type: UiOverlayValue, Sensor: UiSensorCpu}, 0, "52°"},
		{UiOverlay{Type: UiOverlayValue, Sensor: UiSensorGpu}, 0, "61°"},
		{UiOverlay{Type: UiOverlayValue, Sensor: UiSensorLiquid}, 33.6, "34°"},
		{UiOverlay{Type: UiOverlayValue, Sensor: UiSensorLiquid}, 0, ""},
		{UiOverlay{Type: UiOverlayValue, Sensor: UiSensorCpuLoad}, 0, "18 %"},
		{UiOverlay{Type: UiOverlayValue, Sensor: UiSensorGpuLoad}, 0, "28 %"},
		{UiOverlay{Type: UiOverlayTime}, 0, "14:05"},
		{UiOverlay{Type: UiOverlayTime, Hour12: true}, 0, "2:05 PM"},
		{UiOverlay{Type: UiOverlayDate, DateFormat: UiDateDayFirst}, 0, "15.11.2026"},
		{UiOverlay{Type: UiOverlayDate, DateFormat: UiDateMonthFirst}, 0, "11/15/2026"},
		{UiOverlay{Type: UiOverlayDate, DateFormat: UiDateIso}, 0, "2026-11-15"},
		{UiOverlay{Type: UiOverlayDate, DateFormat: UiDateShort}, 0, "15. Nov"},
		{UiOverlay{Type: UiOverlayText, Text: "Hello"}, 0, "Hello"},
	}
	for _, c := range cases {
		if got := uiOverlayText(c.overlay, testClock, c.liquid); got != c.want {
			t.Errorf("%+v liquid %v: got %q, want %q", c.overlay, c.liquid, got, c.want)
		}
	}

	uiIsCelsius = func() bool { return false }
	if got := uiOverlayText(UiOverlay{Type: UiOverlayValue, Sensor: UiSensorLiquid}, testClock, 30); got != "86°" {
		t.Errorf("Fahrenheit: got %q, want 86°", got)
	}
}

func TestSanitizeUiLayoutClampsNumbers(t *testing.T) {
	in := UiLayout{
		Image: testImage, Zoom: 99, OffsetX: -5, OffsetY: 5, Background: "#ABCDEF",
		Overlays: []UiOverlay{
			{Type: UiOverlayText, Text: "a", X: -1, Y: 2, Size: 1, Color: "#FFFFFF"},
			{Type: UiOverlayText, Text: "b", X: 0.5, Y: 0.5, Size: 999},
			{Type: UiOverlayTime, X: 0.5, Y: 0.5}, // size and color not set
		},
	}
	out, err := SanitizeUiLayout(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Zoom != 4 || out.OffsetX != -1 || out.OffsetY != 1 || out.Background != "#abcdef" {
		t.Fatalf("layout not clamped: %+v", out)
	}
	if o := out.Overlays[0]; o.X != 0 || o.Y != 1 || o.Size != 8 || o.Color != "#ffffff" {
		t.Fatalf("overlay 0 not clamped: %+v", o)
	}
	if o := out.Overlays[1]; o.Size != 200 || o.Color != "#ffffff" {
		t.Fatalf("overlay 1 not clamped: %+v", o)
	}
	if o := out.Overlays[2]; o.Size != uiSizeDefault || o.Color != "#ffffff" {
		t.Fatalf("overlay 2 defaults missing: %+v", o)
	}

	low, _ := SanitizeUiLayout(UiLayout{Image: testImage, Zoom: 0.01})
	if low.Zoom != 0.2 {
		t.Fatalf("zoom below range should clamp to 0.2, got %v", low.Zoom)
	}
	unset, _ := SanitizeUiLayout(UiLayout{Image: testImage})
	if unset.Zoom != 1 || unset.Background != "#000000" || unset.Overlays == nil {
		t.Fatalf("unset values should get defaults: %+v", unset)
	}
}

func TestSanitizeUiLayoutRejectsInvalidInput(t *testing.T) {
	valid := func() UiLayout { return UiLayout{Image: testImage, Zoom: 1} }
	overlays := func(o ...UiOverlay) UiLayout { l := valid(); l.Overlays = o; return l }

	cases := map[string]UiLayout{
		"image name with path":   {Image: "../etc/passwd", Zoom: 1},
		"image name with dash":   {Image: "my-image", Zoom: 1},
		"empty image name":       {Zoom: 1},
		"bad background":         {Image: testImage, Zoom: 1, Background: "red"},
		"background without #":   {Image: testImage, Zoom: 1, Background: "ff0000"},
		"NaN zoom":               {Image: testImage, Zoom: math.NaN()},
		"infinite offset":        {Image: testImage, Zoom: 1, OffsetX: math.Inf(1)},
		"unknown overlay type":   overlays(UiOverlay{Type: "image"}),
		"unknown sensor":         overlays(UiOverlay{Type: UiOverlayValue, Sensor: "fan"}),
		"value without sensor":   overlays(UiOverlay{Type: UiOverlayValue}),
		"unknown date format":    overlays(UiOverlay{Type: UiOverlayDate, DateFormat: "yy"}),
		"bad overlay color":      overlays(UiOverlay{Type: UiOverlayText, Color: "#12345"}),
		"NaN overlay position":   overlays(UiOverlay{Type: UiOverlayText, X: math.NaN()}),
		"too many overlays":      overlays(make([]UiOverlay, uiMaxOverlays+1)...),
		"overlay type is empty":  overlays(UiOverlay{}),
		"color with extra chars": overlays(UiOverlay{Type: UiOverlayText, Color: "#ffffff\n"}),
	}
	for name, layout := range cases {
		if _, err := SanitizeUiLayout(layout); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSanitizeUiLayoutCleansText(t *testing.T) {
	out, err := SanitizeUiLayout(UiLayout{Image: testImage, Overlays: []UiOverlay{
		{Type: UiOverlayText, Text: "a\x00b\nc\td"},
		{Type: UiOverlayText, Text: strings.Repeat("ä", 100)},
		{Type: UiOverlayDate},
		{Type: UiOverlayTime, Text: "ignored", Sensor: "cpu", DateFormat: "bad"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Overlays[0].Text != "abcd" {
		t.Errorf("control characters should be removed, got %q", out.Overlays[0].Text)
	}
	if n := len([]rune(out.Overlays[1].Text)); n != uiMaxTextLength {
		t.Errorf("text should be cut to %d characters, got %d", uiMaxTextLength, n)
	}
	if out.Overlays[2].DateFormat != UiDateDayFirst {
		t.Errorf("date without a format should use the default, got %q", out.Overlays[2].DateFormat)
	}
	if o := out.Overlays[3]; o.Text != "" || o.Sensor != "" || o.DateFormat != "" {
		t.Errorf("fields that do not belong to the type should be cleared: %+v", o)
	}
}

func TestLayoutPersistence(t *testing.T) {
	setupUiTest(t)

	layout := plainLayout(testImage)
	layout.Zoom = 2.5
	layout.Overlays = []UiOverlay{{Type: UiOverlayValue, Sensor: UiSensorCpu, X: 0.5, Y: 0.5, Size: 60, Color: "#ff8800"}}
	saved, err := SetUiLayout("SERIAL1", 2, layout)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate a restart: nothing in memory, only the file
	resetUiState()
	got, ok := GetUiLayout("SERIAL1", 2)
	if !ok || got.Zoom != 2.5 || len(got.Overlays) != 1 || got.Overlays[0].Color != "#ff8800" || got.Image != saved.Image {
		t.Fatalf("layout did not survive a reload: %+v", got)
	}
	if _, ok = GetUiLayout("SERIAL1", 3); ok {
		t.Fatal("other channels must not have a layout")
	}

	// The getter returns a copy
	got.Overlays[0].Size = 10
	if again, _ := GetUiLayout("SERIAL1", 2); again.Overlays[0].Size != 60 {
		t.Fatal("changing a returned layout must not change the stored one")
	}

	if err = DeleteUiLayout("SERIAL1", 2); err != nil {
		t.Fatal(err)
	}
	resetUiState()
	if _, ok = GetUiLayout("SERIAL1", 2); ok {
		t.Fatal("deleted layout came back")
	}
	if err = DeleteUiLayout("SERIAL1", 2); err != nil {
		t.Fatal("deleting a missing layout is not an error")
	}
}

func TestSetUiLayoutValidatesTarget(t *testing.T) {
	setupUiTest(t)
	for _, serial := range []string{"", "../x", "a b", strings.Repeat("A", 97), "A/B"} {
		if _, err := SetUiLayout(serial, 0, plainLayout(testImage)); err == nil {
			t.Errorf("serial %q should be rejected", serial)
		}
	}
	for _, channel := range []int{-1, uiMaxChannel + 1} {
		if _, err := SetUiLayout("SERIAL1", channel, plainLayout(testImage)); err == nil {
			t.Errorf("channel %d should be rejected", channel)
		}
	}
	if _, err := SetUiLayout("SERIAL1", 0, UiLayout{Image: "bad name"}); err == nil {
		t.Error("an invalid layout should be rejected")
	}
	if _, err := os.Stat(uiLayoutsPath); err == nil {
		t.Error("nothing should be written for rejected layouts")
	}
}

func TestSetUiLayoutLimit(t *testing.T) {
	setupUiTest(t)
	for i := 0; i < uiMaxLayouts; i++ {
		if _, err := SetUiLayout(fmt.Sprintf("S%d", i), 0, plainLayout(testImage)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := SetUiLayout("ONEMORE", 0, plainLayout(testImage)); err == nil {
		t.Fatal("the number of saved layouts must be limited")
	}
	if _, err := SetUiLayout("S0", 0, plainLayout(testImage)); err != nil {
		t.Fatal("updating an existing layout must still work at the limit")
	}
}

func TestFinishedFramesAreCached(t *testing.T) {
	setupUiTest(t)
	layout := plainLayout(testImage)
	layout.Overlays = []UiOverlay{
		{Type: UiOverlayTime, X: 0.5, Y: 0.3, Size: 60, Color: "#ffffff"},
		{Type: UiOverlayValue, Sensor: UiSensorLiquid, X: 0.5, Y: 0.7, Size: 60, Color: "#ffffff"},
	}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}

	first := applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 30)
	second := applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 30)
	if &first[0] != &second[0] {
		t.Fatal("an unchanged frame should come from the cache")
	}

	// The clock moves a minute: the time text changes, so the frame is rendered again
	uiNow = func() time.Time { return testClock.Add(time.Minute) }
	third := applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 30)
	if bytes.Equal(first, third) {
		t.Fatal("a changed time must change the frame")
	}

	// A changed liquid temperature, too
	fourth := applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 31)
	if bytes.Equal(third, fourth) {
		t.Fatal("a changed liquid temperature must change the frame")
	}

	// Liquid without a reading hides the overlay
	hidden := applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 0)
	if bytes.Equal(fourth, hidden) {
		t.Fatal("liquid overlays must be skipped without a coolant temperature")
	}
}

func TestSourceChangeInvalidatesCaches(t *testing.T) {
	setupUiTest(t)
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testImage)); err != nil {
		t.Fatal(err)
	}
	before := readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 0))
	if !near(before, 60, 240, red, 40) {
		t.Fatal("setup: expected a red left side")
	}

	// Upload the same name again with different content
	path := filepath.Join(images, testImage+".jpg")
	img := image.NewRGBA(image.Rect(0, 0, 600, 300))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+1], img.Pix[i+3] = 255, 255 // all green
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}

	after := readJpeg(t, applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 0))
	if !near(after, 60, 240, green, 40) {
		t.Fatal("a re-uploaded image must be picked up")
	}
}

func TestRenderUiPreviewMatchesTheDisplay(t *testing.T) {
	setupUiTest(t)
	layout := plainLayout(testImage)
	layout.Zoom, layout.OffsetX = 1.3, 0.1
	layout.Overlays = []UiOverlay{
		{Type: UiOverlayValue, Sensor: UiSensorCpu, X: 0.5, Y: 0.5, Size: 90, Color: "#ffcc00"},
		{Type: UiOverlayDate, DateFormat: UiDateIso, X: 0.5, Y: 0.85, Size: 40, Color: "#ffffff"},
	}

	// Preview first: it must not depend on anything saved
	preview, err := RenderUiPreview(layout, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bounds := readJpeg(t, preview).Bounds(); bounds.Dx() != 480 || bounds.Dy() != 480 {
		t.Fatalf("expected 480x480, got %v", bounds)
	}
	if _, ok := GetUiLayout("SERIAL1", 0); ok {
		t.Fatal("a preview must not save the layout")
	}

	if _, err = SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	live := applyReady(t, "SERIAL1", 0, testImage, 0, []byte("x"), 0)
	if !bytes.Equal(preview, live) {
		t.Fatal("the preview must be byte for byte what the display gets")
	}

	if _, err = RenderUiPreview(plainLayout("doesnotexist"), 0, 0); err == nil {
		t.Fatal("a preview of a missing image should fail")
	}
	if _, err = RenderUiPreview(UiLayout{Image: "../bad"}, 0, 0); err == nil {
		t.Fatal("a preview of an invalid layout should fail")
	}
}

func TestImageSourceAndFont(t *testing.T) {
	setupUiTest(t)

	data, contentType, err := UiImageSource(testImage)
	if err != nil || contentType != "image/jpeg" || len(data) < 100 {
		t.Fatalf("jpeg source: %v %q %d", err, contentType, len(data))
	}
	if _, contentType, err = UiImageSource(testGif); err != nil || contentType != "image/gif" {
		t.Fatalf("gif source: %v %q", err, contentType)
	}
	for _, name := range []string{"missing", "../x", "a/b", ""} {
		if _, _, err = UiImageSource(name); err == nil {
			t.Errorf("source %q should fail", name)
		}
	}

	fontFile, contentType, err := UiFontData()
	if err != nil || contentType != "font/ttf" || len(fontFile) < 1000 {
		t.Fatalf("font: %v %q %d", err, contentType, len(fontFile))
	}
}

func TestLargeStillIsScaledDown(t *testing.T) {
	width, height := uiFitBudget(480, 480, 1)
	if width != 480 || height != 480 {
		t.Fatalf("a small image must keep its size, got %dx%d", width, height)
	}
	width, height = uiFitBudget(8000, 6000, 1)
	if width*height*4 > uiSourceBudget || width < 4000 {
		t.Fatalf("a huge image must fit the budget and keep most of its detail, got %dx%d", width, height)
	}
	width, height = uiFitBudget(480, 480, 1000)
	if width*height*4*1000 > uiSourceBudget {
		t.Fatalf("a long animation must fit the budget, got %dx%d", width, height)
	}
}

func BenchmarkApplyUiLayoutAnimation(b *testing.B) {
	setupUiTest(b)
	layout := plainLayout(testGif)
	layout.Overlays = []UiOverlay{{Type: UiOverlayTime, X: 0.5, Y: 0.5, Size: 80, Color: "#ffffff"}}
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		applyReady(b, "SERIAL1", 0, testGif, i, []byte("x"), 0)
	}
}

func TestBaseCacheKeepsAllFramesOfAnAnimation(t *testing.T) {
	setupUiTest(t)

	// A typical animation: 60 frames of 480x480
	delays := make([]int, 60)
	for i := range delays {
		delays[i] = 4
	}
	writeGifWithDelays(t, filepath.Join(images, "sixty.gif"), delays)

	layout := plainLayout("sixty")
	layout.Overlays = []UiOverlay{{Type: UiOverlayTime, X: 0.5, Y: 0.5, Size: 60, Color: "#ffffff"}}

	// The editor plays all frames in a loop. The first pass fills the caches, later passes only draw the overlays.
	for pass := 0; pass < 2; pass++ {
		for frame := 0; frame < 60; frame++ {
			data, err := RenderUiPreview(layout, frame, 0)
			if err != nil {
				t.Fatal(err)
			}
			if bounds := readJpeg(t, data).Bounds(); bounds.Dx() != 480 || bounds.Dy() != 480 {
				t.Fatalf("frame %d is %v", frame, bounds)
			}
		}
		uiBaseMutex.Lock()
		cached := uiBaseCachedFrames
		uiBaseMutex.Unlock()
		if cached != 60 {
			t.Fatalf("pass %d: %d base frames cached, expected all 60", pass, cached)
		}
		uiSourceMutex.Lock()
		sources := len(uiSources)
		uiSourceMutex.Unlock()
		if sources != 1 {
			t.Fatalf("pass %d: %d sources loaded, expected 1", pass, sources)
		}
	}

	// The display of a device with the same layout uses the same base frames
	if _, err := SetUiLayout("SERIAL1", 0, layout); err != nil {
		t.Fatal(err)
	}
	for frame := 0; frame < 60; frame++ {
		applyReady(t, "SERIAL1", 0, "sixty", frame, []byte("x"), 0)
	}
	uiBaseMutex.Lock()
	cached := uiBaseCachedFrames
	uiBaseMutex.Unlock()
	if cached != 60 {
		t.Fatalf("the display added base frames: %d cached", cached)
	}
}

func BenchmarkRenderUiPreviewAnimation(b *testing.B) {
	setupUiTest(b)
	delays := make([]int, 60)
	writeGifWithDelays(b, filepath.Join(images, "sixty.gif"), delays)
	layout := plainLayout("sixty")
	layout.Overlays = []UiOverlay{{Type: UiOverlayTime, X: 0.5, Y: 0.5, Size: 60, Color: "#ffffff"}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := RenderUiPreview(layout, i, 0); err != nil {
			b.Fatal(err)
		}
	}
}
