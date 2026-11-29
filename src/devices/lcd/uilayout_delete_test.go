package lcd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// registerTestImages puts the test files into the list of loaded images, as Init does for real uploads
func registerTestImages(t *testing.T, names ...string) {
	imageDataMutex.Lock()
	old := lcd.ImageData
	lcd.ImageData = nil
	for _, name := range names {
		lcd.ImageData = append(lcd.ImageData, ImageData{Name: name, Frames: 1})
	}
	imageDataMutex.Unlock()
	t.Cleanup(func() {
		imageDataMutex.Lock()
		lcd.ImageData = old
		imageDataMutex.Unlock()
	})
}

func TestDeleteUiImageRemovesFileListAndCaches(t *testing.T) {
	setupUiTest(t)
	registerTestImages(t, testImage, testGif)
	if _, err := SetUiLayout("SERIAL1", 0, plainLayout(testGif)); err != nil {
		t.Fatal(err)
	}
	original := []byte("original")
	if got := applyReady(t, "SERIAL1", 0, testGif, 0, original, 0); bytes.Equal(got, original) {
		t.Fatal("setup: the layout should be applied")
	}

	if err := DeleteUiImage(testGif); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(images, testGif+".gif")); !os.IsNotExist(err) {
		t.Fatal("the file must be gone")
	}
	if GetLcdImage(testGif) != nil {
		t.Fatal("the image must be gone from the list of loaded images")
	}
	if GetLcdImage(testImage) == nil {
		t.Fatal("other images must stay")
	}
	uiSourceMutex.Lock()
	_, cached := uiSources[testGif]
	uiSourceMutex.Unlock()
	if cached {
		t.Fatal("the loaded source must be dropped")
	}
	if got := applyReady(t, "SERIAL1", 0, testGif, 0, original, 0); !bytes.Equal(got, original) {
		t.Fatal("without the image the original frame must go out")
	}
	if _, err := RenderUiPreview(plainLayout(testGif), 0, 0); err == nil {
		t.Fatal("a preview of a deleted image must fail")
	}
}

func TestDeleteUiImageRefusals(t *testing.T) {
	setupUiTest(t)
	registerTestImages(t, testImage, testGif)

	if err := DeleteUiImage("doesnotexist"); !errors.Is(err, ErrUiImageMissing) {
		t.Fatalf("missing image: %v", err)
	}
	if err := DeleteUiImage("../" + testGif); !errors.Is(err, ErrUiImageMissing) {
		t.Fatalf("a path must be refused: %v", err)
	}

	old := animation
	animation = &Animation{Background: testGif}
	t.Cleanup(func() { animation = old })
	if err := DeleteUiImage(testGif); !errors.Is(err, ErrUiImageAnimation) {
		t.Fatalf("the animation background must be kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(images, testGif+".gif")); err != nil {
		t.Fatal("a refused delete must not touch the file")
	}
}
