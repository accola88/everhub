package server

import (
	"OpenLinkHub/src/config"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// pageProbe answers every request the way the routes behind the redirect would, so a test sees which ones get there
func pageProbe() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
}

func probe(method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	redirectClassicPages(pageProbe()).ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

// every address of a classic page leads to the modern UI
func TestClassicPagesRedirectToModernUi(t *testing.T) {
	for _, target := range []string{
		"/", "/?x=1", "/classic", "/device/", "/settings", "/temperature", "/temperatureGraphs", "/color",
		"/rgb", "/rgbCluster", "/macros", "/lcd", "/apps", "/does-not-exist", "/apix", "/staticfile", "/uix", "/login/", "/xeneon/",
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := probe(method, target)
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/ui/" {
				t.Errorf("%s %s: %d, Location %q, want 302 /ui/", method, target, rec.Code, rec.Header().Get("Location"))
			}
		}
	}
}

// the old address of a device page (a bookmark) leads to the page of that device in the modern UI
func TestClassicDevicePageLeadsToTheDevice(t *testing.T) {
	for target, want := range map[string]string{
		"/device/ABCD1234EF567890":                 "/ui/#/d/ABCD1234EF567890",
		"/device/ABCD1234EF567890/":                "/ui/#/d/ABCD1234EF567890",
		"/device/00000000000000000000000000000001": "/ui/#/d/00000000000000000000000000000001",
		"/device/abc-123?tab=2":                    "/ui/#/d/abc-123",
		// not a serial: the start page, never a fragment that carries the input
		"/device/":                "/ui/",
		"/device//":               "/ui/",
		"/device/a/b":             "/ui/",
		"/device/a%2Fb":           "/ui/",
		"/device/a%20b":           "/ui/",
		"/device/..%2Fsettings":   "/ui/",
		"/device/<script>":        "/ui/",
		"/device/a%23b":           "/ui/",
		"/device/a_b":             "/ui/",
		"/devices/ABC123":         "/ui/",
		"/device":                 "/ui/",
		"/device/ABC123/settings": "/ui/",
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := probe(method, target)
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != want {
				t.Errorf("%s %s: %d, Location %q, want 302 %s", method, target, rec.Code, rec.Header().Get("Location"), want)
			}
		}
	}
	// other methods are left to the route, as for every page
	if rec := probe(http.MethodPost, "/device/ABC123"); rec.Code != http.StatusTeapot {
		t.Errorf("POST /device/ABC123: %d, want the route to answer", rec.Code)
	}
}

// what the modern UI and the devices use is not touched
func TestServedPathsAreNotRedirected(t *testing.T) {
	for _, target := range []string{
		"/ui", "/ui/", "/ui/index.html", "/api", "/api/", "/api/devices/", "/api/ui/devices", "/api/metrics",
		"/static/ui/index.html", "/static/ui/app.css", "/static/css/themes/default.css", "/static/img/favicon.ico",
		"/login", "/xeneon",
	} {
		rec := probe(http.MethodGet, target)
		if rec.Code != http.StatusTeapot || rec.Header().Get("Location") != "" {
			t.Errorf("GET %s: %d, Location %q, want the route to answer", target, rec.Code, rec.Header().Get("Location"))
		}
	}
}

// only page requests are redirected: the routes answer other methods themselves (405 for a page)
func TestOtherMethodsReachTheRoutes(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		for _, target := range []string{"/", "/device/ABC123", "/settings", "/api/devices/"} {
			if rec := probe(method, target); rec.Code != http.StatusTeapot {
				t.Errorf("%s %s: %d, want the route to answer", method, target, rec.Code)
			}
		}
	}
}

// localRequest is a request as the service gets it from the browser on the same computer (Host 127.0.0.1:27003; httptest's
// default example.com is a name the request guard refuses, fork_request_guard.go)
func localRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.Host = "127.0.0.1:27003"
	return req
}

