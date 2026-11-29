package lcd

// Package: LCD Controller
// Rendering side of the optional image layouts: source images, zoom / pan, overlays and caches.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/dashboard"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/systeminfo"
	"OpenLinkHub/src/temperatures"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/webp"
)

// Memory follows upstream's approach for images: the work is done once and only finished JPEG frames are kept.
// The loaded original is only needed to build the base frames (zoom, offset, background) and is dropped when it
// was not used for uiSourceIdle, so a layout that just plays costs a few MB, like a plain upstream image.
const (
	// uiSourceBudget limits the memory of one loaded source image (all frames, RGBA). Larger sources are scaled down.
	uiSourceBudget = 96 << 20
	// uiMaxSources is the number of loaded source images kept in memory
	uiMaxSources = 3
	// uiBaseQuality is the JPEG quality of the cached base frames; the finished frames use the default like upstream
	uiBaseQuality = 95
	// uiBaseBudget limits the bytes of all cached base frames (JPEG)
	uiBaseBudget = 48 << 20
	// uiMaxBases is the number of layouts that keep base frames
	uiMaxBases = 6
	// uiAnimatedTextInterval: on animations a changed text (live value, clock) is rendered again at most this often,
	// so a playing animation is not encoded again for every small change
	uiAnimatedTextInterval = 10 * time.Second
	// uiRenderRetry is how long a layout that failed to render waits before it is tried again
	uiRenderRetry = 10 * time.Second
	// uiMaxFaces is the number of font faces (one per size) that are kept
	uiMaxFaces = 32
	// uiSensorTtl is how long a host sensor reading is reused
	uiSensorTtl = time.Second
)

// uiSensorWait is how long a caller waits for a host sensor reading before it gets the last one (tests lower it).
// Some readers run a process (GPU load and temperature call nvidia-smi without a timeout), which can hang.
var uiSensorWait = 2 * time.Second

// uiStateBudget limits the bytes of the finished JPEG frames of one device channel (tests lower it). A layout whose
// frames do not fit is not played, the display keeps showing the plain image.
var uiStateBudget = 24 << 20

var uiImageTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".bmp":  "image/bmp",
	".webp": "image/webp",
	".gif":  "image/gif",
}

// uiSource is an uploaded image loaded from its original file, one entry per frame
type uiSource struct {
	name    string
	path    string
	stamp   string
	used    uint64
	lastUse time.Time
	once    sync.Once
	frames  []image.Image
	err     error
}

// uiBaseEntry holds the base frames of one layout (zoom, offset, background over the source) as JPEG
type uiBaseEntry struct {
	frames [][]byte
	bytes  int
	cached int
	used   uint64
}

// uiRenderJob is what a worker renders: the finished frames of one layout over one version of an image, with the
// overlay texts of the moment the job was started
type uiRenderJob struct {
	entry uiLayoutEntry
	image string
	stamp string
	texts []string
}

// uiRenderState is the finished frame cache of one device channel. The frames are rendered by a background worker, so
// loading the image and encoding frames never delays a transfer to the display: the display loop takes what is
// finished and keeps getting the previous set (or its plain frame) until a new set is complete. A set replaces the
// previous one as a whole, so a loop never mixes two versions.
//
// On animations new texts (live values, clock) are taken over at most every uiAnimatedTextInterval, otherwise every
// small change would encode the whole animation again.
type uiRenderState struct {
	mutex      sync.Mutex
	signature  string    // layout and file stamp of the job that was started last
	texts      []string  // overlay texts of that job
	textsAt    time.Time // when a job with these texts was started
	job        uiRenderJob
	generation uint64   // number of the job that was started last, a worker whose job was replaced gives up
	finished   uint64   // number of the last job that ran to its end (or failed)
	rendering  bool     // a worker goroutine is running
	frames     [][]byte // the finished set that is played, nil until the first job is done
	failed     bool     // the last job failed, it is tried again after uiRenderRetry
	failedAt   time.Time
	tooLarge   bool // the frames do not fit into uiStateBudget, only a changed layout or image is tried again
	lastError  string
	dropped    bool // forgotten, a worker discards its result
	usedAt     atomic.Int64
}

type uiStatEntry struct {
	path    string
	stamp   string
	ok      bool
	checked time.Time
}

type uiSensorSample struct {
	value float64
	at    time.Time
}

// uiSensorFlight is the one reading of a sensor that is in progress. The reader cannot be cancelled, so it runs on a
// goroutine of its own and the callers only wait for done.
type uiSensorFlight struct {
	started time.Time     // real time: how long the reading has been running
	done    chan struct{} // closed when the reader returned
}

