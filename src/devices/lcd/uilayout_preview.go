package lcd

// Package: LCD Controller
// Assets for rendering LCD modes without an LCD panel.
//
// Init loads the background, the font, the images and the mode profiles only when an LCD panel is found. The
// modern UI renders live previews of every LCD mode, so it needs them regardless. EnsurePreviewAssets loads
// what Init would have loaded, once, and does nothing when Init already did.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/logger"
	"errors"
	"image/jpeg"
	"os"
	"strings"
	"sync"

	"github.com/golang/freetype"
	"golang.org/x/image/font/opentype"
)

var (
	previewMutex  sync.Mutex
	previewLoaded bool
)

// EnsurePreviewAssets makes the screen image generators usable when Init did not run for an LCD panel
func EnsurePreviewAssets() error {
	previewMutex.Lock()
	defer previewMutex.Unlock()

	if previewLoaded || (lcd.image != nil && lcd.font != nil && lcd.sfntFont != nil) {
		return nil
	}

	file, err := os.Open(location)
	if err != nil {
		return err
	}
	img, err := jpeg.Decode(file)
	_ = file.Close()
	if err != nil {
		return err
	}

	fontBytes, err := os.ReadFile(fontLocation)
	if err != nil {
		return err
	}
	fontParsed, err := freetype.ParseFont(fontBytes)
	if err != nil {
		return err
	}
	sfntFont, err := opentype.Parse(fontBytes)
	if err != nil {
		return err
	}
	if fontParsed == nil || sfntFont == nil {
		return errors.New("unable to parse LCD font")
	}

	lcd.image = img
	lcd.font = fontParsed
	lcd.fontBytes = fontBytes
	lcd.sfntFont = sfntFont

	loadLcdImages()
	InitArc()
	InitDots()
	InitFill()
	InitDoubleArc()
	InitAnimation()

	for i := range lcdSensors {
		sensorTextCache[i] = strings.ToUpper(lcdSensors[i])
	}
	previewLoaded = true
	logger.Log(logger.Fields{}).Info("LCD preview assets loaded")
	return nil
}
