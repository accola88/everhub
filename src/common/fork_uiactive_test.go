package common

// License: GPL-3.0 or later

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestUiActiveWindow(t *testing.T) {
	var now atomic.Int64
	now.Store(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC).UnixNano())
	previousNow, previousAt := uiNow, uiActiveAt.Load()
	uiNow = func() time.Time { return time.Unix(0, now.Load()) }
	t.Cleanup(func() { uiNow = previousNow; uiActiveAt.Store(previousAt) })
	advance := func(d time.Duration) { now.Add(int64(d)) }

	uiActiveAt.Store(0)
	if UiActive(30 * time.Second) {
		t.Fatal("active before any request")
	}
	MarkUiActive()
	if !UiActive(30 * time.Second) {
		t.Fatal("not active right after a request")
	}
	advance(29 * time.Second)
	if !UiActive(30 * time.Second) {
		t.Fatal("not active 29 s after a request")
	}
	advance(2 * time.Second) // 31 s
	if UiActive(30 * time.Second) {
		t.Fatal("still active 31 s after the last request")
	}
	if !UiActive(time.Minute) {
		t.Fatal("the window is the caller's")
	}
	MarkUiActive() // the next request starts the time again
	if !UiActive(30 * time.Second) {
		t.Fatal("not active after a new request")
	}
}