var (
	uiSourceMutex   sync.Mutex
	uiSources       = make(map[string]*uiSource)
	uiSourceCounter uint64
	uiSourceJanitor *time.Timer

	uiStatMutex sync.Mutex
	uiStats     = make(map[string]uiStatEntry)
	// uiStatTtl is how long the file stamp of a source is trusted before it is checked again (tests set 0)
	uiStatTtl = time.Second
	// uiSourceIdle is how long a loaded source is kept after its last use (editing, building base frames)
	uiSourceIdle = 90 * time.Second

	uiBaseMutex        sync.Mutex
	uiBases            = make(map[string]*uiBaseEntry)
	uiBaseCounter      uint64
	uiBaseCachedFrames int
	uiBaseBytes        int

	uiStateMutex   sync.Mutex
	uiStates       = make(map[string]*uiRenderState)
	uiStateJanitor *time.Timer
	// uiStateIdle is how long the finished frames of a channel are kept after the display last asked for one, for
	// example after the device left the image mode
	uiStateIdle = 5 * time.Minute

	// uiRenderMutex lets one set of frames render at a time, several channels do not load large sources in parallel
	uiRenderMutex sync.Mutex
	// uiWorkers counts the running render workers (tests wait for it to reach 0)
	uiWorkers atomic.Int32

	// uiIsCelsius reports the temperature unit selected in the dashboard
	uiIsCelsius = func() bool { return dashboard.GetDashboard().Celsius }

	// uiSensorMutex guards the readings below. It is never held while a reader runs.
	uiSensorMutex   sync.Mutex
	uiSensorSamples = make(map[string]uiSensorSample)
	uiSensorFlights = make(map[string]*uiSensorFlight)
	uiSensorReader  = defaultUiSensorReader
	// uiSensorGeneration changes when the reader is replaced: a reading of the former reader is dropped
	uiSensorGeneration uint64
	// uiSensorReaders counts the goroutines that run a reader (tests wait for it to reach 0)
	uiSensorReaders atomic.Int32

	// Font faces are not safe for concurrent use, so all text drawing runs under uiFontMutex
	uiFontMutex  sync.Mutex
	uiFontLoaded bool
	uiFontData   []byte
	uiFontParsed *opentype.Font
	uiFontError  error
	uiFaces      = make(map[float64]font.Face)
)

// SetUiSensorReader replaces the source of host sensor readings used by value overlays. The reader receives
// "cpu", "gpu", "cpuLoad" or "gpuLoad". Passing nil restores the default. Meant for tests and development tools.
func SetUiSensorReader(reader func(sensor string) float64) {
	uiSensorMutex.Lock()
	defer uiSensorMutex.Unlock()
	if reader == nil {
		reader = defaultUiSensorReader
	}
	uiSensorReader = reader
	uiSensorSamples = make(map[string]uiSensorSample)
	uiSensorFlights = make(map[string]*uiSensorFlight)
	uiSensorGeneration++
}

// defaultUiSensorReader reads the same host sensors the other LCD modes use
func defaultUiSensorReader(sensor string) float64 {
	switch sensor {
	case UiSensorCpu:
		return float64(temperatures.GetCpuTemperature())
	case UiSensorGpu:
		return float64(temperatures.GetGpuTemperature())
	case UiSensorCpuLoad:
		return readUiCpuLoad()
	case UiSensorGpuLoad:
		return float64(systeminfo.GetGPUUtilization())
	}
	return 0
}

// uiCpuCounters are the CPU time counters of /proc/stat at the previous reading of the CPU load
type uiCpuCounters struct {
	total, idle uint64
	valid       bool
}

var (
	// uiProcStat is replaced in tests
	uiProcStat = "/proc/stat"
	// uiCpuPrevious and uiCpuLast belong to the overlay and preview readings; uiCpuMutex serialises the readings
	// (the reader runs on a goroutine of its own, outside uiSensorMutex)
	uiCpuMutex    sync.Mutex
	uiCpuPrevious uiCpuCounters
	uiCpuLast     float64
)

// readUiCpuLoad measures the CPU load in percent since the previous call. It keeps counters of its own: the load of
// systeminfo.GetCpuUtilization is the difference to ITS previous call, so every extra reader shortens the window of
// the displays and the dashboard (and a window without a single tick gives NaN). The calls are serialised here.
func readUiCpuLoad() float64 {
	uiCpuMutex.Lock()
	defer uiCpuMutex.Unlock()

	data, err := os.ReadFile(uiProcStat)
	if err != nil {
		return uiCpuLast
	}
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(line)
	if len(fields) < 8 || fields[0] != "cpu" {
		return uiCpuLast
	}
	var total, idle uint64
	for i, field := range fields[1:8] {
		value, e := strconv.ParseUint(field, 10, 64)
		if e != nil {
			return uiCpuLast
		}
		total += value
		if i == 3 || i == 4 { // idle and iowait
			idle += value
		}
	}

	previous := uiCpuPrevious
	uiCpuPrevious = uiCpuCounters{total: total, idle: idle, valid: true}
	if !previous.valid {
		previous = uiCpuCounters{} // first reading: the average since boot
	}
	if total <= previous.total || idle < previous.idle {
		return uiCpuLast // no tick since the previous reading
	}
	totalDiff, idleDiff := total-previous.total, idle-previous.idle
	if idleDiff > totalDiff {
		return uiCpuLast
	}
	uiCpuLast = float64(totalDiff-idleDiff) / float64(totalDiff) * 100
	return uiCpuLast
}

