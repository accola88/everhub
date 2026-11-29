package server

// Package: server
// LCD endpoints of the modern WebUI: image layouts (zoom, pan and live overlays for the Image / GIF mode)
// and live previews of every LCD mode. Previews are rendered by the same generators the devices use, so
// they match the display. Nothing here writes to a device.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/devices/lcd"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/server/requests"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"sync"
	"time"
)

const (
	uiLcdMaxBody = 64 * 1024
	// uiLcdPlaceholderLiquid is shown by the layout preview when no coolant temperature is known
	uiLcdPlaceholderLiquid = 32.0
	// uiLcdImageDelayFallback is the pause the lsh image loop makes after a frame without a delay
	uiLcdImageDelayFallback = 10
	// uiLcdAnimationTtl is how long generated animation frames are reused, uiLcdAnimationEntries how many
	// variations (sensor values, draft) are kept
	uiLcdAnimationTtl     = 2 * time.Second
	uiLcdAnimationEntries = 4
)

type uiLcdImageInfo struct {
	Name   string `json:"name"`
	Frames int    `json:"frames"`
	Delays []int  `json:"delays"` // milliseconds to show each frame, frames without a delay get the device pause
}

// uiLcdModeInfo describes the frames a mode preview can return
type uiLcdModeInfo struct {
	Frames int   `json:"frames"`
	Delays []int `json:"delays"`
}

// uiLcdModeRequest is the body of POST /api/ui/lcd/modepreview
type uiLcdModeRequest struct {
	Serial    string          `json:"serial"`
	ChannelId int             `json:"channelId"`
	Mode      int             `json:"mode"`
	Frame     int             `json:"frame"`
	Image     string          `json:"image"`
	Profile   json.RawMessage `json:"profile"` // draft in the shape of the PUT /api/lcd/modes payload
}

// uiLcdModeQuery holds what a mode preview needs, whether it came from a GET or a POST
type uiLcdModeQuery struct {
	serial  string
	channel int
	frame   int
	mode    uint8
	image   string
	draft   *uiLcdDraft
}

// uiLcdDraft is a custom mode profile that is not saved. Only the profile of the requested mode is set.
type uiLcdDraft struct {
	arc       *lcd.Arc
	doubleArc *lcd.DoubleArc
	dots      *lcd.Dots
	fill      *lcd.Fill
	animation *lcd.Animation
}

// uiLcdAnimation caches the frames of the animation mode that were drawn for one profile and sensor readings
type uiLcdAnimation struct {
	mutex   sync.Mutex
	preview *lcd.AnimationPreview
	values  []float32
	frames  map[int][]byte
	created time.Time
	used    time.Time // last request that got these frames; guarded by uiLcdAnimationMutex
}

type uiLcdLayoutRequest struct {
	Serial    string          `json:"serial"`
	ChannelId int             `json:"channelId"`
	Layout    json.RawMessage `json:"layout"`
}

type uiLcdPreviewRequest struct {
	Layout    lcd.UiLayout `json:"layout"`
	Frame     int          `json:"frame"`
	Serial    string       `json:"serial"`
	ChannelId int          `json:"channelId"`
	Liquid    *float64     `json:"liquid"`
}

// uiLcdHostSensors reads the host sensors of the LCD modes
type uiLcdHostSensors struct {
	cpuTemp func() float32
	gpuTemp func() float32
	cpuLoad func() int
	gpuLoad func() int
}

// uiLcdDeviceInfo holds what a device channel reports for the LCD modes
type uiLcdDeviceInfo struct {
	liquid float32 // coolant temperature in Celsius, 0 when unavailable
	pump   float32 // pump speed in RPM, 0 when unavailable
	image  string  // image selected for the channel
}

var (
	// uiLcdHost and uiLcdDeviceLookup are variables so tests and development tools can replace them. The readings
	// come from the one second cache of the layout overlays: a preview is requested for every frame of an animation,
	// and an uncached read starts a process (GPU) or moves the counters of the CPU load that the displays and the
	// dashboard use too.
	uiLcdHost = uiLcdHostSensors{
		cpuTemp: func() float32 { return float32(lcd.UiHostSensor(lcd.UiSensorCpu)) },
		gpuTemp: func() float32 { return float32(lcd.UiHostSensor(lcd.UiSensorGpu)) },
		cpuLoad: func() int { return uiLcdPercent(lcd.UiHostSensor(lcd.UiSensorCpuLoad)) },
		gpuLoad: func() int { return uiLcdPercent(lcd.UiHostSensor(lcd.UiSensorGpuLoad)) },
	}
	uiLcdDeviceLookup = lookupUiLcdDevice

	uiLcdAnimationMutex sync.Mutex
	uiLcdAnimations     = make(map[string]*uiLcdAnimation)
	// uiLcdAnimationJanitor drops the entries nobody asks for any more; it exists only while there are entries
	uiLcdAnimationJanitor *time.Timer
	// uiLcdAnimationIdle is how long an entry is kept after the last request for it (tests lower it). Entries are
	// also dropped when they expire and a request comes in, but when the previews stop nothing comes in.
	uiLcdAnimationIdle = 60 * time.Second

	// uiLcdModes lists the LCD mode ids a preview can render
	uiLcdModes = map[uint8]bool{
		lcd.DisplayLiquid: true, lcd.DisplayPump: true, lcd.DisplayCPU: true, lcd.DisplayGPU: true,
		lcd.DisplayAllInOne: true, lcd.DisplayLiquidCPU: true, lcd.DisplayCpuGpuTemp: true,
		lcd.DisplayCpuGpuLoad: true, lcd.DisplayCpuGpuLoadTemp: true, lcd.DisplayTime: true,
		lcd.DisplayImage: true, lcd.DisplayArc: true, lcd.DisplayDoubleArc: true,
		lcd.DisplayAnimation: true, lcd.DisplayDots: true, lcd.DisplayFill: true,
	}
)

