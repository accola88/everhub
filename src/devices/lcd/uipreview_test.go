package lcd

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"OpenLinkHub/src/rgb"

	"github.com/golang/freetype"
	"golang.org/x/image/font/opentype"
)

var previewValues = []float32{52.4, 61.2, 33.4, 18, 27, 2150, 40}

// setupModeTest prepares the generators the way Init does, without an LCD panel, using the repository's assets and
// profiles with fixed values. Everything is restored afterwards.
func setupModeTest(t testing.TB) {
	t.Helper()

	repo := filepath.Join("..", "..", "..")
	oldImages, oldLocation, oldFont := images, location, fontLocation
	oldLcd, oldArc, oldAngle, oldDots, oldFill, oldDouble, oldAnimation := lcd, arc, startAngle, dots, fill, doubleRrc, animation
	oldSensorText := make(map[uint8]string, len(sensorTextCache))
	for k, v := range sensorTextCache {
		oldSensorText[k] = v
	}
	t.Cleanup(func() {
		images, location, fontLocation = oldImages, oldLocation, oldFont
		lcd, arc, startAngle, dots, fill, doubleRrc, animation = oldLcd, oldArc, oldAngle, oldDots, oldFill, oldDouble, oldAnimation
		sensorTextCache = oldSensorText
		dropPreviewAnimation()
	})

	// Small animations keep loading the images fast, the drawing code does not care how long they are
	images = t.TempDir() + "/"
	writeGifWithDelays(t, filepath.Join(images, "concentric.gif"), []int{5, 5, 0, 5, 5, 5})
	writeGifWithDelays(t, filepath.Join(images, "second.gif"), []int{4, 4, 4})
	location = filepath.Join(repo, "database", "lcd", "background.jpg")
	fontLocation = filepath.Join(repo, "static", "fonts", "teko.ttf")

	file, err := os.Open(location)
	if err != nil {
		t.Fatal(err)
	}
	background, err := jpeg.Decode(file)
	_ = file.Close()
	if err != nil {
		t.Fatal(err)
	}
	fontBytes, err := os.ReadFile(fontLocation)
	if err != nil {
		t.Fatal(err)
	}
	fontParsed, err := freetype.ParseFont(fontBytes)
	if err != nil {
		t.Fatal(err)
	}
	sfntFont, err := opentype.Parse(fontBytes)
	if err != nil {
		t.Fatal(err)
	}
	lcd = LCD{image: background, font: fontParsed, fontBytes: fontBytes, sfntFont: sfntFont}
	sensorTextCache = make(map[uint8]string)
	for i := range lcdSensors {
		sensorTextCache[i] = strings.ToUpper(lcdSensors[i])
	}
	loadLcdImages()

	arc = &Arc{Id: 100, Sensor: 0, Thickness: 40, Margin: 25, MaxValue: 100, GapRadians: 0.7,
		Background: modeColor(10, 20, 30), BorderColor: modeColor(70, 70, 70), StartColor: modeColor(0, 100, 255),
		EndColor: modeColor(0, 255, 200), TextColor: modeColor(200, 220, 255)}
	startAngle = math.Pi/2 + arc.GapRadians
	dots = &Dots{Id: 103, Sensor: 0, Margin: 22, Background: modeColor(5, 5, 5), StartColor: modeColor(255, 0, 0),
		EndColor: modeColor(255, 255, 0), TextColor: modeColor(250, 250, 250)}
	fill = &Fill{Id: 104, Sensor: 1, Margin: 18, Background: modeColor(5, 5, 20), StartColor: modeColor(0, 0, 255),
		EndColor: modeColor(0, 255, 255), TextColor: modeColor(250, 250, 250)}
	doubleRrc = &DoubleArc{Id: 101, Thickness: 35, Margin: 30, GapRadians: 0.4, Background: modeColor(15, 15, 15),
		BorderColor: modeColor(60, 60, 60), SeparatorColor: modeColor(150, 150, 150),
		Arcs: map[int]Arcs{
			0: {Name: "Left", Sensor: 0, StartColor: modeColor(0, 128, 255), EndColor: modeColor(0, 255, 255), TextColor: modeColor(140, 220, 255)},
			1: {Name: "Right", Sensor: 3, StartColor: modeColor(255, 128, 0), EndColor: modeColor(255, 255, 0), TextColor: modeColor(255, 220, 140)},
		}}
	animation = &Animation{Id: 102, Background: "concentric", Margin: 60, Workers: 3, FrameDelay: 12, SeparatorColor: modeColor(0, 255, 255),
		Sensors: map[int]Sensors{
			0: {Name: "Sensor 1", Sensor: 0, TextColor: modeColor(255, 255, 0), Enabled: true},
			1: {Name: "Sensor 2", Sensor: 2, TextColor: modeColor(0, 255, 255), Enabled: true},
			2: {Name: "Sensor 3", Sensor: 1, TextColor: modeColor(0, 255, 0), Enabled: true},
		}}
	loadAnimationCatalog()
}

