package server

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/devices/lcd"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/server/requests"
	"OpenLinkHub/src/temperatures"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestMain gives the handlers a configuration and a logger that live in a temporary directory, so nothing is
// written next to the sources and a handler that logs does not fail
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "openlinkhub-server-test")
	if err != nil {
		panic(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if err = os.Chdir(dir); err != nil {
		panic(err)
	}
	config.Init()
	logger.Init()
	// fan curve tests save profiles: give the temperatures package its folder inside the temporary directory
	if err = os.MkdirAll(dir+"/database/temperatures", 0o755); err != nil {
		panic(err)
	}
	temperatures.Init()
	if err = os.Chdir(wd); err != nil {
		panic(err)
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func lcdTestMux() *http.ServeMux {
	mux := http.NewServeMux()
	setModernUiLcdRoutes(mux)
	return mux
}

func lcdRequest(method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	lcdTestMux().ServeHTTP(rec, req)
	return rec
}

// lcdJson parses a Response body
func lcdJson(t *testing.T, rec *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	out := make(map[string]json.RawMessage)
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("not a JSON response: %v: %s", err, rec.Body.String())
	}
	return out
}

func lcdStatus(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	return string(lcdJson(t, rec)["status"])
}

func TestUiLcdImagesAreListed(t *testing.T) {
	rec := lcdRequest(http.MethodGet, "/api/ui/lcd/images", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	out := lcdJson(t, rec)
	if string(out["status"]) != "1" {
		t.Fatalf("unexpected response %s", rec.Body.String())
	}
	var list []uiLcdImageInfo
	if err := json.Unmarshal(out["data"], &list); err != nil || list == nil {
		t.Fatalf("data must be a list, got %s", out["data"])
	}
}

func TestUiLcdImageAndSourceValidateInput(t *testing.T) {
	cases := map[string]int{
		"/api/ui/lcd/image?name=../etc/passwd":    http.StatusBadRequest,
		"/api/ui/lcd/image?name=":                 http.StatusBadRequest,
		"/api/ui/lcd/image?name=a/b":              http.StatusBadRequest,
		"/api/ui/lcd/image?name=photo&frame=abc":  http.StatusBadRequest,
		"/api/ui/lcd/image?name=missing":          http.StatusNotFound,
		"/api/ui/lcd/image?name=missing&frame=-1": http.StatusNotFound,
		"/api/ui/lcd/source?name=../x":            http.StatusBadRequest,
		"/api/ui/lcd/source?name=":                http.StatusBadRequest,
		"/api/ui/lcd/source?name=missing":         http.StatusNotFound,
	}
	for target, want := range cases {
		if rec := lcdRequest(http.MethodGet, target, ""); rec.Code != want {
			t.Errorf("%s: status %d, want %d", target, rec.Code, want)
		}
	}
}

func TestUiLcdMethodsAreChecked(t *testing.T) {
	cases := map[string]string{
		"/api/ui/lcd/images":       http.MethodPost,
		"/api/ui/lcd/image":        http.MethodPost,
		"/api/ui/lcd/source":       http.MethodDelete,
		"/api/ui/lcd/font":         http.MethodPost,
		"/api/ui/lcd/preview":      http.MethodGet,
		"/api/ui/lcd/modepreview":  http.MethodPut,
		"/api/ui/lcd/modeinfo":     http.MethodPost,
		"/api/ui/lcd/profiles":     http.MethodPost,
		"/api/ui/lcd/layout":       http.MethodPut,
		"/api/ui/lcd/image/delete": http.MethodGet,
	}
	for target, method := range cases {
		if rec := lcdRequest(method, target, ""); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: status %d, want 405", method, target, rec.Code)
		}
	}
}

func TestUiLcdLayoutGet(t *testing.T) {
	// Invalid targets are rejected
	for _, target := range []string{
		"/api/ui/lcd/layout",
		"/api/ui/lcd/layout?serial=../x&channel=0",
		"/api/ui/lcd/layout?serial=ABC&channel=-1",
		"/api/ui/lcd/layout?serial=ABC&channel=x",
		"/api/ui/lcd/layout?serial=ABC&channel=9999",
	} {
		if rec := lcdRequest(http.MethodGet, target, ""); lcdStatus(t, rec) != "0" {
			t.Errorf("%s should be rejected: %s", target, rec.Body.String())
		}
	}

	// A device without a layout gets null
	rec := lcdRequest(http.MethodGet, "/api/ui/lcd/layout?serial=NOLAYOUTSERIAL&channel=3", "")
	out := lcdJson(t, rec)
	if string(out["status"]) != "1" || string(out["data"]) != "null" {
		t.Fatalf("expected status 1 and data null, got %s", rec.Body.String())
	}
}

func TestUiLcdLayoutPostValidatesInput(t *testing.T) {
	huge := `{"serial":"ABC","channelId":0,"layout":{"image":"photo","overlays":[{"type":"text","text":"` +
		strings.Repeat("x", uiLcdMaxBody) + `"}]}}`

	cases := map[string]string{
		"not json":               `nope`,
		"empty body":             ``,
		"no layout field":        `{"serial":"ABC","channelId":0}`,
		"bad serial":             `{"serial":"../x","channelId":0,"layout":null}`,
		"no serial":              `{"channelId":0,"layout":null}`,
		"bad channel":            `{"serial":"ABC","channelId":-1,"layout":null}`,
		"channel is not integer": `{"serial":"ABC","channelId":1.5,"layout":null}`,
		"layout is a string":     `{"serial":"ABC","channelId":0,"layout":"x"}`,
		"image does not exist":   `{"serial":"ABC","channelId":0,"layout":{"image":"missing","zoom":1}}`,
		"image name is a path":   `{"serial":"ABC","channelId":0,"layout":{"image":"../x","zoom":1}}`,
		"body too large":         huge,
	}
	for name, body := range cases {
		rec := lcdRequest(http.MethodPost, "/api/ui/lcd/layout", body)
		if rec.Code != http.StatusOK || lcdStatus(t, rec) != "0" {
			t.Errorf("%s: should be rejected, got %d %s", name, rec.Code, rec.Body.String())
		}
	}

	// Deleting a layout that does not exist succeeds and writes nothing
	rec := lcdRequest(http.MethodPost, "/api/ui/lcd/layout", `{"serial":"NOLAYOUTSERIAL","channelId":0,"layout":null}`)
	out := lcdJson(t, rec)
	if string(out["status"]) != "1" || string(out["data"]) != "null" {
		t.Fatalf("deleting nothing should succeed, got %s", rec.Body.String())
	}
}

func TestUiLcdPreviewValidatesInput(t *testing.T) {
	cases := map[string]struct {
		body string
		code int
	}{
		"not json":         {`nope`, http.StatusBadRequest},
		"negative frame":   {`{"layout":{"image":"photo"},"frame":-1}`, http.StatusBadRequest},
		"bad serial":       {`{"layout":{"image":"photo"},"serial":"../x"}`, http.StatusBadRequest},
		"image is missing": {`{"layout":{"image":"missing"},"frame":0}`, http.StatusNotFound},
		"no image":         {`{"layout":{}}`, http.StatusNotFound},
	}
	for name, c := range cases {
		if rec := lcdRequest(http.MethodPost, "/api/ui/lcd/preview", c.body); rec.Code != c.code {
			t.Errorf("%s: status %d, want %d", name, rec.Code, c.code)
		}
	}
}

func TestUiLcdModePreviewValidatesInput(t *testing.T) {
	for _, target := range []string{
		"/api/ui/lcd/modepreview",
		"/api/ui/lcd/modepreview?mode=abc",
		"/api/ui/lcd/modepreview?mode=-1",
		"/api/ui/lcd/modepreview?mode=11",
		"/api/ui/lcd/modepreview?mode=105",
		"/api/ui/lcd/modepreview?mode=256",
		"/api/ui/lcd/modepreview?mode=2&channel=x",
		"/api/ui/lcd/modepreview?mode=2&serial=../x",
		"/api/ui/lcd/modepreview?mode=2&serial=ABC&channel=-1",
	} {
		if rec := lcdRequest(http.MethodGet, target, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", target, rec.Code)
		}
	}
}

func TestUiLcdArcArguments(t *testing.T) {
	host := uiLcdHostSensors{
		cpuTemp: func() float32 { return 51.9 },
		gpuTemp: func() float32 { return 62.1 },
		cpuLoad: func() int { return 18 },
		gpuLoad: func() int { return 27 },
	}
	cases := []struct {
		sensor                   uint8
		arcType, arcSensor, want int
	}{
		{0, 0, 0, 51},
		{1, 1, 0, 62},
		{2, 2, 2, 33},
		{3, 0, 3, 18},
		{4, 0, 4, 27},
		{5, 5, 5, 2100},
		{6, 6, 6, 0},
	}
	for _, c := range cases {
		arcType, arcSensor, value := uiLcdArcArguments(c.sensor, host, 33.4, 2100)
		if arcType != c.arcType || arcSensor != c.arcSensor || value != c.want {
			t.Errorf("sensor %d: got %d %d %d, want %d %d %d", c.sensor, arcType, arcSensor, value, c.arcType, c.arcSensor, c.want)
		}
	}
}

func TestUiLcdModesCoverEveryDisplayMode(t *testing.T) {
	for _, mode := range []uint8{
		lcd.DisplayLiquid, lcd.DisplayPump, lcd.DisplayCPU, lcd.DisplayGPU, lcd.DisplayAllInOne, lcd.DisplayLiquidCPU,
		lcd.DisplayCpuGpuTemp, lcd.DisplayCpuGpuLoad, lcd.DisplayCpuGpuLoadTemp, lcd.DisplayTime, lcd.DisplayImage,
		lcd.DisplayArc, lcd.DisplayDoubleArc, lcd.DisplayAnimation, lcd.DisplayDots, lcd.DisplayFill,
	} {
		if !uiLcdModes[mode] {
			t.Errorf("mode %d is missing", mode)
		}
	}
}

// Fake device implementations shaped like the real ones
type fakeChannel struct {
	ChannelId    int
	AIO          bool
	ContainsPump bool
	Temperature  float32
	Rpm          int16
}

type fakeProfile struct {
	LCDImages map[int]string
	LCDImage  string
}

type fakeHub struct { // like lsh: one entry per channel, an image per channel
	Devices       map[int]*fakeChannel
	DeviceProfile *fakeProfile
}

type fakeCommander struct { // like cc: the pump is one of the channels, one image
	Devices       map[int]*fakeChannel
	DeviceProfile *fakeProfile
}

type fakeAio struct { // like xc7 and nautilus: device wide values
	Temperature   float32
	Devices       map[int]string
	DeviceProfile *fakeProfile
}

func TestReadUiLcdInstance(t *testing.T) {
	hub := &fakeHub{
		Devices: map[int]*fakeChannel{
			1: {ChannelId: 1, Temperature: 99, Rpm: 1200}, // a fan, not the pump
			3: {ChannelId: 3, AIO: true, Temperature: 34.5, Rpm: 2400},
			5: {ChannelId: 5, ContainsPump: true, Temperature: 40, Rpm: 3000},
		},
		DeviceProfile: &fakeProfile{LCDImages: map[int]string{3: "photo", 5: "other"}},
	}
	if got := readUiLcdInstance(hub, 3); got.liquid != 34.5 || got.pump != 2400 || got.image != "photo" {
		t.Errorf("hub channel 3: %+v", got)
	}
	if got := readUiLcdInstance(hub, 5); got.liquid != 40 || got.pump != 3000 || got.image != "other" {
		t.Errorf("hub channel 5: %+v", got)
	}
	// A channel that is not a pump falls back to the first pump
	if got := readUiLcdInstance(hub, 1); got.liquid == 99 || got.liquid == 0 {
		t.Errorf("hub channel 1 must not report the fan: %+v", got)
	}

	commander := &fakeCommander{
		Devices: map[int]*fakeChannel{
			0: {ChannelId: 0, Temperature: 99, Rpm: 800},
			1: {ChannelId: 1, ContainsPump: true, Temperature: 31, Rpm: 2100},
		},
		DeviceProfile: &fakeProfile{LCDImage: "anim"},
	}
	if got := readUiLcdInstance(commander, 0); got.liquid != 31 || got.pump != 2100 || got.image != "anim" {
		t.Errorf("commander: %+v", got)
	}

	aio := &fakeAio{Temperature: 29, Devices: map[int]string{0: "x"}, DeviceProfile: &fakeProfile{LCDImage: "still"}}
	if got := readUiLcdInstance(aio, 0); got.liquid != 29 || got.pump != 0 || got.image != "still" {
		t.Errorf("aio: %+v", got)
	}

	for _, empty := range []interface{}{nil, 42, "x", (*fakeHub)(nil), &fakeHub{}} {
		if got := readUiLcdInstance(empty, 0); got != (uiLcdDeviceInfo{}) {
			t.Errorf("%T should give empty values, got %+v", empty, got)
		}
	}
	if got := lookupUiLcdDevice("", 0); got != (uiLcdDeviceInfo{}) {
		t.Errorf("no serial should give empty values, got %+v", got)
	}
	if got := lookupUiLcdDevice("UNKNOWNSERIAL", 0); got != (uiLcdDeviceInfo{}) {
		t.Errorf("an unknown device should give empty values, got %+v", got)
	}
}

func TestUiLcdImageDelays(t *testing.T) {
	got := uiLcdImageDelays([]lcd.Frames{{Delay: 40}, {Delay: 0}, {Delay: 100}, {Delay: 29.6}, {Delay: -5}})
	if want := []int{40, uiLcdImageDelayFallback, 100, 30, uiLcdImageDelayFallback}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got = uiLcdImageDelays(nil); got == nil || len(got) != 0 {
		t.Errorf("no frames should give an empty list, got %#v", got)
	}
}

func TestUiLcdWrapFrame(t *testing.T) {
	for frame, want := range map[int]int{0: 0, 5: 5, 6: 0, 13: 1, -1: 5, -6: 0, -7: 5} {
		if got := uiLcdWrapFrame(frame, 6); got != want {
			t.Errorf("frame %d: got %d, want %d", frame, got, want)
		}
	}
	if uiLcdWrapFrame(3, 0) != 0 {
		t.Error("no frames should give index 0")
	}
}

const (
	draftColors = `"backgroundColor":{"red":1,"green":2,"blue":3},"borderColor":{"red":4,"green":5,"blue":6},` +
		`"separatorColor":{"red":7,"green":8,"blue":9},"startColor":{"red":10,"green":11,"blue":12},` +
		`"endColor":{"red":13,"green":14,"blue":15},"textColor":{"red":16,"green":17,"blue":18}`
	draftArc    = `{"profileId":100,"sensor":2,"thickness":30,"margin":20,"gapRadians":0.5,` + draftColors + `,"deviceId":"X","channelId":1}`
	draftDots   = `{"profileId":103,"sensor":3,"margin":20,` + draftColors + `,"deviceId":"X","channelId":1}`
	draftFill   = `{"profileId":104,"sensor":4,"margin":20,` + draftColors + `,"deviceId":"X","channelId":1}`
	draftDouble = `{"profileId":101,"thickness":30,"margin":20,"gapRadians":0.5,` + draftColors + `,"arcs":{` +
		`"0":{"sensor":1,"startColor":{"red":1},"endColor":{"red":2},"textColor":{"red":3},"channelId":0,"deviceId":"A"},` +
		`"1":{"sensor":5,"startColor":{"red":4},"endColor":{"red":5},"textColor":{"red":6},"channelId":2,"deviceId":"B"}}}`
	draftAnimation = `{"profileId":102,"backgroundImage":"concentric","separatorColor":{"red":7},"margin":50,"workers":4,"frameDelay":20,` +
		`"sensors":{"0":{"sensor":21,"textColor":{"red":1},"enabled":true},"1":{"sensor":2,"textColor":{"red":2},"enabled":false},` +
		`"2":{"sensor":1,"textColor":{"red":3},"enabled":true,"deviceId":"C","channelId":3}}}`
)

func draftPayload(t *testing.T, body string) *requests.Payload {
	t.Helper()
	payload := &requests.Payload{}
	if err := json.Unmarshal([]byte(body), payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

// savedProfiles snapshots the stored custom mode profiles as JSON
func savedProfiles(t *testing.T) string {
	t.Helper()
	data, err := json.Marshal(lcd.GetCustomLcdProfiles())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestNewUiLcdDraftAppliesThePayload(t *testing.T) {
	before := savedProfiles(t)

	draft, err := newUiLcdDraft(lcd.DisplayArc, draftPayload(t, draftArc))
	if err != nil || draft.arc == nil {
		t.Fatalf("arc: %v", err)
	}
	if a := draft.arc; a.Sensor != 2 || a.Thickness != 30 || a.Margin != 20 || a.GapRadians != 0.5 || a.Background.Red != 1 ||
		a.BorderColor.Red != 4 || a.StartColor.Red != 10 || a.EndColor.Red != 13 || a.TextColor.Red != 16 || a.DeviceId != "X" || a.ChannelId != 1 {
		t.Errorf("arc draft does not match the payload: %+v", a)
	}

	if draft, err = newUiLcdDraft(lcd.DisplayDots, draftPayload(t, draftDots)); err != nil || draft.dots == nil ||
		draft.dots.Sensor != 3 || draft.dots.Margin != 20 || draft.dots.Background.Red != 1 || draft.dots.StartColor.Red != 10 {
		t.Errorf("dots draft: %v %+v", err, draft)
	}
	if draft, err = newUiLcdDraft(lcd.DisplayFill, draftPayload(t, draftFill)); err != nil || draft.fill == nil ||
		draft.fill.Sensor != 4 || draft.fill.Margin != 20 || draft.fill.TextColor.Red != 16 {
		t.Errorf("fill draft: %v %+v", err, draft)
	}

	if draft, err = newUiLcdDraft(lcd.DisplayDoubleArc, draftPayload(t, draftDouble)); err != nil || draft.doubleArc == nil {
		t.Fatalf("double arc: %v", err)
	}
	if d := draft.doubleArc; d.Thickness != 30 || d.Margin != 20 || d.GapRadians != 0.5 || d.SeparatorColor.Red != 7 ||
		d.Arcs[0].Sensor != 1 || d.Arcs[0].DeviceId != "A" || d.Arcs[1].Sensor != 5 || d.Arcs[1].ChannelId != 2 || d.Arcs[1].TextColor.Red != 6 {
		t.Errorf("double arc draft does not match the payload: %+v", d)
	}

	if draft, err = newUiLcdDraft(lcd.DisplayAnimation, draftPayload(t, draftAnimation)); err != nil || draft.animation == nil {
		t.Fatalf("animation: %v", err)
	}
	if a := draft.animation; a.Background != "concentric" || a.Margin != 50 || a.Workers != 4 || a.FrameDelay != 20 || a.SeparatorColor.Red != 7 ||
		a.Sensors[0].Sensor != 21 || !a.Sensors[0].Enabled || a.Sensors[1].Enabled || a.Sensors[2].DeviceId != "C" || a.Sensors[2].ChannelId != 3 {
		t.Errorf("animation draft does not match the payload: %+v", a)
	}

	if after := savedProfiles(t); after != before {
		t.Errorf("building drafts changed the saved profiles:\n%s\n%s", before, after)
	}
}

func TestNewUiLcdDraftRejectsWhatTheUpdateRejects(t *testing.T) {
	arc := func(change string) string {
		return strings.Replace(draftArc, change[:strings.Index(change, "=>")], change[strings.Index(change, "=>")+2:], 1)
	}
	cases := map[string]struct {
		mode uint8
		body string
	}{
		"profile below 100":        {lcd.DisplayArc, `{"profileId":10}`},
		"no profile id":            {lcd.DisplayArc, `{}`},
		"profile of another mode":  {lcd.DisplayDots, draftArc},
		"unknown profile":          {105, `{"profileId":105}`},
		"arc sensor too high":      {lcd.DisplayArc, arc(`"sensor":2=>"sensor":31`)},
		"arc thickness too small":  {lcd.DisplayArc, arc(`"thickness":30=>"thickness":9`)},
		"arc thickness too big":    {lcd.DisplayArc, arc(`"thickness":30=>"thickness":51`)},
		"arc margin too small":     {lcd.DisplayArc, arc(`"margin":20=>"margin":9`)},
		"arc margin too big":       {lcd.DisplayArc, arc(`"margin":20=>"margin":51`)},
		"arc gap is not an angle":  {lcd.DisplayArc, arc(`"gapRadians":0.5=>"gapRadians":1000000000`)},
		"dots sensor too high":     {lcd.DisplayDots, strings.Replace(draftDots, `"sensor":3`, `"sensor":7`, 1)},
		"dots margin too small":    {lcd.DisplayDots, strings.Replace(draftDots, `"margin":20`, `"margin":9`, 1)},
		"dots margin too big":      {lcd.DisplayDots, strings.Replace(draftDots, `"margin":20`, `"margin":51`, 1)},
		"fill sensor too high":     {lcd.DisplayFill, strings.Replace(draftFill, `"sensor":4`, `"sensor":7`, 1)},
		"fill margin too small":    {lcd.DisplayFill, strings.Replace(draftFill, `"margin":20`, `"margin":9`, 1)},
		"double thickness":         {lcd.DisplayDoubleArc, strings.Replace(draftDouble, `"thickness":30`, `"thickness":60`, 1)},
		"double margin":            {lcd.DisplayDoubleArc, strings.Replace(draftDouble, `"margin":20`, `"margin":5`, 1)},
		"double margin too big":    {lcd.DisplayDoubleArc, strings.Replace(draftDouble, `"margin":20`, `"margin":51`, 1)},
		"double gap":               {lcd.DisplayDoubleArc, strings.Replace(draftDouble, `"gapRadians":0.5`, `"gapRadians":-100`, 1)},
		"double arc sensor":        {lcd.DisplayDoubleArc, strings.Replace(draftDouble, `"sensor":5`, `"sensor":99`, 1)},
		"animation margin small":   {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"margin":50`, `"margin":9`, 1)},
		"animation margin big":     {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"margin":50`, `"margin":101`, 1)},
		"animation no workers":     {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"workers":4`, `"workers":0`, 1)},
		"animation many workers":   {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"workers":4`, `"workers":17`, 1)},
		"animation negative delay": {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"frameDelay":20`, `"frameDelay":-1`, 1)},
		"animation long delay":     {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"frameDelay":20`, `"frameDelay":101`, 1)},
		"animation sensor":         {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"sensor":21`, `"sensor":31`, 1)},
	}
	for name, c := range cases {
		payload := &requests.Payload{}
		if err := json.Unmarshal([]byte(c.body), payload); err != nil {
			t.Errorf("%s: test payload is invalid: %v", name, err)
			continue
		}
		if draft, err := newUiLcdDraft(c.mode, payload); err == nil {
			t.Errorf("%s: should be rejected, got %+v", name, draft)
		}
	}

	// The limits themselves are accepted, like the update does
	for name, c := range map[string]struct {
		mode uint8
		body string
	}{
		"thickness 10": {lcd.DisplayArc, arc(`"thickness":30=>"thickness":10`)},
		"thickness 50": {lcd.DisplayArc, arc(`"thickness":30=>"thickness":50`)},
		"margin 10":    {lcd.DisplayArc, arc(`"margin":20=>"margin":10`)},
		"margin 50":    {lcd.DisplayArc, arc(`"margin":20=>"margin":50`)},
		"double 50":    {lcd.DisplayDoubleArc, strings.Replace(draftDouble, `"margin":20`, `"margin":50`, 1)},
		"sensor 30":    {lcd.DisplayArc, arc(`"sensor":2=>"sensor":30`)},
		"gap -2pi":     {lcd.DisplayArc, arc(`"gapRadians":0.5=>"gapRadians":-6.28`)},
		"workers 16":   {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"workers":4`, `"workers":16`, 1)},
		"delay 0":      {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"frameDelay":20`, `"frameDelay":0`, 1)},
		"margin 100":   {lcd.DisplayAnimation, strings.Replace(draftAnimation, `"margin":50`, `"margin":100`, 1)},
	} {
		if _, err := newUiLcdDraft(c.mode, draftPayload(t, c.body)); err != nil {
			t.Errorf("%s should be accepted: %v", name, err)
		}
	}
}

func TestUiLcdModePreviewPostValidatesInput(t *testing.T) {
	post := func(body string) *httptest.ResponseRecorder {
		return lcdRequest(http.MethodPost, "/api/ui/lcd/modepreview", body)
	}
	cases := map[string]string{
		"not json":                 `nope`,
		"no mode":                  `{"serial":"ABC"}`,
		"unknown mode":             `{"mode":42}`,
		"mode out of range":        `{"mode":256}`,
		"bad serial":               `{"mode":100,"serial":"../x"}`,
		"bad channel":              `{"mode":100,"serial":"ABC","channelId":-1}`,
		"bad image":                `{"mode":10,"image":"../x"}`,
		"frame is not a number":    `{"mode":102,"frame":"a"}`,
		"profile is not an object": `{"mode":100,"profile":"x"}`,
		"profile of another mode":  `{"mode":103,"profile":` + draftArc + `}`,
		"profile for a fixed mode": `{"mode":2,"profile":` + draftArc + `}`,
		"invalid arc draft":        `{"mode":100,"profile":` + strings.Replace(draftArc, `"thickness":30`, `"thickness":5`, 1) + `}`,
		"invalid dots draft":       `{"mode":103,"profile":` + strings.Replace(draftDots, `"margin":20`, `"margin":0`, 1) + `}`,
		"invalid animation draft":  `{"mode":102,"profile":` + strings.Replace(draftAnimation, `"workers":4`, `"workers":99`, 1) + `}`,
	}
	for name, body := range cases {
		if rec := post(body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400: %s", name, rec.Code, rec.Body.String())
		}
	}

	// A valid draft is accepted. There are no LCD assets in the test environment, so rendering stops there, and
	// the saved profiles are untouched either way.
	before := savedProfiles(t)
	for _, body := range []string{
		`{"mode":100,"profile":` + draftArc + `}`,
		`{"mode":101,"profile":` + draftDouble + `}`,
		`{"mode":102,"profile":` + draftAnimation + `}`,
		`{"mode":103,"profile":` + draftDots + `}`,
		`{"mode":104,"profile":` + draftFill + `}`,
		`{"mode":100,"profile":null}`,
		`{"mode":100}`,
	} {
		if rec := post(body); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%.40s: status %d, want 503: %s", body, rec.Code, rec.Body.String())
		}
	}
	if after := savedProfiles(t); after != before {
		t.Errorf("a draft changed the saved profiles:\n%s\n%s", before, after)
	}
}

func TestUiLcdModePreviewGetValidatesFrame(t *testing.T) {
	for _, target := range []string{
		"/api/ui/lcd/modepreview?mode=102&frame=x",
		"/api/ui/lcd/modepreview?mode=102&frame=1.5",
		"/api/ui/lcd/modepreview?mode=10&image=../x",
	} {
		if rec := lcdRequest(http.MethodGet, target, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", target, rec.Code)
		}
	}
}

func TestUiLcdModeInfo(t *testing.T) {
	for _, target := range []string{
		"/api/ui/lcd/modeinfo",
		"/api/ui/lcd/modeinfo?mode=42",
		"/api/ui/lcd/modeinfo?mode=2&serial=../x",
		"/api/ui/lcd/modeinfo?mode=2&channel=x",
		"/api/ui/lcd/modeinfo?mode=10&image=../x",
	} {
		if rec := lcdRequest(http.MethodGet, target, ""); lcdStatus(t, rec) != "0" {
			t.Errorf("%s should be rejected: %s", target, rec.Body.String())
		}
	}

	// Modes without frames have one
	for _, mode := range []string{"0", "2", "9", "100", "103"} {
		rec := lcdRequest(http.MethodGet, "/api/ui/lcd/modeinfo?mode="+mode, "")
		out := lcdJson(t, rec)
		var info uiLcdModeInfo
		if string(out["status"]) != "1" || json.Unmarshal(out["data"], &info) != nil || info.Frames != 1 || !reflect.DeepEqual(info.Delays, []int{0}) {
			t.Errorf("mode %s: %s", mode, rec.Body.String())
		}
	}

	// The image mode of a system without images has one frame too
	rec := lcdRequest(http.MethodGet, "/api/ui/lcd/modeinfo?mode=10", "")
	if lcdStatus(t, rec) != "1" {
		t.Errorf("image mode: %s", rec.Body.String())
	}
}

func TestUiLcdDeleteRejectsBadRequests(t *testing.T) {
	for _, body := range []string{"", "{", `{"name":"../etc"}`, `{"name":""}`, `{"name":"doesnotexist"}`} {
		rec := lcdRequest(http.MethodDelete, "/api/ui/lcd/image/delete", body)
		if out := lcdJson(t, rec); string(out["status"]) != "0" {
			t.Errorf("%q: must be refused, got %s", body, rec.Body.String())
		}
	}
}