// setModernUiLcdRoutes registers the LCD endpoints of the modern UI
func setModernUiLcdRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/ui/lcd/images", http.MethodGet, getUiLcdImages)
	handleFunc(r, "/api/ui/lcd/image", http.MethodGet, getUiLcdImage)
	handleFunc(r, "/api/ui/lcd/source", http.MethodGet, getUiLcdSource)
	handleFunc(r, "/api/ui/lcd/font", http.MethodGet, getUiLcdFont)
	handleFunc(r, "/api/ui/lcd/devices", http.MethodGet, getUiLcdDevices)
	handleFunc(r, "/api/ui/lcd/preview", http.MethodPost, postUiLcdPreview)
	handleFunc(r, "/api/ui/lcd/modeinfo", http.MethodGet, getUiLcdModeInfo)
	handleFunc(r, "/api/ui/lcd/profiles", http.MethodGet, getUiLcdProfiles)
	handleFunc(r, "/api/ui/lcd/image/delete", http.MethodDelete, deleteUiLcdImage)

	// Layouts are read and written on the same path, mode previews are requested saved (GET) or as a draft (POST)
	r.HandleFunc("/api/ui/lcd/modepreview", func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getUiLcdModePreview(w, req)
		case http.MethodPost:
			postUiLcdModePreview(w, req)
		default:
			http.Error(w, language.GetValue("txtMethodNotAllowed"), http.StatusMethodNotAllowed)
		}
	})

	r.HandleFunc("/api/ui/lcd/layout", func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getUiLcdLayout(w, req)
		case http.MethodPost:
			setUiLcdLayout(w, req)
		default:
			http.Error(w, language.GetValue("txtMethodNotAllowed"), http.StatusMethodNotAllowed)
		}
	})
}

// uiLcdFail answers a JSON request that could not be processed
func uiLcdFail(w http.ResponseWriter, detail string) {
	message := language.GetValue("txtUnableToValidateRequest")
	if len(message) == 0 {
		message = "Unable to validate request"
	}
	if len(detail) > 0 {
		message += ": " + detail
	}
	resp := &Response{Code: http.StatusOK, Status: 0, Message: message}
	resp.Send(w)
}

// uiLcdSendData answers a request with binary data
func uiLcdSendData(w http.ResponseWriter, contentType string, data []byte) {
	for header := range headers {
		w.Header().Set(headers[header].Key, headers[header].Value)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		logger.Log(logger.Fields{"error": err}).Warn("Unable to send LCD data")
	}
}

// uiLcdBadRequest answers a binary request that could not be processed
func uiLcdBadRequest(w http.ResponseWriter, detail string) {
	http.Error(w, detail, http.StatusBadRequest)
}

// uiLcdQueryName reads and validates an image name
func uiLcdQueryName(r *http.Request, key string) (string, bool) {
	name := r.URL.Query().Get(key)
	return name, common.AlphanumericRegex.MatchString(name)
}

// uiLcdQueryInt reads an integer, a missing value is the fallback
func uiLcdQueryInt(r *http.Request, key string, fallback int) (int, bool) {
	value := r.URL.Query().Get(key)
	if len(value) == 0 {
		return fallback, true
	}
	number, err := strconv.Atoi(value)
	return number, err == nil
}

