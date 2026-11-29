package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeLive is a controller whose state the test changes
type fakeLive struct {
	mu    sync.Mutex
	state map[string]any
	ok    bool
	calls int
}

func (f *fakeLive) LiveState(bool) (any, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if !f.ok {
		return nil, false
	}
	cp := map[string]any{}
	for k, v := range f.state {
		cp[k] = v
	}
	return cp, true
}

func (f *fakeLive) set(ok bool, x int) {
	f.mu.Lock()
	f.ok, f.state = ok, map[string]any{"buttons": 0, "sticks": []int{0, x, 0, 0, 0, 0, 0, 0}}
	f.mu.Unlock()
}

// the stream sends every changed state once, nothing while it stays the same, "off" once while the controller gives
// none, and ends when the client goes away
func TestOmegaLiveStreamSendsChangesOnly(t *testing.T) {
	src := &fakeLive{}
	src.set(true, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		streamOmegaLive(w, r, src, true, 5*time.Millisecond)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %q", ct)
	}
	lines := make(chan string, 100)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if l := sc.Text(); l != "" {
				lines <- l
			}
		}
		close(lines)
	}()
	next := func() string {
		select {
		case l := <-lines:
			return l
		case <-time.After(2 * time.Second):
			t.Fatal("no event")
			return ""
		}
	}
	if l := next(); !strings.Contains(l, `"sticks":[0,1,`) {
		t.Fatalf("first event %q", l)
	}
	time.Sleep(60 * time.Millisecond) // the same state for many ticks: nothing new
	select {
	case l := <-lines:
		t.Fatalf("unchanged state sent again: %q", l)
	default:
	}
	src.set(true, 2)
	if l := next(); !strings.Contains(l, `"sticks":[0,2,`) {
		t.Fatalf("changed state %q", l)
	}
	src.set(false, 2)
	if l := next(); l != "event: off" {
		t.Fatalf("off: %q", l)
	}
	next() // its data line
	time.Sleep(40 * time.Millisecond)
	select {
	case l := <-lines:
		t.Fatalf("off sent twice: %q", l)
	default:
	}
	src.set(true, 3)
	if l := next(); !strings.Contains(l, `"sticks":[0,3,`) {
		t.Fatalf("after off %q", l)
	}
	cancel()
	res.Body.Close()
	time.Sleep(30 * time.Millisecond)
	src.mu.Lock()
	before := src.calls
	src.mu.Unlock()
	time.Sleep(40 * time.Millisecond)
	src.mu.Lock()
	after := src.calls
	src.mu.Unlock()
	if after != before {
		t.Fatalf("stream still asks the controller after the client left (%d -> %d)", before, after)
	}
}