func modeColor(r, g, b float64) (c rgb.Color) {
	c.Red, c.Green, c.Blue = r, g, b
	return c
}

func TestDraftRenderingMatchesTheSavedMode(t *testing.T) {
	setupModeTest(t)

	arcCopy := *arc
	if live, draft := GenerateArcScreenImage(2, 2, 33), RenderArcDraft(arcCopy, 2, 2, 33); !bytes.Equal(live, draft) || len(live) == 0 {
		t.Error("arc draft differs from the saved arc")
	}
	// The border starts where InitArc puts it, which is where the saved profile has it after a restart
	arcCopy.Sensor = 3
	if live, draft := GenerateArcScreenImage(0, 3, 18), RenderArcDraft(arcCopy, 0, 3, 18); !bytes.Equal(live, draft) {
		t.Error("arc draft differs for a load sensor")
	}

	doubleCopy := *doubleRrc
	doubleCopy.Arcs = map[int]Arcs{0: doubleRrc.Arcs[0], 1: doubleRrc.Arcs[1]}
	if live, draft := GenerateDoubleArcScreenImage(previewValues), RenderDoubleArcDraft(doubleCopy, previewValues); !bytes.Equal(live, draft) || len(live) == 0 {
		t.Error("double arc draft differs from the saved double arc")
	}
	if live, draft := GenerateDotsScreenImage(previewValues), RenderDotsDraft(*dots, previewValues); !bytes.Equal(live, draft) || len(live) == 0 {
		t.Error("dots draft differs from the saved dots")
	}
	if live, draft := GenerateFillScreenImage(previewValues), RenderFillDraft(*fill, previewValues); !bytes.Equal(live, draft) || len(live) == 0 {
		t.Error("fill draft differs from the saved fill")
	}
}

func TestDraftChangesTheImageButNotTheSavedProfile(t *testing.T) {
	setupModeTest(t)

	savedArc, savedDots, savedFill := *arc, *dots, *fill
	savedDouble := *doubleRrc
	savedDouble.Arcs = map[int]Arcs{0: doubleRrc.Arcs[0], 1: doubleRrc.Arcs[1]}
	savedAnimation := GetAnimation()

	arcBefore := GenerateArcScreenImage(0, 0, 55)
	arcDraft := savedArc
	arcDraft.StartColor, arcDraft.EndColor, arcDraft.GapRadians, arcDraft.Margin = modeColor(255, 0, 0), modeColor(255, 255, 0), 1.2, 40
	if bytes.Equal(RenderArcDraft(arcDraft, 0, 0, 55), arcBefore) {
		t.Error("an arc draft with other colors must look different")
	}

	dotsDraft := savedDots
	dotsDraft.StartColor = modeColor(0, 255, 0)
	if bytes.Equal(RenderDotsDraft(dotsDraft, previewValues), GenerateDotsScreenImage(previewValues)) {
		t.Error("a dots draft with other colors must look different")
	}
	fillDraft := savedFill
	fillDraft.Sensor = 3
	if bytes.Equal(RenderFillDraft(fillDraft, previewValues), GenerateFillScreenImage(previewValues)) {
		t.Error("a fill draft with another sensor must look different")
	}
	doubleDraft := savedDouble
	doubleDraft.Arcs = map[int]Arcs{0: savedDouble.Arcs[1], 1: savedDouble.Arcs[0]}
	if bytes.Equal(RenderDoubleArcDraft(doubleDraft, previewValues), GenerateDoubleArcScreenImage(previewValues)) {
		t.Error("a double arc draft with swapped arcs must look different")
	}

	animationDraft := *savedAnimation
	animationDraft.Sensors = map[int]Sensors{0: {Sensor: 1, TextColor: modeColor(255, 0, 255), Enabled: true}}
	preview, err := NewAnimationPreview(animationDraft)
	if err != nil {
		t.Fatal(err)
	}
	live, err := NewAnimationPreview(*savedAnimation)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(preview.Frame(0, previewValues[:6]), live.Frame(0, previewValues[:6])) {
		t.Error("an animation draft with other sensors must look different")
	}

	// Nothing of the saved profiles changed, and the live generators still draw the same
	if !reflect.DeepEqual(*arc, savedArc) || !reflect.DeepEqual(*dots, savedDots) || !reflect.DeepEqual(*fill, savedFill) ||
		!reflect.DeepEqual(*doubleRrc, savedDouble) {
		t.Error("a draft changed a saved profile")
	}
	after := GetAnimation()
	if !reflect.DeepEqual(after.Sensors, savedAnimation.Sensors) || after.Background != savedAnimation.Background {
		t.Error("an animation draft changed the saved animation")
	}
	if !bytes.Equal(GenerateArcScreenImage(0, 0, 55), arcBefore) {
		t.Error("the saved arc looks different after a draft was rendered")
	}
}