// getUiLcdImages lists the uploaded images (GET /api/ui/lcd/images)
func getUiLcdImages(w http.ResponseWriter, _ *http.Request) {
	list := lcd.GetLcdImages()
	out := make([]uiLcdImageInfo, 0, len(list))
	for _, image := range list {
		out = append(out, uiLcdImageInfo{Name: image.Name, Frames: image.Frames, Delays: uiLcdImageDelays(image.Buffer)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	resp := &Response{Code: http.StatusOK, Status: 1, Data: out}
	resp.Send(w)
}

// getUiLcdImage returns one frame of an image as the device loaded it, stretched to the display
// (GET /api/ui/lcd/image?name=&frame=)
func getUiLcdImage(w http.ResponseWriter, r *http.Request) {
	name, ok := uiLcdQueryName(r, "name")
	frame, frameOk := uiLcdQueryInt(r, "frame", 0)
	if !ok || !frameOk {
		uiLcdBadRequest(w, "invalid request")
		return
	}

	image := lcd.GetLcdImage(name)
	if image == nil || frame < 0 || frame >= len(image.Buffer) {
		http.NotFound(w, r)
		return
	}
	uiLcdSendData(w, "image/jpeg", image.Buffer[frame].Buffer)
}

// getUiLcdSource returns the original uploaded file, so the browser can zoom and pan without the stretch to the
// display (GET /api/ui/lcd/source?name=)
func getUiLcdSource(w http.ResponseWriter, r *http.Request) {
	name, ok := uiLcdQueryName(r, "name")
	if !ok {
		uiLcdBadRequest(w, "invalid request")
		return
	}
	data, contentType, err := lcd.UiImageSource(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	uiLcdSendData(w, contentType, data)
}

// getUiLcdFont returns the font the display uses for text (GET /api/ui/lcd/font)
func getUiLcdFont(w http.ResponseWriter, r *http.Request) {
	data, contentType, err := lcd.UiFontData()
	if err != nil {
		logger.Log(logger.Fields{"error": err}).Warn("Unable to read LCD font")
		http.NotFound(w, r)
		return
	}
	uiLcdSendData(w, contentType, data)
}

// uiLcdModule is one LCD module the backend knows (the list the classic hub page offers for XD5 pumps)
type uiLcdModule struct {
	Serial  string `json:"serial"`
	Product string `json:"product"`
	AIO     bool   `json:"aio"`
}

// uiLcdModules lists the LCD modules without their HID handles; a variable so tests can replace it
var uiLcdModules = func() []uiLcdModule {
	list := lcd.GetLcdDevices()
	out := make([]uiLcdModule, 0, len(list))
	for _, m := range list {
		out = append(out, uiLcdModule{Serial: m.Serial, Product: m.Product, AIO: m.AIO})
	}
	return out
}

// getUiLcdDevices returns the LCD modules the backend found (GET /api/ui/lcd/devices); the LCD page of a LINK hub
// offers the non-AIO ones as the display of an XD5 pump (POST /api/lcd/device)
func getUiLcdDevices(w http.ResponseWriter, _ *http.Request) {
	resp := &Response{Code: http.StatusOK, Status: 1, Data: uiLcdModules()}
	resp.Send(w)
}

// getUiLcdLayout returns the saved layout of a device channel, or null (GET /api/ui/lcd/layout?serial=&channel=)
func getUiLcdLayout(w http.ResponseWriter, r *http.Request) {
	serial := r.URL.Query().Get("serial")
	channel, ok := uiLcdQueryInt(r, "channel", 0)
	if !ok || !lcd.ValidUiTarget(serial, channel) {
		uiLcdFail(w, "invalid serial or channel")
		return
	}

	var data interface{} = json.RawMessage("null")
	if layout, found := lcd.GetUiLayout(serial, channel); found {
		data = layout
	}
	resp := &Response{Code: http.StatusOK, Status: 1, Data: data}
	resp.Send(w)
}

// setUiLcdLayout saves or deletes the layout of a device channel
// (POST /api/ui/lcd/layout {serial, channelId, layout | null}). The saved layout is returned with its values
// clamped into the supported ranges.
func setUiLcdLayout(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiLcdMaxBody))
	req := &uiLcdLayoutRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil || len(req.Layout) == 0 || !lcd.ValidUiTarget(req.Serial, req.ChannelId) {
		uiLcdFail(w, "invalid request")
		return
	}

	// A null layout removes the saved one
	if string(req.Layout) == "null" {
		if err = lcd.DeleteUiLayout(req.Serial, req.ChannelId); err != nil {
			uiLcdFail(w, err.Error())
			return
		}
		resp := &Response{Code: http.StatusOK, Status: 1, Data: json.RawMessage("null")}
		resp.Send(w)
		return
	}

	layout := lcd.UiLayout{}
	if err = json.Unmarshal(req.Layout, &layout); err != nil {
		uiLcdFail(w, "invalid layout")
		return
	}
	if lcd.GetLcdImage(layout.Image) == nil {
		uiLcdFail(w, "image does not exist")
		return
	}
	saved, err := lcd.SetUiLayout(req.Serial, req.ChannelId, layout)
	if err != nil {
		uiLcdFail(w, err.Error())
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1, Data: saved}
	resp.Send(w)
}

// postUiLcdPreview renders a layout that is not saved (POST /api/ui/lcd/preview {layout, frame}). The optional
// serial and channelId select the device the coolant temperature is read from, liquid overrides it. Without
// any of them a placeholder temperature is used so liquid overlays can be positioned.
func postUiLcdPreview(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiLcdMaxBody))
	req := &uiLcdPreviewRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil || req.Frame < 0 || (len(req.Serial) > 0 && !lcd.ValidUiTarget(req.Serial, req.ChannelId)) {
		uiLcdBadRequest(w, "invalid request")
		return
	}
	if lcd.GetLcdImage(req.Layout.Image) == nil {
		http.Error(w, "image does not exist", http.StatusNotFound)
		return
	}

	liquid := uiLcdPlaceholderLiquid
	if req.Liquid != nil {
		liquid = *req.Liquid
	} else if info := uiLcdDeviceLookup(req.Serial, req.ChannelId); info.liquid > 0 {
		liquid = float64(info.liquid)
	}

	data, err := lcd.RenderUiPreview(req.Layout, req.Frame, liquid)
	if err != nil {
		uiLcdBadRequest(w, err.Error())
		return
	}
	uiLcdSendData(w, "image/jpeg", data)
}

// getUiLcdProfiles returns the profiles of the custom LCD modes, keyed by mode id (GET /api/ui/lcd/profiles).
// They are saved with the existing PUT /api/lcd/modes endpoint.
func getUiLcdProfiles(w http.ResponseWriter, _ *http.Request) {
	if err := lcd.EnsurePreviewAssets(); err != nil {
		logger.Log(logger.Fields{"error": err}).Warn("Unable to load LCD assets")
	}
	resp := &Response{Code: http.StatusOK, Status: 1, Data: lcd.GetCustomLcdProfiles()}
	resp.Send(w)
}

// uiLcdImageDelays returns the milliseconds each frame of an image is shown. A frame without a delay gets the
// pause of the lsh image loop, 10 ms. The cc, xc7 and nautilus loops pause 100 ms there.
func uiLcdImageDelays(frames []lcd.Frames) []int {
	delays := make([]int, len(frames))
	for i, frame := range frames {
		delays[i] = int(math.Round(frame.Delay))
		if delays[i] <= 0 {
			delays[i] = uiLcdImageDelayFallback
		}
	}
	return delays
}

