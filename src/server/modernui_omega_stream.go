package server

// License: GPL-3.0 or later
//
// GET /api/ui/omega/live/stream?deviceId=…&analog=1 – the controller's live state as Server-Sent Events. The driver
// keeps the last report of the controller (buttons, stick and trigger positions); asking for it with a request every
// few ten milliseconds shows a moving stick in steps. The stream sends the state as soon as it changed, at most every
// streamTick (60 per second), so the drawing follows the stick smoothly. Every look renews the lease of the reports, as
// POST /api/ui/omega/live does; the stream ends when the page closes the connection.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	omegaStreamTick      = 16 * time.Millisecond // at most 60 states per second
	omegaStreamKeepAlive = 2 * time.Second       // a comment line when nothing changed, so a dead connection is noticed
)

// omegaLiveSource is what the stream needs of the controller (the driver's Device; tests use a fake)
type omegaLiveSource interface {
	LiveState(analog bool) (snap any, ok bool)
}

// omegaLiveAdapter turns the driver's typed LiveState into omegaLiveSource
type omegaLiveAdapter struct {
	state func(analog bool) (any, bool)
}

func (a omegaLiveAdapter) LiveState(analog bool) (any, bool) { return a.state(analog) }

func streamUiOmegaLive(w http.ResponseWriter, r *http.Request) {
	d := omegaDevice(r.URL.Query().Get("deviceId"))
	if d == nil {
		http.Error(w, "unknown device", http.StatusNotFound)
		return
	}
	src := omegaLiveAdapter{state: func(analog bool) (any, bool) {
		snap, ok := d.LiveState(analog)
		return snap, ok
	}}
	streamOmegaLive(w, r, src, r.URL.Query().Get("analog") == "1", omegaStreamTick)
}

// streamOmegaLive writes "data: <json>" for every changed state and "event: off" while the controller gives none
func streamOmegaLive(w http.ResponseWriter, r *http.Request, src omegaLiveSource, analog bool, tick time.Duration) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if rc.Flush() != nil {
		return // the connection cannot stream; the page falls back to asking
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	var last []byte
	off, wrote := false, time.Now()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		var out []byte
		if snap, ok := src.LiveState(analog); !ok {
			if !off {
				out, off, last = []byte("event: off\ndata: {}\n\n"), true, nil
			}
		} else if b, err := json.Marshal(snap); err == nil && !bytes.Equal(b, last) {
			out, off, last = []byte(fmt.Sprintf("data: %s\n\n", b)), false, b
		}
		if out == nil && time.Since(wrote) >= omegaStreamKeepAlive {
			out = []byte(": keep-alive\n\n")
		}
		if out == nil {
			continue
		}
		if _, err := w.Write(out); err != nil || rc.Flush() != nil {
			return
		}
		wrote = time.Now()
	}
}