func TestDraftsRenderNextToTheDevices(t *testing.T) {
	setupModeTest(t)

	arcBefore := GenerateArcScreenImage(0, 0, 55)
	dotsBefore := GenerateDotsScreenImage(previewValues)
	doubleBefore := GenerateDoubleArcScreenImage(previewValues)
	animationBefore := GenerateAnimationScreenImage(previewValues[:6])

	arcDraft, dotsDraft := *arc, *dots
	arcDraft.StartColor, dotsDraft.StartColor = modeColor(255, 0, 0), modeColor(0, 255, 0)
	doubleDraft := *doubleRrc
	doubleDraft.Arcs = map[int]Arcs{0: doubleRrc.Arcs[1], 1: doubleRrc.Arcs[0]}
	animationDraft := *GetAnimation()
	animationDraft.Sensors = map[int]Sensors{0: {Sensor: 1, TextColor: modeColor(255, 0, 255), Enabled: true}}
	preview, err := NewAnimationPreview(animationDraft)
	if err != nil {
		t.Fatal(err)
	}

	// The devices render the saved profiles while drafts are rendered in other goroutines (run with -race)
	var wg sync.WaitGroup
	failures := make(chan string, 64)
	for worker := 0; worker < 4; worker++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				RenderArcDraft(arcDraft, 0, 0, 55)
				RenderDotsDraft(dotsDraft, previewValues)
				RenderDoubleArcDraft(doubleDraft, previewValues)
				preview.Frame(i, previewValues[:6])
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				if !bytes.Equal(GenerateArcScreenImage(0, 0, 55), arcBefore) {
					failures <- "arc"
				}
				if !bytes.Equal(GenerateDotsScreenImage(previewValues), dotsBefore) {
					failures <- "dots"
				}
				if !bytes.Equal(GenerateDoubleArcScreenImage(previewValues), doubleBefore) {
					failures <- "double arc"
				}
				if frames := GenerateAnimationScreenImage(previewValues[:6]); !bytes.Equal(frames[0].Buffer, animationBefore[0].Buffer) {
					failures <- "animation"
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Errorf("the saved %s changed while drafts were rendered", failure)
	}
}

func TestAnimationPreviewFrames(t *testing.T) {
	setupModeTest(t)

	preview, err := NewAnimationPreview(*GetAnimation())
	if err != nil {
		t.Fatal(err)
	}
	generated := GenerateAnimationScreenImage(previewValues[:6])
	if preview.Frames() != len(generated) || preview.Frames() != 6 {
		t.Fatalf("frames: preview %d, device %d", preview.Frames(), len(generated))
	}

	// Frame n is the frame the device draws, the number wraps around
	n := preview.Frames()
	for index, want := range map[int]int{0: 0, 2: 2, n - 1: n - 1, n: 0, n + 3: 3, -1: n - 1} {
		if !bytes.Equal(preview.Frame(index, previewValues[:6]), generated[want].Buffer) {
			t.Errorf("preview frame %d is not frame %d of the device", index, want)
		}
	}

	// Delays are those of the device, which pauses for the delay of the frame, or the delay of the profile
	delays := preview.Delays()
	if len(delays) != n {
		t.Fatalf("expected %d delays, got %d", n, len(delays))
	}
	for i, delay := range delays {
		if delay != generated[i].Delay || delay <= 0 {
			t.Errorf("frame %d: preview delay %v, device delay %v", i, delay, generated[i].Delay)
		}
	}
	delays[0] = -1
	if preview.Delays()[0] == -1 {
		t.Error("Delays must return a copy")
	}
}

// writeGifWithDelays writes an animation of solid frames with the given delays in 1/100 s
func writeGifWithDelays(t testing.TB, path string, delays []int) {
	t.Helper()
	palette := color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}}
	animation := &gif.GIF{Config: image.Config{Width: 480, Height: 480, ColorModel: palette}}
	for i, delay := range delays {
		frame := image.NewPaletted(image.Rect(0, 0, 480, 480), palette)
		for p := range frame.Pix {
			frame.Pix[p] = uint8(i % 2)
		}
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, delay)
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