// uiLcdWrapFrame maps any frame number to a valid index
func uiLcdWrapFrame(frame, count int) int {
	if count <= 0 {
		return 0
	}
	return ((frame % count) + count) % count
}

// uiLcdFrameHeaders tells the client how many frames the mode has and how long the returned one is shown
func uiLcdFrameHeaders(w http.ResponseWriter, frames, delay int) {
	w.Header().Set("X-Lcd-Frames", strconv.Itoa(frames))
	w.Header().Set("X-Lcd-Delay-Ms", strconv.Itoa(delay))
}

// newUiLcdModeQuery validates what a mode preview is asked for
func newUiLcdModeQuery(serial string, channel, mode, frame int, image string) (*uiLcdModeQuery, error) {
	if mode < 0 || mode > 255 || !uiLcdModes[uint8(mode)] {
		return nil, errors.New("invalid mode")
	}
	if len(serial) > 0 && !lcd.ValidUiTarget(serial, channel) {
		return nil, errors.New("invalid serial or channel")
	}
	if len(image) > 0 && !common.AlphanumericRegex.MatchString(image) {
		return nil, errors.New("invalid image")
	}
	return &uiLcdModeQuery{serial: serial, channel: channel, frame: frame, mode: uint8(mode), image: image}, nil
}

// getUiLcdModePreview renders what a device shows in an LCD mode with the saved profiles, using the same
// generators and sensors as the device (GET /api/ui/lcd/modepreview?serial=&channel=&mode=&frame=&image=).
// Serial and channel are optional, they select the device the coolant temperature and pump speed are read from;
// without them both are 0. The image and animation modes have frames, frame selects one and wraps around. The
// X-Lcd-Frames and X-Lcd-Delay-Ms headers carry the number of frames and the delay of the returned one. The image
// mode returns the saved layout, or the plain image.
func getUiLcdModePreview(w http.ResponseWriter, r *http.Request) {
	channel, channelOk := uiLcdQueryInt(r, "channel", 0)
	mode, modeOk := uiLcdQueryInt(r, "mode", -1)
	frame, frameOk := uiLcdQueryInt(r, "frame", 0)
	if !channelOk || !modeOk || !frameOk {
		uiLcdBadRequest(w, "invalid request")
		return
	}
	query, err := newUiLcdModeQuery(r.URL.Query().Get("serial"), channel, mode, frame, r.URL.Query().Get("image"))
	if err != nil {
		uiLcdBadRequest(w, err.Error())
		return
	}
	serveUiLcdModePreview(w, r, query)
}

// postUiLcdModePreview renders an LCD mode with a draft profile that is not saved
// (POST /api/ui/lcd/modepreview {serial, channelId, mode, frame, image, profile}). The profile has the shape of the
// PUT /api/lcd/modes payload and is checked with the same rules. The stored profile is not read for the draft, not
// changed and nothing is written, so devices keep showing the saved one. Without a profile it is the same as GET.
// The response is the same as the one of GET.
func postUiLcdModePreview(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiLcdMaxBody))
	req := &uiLcdModeRequest{Mode: -1}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil {
		uiLcdBadRequest(w, "invalid request")
		return
	}
	query, err := newUiLcdModeQuery(req.Serial, req.ChannelId, req.Mode, req.Frame, req.Image)
	if err != nil {
		uiLcdBadRequest(w, err.Error())
		return
	}

	if len(req.Profile) > 0 && string(req.Profile) != "null" {
		payload := &requests.Payload{}
		if err = json.Unmarshal(req.Profile, payload); err != nil {
			uiLcdBadRequest(w, "invalid profile")
			return
		}
		if query.draft, err = newUiLcdDraft(query.mode, payload); err != nil {
			uiLcdBadRequest(w, err.Error())
			return
		}
	}
	serveUiLcdModePreview(w, r, query)
}

// serveUiLcdModePreview renders a mode and sends it
func serveUiLcdModePreview(w http.ResponseWriter, r *http.Request, query *uiLcdModeQuery) {
	if err := lcd.EnsurePreviewAssets(); err != nil {
		logger.Log(logger.Fields{"error": err}).Warn("Unable to load LCD assets")
		http.Error(w, "LCD assets are not available", http.StatusServiceUnavailable)
		return
	}

	info := uiLcdDeviceLookup(query.serial, query.channel)
	var data []byte
	frames, delay := 1, 0
	switch query.mode {
	case lcd.DisplayImage:
		data, frames, delay = uiLcdImagePreview(query, info)
	case lcd.DisplayAnimation:
		var err error
		if data, frames, delay, err = uiLcdAnimationPreview(query, info); err != nil {
			// A draft that names an unusable background is a bad request, a saved one is just not there
			status := http.StatusNotFound
			if query.draft != nil {
				status = http.StatusBadRequest
			}
			http.Error(w, err.Error(), status)
			return
		}
	default:
		data = renderUiLcdMode(query.mode, uiLcdHost, info.liquid, info.pump, query.draft)
	}
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	uiLcdFrameHeaders(w, frames, delay)
	uiLcdSendData(w, "image/jpeg", data)
}

