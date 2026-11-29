package lcd

// Deleting uploaded images for the modern UI (pure addition, upstream has no way to remove an image).
// The server checks first that no device uses the image (see server/modernui_lcd_delete.go).

import (
	"OpenLinkHub/src/common"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrUiImageMissing: there is no uploaded image of that name
	ErrUiImageMissing = errors.New("image does not exist")
	// ErrUiImageAnimation: the image is the background of the "Animation" mode
	ErrUiImageAnimation = errors.New("image is the background of the animation mode")
)

// UiImageIsAnimationBackground reports whether the custom "Animation" mode draws on this image
func UiImageIsAnimationBackground(name string) bool {
	animation := GetAnimation()
	return animation != nil && animation.Background == name
}

// DeleteUiImage removes an uploaded image: every file of that name in the image folder, its entry in the list
// of loaded images (as if it had never been uploaded) and everything the UI layouts cached for it. Saved UI
// layouts of the image stay; they are ignored while the image is missing.
func DeleteUiImage(name string) error {
	if !common.AlphanumericRegex.MatchString(name) {
		return ErrUiImageMissing
	}
	if UiImageIsAnimationBackground(name) {
		return ErrUiImageAnimation
	}

	entries, err := os.ReadDir(images)
	if err != nil {
		return err
	}
	removed := 0
	for _, entry := range entries {
		file := entry.Name()
		ext := filepath.Ext(file)
		if entry.IsDir() || strings.TrimSuffix(file, ext) != name {
			continue
		}
		if _, known := uiImageTypes[strings.ToLower(ext)]; !known {
			continue
		}
		if err = os.Remove(filepath.Join(images, file)); err != nil {
			return err
		}
		removed++
	}

	imageDataMutex.Lock()
	kept := lcd.ImageData[:0]
	found := false
	for _, image := range lcd.ImageData {
		if image.Name == name {
			found = true
			continue
		}
		kept = append(kept, image)
	}
	lcd.ImageData = kept
	imageDataMutex.Unlock()

	if removed == 0 && !found {
		return ErrUiImageMissing
	}
	forgetUiImage(name)
	return nil
}

// forgetUiImage drops the loaded source, file stamp, base frames and finished frames of an image
func forgetUiImage(name string) {
	uiSourceMutex.Lock()
	delete(uiSources, name)
	uiSourceMutex.Unlock()

	uiStatMutex.Lock()
	delete(uiStats, name)
	uiStatMutex.Unlock()

	uiBaseMutex.Lock()
	prefix := name + "|"
	for key, entry := range uiBases {
		if strings.HasPrefix(key, prefix) {
			uiBaseCachedFrames -= entry.cached
			uiBaseBytes -= entry.bytes
			delete(uiBases, key)
		}
	}
	uiBaseMutex.Unlock()

	uiLayoutMutex.Lock()
	var targets []string
	for key, entry := range uiLayouts {
		if entry.layout.Image == name {
			targets = append(targets, key)
		}
	}
	uiLayoutMutex.Unlock()
	for _, key := range targets {
		dropUiRenderState(key)
	}
}