// The routes of the server as they are built (setRoutes with the hook): "/" and every classic page lead to the modern UI,
// the modern UI, the files, the API and the kiosk page are served
func TestSetRoutesLeadsClassicPagesToModernUi(t *testing.T) {
	if !config.GetConfig().Frontend {
		t.Skip("web frontend is not enabled in the test configuration")
	}
	t.Chdir("../..") // the index file and the files are found relative to the working directory of the service
	h := setRoutes()

	for target, want := range map[string]int{
		"/": http.StatusFound, "/settings": http.StatusFound, "/temperature": http.StatusFound,
		"/rgb": http.StatusFound, "/macros": http.StatusFound, "/lcd": http.StatusFound, "/apps": http.StatusFound, "/classic": http.StatusFound,
		"/ui/": http.StatusOK, "/ui": http.StatusOK, "/api/devices/": http.StatusOK, "/static/ui/app.css": http.StatusOK,
		"/static/css/themes/default.css": http.StatusOK,
		"/xeneon":                        http.StatusInternalServerError, // the kiosk handler answers (no XENEON EDGE here), the redirect does not
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, localRequest(http.MethodGet, target))
		if rec.Code != want {
			t.Errorf("GET %s: %d, want %d", target, rec.Code, want)
		}
		if want == http.StatusFound && rec.Header().Get("Location") != "/ui/" {
			t.Errorf("GET %s: Location %q, want /ui/", target, rec.Header().Get("Location"))
		}
		if (target == "/ui/" || target == "/ui") && !strings.Contains(rec.Body.String(), `<script type="module" src="/static/ui/js/app.js">`) {
			t.Errorf("GET %s: not the modern UI index", target)
		}
	}

	// the old address of a device page goes to the device in the modern UI
	rec0 := httptest.NewRecorder()
	h.ServeHTTP(rec0, localRequest(http.MethodGet, "/device/ABC123"))
	if rec0.Code != http.StatusFound || rec0.Header().Get("Location") != "/ui/#/d/ABC123" {
		t.Errorf("GET /device/ABC123: %d, Location %q, want 302 /ui/#/d/ABC123", rec0.Code, rec0.Header().Get("Location"))
	}

	// a page is not served to other methods either: still "method not allowed", not a redirect
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localRequest(http.MethodPost, "/settings"))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /settings: %d, want 405", rec.Code)
	}
}

// Every route of setRoutes outside /api is known here: the modern UI, the files, the sign-in page and the kiosk page
// stay, every other one is a classic page and is redirected. A new upstream route that fits neither shows up here.
func TestClassicPageRoutesAreRedirected(t *testing.T) {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]bool{}
	for _, m := range regexp.MustCompile(`handleFunc\(r, "(/[^"]*)"`).FindAllStringSubmatch(string(src), -1) {
		if !strings.HasPrefix(m[1], "/api/") && m[1] != "/api" {
			routes[m[1]] = true
		}
	}
	// "/static/" is registered as r.Handle("/static/", ...)
	if strings.Contains(string(src), `r.Handle("/static/"`) {
		routes["/static/"] = true
	}
	kept := map[string]bool{"/static/": true, "/login": true, "/xeneon": true}
	for _, page := range []string{"/", "/device/", "/temperature", "/temperatureGraphs", "/color", "/rgb", "/rgbCluster", "/macros", "/lcd", "/settings", "/apps"} {
		if !routes[page] {
			t.Errorf("route %s is not registered in server.go any more: update this test", page)
		}
	}
	for route := range kept {
		if !routes[route] {
			t.Errorf("route %s is not registered in server.go any more: update modernui_pages.go and this test", route)
		}
	}
	for route := range routes {
		if servedPath(route) != kept[route] {
			t.Errorf("route %s: kept = %v, want %v (decide in modernui_pages.go whether it is a classic page)", route, servedPath(route), kept[route])
		}
	}
}