// getUiLcdModeInfo returns how many frames a mode has and how long each is shown, for the saved profiles
// (GET /api/ui/lcd/modeinfo?mode=&serial=&channel=&image=). Modes other than the image and animation mode have one frame.
func getUiLcdModeInfo(w http.ResponseWriter, r *http.Request) {
	channel, channelOk := uiLcdQueryInt(r, "channel", 0)
	mode, modeOk := uiLcdQueryInt(r, "mode", -1)
	if !channelOk || !modeOk {
		uiLcdFail(w, "invalid request")
		return
	}
	query, err := newUiLcdModeQuery(r.URL.Query().Get("serial"), channel, mode, 0, r.URL.Query().Get("image"))
	if err != nil {
		uiLcdFail(w, err.Error())
		return
	}

	info := uiLcdModeInfo{Frames: 1, Delays: []int{0}}
	switch query.mode {
	case lcd.DisplayImage:
		if image := uiLcdPickImage(query, uiLcdDeviceLookup(query.serial, query.channel)); image != nil {
			info = uiLcdModeInfo{Frames: len(image.Buffer), Delays: uiLcdImageDelays(image.Buffer)}
		}
	case lcd.DisplayAnimation:
		if err = lcd.EnsurePreviewAssets(); err != nil {
			uiLcdFail(w, "LCD assets are not available")
			return
		}
		preview, e := lcd.NewAnimationPreview(*lcd.GetAnimation())
		if e != nil {
			uiLcdFail(w, e.Error())
			return
		}
		info = uiLcdModeInfo{Frames: preview.Frames(), Delays: uiLcdRoundDelays(preview.Delays())}
	}
	resp := &Response{Code: http.StatusOK, Status: 1, Data: info}
	resp.Send(w)
}

// uiLcdRoundDelays converts delays to whole milliseconds
func uiLcdRoundDelays(delays []float64) []int {
	out := make([]int, len(delays))
	for i, delay := range delays {
		out[i] = int(math.Round(delay))
	}
	return out
}

// uiLcdPickImage returns the image an image mode preview shows: the requested one, else the one selected for the
// device channel, else the first uploaded one
func uiLcdPickImage(query *uiLcdModeQuery, info uiLcdDeviceInfo) *lcd.ImageData {
	name := query.image
	if len(name) == 0 {
		name = info.image
	}
	if image := lcd.GetLcdImage(name); image != nil && len(image.Buffer) > 0 {
		return image
	}
	list := lcd.GetLcdImages()
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	if image := lcd.GetLcdImage(list[0].Name); image != nil && len(image.Buffer) > 0 {
		return image
	}
	return nil
}

// uiLcdImagePreview returns one frame of an image as the display shows it: with the saved layout of the device
// channel when there is one for this image. The layout is rendered here with the same pipeline as the display (the
// bytes are the same), but not through the render state of the device: the device loop and the page would otherwise
// share one cache with different overlay texts (another liquid temperature, for example) and clear it for each other.
func uiLcdImagePreview(query *uiLcdModeQuery, info uiLcdDeviceInfo) ([]byte, int, int) {
	image := uiLcdPickImage(query, info)
	if image == nil {
		return nil, 1, 0
	}
	index := uiLcdWrapFrame(query.frame, len(image.Buffer))
	data := image.Buffer[index].Buffer
	if layout, found := lcd.GetUiLayout(query.serial, query.channel); found && layout.Image == image.Name {
		if rendered, err := lcd.RenderUiPreview(layout, index, float64(info.liquid)); err == nil {
			data = rendered
		}
	}
	return data, len(image.Buffer), uiLcdImageDelays(image.Buffer)[index]
}

// uiLcdPercent converts a load reading to a whole percent, anything that is not a number is 0
func uiLcdPercent(value float64) int {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return int(math.Round(math.Min(math.Max(value, 0), 100)))
}

// uiLcdFinite makes a sensor reading usable: NaN and infinity become 0
func uiLcdFinite(value float32) float32 {
	if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
		return 0
	}
	return value
}

// uiLcdValues lists the sensor readings in the order of the sensors of the profiles: CPU, GPU, liquid, CPU load,
// GPU load, pump and the temperature probe
func uiLcdValues(host uiLcdHostSensors, liquid, pump float32) []float32 {
	return []float32{
		uiLcdFinite(host.cpuTemp()),
		uiLcdFinite(host.gpuTemp()),
		uiLcdFinite(liquid),
		float32(host.cpuLoad()),
		float32(host.gpuLoad()),
		uiLcdFinite(pump),
		0, // Temperature probe placeholder
	}
}

// uiLcdAnimationPreview draws one frame of the animation mode, with the draft profile if there is one
func uiLcdAnimationPreview(query *uiLcdModeQuery, info uiLcdDeviceInfo) ([]byte, int, int, error) {
	profile := lcd.GetAnimation()
	if query.draft != nil && query.draft.animation != nil {
		profile = query.draft.animation
	}
	values := uiLcdAnimationValues(*profile, uiLcdValues(uiLcdHost, info.liquid, info.pump)[:6])

	animation, err := getUiLcdAnimation(*profile, values)
	if err != nil {
		return nil, 0, 0, err
	}
	data, index := animation.frame(query.frame)
	return data, animation.preview.Frames(), int(math.Round(animation.preview.Delays()[index])), nil
}

// uiLcdAnimationValues keeps the readings of the sensors the animation shows and zeroes the others. Only those end
// up on a frame, so only those may tell two sets of frames apart: a pump speed that changes every second must not
// draw an animation that does not show it again.
func uiLcdAnimationValues(profile lcd.Animation, values []float32) []float32 {
	used := make([]float32, len(values))
	for _, sensor := range profile.Sensors {
		if sensor.Enabled && int(sensor.Sensor) < len(values) {
			used[sensor.Sensor] = values[sensor.Sensor]
		}
	}
	return used
}

