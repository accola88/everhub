package server

// Package: server
// Tells the drivers whether anybody looks at the modern UI: every request under /api/ui/ counts (the UI asks
// /api/ui/devices every few seconds while a browser tab is visible). Drivers poll less while nobody looks
// (common.UiActive); see src/devices/sabrev3pro/olh_poll.go.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"net/http"
	"strings"
)

// modernUiApiPrefix is the path of the endpoints the modern UI asks for
const modernUiApiPrefix = "/api/ui/"

// trackUiActivity marks the UI as active for every request under /api/ui/. One wrapper around all routes: the endpoints
// are registered in many files, and one added later is counted without a change here.
func trackUiActivity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, modernUiApiPrefix) {
			common.MarkUiActive()
		}
		next.ServeHTTP(w, r)
	})
}