// uiSensorValue returns a host sensor reading. Readings are reused for a second, overlays are drawn for
// every frame and some sensors are expensive to read.
//
// The reader runs outside the lock, on a goroutine of its own, and only one reading per sensor is in flight: a reader
// that hangs (nvidia-smi) costs one goroutine, and neither freezes the other sensors nor piles up. A caller waits for
// the reading for at most uiSensorWait (counted from the start of the reading, so once it has run that long the
// callers do not wait any more) and gets the last good value while the reading runs, 0 when there never was one.
func uiSensorValue(sensor string) float64 {
	uiSensorMutex.Lock()
	now := uiNow()
	if sample, ok := uiSensorSamples[sensor]; ok && now.Sub(sample.at) < uiSensorTtl {
		uiSensorMutex.Unlock()
		return sample.value
	}
	flight := uiSensorFlights[sensor]
	if flight == nil {
		flight = &uiSensorFlight{started: time.Now(), done: make(chan struct{})}
		uiSensorFlights[sensor] = flight
		uiSensorReaders.Add(1)
		go runUiSensorReader(sensor, flight, uiSensorReader, uiSensorGeneration)
	}
	wait := uiSensorWait - time.Since(flight.started)
	uiSensorMutex.Unlock()

	if wait > 0 {
		timer := time.NewTimer(wait)
		select {
		case <-flight.done:
		case <-timer.C:
		}
		timer.Stop()
	}

	uiSensorMutex.Lock()
	defer uiSensorMutex.Unlock()
	return uiSensorSamples[sensor].value
}

// runUiSensorReader reads a sensor and stores the reading, unless the reader was replaced meanwhile. A reading that
// is not a number is 0; a reader that panics keeps the last value (a panic on this goroutine would end the service).
func runUiSensorReader(sensor string, flight *uiSensorFlight, reader func(string) float64, generation uint64) {
	defer uiSensorReaders.Add(-1)
	value, ok := readUiSensorSafely(sensor, reader)

	uiSensorMutex.Lock()
	defer uiSensorMutex.Unlock()
	defer close(flight.done)
	if uiSensorFlights[sensor] == flight {
		delete(uiSensorFlights, sensor)
	}
	if generation != uiSensorGeneration {
		return
	}
	if !ok {
		value = uiSensorSamples[sensor].value
	} else if !finiteUi(value) {
		value = 0
	}
	uiSensorSamples[sensor] = uiSensorSample{value: value, at: uiNow()}
}

// readUiSensorSafely calls the reader and reports false when it panicked
func readUiSensorSafely(sensor string, reader func(string) float64) (value float64, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			logger.Log(logger.Fields{"sensor": sensor, "panic": fmt.Sprint(r)}).Error("Host sensor reader failed")
			value, ok = 0, false
		}
	}()
	return reader(sensor), true
}

// UiHostSensor returns a host sensor reading for the previews of the modern UI: "cpu", "gpu", "cpuLoad" or "gpuLoad".
// It shares the one second cache of the value overlays, so a preview that is requested for every frame neither starts
// a process per request (GPU load) nor disturbs the counters of the CPU load, whose readings are the difference to
// the previous call. A reading that is not a number is 0.
func UiHostSensor(sensor string) float64 {
	return uiSensorValue(sensor)
}

// uiOverlayTexts returns the text of every overlay. An empty string means the overlay is not drawn.
func uiOverlayTexts(overlays []UiOverlay, now time.Time, liquid float64) []string {
	texts := make([]string, len(overlays))
	for i, overlay := range overlays {
		texts[i] = uiOverlayText(overlay, now, liquid)
	}
	return texts
}

// uiOverlayText formats the text of one overlay
func uiOverlayText(overlay UiOverlay, now time.Time, liquid float64) string {
	switch overlay.Type {
	case UiOverlayText:
		return overlay.Text
	case UiOverlayTime:
		if overlay.Hour12 {
			return now.Format("3:04 PM")
		}
		return now.Format("15:04")
	case UiOverlayDate:
		switch overlay.DateFormat {
		case UiDateMonthFirst:
			return now.Format("01/02/2006")
		case UiDateIso:
			return now.Format("2006-01-02")
		case UiDateShort:
			return now.Format("02. Jan")
		}
		return now.Format("02.01.2006")
	case UiOverlayValue:
		switch overlay.Sensor {
		case UiSensorLiquid:
			// The coolant temperature only exists for pump / AIO channels
			if !finiteUi(liquid) || liquid <= 0 {
				return ""
			}
			return uiTemperatureText(liquid)
		case UiSensorCpu, UiSensorGpu:
			return uiTemperatureText(uiSensorValue(overlay.Sensor))
		case UiSensorCpuLoad, UiSensorGpuLoad:
			return fmt.Sprintf("%d %%", int(math.Round(clampUi(uiSensorValue(overlay.Sensor), 0, 100))))
		}
	}
	return ""
}