// getUiLcdAnimation returns the animation frames for a profile and sensor readings. Frames are drawn when they are
// asked for and kept for a short time, so a client can play through them without drawing every request again.
func getUiLcdAnimation(profile lcd.Animation, values []float32) (*uiLcdAnimation, error) {
	profileJson, err := json.Marshal(profile)
	if err != nil {
		return nil, err
	}
	// The texts show one decimal, and date and time change by the minute
	now := time.Now()
	key := fmt.Sprintf("%s|%.1f|%s", profileJson, values, now.Format("0102 15:04"))

	uiLcdAnimationMutex.Lock()
	defer uiLcdAnimationMutex.Unlock()

	oldest := ""
	for name, entry := range uiLcdAnimations {
		if now.Sub(entry.created) > uiLcdAnimationTtl {
			delete(uiLcdAnimations, name)
		} else if len(oldest) == 0 || entry.created.Before(uiLcdAnimations[oldest].created) {
			oldest = name
		}
	}
	if entry := uiLcdAnimations[key]; entry != nil {
		entry.used = now
		return entry, nil
	}

	preview, err := lcd.NewAnimationPreview(profile)
	if err != nil {
		return nil, err
	}
	if len(uiLcdAnimations) >= uiLcdAnimationEntries && len(oldest) > 0 {
		delete(uiLcdAnimations, oldest)
	}
	entry := &uiLcdAnimation{preview: preview, values: values, frames: make(map[int][]byte), created: now, used: now}
	uiLcdAnimations[key] = entry
	scheduleUiLcdAnimationJanitorLocked()
	return entry, nil
}

// scheduleUiLcdAnimationJanitorLocked makes sure entries that nobody asks for any more are dropped (their frames are
// JPEGs of every frame that was drawn, and the preview holds the loaded background). It fires when the least recently
// used entry has been idle for uiLcdAnimationIdle and schedules itself again only while entries are left. The caller
// holds uiLcdAnimationMutex.
func scheduleUiLcdAnimationJanitorLocked() {
	if uiLcdAnimationJanitor != nil || len(uiLcdAnimations) == 0 {
		return
	}
	wait := uiLcdAnimationIdle
	for _, entry := range uiLcdAnimations {
		if left := uiLcdAnimationIdle - time.Since(entry.used); left < wait {
			wait = left
		}
	}
	uiLcdAnimationJanitor = time.AfterFunc(max(wait, 10*time.Millisecond), func() {
		uiLcdAnimationMutex.Lock()
		defer uiLcdAnimationMutex.Unlock()
		uiLcdAnimationJanitor = nil
		for key, entry := range uiLcdAnimations {
			if time.Since(entry.used) >= uiLcdAnimationIdle {
				delete(uiLcdAnimations, key)
			}
		}
		scheduleUiLcdAnimationJanitorLocked()
	})
}

// frame returns one drawn frame and its index, the number wraps around
func (a *uiLcdAnimation) frame(number int) ([]byte, int) {
	index := uiLcdWrapFrame(number, a.preview.Frames())

	a.mutex.Lock()
	defer a.mutex.Unlock()
	if data, ok := a.frames[index]; ok {
		return data, index
	}
	data := a.preview.Frame(index, a.values)
	if len(data) > 0 {
		a.frames[index] = data
	}
	return data, index
}

