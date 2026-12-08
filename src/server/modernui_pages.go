package server

// Package: server
// The classic WebUI (web/*.html with static/js and static/css) is no longer offered. Its files stay in the repository
// exactly as upstream has them, so upstream updates merge without conflicts, but every address of a classic page
// leads to the modern UI.
//
// The rule is deny by default: a GET or HEAD request goes to the modern UI unless its path is on the short list
// below. A page that upstream adds later is therefore hidden without a change here. The price is that a new
// upstream route outside /api that is not a page has to be added to the list; TestClassicPageRoutesAreRedirected
// reads setRoutes and fails when a route appears that this file does not know.
//
// One old address keeps its meaning: /device/<serial>, the page of a device in the classic interface (bookmarks),
// leads to the page of that device in the modern UI (/ui/#/d/<serial>).
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"net/http"
	"strings"
)

// modernUiHome is where every classic page address leads
const modernUiHome = "/ui/"

// classicDeviceSerial returns the serial when the path is the old address of a device page, /device/<serial> (a trailing
// slash is allowed). The serial has to be a plain identifier (letters, digits, dashes); anything else is not a device
// address and goes to the start page.
func classicDeviceSerial(path string) (string, bool) {
	serial, ok := strings.CutPrefix(path, "/device/")
	serial = strings.TrimSuffix(serial, "/")
	if !ok || !common.AlphanumericDashRegex.MatchString(serial) {
		return "", false
	}
	return serial, true
}

// servedPath tells whether a path is something other than a classic page and stays as it is:
//   - /ui and /ui/...  the modern UI
//   - /api and /api/...  the REST API (also the API overview page /api/)
//   - /static/...  files: the modern UI, and the scripts and styles of the pages below
//   - /login  sign-in page of the authentication (web/login.html), the modern UI has none of its own
//   - /xeneon  page of the XENEON EDGE kiosk, it runs on the display itself (web/xeneon.html)
func servedPath(path string) bool {
	switch {
	case path == "/ui", strings.HasPrefix(path, "/ui/"):
	case path == "/api", strings.HasPrefix(path, "/api/"):
	case strings.HasPrefix(path, "/static/"):
	case path == "/login", path == "/xeneon":
	default:
		return false
	}
	return true
}

// redirectClassicPages sends GET and HEAD requests for classic pages to the modern UI. Other methods are left to the
// routes: they answer "method not allowed" for a page, as before.
func redirectClassicPages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !servedPath(r.URL.Path) {
			target := modernUiHome
			if serial, ok := classicDeviceSerial(r.URL.Path); ok {
				target += "#/d/" + serial
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// modernUiPagesOnly is the one hook in setRoutes: the pages exist only with the web frontend enabled (config Frontend),
// without it there is nothing to redirect to either. It also wraps every route in trackUiActivity (modernui_active.go)
// and, outermost, in refuseForeignRequests (fork_request_guard.go), which applies with and without the frontend.
func modernUiPagesOnly(next http.Handler) http.Handler {
	next = trackUiActivity(next) // also without the frontend: the API is served either way
	if config.GetConfig().Frontend {
		next = redirectClassicPages(next)
	}
	return refuseForeignRequests(next)
}