// uiTemperatureText formats a Celsius temperature in the unit selected in the dashboard, e.g. "52°"
func uiTemperatureText(celsius float64) string {
	if !uiIsCelsius() {
		celsius = celsius*9/5 + 32
	}
	return fmt.Sprintf("%d°", int(math.Round(celsius)))
}

// resolveUiImagePath finds the original file of an uploaded image. The path is assembled from entries the
// filesystem reported, the name only selects among them. Several files can share a name with different
// extensions; the loader replaces earlier ones with later ones, so the last match wins.
func resolveUiImagePath(name string) (string, string, bool) {
	if !common.AlphanumericRegex.MatchString(name) {
		return "", "", false
	}
	entries, err := os.ReadDir(images)
	if err != nil {
		return "", "", false
	}

	path, contentType := "", ""
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		file := entry.Name()
		ext := filepath.Ext(file)
		if strings.TrimSuffix(file, ext) != name {
			continue
		}
		if kind, ok := uiImageTypes[strings.ToLower(ext)]; ok {
			path, contentType = filepath.Join(images, file), kind
		}
	}
	return path, contentType, len(path) > 0
}

// UiImageSource returns the original uploaded file of an image and its content type
func UiImageSource(name string) ([]byte, string, error) {
	path, contentType, ok := resolveUiImagePath(name)
	if !ok {
		return nil, "", errors.New("image not found")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	return data, contentType, nil
}

// uiFileStamp identifies a version of a file
func uiFileStamp(info os.FileInfo) string {
	return fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano())
}

// getUiSource returns the loaded original of an image, or nil when it is missing or cannot be read.
// The loaded frames are cached until the file changes.
func getUiSource(name string) *uiSource {
	if !common.AlphanumericRegex.MatchString(name) {
		return nil
	}

	uiSourceMutex.Lock()
	uiSourceCounter++
	source := uiSources[name]
	if source != nil {
		if info, err := os.Stat(source.path); err != nil || uiFileStamp(info) != source.stamp {
			source = nil
		}
	}
	if source == nil {
		path, _, ok := resolveUiImagePath(name)
		if !ok {
			delete(uiSources, name)
			uiSourceMutex.Unlock()
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			delete(uiSources, name)
			uiSourceMutex.Unlock()
			return nil
		}
		source = &uiSource{name: name, path: path, stamp: uiFileStamp(info)}
		uiSources[name] = source

		for len(uiSources) > uiMaxSources {
			oldest := ""
			for key, entry := range uiSources {
				if key != name && (oldest == "" || entry.used < uiSources[oldest].used) {
					oldest = key
				}
			}
			delete(uiSources, oldest)
		}
	}
	source.used = uiSourceCounter
	source.lastUse = time.Now()
	scheduleUiSourceJanitorLocked()
	uiSourceMutex.Unlock()

	// Loading happens outside the lock, concurrent callers wait for the same result
	source.once.Do(func() {
		source.frames, source.err = loadUiSource(source.path)
		if source.err != nil {
			logger.Log(logger.Fields{"error": source.err, "image": source.name}).Warn("Unable to load LCD layout source image")
		}
	})
	if source.err != nil || len(source.frames) == 0 {
		return nil
	}
	return source
}

// scheduleUiSourceJanitorLocked makes sure idle loaded sources are dropped. The caller holds uiSourceMutex.
// It fires when the least recently used source has been idle for uiSourceIdle (not on a fixed period, which could
// keep a source up to twice as long).
func scheduleUiSourceJanitorLocked() {
	if uiSourceJanitor != nil {
		return
	}
	wait := uiSourceIdle
	for _, source := range uiSources {
		if left := uiSourceIdle - time.Since(source.lastUse); left < wait {
			wait = left
		}
	}
	uiSourceJanitor = time.AfterFunc(max(wait, 10*time.Millisecond), func() {
		uiSourceMutex.Lock()
		defer uiSourceMutex.Unlock()
		uiSourceJanitor = nil
		dropped := false
		for name, source := range uiSources {
			if time.Since(source.lastUse) >= uiSourceIdle {
				delete(uiSources, name)
				dropped = true
			}
		}
		if len(uiSources) > 0 {
			scheduleUiSourceJanitorLocked()
		}
		if dropped {
			// a loaded animation is tens of MB: hand the memory back to the system now, not minutes later
			go debug.FreeOSMemory()
		}
	})
}

