package server

import (
	"testing"
	"time"
)

func uiLcdAnimationCount() (int, bool) {
	uiLcdAnimationMutex.Lock()
	defer uiLcdAnimationMutex.Unlock()
	return len(uiLcdAnimations), uiLcdAnimationJanitor != nil
}

func waitUiLcdAnimations(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		n, _ := uiLcdAnimationCount()
		if n == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d animation entries, expected %d", n, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Animation frames that nobody asks for any more are dropped by themselves, not at the next request, and the janitor
// stays scheduled only while there are entries
func TestUiLcdAnimationJanitorDropsIdleEntries(t *testing.T) {
	oldIdle := uiLcdAnimationIdle
	uiLcdAnimationIdle = 120 * time.Millisecond
	t.Cleanup(func() {
		uiLcdAnimationMutex.Lock()
		uiLcdAnimationIdle = oldIdle
		uiLcdAnimations = make(map[string]*uiLcdAnimation)
		if uiLcdAnimationJanitor != nil {
			uiLcdAnimationJanitor.Stop()
			uiLcdAnimationJanitor = nil
		}
		uiLcdAnimationMutex.Unlock()
	})

	uiLcdAnimationMutex.Lock()
	uiLcdAnimations = make(map[string]*uiLcdAnimation)
	uiLcdAnimations["old"] = &uiLcdAnimation{frames: map[int][]byte{0: {1}}, used: time.Now().Add(-time.Hour)}
	uiLcdAnimations["recent"] = &uiLcdAnimation{frames: map[int][]byte{0: {1}}, used: time.Now()}
	scheduleUiLcdAnimationJanitorLocked()
	scheduleUiLcdAnimationJanitorLocked() // a second call must not start a second timer
	uiLcdAnimationMutex.Unlock()

	// the entry that has been idle for an hour goes at the first run, the recent one stays until it is idle too
	waitUiLcdAnimations(t, 1)
	uiLcdAnimationMutex.Lock()
	_, recent := uiLcdAnimations["recent"]
	uiLcdAnimationMutex.Unlock()
	if !recent {
		t.Fatal("an entry that was just used was dropped")
	}
	if _, scheduled := uiLcdAnimationCount(); !scheduled {
		t.Fatal("the janitor must stay scheduled while an entry is left")
	}

	waitUiLcdAnimations(t, 0)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, scheduled := uiLcdAnimationCount(); !scheduled {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the janitor is still scheduled although no entry is left")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// without entries nothing is scheduled
	uiLcdAnimationMutex.Lock()
	scheduleUiLcdAnimationJanitorLocked()
	scheduled := uiLcdAnimationJanitor != nil
	uiLcdAnimationMutex.Unlock()
	if scheduled {
		t.Fatal("the janitor was scheduled without entries")
	}
}
