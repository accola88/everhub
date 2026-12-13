package server

// Package: server
// Modern WebUI support. The modern UI is a single page application made of plain static files in ./static/ui
// (no build step) and talks to the REST API only. It is the only user interface: modernui_pages.go leads every
// address of the classic pages to it.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/systeminfo"
	"OpenLinkHub/src/version"
	"net/http"
	"path/filepath"
)

const (
	modernUiIndex = "./static/ui/index.html"

	modernUiMissingMessage = "Modern UI files (static/ui) are missing from this installation"
)

// setModernUiPageRoutes registers the modern UI pages. Like the classic pages they are only served
// when the web frontend is enabled (config Frontend).
func setModernUiPageRoutes(r *http.ServeMux) {
	handleFunc(r, "/ui", http.MethodGet, uiModern)
	handleFunc(r, "/ui/", http.MethodGet, uiModern)
	handleFunc(r, "/ui/xeneon-preview", http.MethodGet, uiXeneonPreview)
	setModernUiStaticRoutes(r)
}

// setModernUiApiRoutes registers the helper API endpoints of the modern UI. Like the classic /api endpoints
// they are registered whether the web frontend is enabled or not.
func setModernUiApiRoutes(r *http.ServeMux) {
	handleFunc(r, "/api/systemInfo", http.MethodGet, getSystemInfo)
	handleFunc(r, "/api/ui/devices", http.MethodGet, getUiDevices)
	handleFunc(r, "/api/ui/layout", http.MethodGet, getUiLayout)
	handleFunc(r, "/api/ui/layout/update", http.MethodPost, setUiLayout)
	handleFunc(r, "/api/ui/identify", http.MethodPost, setUiIdentify)
	handleFunc(r, "/api/ui/speeds", http.MethodGet, getUiSpeeds)
	setModernUiLcdRoutes(r)
	setModernUiTemperatureRoutes(r)
	setModernUiSettingsRoutes(r)
	setModernUiOmegaRoutes(r)
	setModernUiMouseRoutes(r)
	setModernUiSabreRoutes(r)
	setModernUiCaptureRoutes(r)
	setModernUiAutostartRoutes(r)
	setModernUiBatteryRoutes(r)
	setModernUiHwmonRoutes(r)
}

// uiModern serves the modern UI single page application. Routing is hash based,
// so every path below /ui/ returns the same index file.
func uiModern(w http.ResponseWriter, r *http.Request) {
	if !common.FileExists(modernUiIndex) {
		resp := &Response{
			Code:    http.StatusNotFound,
			Status:  0,
			Message: modernUiMissingMessage,
		}
		resp.Send(w)
		return
	}
	for header := range headers {
		w.Header().Set(headers[header].Key, headers[header].Value)
	}
	http.ServeFile(w, r, filepath.Clean(modernUiIndex))
}

func getSystemInfo(w http.ResponseWriter, _ *http.Request) {
	resp := &Response{
		Code:   http.StatusOK,
		Status: 1,
		Data: map[string]interface{}{
			"system": systeminfo.GetInfo(),
			"build":  version.GetBuildInfo(),
			// name and versions of this program for "About" in the settings
			"product": version.GetProduct(),
		},
	}
	resp.Send(w)
}