// uiStat returns the path and file stamp of an image, checked at most every uiStatTtl, so a playing display
// does not touch the file system for every frame
func uiStat(name string) (string, string, bool) {
	if !common.AlphanumericRegex.MatchString(name) {
		return "", "", false
	}
	uiStatMutex.Lock()
	defer uiStatMutex.Unlock()
	if entry, found := uiStats[name]; found && time.Since(entry.checked) < uiStatTtl {
		return entry.path, entry.stamp, entry.ok
	}
	entry := uiStatEntry{checked: time.Now()}
	if path, _, ok := resolveUiImagePath(name); ok {
		if info, err := os.Stat(path); err == nil {
			entry.path, entry.stamp, entry.ok = path, uiFileStamp(info), true
		}
	}
	if len(uiStats) > 64 {
		uiStats = make(map[string]uiStatEntry)
	}
	uiStats[name] = entry
	return entry.path, entry.stamp, entry.ok
}

// normalizeFrame maps any frame index to a valid frame of the source
func (s *uiSource) normalizeFrame(frame int) int {
	n := len(s.frames)
	if n == 0 {
		return 0
	}
	return ((frame % n) + n) % n
}

// uiFitBudget returns the frame size at which all frames fit into uiSourceBudget
func uiFitBudget(width, height, frames int) (int, int) {
	total := float64(width) * float64(height) * 4 * float64(frames)
	if total <= uiSourceBudget {
		return width, height
	}
	factor := math.Sqrt(uiSourceBudget / total)
	return max(1, int(float64(width)*factor)), max(1, int(float64(height)*factor))
}

// loadUiSource reads the original file of an image into frames
func loadUiSource(path string) ([]image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	switch strings.ToLower(filepath.Ext(path)) {
	case ".gif":
		animation, e := gif.DecodeAll(file)
		if e != nil {
			return nil, e
		}
		return composeUiGifFrames(animation)
	case ".jpg", ".jpeg":
		return loadUiStill(jpeg.Decode(file))
	case ".bmp":
		return loadUiStill(bmp.Decode(file))
	case ".webp":
		return loadUiStill(webp.Decode(file))
	}
	return nil, errors.New("unsupported image format")
}

// loadUiStill wraps a loaded still image, scaled down when it exceeds the memory budget
func loadUiStill(img image.Image, err error) ([]image.Image, error) {
	if err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	if bounds.Empty() {
		return nil, errors.New("empty image")
	}
	width, height := uiFitBudget(bounds.Dx(), bounds.Dy(), 1)
	if width != bounds.Dx() || height != bounds.Dy() {
		scaled := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, bounds, draw.Src, nil)
		img = scaled
	}
	return []image.Image{img}, nil
}

// composeUiGifFrames renders every frame of an animation to a full canvas, honouring disposal methods
func composeUiGifFrames(animation *gif.GIF) ([]image.Image, error) {
	count := len(animation.Image)
	if count == 0 {
		return nil, errors.New("gif without frames")
	}

	width, height := animation.Config.Width, animation.Config.Height
	if width <= 0 || height <= 0 {
		union := image.Rectangle{}
		for _, frame := range animation.Image {
			union = union.Union(frame.Bounds())
		}
		width, height = union.Max.X, union.Max.Y
	}
	if width <= 0 || height <= 0 {
		return nil, errors.New("gif without size")
	}

	scaledWidth, scaledHeight := uiFitBudget(width, height, count)
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	var restore *image.RGBA
	frames := make([]image.Image, count)

	for i, patch := range animation.Image {
		disposal := byte(gif.DisposalNone)
		if i < len(animation.Disposal) {
			disposal = animation.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			restore = image.NewRGBA(canvas.Rect)
			copy(restore.Pix, canvas.Pix)
		}
		draw.Draw(canvas, patch.Bounds(), patch, patch.Bounds().Min, draw.Over)

		frame := image.NewRGBA(image.Rect(0, 0, scaledWidth, scaledHeight))
		if scaledWidth == width && scaledHeight == height {
			copy(frame.Pix, canvas.Pix)
		} else {
			draw.ApproxBiLinear.Scale(frame, frame.Bounds(), canvas, canvas.Bounds(), draw.Src, nil)
		}
		frames[i] = frame

		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, patch.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			if restore != nil {
				copy(canvas.Pix, restore.Pix)
			}
		}
	}
	return frames, nil
}

