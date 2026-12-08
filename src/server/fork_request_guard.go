package server

// Package: server
// Refuses requests that a foreign web page makes through the browser of the person using EverHub.
//
// The API has no sign-in by default and listens on 127.0.0.1, but every page open in a browser on the same computer can
// still send it requests: a POST with text/plain or multipart/form-data needs no CORS preflight, so a foreign page
// could change curves, replace all settings with an uploaded backup or point a curve at a program. It cannot read the
// answers, unless it uses DNS rebinding: a name of its own that resolves to 127.0.0.1 makes the page "same origin"
// with EverHub. Two checks close both ways:
//   - a request the browser marks as coming from another site (Sec-Fetch-Site cross-site or same-site, e.g. another
//     port on localhost) is refused, except when the person opens a page of EverHub (a link or
//     bookmark: a GET navigation outside /api); a request that changes something is also refused when its Origin is not the
//     address it was sent to (browsers without Sec-Fetch-Site);
//   - a request with a Host name EverHub does not answer to is refused (DNS rebinding). Allowed are IP addresses,
//     localhost (and *.localhost), the name of the computer (also with .local), the host of the sign-in origin and
//     the names in EVERHUB_ALLOWED_HOSTS.
//
// Programs that are not browsers (curl, scripts, the tray, Home Assistant) send none of these headers and an IP address
// or localhost as Host, so they are not affected. Further names (a reverse proxy, a name in the local network) go into
// the environment variable EVERHUB_ALLOWED_HOSTS, separated by commas; "*" turns the name check off.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/dashboard"
	"OpenLinkHub/src/logger"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const allowedHostsEnv = "EVERHUB_ALLOWED_HOSTS"

var (
	computerNames     []string
	computerNamesOnce sync.Once
	lastRefusalLog    atomic.Int64
)

// refuseForeignRequests wraps the whole router (modernUiPagesOnly)
func refuseForeignRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reason := foreignRequest(r); reason != "" {
			logRefusal(r, reason)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":    http.StatusForbidden,
				"status":  0,
				"message": "Request refused: it came from another website or used an unknown host name",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// foreignRequest returns why a request is refused, or "" when it may pass
func foreignRequest(r *http.Request) string {
	if !allowedHostName(hostWithoutPort(r.Host)) {
		return "unknown host name"
	}
	// a link from another site may open a page of EverHub, never an API address (/api/media/play presses a key)
	navigation := (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.Header.Get("Sec-Fetch-Mode") == "navigate" &&
		r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/")
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		if !navigation {
			return "request from another website"
		}
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return ""
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return "" // not a browser, or an old one that sends no Origin for same-origin requests
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return "request from another website" // "null": a sandboxed frame or a local file
	}
	if strings.EqualFold(u.Host, r.Host) || configuredName(strings.ToLower(u.Hostname()), false) {
		return ""
	}
	return "request from another website"
}

// hostWithoutPort returns the lower-case host name of a Host header ("[::1]:27003" -> "::1")
func hostWithoutPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
}

// allowedHostName reports whether EverHub answers to this name
func allowedHostName(host string) bool {
	if host == "" || net.ParseIP(host) != nil {
		return true // no Host (HTTP/1.0, not a browser) or an address: no name a foreign page controls
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true // browsers resolve these themselves, to the computer itself
	}
	computerNamesOnce.Do(func() {
		if name, err := os.Hostname(); err == nil && name != "" {
			name = strings.ToLower(name)
			computerNames = []string{name, name + ".local"}
		}
	})
	for _, name := range computerNames {
		if host == name {
			return true
		}
	}
	return configuredName(host, true)
}

// configuredName reports whether the name was given by the person: the sign-in origin or EVERHUB_ALLOWED_HOSTS.
// "*" only counts for the Host check (wildcard): it never lets a foreign Origin change something.
func configuredName(host string, wildcard bool) bool {
	if host == "" {
		return false
	}
	if d := dashboard.GetDashboard(); d.AuthEnabled && d.AuthOrigin != "" {
		if u, err := url.Parse(d.AuthOrigin); err == nil && strings.EqualFold(u.Hostname(), host) {
			return true
		}
	}
	for _, name := range strings.Split(os.Getenv(allowedHostsEnv), ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if (wildcard && name == "*") || (name != "" && name != "*" && name == host) {
			return true
		}
	}
	return false
}

// logRefusal writes at most one line a minute, a foreign page could send many requests
func logRefusal(r *http.Request, reason string) {
	now := time.Now().Unix()
	last := lastRefusalLog.Load()
	if now-last < 60 || !lastRefusalLog.CompareAndSwap(last, now) {
		return
	}
	logger.Log(logger.Fields{
		"reason": reason,
		"method": r.Method,
		"path":   r.URL.Path,
		"host":   r.Host,
		"origin": r.Header.Get("Origin"),
		"hint":   "add the host name to " + allowedHostsEnv + " if this is your own setup",
	}).Warn("Refused a request from another website (at most one message a minute)")
}
