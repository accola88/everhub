package common

// License: GPL-3.0 or later
//
// Whether anybody looks at the modern UI. The UI asks /api/ui/devices every few seconds while a browser tab is visible
// and not at all otherwise; the server marks every request under /api/ui/ (src/server/modernui_active.go). Drivers use
// this to stop polling what nobody sees: a mouse that is asked over the radio every ten seconds never goes to sleep.

import (
	"sync/atomic"
	"time"
)

var (
	uiActiveAt atomic.Int64 // unix nanoseconds of the last request of the UI, 0 = none yet
	uiNow      = time.Now   // replaced in tests
)

// MarkUiActive records that the UI just asked for something
func MarkUiActive() {
	uiActiveAt.Store(uiNow().UnixNano())
}

// UiActive tells whether the UI asked for something within the given time
func UiActive(within time.Duration) bool {
	last := uiActiveAt.Load()
	return last != 0 && uiNow().Sub(time.Unix(0, last)) <= within
}