// composeUiBase places one source frame on the display: scaled to cover it, multiplied by the zoom and moved
// by the offset, over the background color. The result is always imgWidth x imgHeight.
func composeUiBase(source *uiSource, layout UiLayout, frame int) *image.RGBA {
	r, g, b, _ := parseUiColor(layout.Background)
	base := image.NewRGBA(image.Rect(0, 0, imgWidth, imgHeight))
	draw.Draw(base, base.Bounds(), &image.Uniform{C: color.RGBA{R: r, G: g, B: b, A: 255}}, image.Point{}, draw.Src)

	frameImage := source.frames[source.normalizeFrame(frame)]
	bounds := frameImage.Bounds()
	cover := math.Max(float64(imgWidth)/float64(bounds.Dx()), float64(imgHeight)/float64(bounds.Dy()))
	scale := cover * layout.Zoom
	width := float64(bounds.Dx()) * scale
	height := float64(bounds.Dy()) * scale
	centerX := float64(imgWidth)/2 + layout.OffsetX*float64(imgWidth)
	centerY := float64(imgHeight)/2 + layout.OffsetY*float64(imgHeight)
	target := image.Rect(
		int(math.Round(centerX-width/2)),
		int(math.Round(centerY-height/2)),
		int(math.Round(centerX+width/2)),
		int(math.Round(centerY+height/2)),
	)
	if target.Empty() {
		return base
	}

	// Same filters as the regular upload: still images get the sharper one, animations the cheaper one
	var scaler draw.Scaler = draw.CatmullRom
	if len(source.frames) > 1 {
		scaler = draw.ApproxBiLinear
	}
	scaler.Scale(base, target, frameImage, bounds, draw.Over, nil)
	return base
}

// uiBaseFrames returns the number of frames of an image layout, from the base cache when it is complete enough
// to know it, otherwise from the loaded source. 0 means the image is missing or broken.
func uiBaseFrames(key, name string) int {
	uiBaseMutex.Lock()
	cache := uiBases[key]
	uiBaseMutex.Unlock()
	if cache != nil {
		return len(cache.frames)
	}
	if source := getUiSource(name); source != nil {
		return len(source.frames)
	}
	return 0
}

// getUiBase returns a base frame (zoom, offset and background over the source) as JPEG for the layout entry of
// an image. Built on first use from the loaded source, kept as JPEG within uiBaseBudget. key is entry.base plus
// the file stamp of the source.
func getUiBase(key, name string, entry uiLayoutEntry, frame int) ([]byte, error) {
	uiBaseMutex.Lock()
	uiBaseCounter++
	cache := uiBases[key]
	if cache != nil {
		cache.used = uiBaseCounter
		if frame < len(cache.frames) && cache.frames[frame] != nil {
			data := cache.frames[frame]
			uiBaseMutex.Unlock()
			return data, nil
		}
	}
	uiBaseMutex.Unlock()

	source := getUiSource(name)
	if source == nil {
		return nil, errors.New("image not found")
	}
	frame = source.normalizeFrame(frame)
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, composeUiBase(source, entry.layout, frame), &jpeg.Options{Quality: uiBaseQuality}); err != nil {
		return nil, err
	}
	data := buffer.Bytes()

	uiBaseMutex.Lock()
	defer uiBaseMutex.Unlock()
	cache = uiBases[key]
	if cache == nil || len(cache.frames) != len(source.frames) {
		if cache != nil {
			uiBaseCachedFrames -= cache.cached
			uiBaseBytes -= cache.bytes
		}
		cache = &uiBaseEntry{frames: make([][]byte, len(source.frames))}
		uiBases[key] = cache
		for len(uiBases) > uiMaxBases && evictUiBase(key) {
		}
	}
	cache.used = uiBaseCounter
	if cache.frames[frame] != nil {
		return cache.frames[frame], nil
	}
	// Make room by dropping other layouts, a long animation must not starve a newly edited one
	for uiBaseBytes+len(data) > uiBaseBudget && evictUiBase(key) {
	}
	if uiBaseBytes+len(data) <= uiBaseBudget {
		cache.frames[frame] = data
		cache.cached++
		cache.bytes += len(data)
		uiBaseCachedFrames++
		uiBaseBytes += len(data)
	}
	return data, nil
}

// evictUiBase drops the least recently used base cache except keep. The caller holds uiBaseMutex.
func evictUiBase(keep string) bool {
	oldest := ""
	for key, entry := range uiBases {
		if key != keep && (oldest == "" || entry.used < uiBases[oldest].used) {
			oldest = key
		}
	}
	if oldest == "" {
		return false
	}
	uiBaseCachedFrames -= uiBases[oldest].cached
	uiBaseBytes -= uiBases[oldest].bytes
	delete(uiBases, oldest)
	return true
}

// uiCanvasPool reuses the 480x480 canvases of finishUiFrame, a changed value then does not allocate a new
// canvas for every frame of an animation
var uiCanvasPool = sync.Pool{New: func() any { return image.NewRGBA(image.Rect(0, 0, imgWidth, imgHeight)) }}

