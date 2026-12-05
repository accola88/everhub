package scufomega

import (
	"testing"
	"time"

	"OpenLinkHub/src/common"
)

// The controller behind the receiver talks over the radio: a reply can get lost without the controller being gone.
// One lost keep-alive must not drop it (and make every setting be read again); a controller that is really gone is
// given up after a few, and one the receiver reports as not connected at once.

// connectedReceiver returns a receiver with its controller connected and due for a keep-alive
func connectedReceiver(t *testing.T) (*Receiver, *Device, *fakeHID) {
	t.Helper()
	r, d, f := newFakeReceiver(t)
	r.register = func(*common.Device) {}
	t.Cleanup(func() { r.StopDirty() })
	if _, err := r.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	r.t.sessMu.Lock()
	r.t.lastOK[addrReceiver] = time.Now()                    // only the controller's keep-alive is due
	r.t.lastOK[addrGamepad] = time.Now().Add(-keepAliveIdle) // silent for a minute
	r.t.sessMu.Unlock()
	d.mutex.Lock()
	d.lastBattery = time.Now() // no battery poll in between
	d.mutex.Unlock()
	return r, d, f
}

func gamepadOpens(f *fakeHID) int {
	n := 0
	for _, c := range f.commands(cmdOpenSession) {
		if c.target == addrGamepad {
			n++
		}
	}
	return n
}

func TestReceiverKeepsControllerThroughOneLostReply(t *testing.T) {
	r, d, f := connectedReceiver(t)
	f.dropReplies(addrGamepad, 1)
	if delay := r.check(time.Time{}); delay != missedDelay {
		t.Fatalf("next check in %v after one lost reply, want %v", delay, missedDelay)
	}
	if !r.ControllerConnected || !d.isConnected() {
		t.Fatal("one lost reply dropped the controller")
	}
	if _, ok := r.t.current(addrGamepad); !ok {
		t.Fatal("one lost reply gave the session up")
	}
	if delay := r.check(time.Time{}); delay != monitorInterval || r.missed != 0 {
		t.Fatalf("after the answer: next check in %v, %d misses, want %v and 0", delay, r.missed, monitorInterval)
	}
	if n := gamepadOpens(f); n != 1 {
		t.Fatalf("asked %d times for a controller session, want once (the session stays)", n)
	}
	if n := len(f.commands(cmdKeepAlive)); n != 3 {
		t.Fatalf("sent %d keep-alives, want 3 (the first, the lost one, the one asked again)", n)
	}
}

func TestReceiverGivesControllerUpAfterMissedKeepAlives(t *testing.T) {
	r, d, f := connectedReceiver(t)
	f.dropReplies(addrGamepad, keepAliveMisses)
	for i := 1; i < keepAliveMisses; i++ {
		if delay := r.check(time.Time{}); delay != missedDelay || !r.ControllerConnected {
			t.Fatalf("miss %d: next check in %v, connected %v; want %v and still connected", i, delay, r.ControllerConnected, missedDelay)
		}
	}
	if delay := r.check(time.Time{}); delay != reconnectDelay {
		t.Fatalf("next check in %v after %d misses, want %v", delay, keepAliveMisses, reconnectDelay)
	}
	if r.ControllerConnected || d.isConnected() {
		t.Fatalf("controller still connected after %d keep-alives without an answer", keepAliveMisses)
	}
	if _, ok := r.t.current(addrGamepad); ok {
		t.Fatal("the session of a controller that is gone is still used")
	}
}

func TestReceiverGivesControllerUpWhenNotConnected(t *testing.T) {
	r, d, f := connectedReceiver(t)
	f.answer(addrGamepad, cmdKeepAlive, statusNotConnected)
	if delay := r.check(time.Time{}); delay != reconnectDelay {
		t.Fatalf("next check in %v, want %v", delay, reconnectDelay)
	}
	if r.ControllerConnected || d.isConnected() {
		t.Fatal("a controller reported as not connected is still connected")
	}
}

// a controller that is asleep does not answer: the probe through the receiver waits once (USB host id), not twice
func TestProbeThroughReceiverAsksOnlyFromUSBHost(t *testing.T) {
	r, _, f := newFakeReceiver(t)
	r.register = func(*common.Device) {}
	t.Cleanup(func() { r.StopDirty() })
	r.setControllerConnected(false)
	f.dropReplies(addrGamepad, 100)
	start := time.Now()
	if r.connectController() {
		t.Fatal("a controller without answer was found")
	}
	if took := time.Since(start); took > replyTimeout+time.Second {
		t.Fatalf("the probe took %v, want one reply timeout (%v)", took, replyTimeout)
	}
	opens := f.commands(cmdOpenSession)
	if len(opens) != 1 || opens[0].target != addrGamepad || opens[0].source != addrHost {
		t.Fatalf("session requests %+v, want one to the controller from the USB host id", opens)
	}
}

// the cable controller keeps the BLE host id as fallback
func TestWiredControllerStillTriesBothHostIds(t *testing.T) {
	d, f := newFakeController(t)
	f.dropReplies(addrGamepad, 100)
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err == nil {
		t.Fatal("a command without answer succeeded")
	}
	opens := f.commands(cmdOpenSession)
	if len(opens) != 2 || opens[0].source != addrHost || opens[1].source != addrHostBle {
		t.Fatalf("session requests %+v, want USB host id, then BLE host id", opens)
	}
}
