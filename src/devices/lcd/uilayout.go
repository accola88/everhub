package lcd

// Package: LCD Controller
// Optional layouts for the LCD "Image / GIF" mode: zoom, pan and live overlays
// (sensor value, time, date, text) that are drawn over an uploaded image.
//
// This is a pure addition. Layouts are stored per "<serial>:<channelId>" in
// database/lcd/ui-layouts.json and are applied right before an image frame is
// sent to the display. Without a saved layout (or when the layout belongs to a
// different image) ApplyUiLayout returns the frame it was given, so every device
// behaves exactly as before. The frames of a layout are rendered by a background
// worker per device channel (see uiRenderState), never on the device loop.
//
// The layout file is never overwritten with less than it held: a file that cannot
// be parsed is moved aside before the first save, entries that this version does
// not understand are written back unchanged.
//
// Overlay geometry: X and Y are the centre of the text in 0..1 of the 480 px
// display. Size is the font em size in display pixels (truetype size in points
// at 72 dpi, so 1 pt equals 1 px). The text is centred on (X, Y) by its ink
// bounds, both horizontally and vertically.
//
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/logger"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	UiOverlayValue = "value"
	UiOverlayTime  = "time"
	UiOverlayDate  = "date"
	UiOverlayText  = "text"

	UiSensorCpu      = "cpu"
	UiSensorGpu      = "gpu"
	UiSensorLiquid   = "liquid"
	UiSensorCpuLoad  = "cpuLoad"
	UiSensorGpuLoad  = "gpuLoad"
	UiDateDayFirst   = "dd.mm.yyyy"
	UiDateMonthFirst = "mm/dd/yyyy"
	UiDateIso        = "yyyy-mm-dd"
	UiDateShort      = "dd. MMM"

	uiZoomMin       = 0.2
	uiZoomMax       = 4.0
	uiOffsetMax     = 1.0
	uiSizeMin       = 8.0
	uiSizeMax       = 200.0
	uiSizeDefault   = 32.0
	uiMaxOverlays   = 16
	uiMaxTextLength = 64
	uiMaxLayouts    = 256
	uiMaxChannel    = 127
	uiLayoutsFile   = "ui-layouts.json"
)