// newUiLcdDraft builds a draft profile from the payload of PUT /api/lcd/modes. It starts from a copy of the saved
// profile and applies the payload with the checks of requests.ProcessLcdProfileUpdate, kept the same so a draft is
// accepted exactly when the update would be. The saved profile is only copied, never changed. Beyond those checks the
// gap of arcs must be a plausible angle: the arcs are drawn in steps of the angle, so a huge gap would take forever.
func newUiLcdDraft(mode uint8, req *requests.Payload) (*uiLcdDraft, error) {
	if req.ProfileId < 100 {
		return nil, errors.New("non-existing LCD profile")
	}
	if req.ProfileId != mode {
		return nil, errors.New("the profile does not belong to the mode")
	}

	draft := &uiLcdDraft{}
	switch req.ProfileId {
	case lcd.DisplayArc:
		if req.Sensor > 30 {
			return nil, errors.New("non-existing sensor id")
		}
		if req.Thickness < 10 || req.Thickness > 50 {
			return nil, errors.New("invalid thickness")
		}
		if req.Margin < 10 || req.Margin > 50 {
			return nil, errors.New("invalid margin")
		}
		if math.Abs(req.GapRadians) > 2*math.Pi {
			return nil, errors.New("invalid gap")
		}

		profile := *lcd.GetArc()
		profile.Sensor = req.Sensor
		profile.Margin = req.Margin
		profile.Thickness = req.Thickness
		profile.GapRadians = req.GapRadians
		profile.Background = req.BackgroundColor
		profile.BorderColor = req.BorderColor
		profile.StartColor = req.StartColor
		profile.EndColor = req.EndColor
		profile.TextColor = req.TextColor
		profile.DeviceId = req.DeviceId
		profile.ChannelId = req.ChannelId
		draft.arc = &profile
	case lcd.DisplayDots:
		if req.Sensor > 6 {
			return nil, errors.New("non-existing sensor id")
		}
		if req.Margin < 10 || req.Margin > 50 {
			return nil, errors.New("invalid margin")
		}

		profile := *lcd.GetDots()
		profile.Sensor = req.Sensor
		profile.Margin = req.Margin
		profile.Background = req.BackgroundColor
		profile.StartColor = req.StartColor
		profile.EndColor = req.EndColor
		profile.TextColor = req.TextColor
		profile.DeviceId = req.DeviceId
		profile.ChannelId = req.ChannelId
		draft.dots = &profile
	case lcd.DisplayFill:
		if req.Sensor > 6 {
			return nil, errors.New("non-existing sensor id")
		}
		if req.Margin < 10 || req.Margin > 50 {
			return nil, errors.New("invalid margin")
		}

		profile := *lcd.GetFill()
		profile.Sensor = req.Sensor
		profile.Margin = req.Margin
		profile.Background = req.BackgroundColor
		profile.StartColor = req.StartColor
		profile.EndColor = req.EndColor
		profile.TextColor = req.TextColor
		profile.DeviceId = req.DeviceId
		profile.ChannelId = req.ChannelId
		draft.fill = &profile
	case lcd.DisplayDoubleArc:
		if req.Thickness < 10 || req.Thickness > 50 {
			return nil, errors.New("invalid thickness")
		}
		if req.Margin < 10 || req.Margin > 50 {
			return nil, errors.New("invalid margin")
		}
		if math.Abs(req.GapRadians) > 2*math.Pi {
			return nil, errors.New("invalid gap")
		}

		saved := lcd.GetDoubleArc()
		profile := *saved
		profile.Arcs = make(map[int]lcd.Arcs, 2)
		for i := 0; i < 2; i++ {
			profile.Arcs[i] = saved.Arcs[i]
		}
		for i := 0; i < 2; i++ {
			arc := req.Arcs[uint8(i)]
			if arc.Sensor > 30 {
				return nil, errors.New("non-existing sensor id")
			}
			profile.Arcs[i] = lcd.Arcs{
				Name:       saved.Arcs[i].Name,
				Sensor:     arc.Sensor,
				StartColor: arc.StartColor,
				EndColor:   arc.EndColor,
				TextColor:  arc.TextColor,
				ChannelId:  arc.ChannelId,
				DeviceId:   arc.DeviceId,
			}
		}
		profile.Margin = req.Margin
		profile.GapRadians = req.GapRadians
		profile.Thickness = req.Thickness
		profile.Background = req.BackgroundColor
		profile.BorderColor = req.BorderColor
		profile.SeparatorColor = req.SeparatorColor
		draft.doubleArc = &profile
	case lcd.DisplayAnimation:
		if req.Margin < 10 || req.Margin > 100 {
			return nil, errors.New("invalid margin")
		}
		if req.Workers < 1 || req.Workers > 16 {
			return nil, errors.New("invalid workers")
		}
		if req.FrameDelay < 0 || req.FrameDelay > 100 {
			return nil, errors.New("invalid frame delay")
		}

		profile := *lcd.GetAnimation() // a snapshot with its own maps
		for i := 0; i <= 2; i++ {
			sensor := req.Sensors[uint8(i)]
			if sensor.Sensor > 30 {
				return nil, errors.New("non-existing sensor id")
			}
			profile.Sensors[i] = lcd.Sensors{
				Name:      profile.Sensors[i].Name,
				Sensor:    sensor.Sensor,
				TextColor: sensor.TextColor,
				Enabled:   sensor.Enabled,
				DeviceId:  sensor.DeviceId,
				ChannelId: sensor.ChannelId,
			}
		}
		profile.Margin = req.Margin
		profile.Background = req.BackgroundImage
		profile.SeparatorColor = req.SeparatorColor
		profile.Workers = req.Workers
		profile.FrameDelay = req.FrameDelay
		profile.Images = nil
		draft.animation = &profile
	default:
		return nil, errors.New("non-existing LCD profile")
	}
	return draft, nil
}

// uiLcdArcArguments selects the arguments of the arc generator for the sensor of the arc profile, the same way
// the devices do
func uiLcdArcArguments(sensor uint8, host uiLcdHostSensors, liquid, pump float32) (arcType, arcSensor, value int) {
	switch sensor {
	case 0: // CPU temperature
		value = int(host.cpuTemp())
	case 1: // GPU temperature
		value = int(host.gpuTemp())
		arcType = 1
	case 2: // Liquid temperature
		value = int(liquid)
		arcType, arcSensor = 2, 2
	case 3: // CPU utilization
		value = host.cpuLoad()
		arcSensor = 3
	case 4: // GPU utilization
		value = host.gpuLoad()
		arcSensor = 4
	case 5: // Pump speed
		value = int(pump)
		arcType, arcSensor = 5, 5
	case 6: // Temperature probe
		arcType, arcSensor = 6, 6
	}
	return arcType, arcSensor, value
}