// finishUiFrame draws the overlays over a base frame (JPEG) and encodes the result as the display gets it
func finishUiFrame(base []byte, overlays []UiOverlay, texts []string) ([]byte, error) {
	img, err := jpeg.Decode(bytes.NewReader(base))
	if err != nil {
		return nil, err
	}
	canvas := uiCanvasPool.Get().(*image.RGBA)
	defer uiCanvasPool.Put(canvas)
	if canvas.Rect != img.Bounds() {
		canvas = image.NewRGBA(img.Bounds())
	}
	draw.Draw(canvas, canvas.Rect, img, img.Bounds().Min, draw.Src)
	return renderUiFrame(canvas, overlays, texts, true)
}

var (
	errUiRenderSuperseded = errors.New("render replaced by a newer one")
	errUiFramesTooLarge   = errors.New("the finished frames of the layout do not fit into the frame budget, showing the plain image")
)

// getUiRenderState returns the finished frame cache of a device channel
func getUiRenderState(key string) *uiRenderState {
	uiStateMutex.Lock()
	defer uiStateMutex.Unlock()
	state := uiStates[key]
	if state == nil {
		state = &uiRenderState{}
		state.usedAt.Store(time.Now().UnixNano())
		uiStates[key] = state
		scheduleUiStateJanitorLocked()
	}
	return state
}

// lockUiRenderState returns the locked state of a channel, never one that was dropped meanwhile
func lockUiRenderState(key string) *uiRenderState {
	for {
		state := getUiRenderState(key)
		state.mutex.Lock()
		if !state.dropped {
			return state
		}
		state.mutex.Unlock()
	}
}

// discard frees the frames, a worker that is still running throws its result away
func (s *uiRenderState) discard() {
	s.mutex.Lock()
	s.dropped, s.frames, s.job = true, nil, uiRenderJob{}
	s.mutex.Unlock()
}

// dropUiRenderState forgets the cached frames of a device channel
func dropUiRenderState(key string) {
	uiStateMutex.Lock()
	state := uiStates[key]
	delete(uiStates, key)
	uiStateMutex.Unlock()
	if state != nil {
		state.discard()
	}
}

// ForgetUiDevice frees everything the layouts render for a device. The drivers call it when a device stops; the
// saved layouts stay.
func ForgetUiDevice(serial string) {
	prefix := serial + ":"
	uiStateMutex.Lock()
	var gone []*uiRenderState
	for key, state := range uiStates {
		// serials may contain colons, so only "<serial>:<channel>" belongs to this device
		if channel, ok := strings.CutPrefix(key, prefix); ok && isUiDigits(channel) {
			gone = append(gone, state)
			delete(uiStates, key)
		}
	}
	uiStateMutex.Unlock()
	for _, state := range gone {
		state.discard()
	}
}