var (
	uiColorRegex  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	uiSerialRegex = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,96}$`)

	// uiNow is replaced in tests
	uiNow = time.Now

	// uiLayoutsPath overrides the default location of the layout file (tests)
	uiLayoutsPath string

	uiLayoutMutex   sync.RWMutex
	uiLayouts       = make(map[string]uiLayoutEntry)
	uiLayoutsLoaded bool
	// uiLayoutsRaw holds the entries of the file that could not be used (invalid for this version, for example). They
	// are written back unchanged, a save must never drop what it did not understand.
	uiLayoutsRaw = make(map[string]json.RawMessage)
	// uiLayoutsDamaged is set when the file exists but could not be read or parsed. The first save then moves it aside
	// (see setAsideUiFile) instead of overwriting the only copy of the layouts.
	uiLayoutsDamaged bool
)

// UiOverlay is one live element drawn over the image
type UiOverlay struct {
	Type       string  `json:"type"`       // value, time, date, text
	Sensor     string  `json:"sensor"`     // value only: cpu, gpu, liquid, cpuLoad, gpuLoad
	Text       string  `json:"text"`       // text only
	X          float64 `json:"x"`          // centre, 0..1 of the display
	Y          float64 `json:"y"`          // centre, 0..1 of the display
	Size       float64 `json:"size"`       // font em size in display pixels, 8..200
	Color      string  `json:"color"`      // #rrggbb
	Hour12     bool    `json:"hour12"`     // time only
	DateFormat string  `json:"dateFormat"` // date only
}

// UiLayout describes how an image is placed on the display and what is drawn over it
type UiLayout struct {
	Image      string      `json:"image"`      // image name, same as the uploaded file without extension
	Zoom       float64     `json:"zoom"`       // 0.2..4, 1 = image covers the display keeping its aspect ratio
	OffsetX    float64     `json:"offsetX"`    // pan in display fractions, -1..1
	OffsetY    float64     `json:"offsetY"`    // pan in display fractions, -1..1
	Background string      `json:"background"` // #rrggbb, fills the area the image does not cover
	Overlays   []UiOverlay `json:"overlays"`
}

// uiLayoutEntry is a stored layout together with data derived once on save / load
type uiLayoutEntry struct {
	layout UiLayout
	json   string // canonical JSON, used to detect changes
	base   string // part of the base frame cache key that depends on the layout
}

// uiLayoutKey returns the storage key of a device channel
func uiLayoutKey(serial string, channelId int) string {
	return fmt.Sprintf("%s:%d", serial, channelId)
}

// ValidUiTarget reports whether serial and channel are acceptable layout targets
func ValidUiTarget(serial string, channelId int) bool {
	return uiSerialRegex.MatchString(serial) && channelId >= 0 && channelId <= uiMaxChannel
}

// uiLayoutsFilePath returns the location of the layout file
func uiLayoutsFilePath() string {
	if len(uiLayoutsPath) > 0 {
		return uiLayoutsPath
	}
	return filepath.Join(config.GetConfig().ConfigPath, "database", "lcd", uiLayoutsFile)
}

// parseUiColor converts #rrggbb into red, green and blue components
func parseUiColor(value string) (uint8, uint8, uint8, bool) {
	if !uiColorRegex.MatchString(value) {
		return 0, 0, 0, false
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(value[1:], "%02x%02x%02x", &r, &g, &b); err != nil {
		return 0, 0, 0, false
	}
	return r, g, b, true
}

// normalizeUiColor validates a #rrggbb color and returns it in lower case. An empty value gets the fallback.
func normalizeUiColor(value, fallback string) (string, error) {
	if len(value) == 0 {
		return fallback, nil
	}
	if !uiColorRegex.MatchString(value) {
		return "", fmt.Errorf("invalid color %q, expected #rrggbb", value)
	}
	return strings.ToLower(value), nil
}

// clampUi limits value to min..max. NaN and infinity are rejected by the caller.
func clampUi(value, min, max float64) float64 {
	return math.Min(math.Max(value, min), max)
}

// finiteUi reports whether all values are real numbers
func finiteUi(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// SanitizeUiLayout validates a layout and clamps its numbers into the supported ranges.
// Unknown types, sensors, formats and malformed colors are rejected.
func SanitizeUiLayout(in UiLayout) (UiLayout, error) {
	out := UiLayout{Overlays: make([]UiOverlay, 0, len(in.Overlays))}

	if !common.AlphanumericRegex.MatchString(in.Image) {
		return out, errors.New("invalid image name")
	}
	out.Image = in.Image

	if !finiteUi(in.Zoom, in.OffsetX, in.OffsetY) {
		return out, errors.New("zoom and offsets must be numbers")
	}
	out.Zoom = in.Zoom
	if out.Zoom == 0 {
		out.Zoom = 1 // not set
	}
	out.Zoom = clampUi(out.Zoom, uiZoomMin, uiZoomMax)
	out.OffsetX = clampUi(in.OffsetX, -uiOffsetMax, uiOffsetMax)
	out.OffsetY = clampUi(in.OffsetY, -uiOffsetMax, uiOffsetMax)

	background, err := normalizeUiColor(in.Background, "#000000")
	if err != nil {
		return out, err
	}
	out.Background = background

	if len(in.Overlays) > uiMaxOverlays {
		return out, fmt.Errorf("too many overlays, maximum is %d", uiMaxOverlays)
	}
	for _, overlay := range in.Overlays {
		clean, e := sanitizeUiOverlay(overlay)
		if e != nil {
			return out, e
		}
		out.Overlays = append(out.Overlays, clean)
	}
	return out, nil
}

// sanitizeUiOverlay validates one overlay. Fields that do not belong to the overlay type are cleared.
func sanitizeUiOverlay(in UiOverlay) (UiOverlay, error) {
	out := UiOverlay{Type: in.Type}

	if !finiteUi(in.X, in.Y, in.Size) {
		return out, errors.New("overlay position and size must be numbers")
	}
	out.X = clampUi(in.X, 0, 1)
	out.Y = clampUi(in.Y, 0, 1)
	out.Size = in.Size
	if out.Size == 0 {
		out.Size = uiSizeDefault // not set
	}
	out.Size = clampUi(out.Size, uiSizeMin, uiSizeMax)

	color, err := normalizeUiColor(in.Color, "#ffffff")
	if err != nil {
		return out, err
	}
	out.Color = color

	switch in.Type {
	case UiOverlayValue:
		switch in.Sensor {
		case UiSensorCpu, UiSensorGpu, UiSensorLiquid, UiSensorCpuLoad, UiSensorGpuLoad:
			out.Sensor = in.Sensor
		default:
			return out, fmt.Errorf("invalid sensor %q", in.Sensor)
		}
	case UiOverlayTime:
		out.Hour12 = in.Hour12
	case UiOverlayDate:
		switch in.DateFormat {
		case "":
			out.DateFormat = UiDateDayFirst
		case UiDateDayFirst, UiDateMonthFirst, UiDateIso, UiDateShort:
			out.DateFormat = in.DateFormat
		default:
			return out, fmt.Errorf("invalid date format %q", in.DateFormat)
		}
	case UiOverlayText:
		// Control characters have no place on a display, the length is limited in runes
		text := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, in.Text)
		if runes := []rune(text); len(runes) > uiMaxTextLength {
			text = string(runes[:uiMaxTextLength])
		}
		out.Text = text
	default:
		return out, fmt.Errorf("invalid overlay type %q", in.Type)
	}
	return out, nil
}

// newUiLayoutEntry derives the cached data of a sanitized layout
func newUiLayoutEntry(layout UiLayout) uiLayoutEntry {
	data, _ := json.Marshal(layout)
	return uiLayoutEntry{
		layout: layout,
		json:   string(data),
		base:   fmt.Sprintf("%s|%g|%g|%g|%s", layout.Image, layout.Zoom, layout.OffsetX, layout.OffsetY, layout.Background),
	}
}

// cloneUiLayout returns a copy that shares no memory with the original
func cloneUiLayout(layout UiLayout) UiLayout {
	layout.Overlays = append(make([]UiOverlay, 0, len(layout.Overlays)), layout.Overlays...)
	return layout
}

// ensureUiLayoutsLoaded loads the layout file on first use
func ensureUiLayoutsLoaded() {
	uiLayoutMutex.RLock()
	loaded := uiLayoutsLoaded
	uiLayoutMutex.RUnlock()
	if loaded {
		return
	}

	uiLayoutMutex.Lock()
	defer uiLayoutMutex.Unlock()
	if uiLayoutsLoaded {
		return
	}
	uiLayoutsLoaded = true
	uiLayouts = make(map[string]uiLayoutEntry)
	uiLayoutsRaw = make(map[string]json.RawMessage)
	uiLayoutsDamaged = false

	location := uiLayoutsFilePath()
	data, err := os.ReadFile(location)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			uiLayoutsDamaged = true
			logger.Log(logger.Fields{"error": err, "location": location}).Warn("Unable to read LCD layouts, the file is kept and set aside before the next save")
		}
		return
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return
	}

	stored := make(map[string]json.RawMessage)
	if err = json.Unmarshal(data, &stored); err != nil {
		uiLayoutsDamaged = true
		logger.Log(logger.Fields{"error": err, "location": location}).Warn("Unable to parse LCD layouts, the file is kept and set aside before the next save")
		return
	}
	for key, raw := range stored {
		layout := UiLayout{}
		e := json.Unmarshal(raw, &layout)
		if e == nil {
			layout, e = SanitizeUiLayout(layout)
		}
		if e != nil {
			uiLayoutsRaw[key] = raw
			logger.Log(logger.Fields{"error": e, "key": key}).Warn("Ignoring invalid LCD layout, it stays in the file")
			continue
		}
		uiLayouts[key] = newUiLayoutEntry(layout)
	}
}

// setAsideUiFile moves a file that could not be read or parsed to <name>.<timestamp>.bak next to it, so a save
// does not overwrite the only copy. A missing file is fine. It returns an error when the file cannot be moved; the
// caller must then not write.
func setAsideUiFile(location string) error {
	if _, err := os.Lstat(location); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	stamp := time.Now().Format("20060102-150405")
	target := fmt.Sprintf("%s.%s.bak", location, stamp)
	for i := 1; ; i++ {
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			break
		}
		target = fmt.Sprintf("%s.%s-%d.bak", location, stamp, i)
	}
	if err := os.Rename(location, target); err != nil {
		return err
	}
	logger.Log(logger.Fields{"location": location, "backup": target}).Warn("Unreadable settings file moved aside")
	return nil
}

// saveUiLayoutsLocked writes all layouts to disk. The caller holds uiLayoutMutex.
func saveUiLayoutsLocked() error {
	stored := make(map[string]json.RawMessage, len(uiLayouts)+len(uiLayoutsRaw))
	for key, raw := range uiLayoutsRaw {
		stored[key] = raw
	}
	for key, entry := range uiLayouts {
		data, err := json.Marshal(entry.layout)
		if err != nil {
			return err
		}
		stored[key] = data
	}
	data, err := json.MarshalIndent(stored, "", "    ")
	if err != nil {
		return err
	}

	location := uiLayoutsFilePath()
	if err = os.MkdirAll(filepath.Dir(location), 0755); err != nil {
		return err
	}
	if uiLayoutsDamaged {
		if err = setAsideUiFile(location); err != nil {
			return err
		}
		uiLayoutsDamaged = false
	}

	// Write next to the target and rename, a crash must not leave a truncated file behind
	temp := location + ".tmp"
	if err = os.WriteFile(temp, data, 0644); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err = os.Rename(temp, location); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

// getUiLayoutEntry returns the stored entry of a device channel
func getUiLayoutEntry(serial string, channelId int) (uiLayoutEntry, bool) {
	ensureUiLayoutsLoaded()
	uiLayoutMutex.RLock()
	defer uiLayoutMutex.RUnlock()
	entry, ok := uiLayouts[uiLayoutKey(serial, channelId)]
	return entry, ok
}

// GetUiLayout returns the saved layout of a device channel
func GetUiLayout(serial string, channelId int) (UiLayout, bool) {
	entry, ok := getUiLayoutEntry(serial, channelId)
	if !ok {
		return UiLayout{}, false
	}
	return cloneUiLayout(entry.layout), true
}

// SetUiLayout validates and saves the layout of a device channel. The stored (clamped) layout is returned.
// A device that plays the channel keeps its previous frames until the new ones are rendered.
func SetUiLayout(serial string, channelId int, layout UiLayout) (UiLayout, error) {
	if !ValidUiTarget(serial, channelId) {
		return UiLayout{}, errors.New("invalid serial or channel")
	}
	clean, err := SanitizeUiLayout(layout)
	if err != nil {
		return UiLayout{}, err
	}

	ensureUiLayoutsLoaded()
	key := uiLayoutKey(serial, channelId)

	uiLayoutMutex.Lock()
	defer uiLayoutMutex.Unlock()
	previous, existed := uiLayouts[key]
	unusable, hadUnusable := uiLayoutsRaw[key]
	if !existed && !hadUnusable && len(uiLayouts)+len(uiLayoutsRaw) >= uiMaxLayouts {
		return UiLayout{}, errors.New("too many saved layouts")
	}
	uiLayouts[key] = newUiLayoutEntry(clean)
	delete(uiLayoutsRaw, key)
	if err = saveUiLayoutsLocked(); err != nil {
		if existed {
			uiLayouts[key] = previous
		} else {
			delete(uiLayouts, key)
		}
		if hadUnusable {
			uiLayoutsRaw[key] = unusable
		}
		logger.Log(logger.Fields{"error": err}).Error("Unable to save LCD layouts")
		return UiLayout{}, errors.New("unable to save layout")
	}
	return cloneUiLayout(clean), nil
}

// DeleteUiLayout removes the layout of a device channel, the device then plays the plain image again
func DeleteUiLayout(serial string, channelId int) error {
	if !ValidUiTarget(serial, channelId) {
		return errors.New("invalid serial or channel")
	}

	ensureUiLayoutsLoaded()
	key := uiLayoutKey(serial, channelId)

	uiLayoutMutex.Lock()
	defer uiLayoutMutex.Unlock()
	previous, existed := uiLayouts[key]
	unusable, hadUnusable := uiLayoutsRaw[key]
	if !existed && !hadUnusable {
		return nil
	}
	delete(uiLayouts, key)
	delete(uiLayoutsRaw, key)
	if err := saveUiLayoutsLocked(); err != nil {
		if existed {
			uiLayouts[key] = previous
		}
		if hadUnusable {
			uiLayoutsRaw[key] = unusable
		}
		logger.Log(logger.Fields{"error": err}).Error("Unable to save LCD layouts")
		return errors.New("unable to save layout")
	}
	dropUiRenderState(key)
	return nil
}

// ApplyUiLayout returns the JPEG to send for an image frame. Without a layout for this device channel, or when
// the layout was made for another image, the original frame is returned untouched. liquid is the coolant
// temperature of the channel in Celsius; 0 means unavailable and hides liquid overlays.
//
// It never renders. It runs on the device loop between two transfers, where loading the image and encoding frames
// would stall the display. The frames are rendered by a background worker (see uiRenderState); until a set is
// finished the previous one is returned, or the original frame when there is none yet.
func ApplyUiLayout(serial string, channelId int, imageName string, frame int, original []byte, liquid float64) []byte {
	key := uiLayoutKey(serial, channelId)
	entry, ok := getUiLayoutEntry(serial, channelId)
	if !ok || entry.layout.Image != imageName {
		dropUiRenderState(key)
		return original
	}

	// The file stamp is checked at most every uiStatTtl, playing does not touch the file system for every frame
	_, stamp, found := uiStat(imageName)
	if !found {
		dropUiRenderState(key)
		return original
	}

	now := uiNow()
	texts := uiOverlayTexts(entry.layout.Overlays, now, liquid)
	signature := entry.json + "|" + stamp

	state := lockUiRenderState(key)
	defer state.mutex.Unlock()
	state.usedAt.Store(time.Now().UnixNano())

	start := state.signature != signature
	if !start && !state.tooLarge && !slices.Equal(state.texts, texts) {
		// A still image shows a new value at once. An animation takes it over at most every uiAnimatedTextInterval,
		// otherwise every change would encode the whole animation again.
		start = len(state.frames) == 1 || now.Sub(state.textsAt) >= uiAnimatedTextInterval
	}
	if !start && state.failed && time.Since(state.failedAt) >= uiRenderRetry {
		start = true
	}
	if start {
		state.start(uiRenderJob{entry: entry, image: imageName, stamp: stamp, texts: texts}, signature, now)
	}

	if count := len(state.frames); count > 0 {
		return state.frames[((frame%count)+count)%count]
	}
	return original
}

// RenderUiPreview renders a layout that is not saved, for the live preview of an editor. It uses the same
// pipeline as ApplyUiLayout, so the result matches the display.
func RenderUiPreview(layout UiLayout, frame int, liquid float64) ([]byte, error) {
	clean, err := SanitizeUiLayout(layout)
	if err != nil {
		return nil, err
	}
	_, stamp, ok := uiStat(clean.Image)
	if !ok {
		return nil, errors.New("image not found")
	}
	entry := newUiLayoutEntry(clean)
	key := entry.base + "|" + stamp
	count := uiBaseFrames(key, clean.Image)
	if count == 0 {
		return nil, errors.New("image not found")
	}

	// The base frames come from the same cache as the display's and go through the same steps, so the preview is
	// byte for byte what the display gets. Playing an animation in a loop, or moving overlays over an unchanged
	// image, then costs no scaling after the first pass.
	texts := uiOverlayTexts(clean.Overlays, uiNow(), liquid)
	base, err := getUiBase(key, clean.Image, entry, ((frame%count)+count)%count)
	if err != nil {
		return nil, err
	}
	return finishUiFrame(base, clean.Overlays, texts)
}
