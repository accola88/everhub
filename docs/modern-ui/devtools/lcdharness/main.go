// Command lcdharness serves only the /api/ui/lcd/* endpoints (and POST /api/lcd/upload) of OpenLinkHub on
// 127.0.0.1:27011. It runs against a COPY of the repository's database/lcd folder, uses fixed placeholder sensor
// values and never touches a device, USB/HID or the installed service. See README.md.
package main

import (
	"OpenLinkHub/src/config"
	"OpenLinkHub/src/dashboard"
	"OpenLinkHub/src/devices/lcd"
	"OpenLinkHub/src/logger"
	"OpenLinkHub/src/server"
	"OpenLinkHub/src/templates"
	"flag"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
)

// cors lets a UI dev server on another local port call the harness
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Expose-Headers", "X-Lcd-Frames, X-Lcd-Delay-Ms")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	listen := flag.String("listen", "127.0.0.1:27011", "address to serve on, must be a local address")
	upstream := flag.String("upstream", "http://127.0.0.1:27003",
		"installed OpenLinkHub to read live sensor values from with GET requests, \"off\" for fixed placeholder values")
	flag.Parse()
	if host, _, err := net.SplitHostPort(*listen); err != nil || (host != "127.0.0.1" && host != "localhost") {
		log.Fatalf("the harness only listens on a local address, got %q", *listen)
	}
	if *upstream == "off" {
		*upstream = ""
	}
	if len(*upstream) > 0 {
		// Only a service on this machine is ever contacted
		parsed, err := url.Parse(*upstream)
		if err != nil || (parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "localhost") {
			log.Fatalf("the upstream must be a local OpenLinkHub, got %q", *upstream)
		}
	}

	pwd, _ := os.Getwd()
	log.Printf("data directory: %s (config.json, dashboard.json, stdout.log and database/lcd are created / used here)", pwd)

	// The harness data directory is the working directory, run.sh prepares it
	config.Init()
	logger.Init()
	dashboard.Init()
	templates.Init()
	if err := lcd.EnsurePreviewAssets(); err != nil {
		log.Fatalf("unable to load LCD assets from %s: %v", pwd, err)
	}

	handler := server.HarnessLcdHandler(*upstream)
	log.Printf("serving /api/ui/lcd/* and POST /api/lcd/upload on http://%s", *listen)
	log.Fatal(http.ListenAndServe(*listen, cors(handler)))
}
