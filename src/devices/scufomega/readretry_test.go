package scufomega

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// interruptingHID fails some reads the way HIDAPI reports a poll interrupted by a signal, then hands over to the fake
type interruptingHID struct {
	*fakeHID
	mu    sync.Mutex
	plan  []error // errors returned by the next reads, in order (nil = read the fake)
	reads atomic.Int32
}

func (h *interruptingHID) ReadWithTimeout(p []byte, timeout time.Duration) (int, error) {
	h.reads.Add(1)
	h.mu.Lock()
	if len(h.plan) > 0 {
		err := h.plan[0]
		h.plan = h.plan[1:]
		h.mu.Unlock()
		if err != nil {
			return -1, err
		}
		return h.fakeHID.ReadWithTimeout(p, timeout)
	}
	h.mu.Unlock()
	return h.fakeHID.ReadWithTimeout(p, timeout)
}

// The live view froze for 500 ms several times a second: every read interrupted by a signal of Go's runtime counted as
// a device error. Interrupted reads must be read again at once.
func TestInterruptedReadsAreRetriedAtOnce(t *testing.T) {
	eintr := errors.New("hid_read_timeout/poll: Interrupted system call")
	dev := &interruptingHID{fakeHID: newFakeHID(), plan: []error{eintr, eintr, eintr, eintr, eintr, eintr, eintr, eintr}}
	got := make(chan time.Time, 1)
	tr := newTransport(dev, func(f *frame) {
		select {
		case got <- time.Now():
		default:
		}
	})
	defer tr.close()
	start := time.Now()
	tr.start()
	dev.notify(addrGamepad, evtStickPosition, make([]byte, 16)...)
	select {
	case at := <-got:
		if d := at.Sub(start); d > 150*time.Millisecond {
			t.Fatalf("notification after %v: interrupted reads were slowed down", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("notification never arrived")
	}
}

// A device that is gone keeps failing: after readFailRetries errors in a row the reader slows down (no busy loop)
func TestFailingReadsSlowDown(t *testing.T) {
	gone := errors.New("hid_read_timeout: No such device")
	plan := make([]error, 200)
	for i := range plan {
		plan[i] = gone
	}
	dev := &interruptingHID{fakeHID: newFakeHID(), plan: plan}
	tr := newTransport(dev, nil)
	tr.start()
	time.Sleep(3 * readFailPause / 2)
	tr.close()
	// readFailRetries quick reads, one pause, then at most one more burst
	if n := dev.reads.Load(); n > 3*readFailRetries {
		t.Fatalf("%d reads in %v: the reader does not slow down for a device that is gone", n, 3*readFailPause/2)
	}
}