func TestAnimationPreviewDelays(t *testing.T) {
	setupModeTest(t)

	dir := t.TempDir()
	images = dir + "/"
	writeGifWithDelays(t, filepath.Join(dir, "slowfast.gif"), []int{0, 5, 0, 2})
	loadLcdImages()

	draft := *GetAnimation()
	draft.Background = "slowfast"

	// Frames without a delay get the delay of the profile, or the small pause when the profile has none
	draft.FrameDelay = 0
	preview, err := NewAnimationPreview(draft)
	if err != nil {
		t.Fatal(err)
	}
	if got := preview.Delays(); !reflect.DeepEqual(got, []float64{previewDelayFallback, 50, previewDelayFallback, 20}) {
		t.Errorf("delays without a profile delay: %v", got)
	}
	draft.FrameDelay = 30
	preview, err = NewAnimationPreview(draft)
	if err != nil {
		t.Fatal(err)
	}
	if got := preview.Delays(); !reflect.DeepEqual(got, []float64{30, 50, 30, 20}) {
		t.Errorf("delays with a profile delay: %v", got)
	}
	if preview.Frames() != 4 {
		t.Errorf("expected 4 frames, got %d", preview.Frames())
	}
}

func TestAnimationPreviewDoesNotTouchTheSharedFrames(t *testing.T) {
	setupModeTest(t)

	// The saved background was never loaded for a device, a preview must not do it either
	if len(animation.Images["concentric"]) != 0 || len(animation.Images["second"]) != 0 {
		t.Fatal("setup: no frames expected")
	}
	draft := *GetAnimation()
	draft.Background = "second"
	preview, err := NewAnimationPreview(draft)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Frames() != 3 {
		t.Fatalf("expected the 3 frames of the second animation, got %d", preview.Frames())
	}
	if len(animation.Images["concentric"]) != 0 || len(animation.Images["second"]) != 0 {
		t.Error("a preview filled the frame cache of the devices")
	}

	// Frames the devices hold are shared instead of loaded again
	if frames := GenerateAnimationScreenImage(previewValues[:6]); len(frames) == 0 {
		t.Fatal("the device could not render")
	}
	if len(animation.Images["concentric"]) == 0 {
		t.Fatal("setup: the device should hold its frames now")
	}
	shared, err := NewAnimationPreview(*GetAnimation())
	if err != nil {
		t.Fatal(err)
	}
	if &shared.frames[0] != &animation.Images["concentric"][0] {
		t.Error("frames held by the devices should be shared")
	}
}

func TestAnimationPreviewRejectsBadBackgrounds(t *testing.T) {
	setupModeTest(t)

	dir := t.TempDir()
	images = dir + "/"
	writeTestPhoto(t, filepath.Join(dir, "photo.jpg"), 100, 100)
	writeTestGif(t, filepath.Join(dir, "anim.gif"))

	for _, background := range []string{"", "../concentric", "a/b", "missing", "photo", "bad-name"} {
		draft := *GetAnimation()
		draft.Background = background
		if _, err := NewAnimationPreview(draft); err == nil {
			t.Errorf("background %q should be rejected", background)
		}
	}
	draft := *GetAnimation()
	draft.Background = "anim"
	if _, err := NewAnimationPreview(draft); err != nil {
		t.Errorf("a gif should be accepted: %v", err)
	}
}

// The idle janitor frees the private frames of the animation preview and hands the memory back, once
func TestDropPreviewAnimationFreesMemory(t *testing.T) {
	setupModeTest(t)

	dir := t.TempDir()
	images = dir + "/"
	writeGifWithDelays(t, filepath.Join(dir, "dropme.gif"), []int{5, 5})
	loadLcdImages()

	freed := make(chan struct{}, 4)
	old := previewFreeMemory
	previewFreeMemory = func() { freed <- struct{}{} }
	t.Cleanup(func() { previewFreeMemory = old })

	dropPreviewAnimation() // nothing loaded: nothing to hand back
	select {
	case <-freed:
		t.Fatal("memory handed back although nothing was dropped")
	case <-time.After(50 * time.Millisecond):
	}

	draft := *GetAnimation()
	draft.Background = "dropme"
	if _, err := NewAnimationPreview(draft); err != nil {
		t.Fatal(err)
	}
	previewAnimationMutex.Lock()
	loaded := len(previewAnimationFrames)
	previewAnimationMutex.Unlock()
	if loaded == 0 {
		t.Fatal("the private frames were not loaded")
	}

	dropPreviewAnimation()
	select {
	case <-freed:
	case <-time.After(5 * time.Second):
		t.Fatal("memory was not handed back after the frames were dropped")
	}
	previewAnimationMutex.Lock()
	left := len(previewAnimationFrames) + len(previewAnimationName)
	previewAnimationMutex.Unlock()
	if left != 0 {
		t.Fatal("the private frames are still held")
	}
}