// isUiDigits reports whether the text is a non-empty number without sign
func isUiDigits(text string) bool {
	if len(text) == 0 {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// scheduleUiStateJanitorLocked makes sure the frames of channels that nobody plays any more are freed (a device that
// left the image mode never calls ApplyUiLayout again). The caller holds uiStateMutex.
func scheduleUiStateJanitorLocked() {
	if uiStateJanitor != nil {
		return
	}
	uiStateJanitor = time.AfterFunc(uiStateIdle, func() {
		uiStateMutex.Lock()
		uiStateJanitor = nil
		var idle []*uiRenderState
		for key, state := range uiStates {
			if time.Since(time.Unix(0, state.usedAt.Load())) >= uiStateIdle {
				idle = append(idle, state)
				delete(uiStates, key)
			}
		}
		if len(uiStates) > 0 {
			scheduleUiStateJanitorLocked()
		}
		uiStateMutex.Unlock()
		for _, state := range idle {
			state.discard()
		}
		if len(idle) > 0 {
			go debug.FreeOSMemory()
		}
	})
}

// start begins a new job. The caller holds the state's mutex. The frames that are played stay until the job is done.
func (s *uiRenderState) start(job uiRenderJob, signature string, now time.Time) {
	s.signature, s.texts, s.textsAt = signature, job.texts, now
	s.job = job
	s.generation++
	s.failed, s.tooLarge = false, false
	if !s.rendering {
		s.rendering = true
		uiWorkers.Add(1)
		go s.run()
	}
}

// superseded reports whether the job of a generation was replaced or the state forgotten
func (s *uiRenderState) superseded(generation uint64) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.dropped || s.generation != generation
}

// run is the worker: it renders jobs until the last one that was started is done
func (s *uiRenderState) run() {
	defer uiWorkers.Add(-1)
	for {
		s.mutex.Lock()
		if s.dropped || s.finished == s.generation {
			s.rendering = false
			s.mutex.Unlock()
			return
		}
		job, generation := s.job, s.generation
		s.mutex.Unlock()

		frames, err := s.render(job, generation)

		s.mutex.Lock()
		switch {
		case s.dropped || s.generation != generation:
			// replaced while rendering, the next round takes the newer job
		case err != nil:
			s.finished, s.frames = generation, nil
			s.tooLarge = errors.Is(err, errUiFramesTooLarge)
			s.failed, s.failedAt = !s.tooLarge, time.Now()
			// Report a persistent problem once, a failed layout is tried again every uiRenderRetry
			if s.lastError != err.Error() {
				s.lastError = err.Error()
				logger.Log(logger.Fields{"error": err, "image": job.image}).Warn("Unable to render LCD layout")
			}
		default:
			s.finished, s.frames = generation, frames
			s.tooLarge, s.lastError = false, ""
		}
		s.mutex.Unlock()
	}
}

// render makes all finished frames of a job. It stops early with errUiRenderSuperseded when the job was replaced.
func (s *uiRenderState) render(job uiRenderJob, generation uint64) (frames [][]byte, err error) {
	// A broken image must not take the whole process down from a goroutine nobody waits for
	defer func() {
		if r := recover(); r != nil {
			frames, err = nil, fmt.Errorf("panic while rendering: %v", r)
		}
	}()

	uiRenderMutex.Lock()
	defer uiRenderMutex.Unlock()
	if s.superseded(generation) { // replaced while waiting for its turn: no need to load anything
		return nil, errUiRenderSuperseded
	}

	baseKey := job.entry.base + "|" + job.stamp
	count := uiBaseFrames(baseKey, job.image)
	if count == 0 {
		return nil, errors.New("image not found")
	}
	frames = make([][]byte, count)
	total := 0
	for i := range frames {
		if s.superseded(generation) {
			return nil, errUiRenderSuperseded
		}
		base, e := getUiBase(baseKey, job.image, job.entry, i)
		if e != nil {
			return nil, e
		}
		data, e := finishUiFrame(base, job.entry.layout.Overlays, job.texts)
		if e != nil {
			return nil, e
		}
		if total += len(data); total > uiStateBudget {
			return nil, errUiFramesTooLarge
		}
		frames[i] = data
	}
	return frames, nil
}

// loadUiFont reads the font used for overlays. The caller holds uiFontMutex.
func loadUiFont() error {
	if uiFontLoaded {
		return uiFontError
	}
	uiFontLoaded = true

	data, err := os.ReadFile(fontLocation)
	if err != nil {
		uiFontError = err
		return err
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		uiFontError = err
		return err
	}
	uiFontData, uiFontParsed = data, parsed
	return nil
}

// UiFontData returns the font file used to draw overlay text and its content type
func UiFontData() ([]byte, string, error) {
	uiFontMutex.Lock()
	defer uiFontMutex.Unlock()
	if err := loadUiFont(); err != nil {
		return nil, "", err
	}
	if bytes.HasPrefix(uiFontData, []byte("OTTO")) {
		return uiFontData, "font/otf", nil
	}
	return uiFontData, "font/ttf", nil
}

// uiFace returns the font face of a size. The caller holds uiFontMutex.
func uiFace(size float64) (font.Face, error) {
	if face, ok := uiFaces[size]; ok {
		return face, nil
	}
	if err := loadUiFont(); err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(uiFontParsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	if len(uiFaces) >= uiMaxFaces {
		for key, old := range uiFaces {
			_ = old.Close()
			delete(uiFaces, key)
		}
	}
	uiFaces[size] = face
	return face, nil
}

// drawUiOverlays draws the texts onto the image, each one centred on its position by its ink bounds
func drawUiOverlays(target *image.RGBA, overlays []UiOverlay, texts []string) error {
	uiFontMutex.Lock()
	defer uiFontMutex.Unlock()

	for i, overlay := range overlays {
		if len(texts[i]) == 0 {
			continue
		}
		face, err := uiFace(overlay.Size)
		if err != nil {
			return err
		}
		r, g, b, _ := parseUiColor(overlay.Color)
		drawer := &font.Drawer{
			Dst:  target,
			Src:  image.NewUniform(color.RGBA{R: r, G: g, B: b, A: 255}),
			Face: face,
		}
		bounds, _ := drawer.BoundString(texts[i])
		centerX := fixed.Int26_6(math.Round(overlay.X * float64(imgWidth) * 64))
		centerY := fixed.Int26_6(math.Round(overlay.Y * float64(imgHeight) * 64))
		drawer.Dot = fixed.Point26_6{
			X: centerX - (bounds.Min.X+bounds.Max.X)/2,
			Y: centerY - (bounds.Min.Y+bounds.Max.Y)/2,
		}
		drawer.DrawString(texts[i])
	}
	return nil
}

// renderUiFrame draws the overlays over a base frame and encodes the result. A shared base frame is copied
// first; owned says the caller does not use base afterwards.
func renderUiFrame(base *image.RGBA, overlays []UiOverlay, texts []string, owned bool) ([]byte, error) {
	target := base
	if !owned {
		target = image.NewRGBA(base.Rect)
		copy(target.Pix, base.Pix)
	}
	if err := drawUiOverlays(target, overlays, texts); err != nil {
		return nil, err
	}

	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, target, nil); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
