package server

// Settings data for the modern UI (pure addition, read only).
// GET /api/ui/settings
// The classic settings page gets scheduler, displays, virtual audio and the language list rendered into its
// template; there is no API to read them. This endpoint returns the same values. Saving keeps using the existing
// endpoints (/api/scheduler/rgb, /api/display/update, /api/audio/update, /api/dashboard/update ...).

import (
	"OpenLinkHub/src/audio"
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/display"
	"OpenLinkHub/src/language"
	"OpenLinkHub/src/scheduler"
	"net/http"
	"sort"
)

type uiSettingsLanguage struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type uiSettingsDisplay struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Left   bool   `json:"left"`
	Top    bool   `json:"top"`
}

type uiSettingsAudio struct {
	Available bool         `json:"available"` // false when running as system service (no user audio session)
	Enabled   bool         `json:"enabled"`
	SinkDesc  string       `json:"sinkDesc"`
	Sinks     []audio.Sink `json:"sinks"`
}

type uiSettingsScheduler struct {
	RGBControl bool   `json:"rgbControl"`
	RGBOff     string `json:"rgbOff"`
	RGBOn      string `json:"rgbOn"`
	LCDControl bool   `json:"lcdControl"`
}

type uiSettingsData struct {
	Scheduler  uiSettingsScheduler  `json:"scheduler"`
	Displays   []uiSettingsDisplay  `json:"displays"`
	Audio      uiSettingsAudio      `json:"audio"`
	Languages  []uiSettingsLanguage `json:"languages"`
	RGBModes   []string             `json:"rgbModes"`
	AppMonitor bool                 `json:"appMonitor"` // application profiles switch automatically (config.json, read at start)
}

// uiSettingsRgbModes is the list the classic settings page offers for "RGB for all devices"
var uiSettingsRgbModes = []string{
	"circle", "circleshift", "colorpulse", "colorshift", "colorwarp", "cpu-temperature", "flickering",
	"gpu-temperature", "off", "rainbow", "pastelrainbow", "rotator", "spinner", "static", "storm",
	"watercolor", "wave",
}

func buildUiSettings() uiSettingsData {
	s := scheduler.GetScheduler()
	out := uiSettingsData{
		Scheduler: uiSettingsScheduler{RGBControl: s.RGBControl, RGBOff: s.RGBOff, RGBOn: s.RGBOn, LCDControl: s.LCDControl},
		Displays:  []uiSettingsDisplay{},
		Languages: []uiSettingsLanguage{},
		RGBModes:  uiSettingsRgbModes,
	}
	out.AppMonitor = config.GetConfig().AppMonitor
	for _, d := range display.GetDisplays() {
		out.Displays = append(out.Displays, uiSettingsDisplay{Index: d.Index, Name: d.Name, Width: d.Width, Height: d.Height, Left: d.Left, Top: d.Top})
	}
	out.Audio.Available = !config.IsSystemService()
	if a := audio.GetAudio(); a != nil {
		out.Audio.Enabled = a.Enabled
		out.Audio.SinkDesc = a.SinkDesc
	}
	out.Audio.Sinks = []audio.Sink{}
	if out.Audio.Available && out.Audio.Enabled {
		out.Audio.Sinks = audio.GetSinks()
	}
	for code, l := range language.GetLanguages() {
		out.Languages = append(out.Languages, uiSettingsLanguage{Code: code, Name: l.Name})
	}
	sort.Slice(out.Languages, func(i, j int) bool { return out.Languages[i].Name < out.Languages[j].Name })
	return out
}

func getUiSettings(w http.ResponseWriter, _ *http.Request) {
	resp := &Response{Code: http.StatusOK, Status: 1, Data: buildUiSettings()}
	resp.Send(w)
}

func setModernUiSettingsRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/ui/settings", http.MethodGet, getUiSettings)
}