// renderUiLcdMode renders one LCD mode other than the image and animation mode. A draft replaces the saved profile
// of its mode. It returns nil when the generator fails.
func renderUiLcdMode(mode uint8, host uiLcdHostSensors, liquid, pump float32, draft *uiLcdDraft) []byte {
	if draft == nil {
		draft = &uiLcdDraft{}
	}

	switch mode {
	case lcd.DisplayCPU:
		return lcd.GenerateScreenImage(mode, int(host.cpuTemp()), 0, 0, 0)
	case lcd.DisplayGPU:
		return lcd.GenerateScreenImage(mode, int(host.gpuTemp()), 0, 0, 0)
	case lcd.DisplayLiquid:
		return lcd.GenerateScreenImage(mode, int(liquid), 0, 0, 0)
	case lcd.DisplayPump:
		return lcd.GenerateScreenImage(mode, int(pump), 0, 0, 0)
	case lcd.DisplayAllInOne:
		return lcd.GenerateScreenImage(mode, int(liquid), int(host.cpuTemp()), int(pump), 0)
	case lcd.DisplayLiquidCPU:
		return lcd.GenerateScreenImage(mode, int(liquid), int(host.cpuTemp()), 0, 0)
	case lcd.DisplayCpuGpuTemp:
		return lcd.GenerateScreenImage(mode, int(host.cpuTemp()), int(host.gpuTemp()), 0, 0)
	case lcd.DisplayCpuGpuLoad:
		return lcd.GenerateScreenImage(mode, host.cpuLoad(), host.gpuLoad(), 0, 0)
	case lcd.DisplayCpuGpuLoadTemp:
		return lcd.GenerateScreenImage(mode, int(host.cpuTemp()), int(host.gpuTemp()), host.cpuLoad(), host.gpuLoad())
	case lcd.DisplayTime:
		return lcd.GenerateScreenImage(mode, 0, 0, 0, 0)
	case lcd.DisplayArc:
		if draft.arc != nil {
			arcType, sensor, value := uiLcdArcArguments(draft.arc.Sensor, host, liquid, pump)
			return lcd.RenderArcDraft(*draft.arc, arcType, sensor, value)
		}
		arcType, sensor, value := uiLcdArcArguments(lcd.GetArc().Sensor, host, liquid, pump)
		return lcd.GenerateArcScreenImage(arcType, sensor, value)
	case lcd.DisplayDoubleArc:
		values := uiLcdValues(host, liquid, pump)
		if draft.doubleArc != nil {
			return lcd.RenderDoubleArcDraft(*draft.doubleArc, values)
		}
		return lcd.GenerateDoubleArcScreenImage(values)
	case lcd.DisplayDots:
		values := uiLcdValues(host, liquid, pump)
		if draft.dots != nil {
			return lcd.RenderDotsDraft(*draft.dots, values)
		}
		return lcd.GenerateDotsScreenImage(values)
	case lcd.DisplayFill:
		values := uiLcdValues(host, liquid, pump)
		if draft.fill != nil {
			return lcd.RenderFillDraft(*draft.fill, values)
		}
		return lcd.GenerateFillScreenImage(values)
	}
	return nil
}

// lookupUiLcdDevice reads the coolant temperature, the pump speed and the selected image of a device channel. The
// devices differ in where they keep them, so it follows the structure instead of knowing every model: a "Devices"
// map with one entry per channel (the entry of the channel, else the first pump), or fields of the device itself.
// Everything is read only. Missing values stay empty.
//
// A preview asks for this about 20 times a second, and the "Devices" map and the profile maps it reads belong to the
// driver, which changes them (and the device list changes) while it runs. A concurrent map read and write aborts the
// process, so the read runs under the lock of the devices package: the drivers write those maps only from their API
// methods, which hold that lock (devices.CallDeviceMethod), and while they initialise, before the device is listed
// (see devices.WithDevice). The reader only reflects and takes no other lock.
func lookupUiLcdDevice(serial string, channel int) uiLcdDeviceInfo {
	info := uiLcdDeviceInfo{}
	if len(serial) == 0 {
		return info
	}
	devices.WithDevice(serial, func(instance interface{}) {
		info = readUiLcdInstance(instance, channel)
	})
	return info
}

// readUiLcdInstance reads the LCD values of a device implementation, see lookupUiLcdDevice
func readUiLcdInstance(instance interface{}, channel int) uiLcdDeviceInfo {
	info := uiLcdDeviceInfo{}
	if instance == nil {
		return info
	}
	device := reflectStruct(reflect.ValueOf(instance))
	if !device.IsValid() {
		return info
	}

	found := false
	if channels := device.FieldByName("Devices"); channels.IsValid() && channels.Kind() == reflect.Map {
		entry := reflect.Value{}
		if key := channels.Type().Key(); key.Kind() == reflect.Int || key.Kind() == reflect.Uint8 {
			entry = reflectStruct(channels.MapIndex(reflect.ValueOf(channel).Convert(key)))
		}
		if !isReflectPump(entry) {
			entry = reflect.Value{}
			iterator := channels.MapRange()
			for iterator.Next() {
				if candidate := reflectStruct(iterator.Value()); isReflectPump(candidate) {
					entry = candidate
					break
				}
			}
		}
		if entry.IsValid() {
			info.liquid = float32(reflectNumber(entry, "Temperature"))
			info.pump = float32(reflectNumber(entry, "Rpm"))
			found = true
		}
	}
	if !found {
		info.liquid = float32(reflectNumber(device, "Temperature"))
	}

	if profile := reflectStruct(device.FieldByName("DeviceProfile")); profile.IsValid() {
		if images := profile.FieldByName("LCDImages"); images.IsValid() && images.Kind() == reflect.Map &&
			images.Type().Key().Kind() == reflect.Int && images.Type().Elem().Kind() == reflect.String {
			if name := images.MapIndex(reflect.ValueOf(channel)); name.IsValid() {
				info.image = name.String()
			}
		}
		if name := profile.FieldByName("LCDImage"); len(info.image) == 0 && name.IsValid() && name.Kind() == reflect.String {
			info.image = name.String()
		}
	}
	return info
}

// reflectStruct unwraps pointers and interfaces down to a struct, anything else is invalid
func reflectStruct(v reflect.Value) reflect.Value {
	for v.IsValid() && (v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	if !v.IsValid() || v.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return v
}

// isReflectPump reports whether a device channel is a pump or an AIO
func isReflectPump(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	for _, name := range []string{"ContainsPump", "AIO"} {
		if field := v.FieldByName(name); field.IsValid() && field.Kind() == reflect.Bool && field.Bool() {
			return true
		}
	}
	return false
}

// reflectNumber reads a numeric field, a missing field is 0
func reflectNumber(v reflect.Value, name string) float64 {
	field := v.FieldByName(name)
	if !field.IsValid() {
		return 0
	}
	switch field.Kind() {
	case reflect.Float32, reflect.Float64:
		return field.Float()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(field.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(field.Uint())
	}
	return 0
}
