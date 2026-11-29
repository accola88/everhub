package scufomega

// A stand-in for the HID handle that answers the protocol like a controller does: every command gets a reply with
// status 0 (or 1 for the commands listed in refuse) and is noted in a list. No hardware is involved.

import (
	"bytes"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sstallion/go-hid"
)

// sentCommand is one command the code under test wrote
type sentCommand struct {
	target byte
	cmd    uint16
	args   []byte
}

// fakeAnswer is what the fake replies to one command of one target instead of "status 0, no data"
type fakeAnswer struct {
	status byte
	data   []byte
}

type fakeHID struct {
	replies chan []byte
	mu      sync.Mutex
	sent    []sentCommand
	refuse  map[uint16]bool
	answers map[uint32]fakeAnswer // target<<16 | command id
	silent  map[uint16]bool       // commands that get no reply at all

	reading atomic.Int32 // readers inside ReadWithTimeout
	writing atomic.Int32 // writers inside Write
	closed  atomic.Bool  // Close of the real handle was simulated
	misuse  atomic.Int32 // reads or writes that started, or were still running, after the close
}

func newFakeHID() *fakeHID {
	return &fakeHID{replies: make(chan []byte, 64), refuse: map[uint16]bool{}, answers: map[uint32]fakeAnswer{}, silent: map[uint16]bool{}}
}

// answer sets the reply of one target to one command: its status and data
func (f *fakeHID) answer(target byte, cmd uint16, status byte, data ...byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[uint32(target)<<16|uint32(cmd)] = fakeAnswer{status: status, data: append([]byte{}, data...)}
}

// notify makes the fake send a notification from a source (the controller or the receiver)
func (f *fakeHID) notify(source byte, id uint16, data ...byte) {
	report := make([]byte, reportSize)
	copy(report, encodeFrame(addrHost, source, 0, typeNotification, append([]byte{byte(id), byte(id >> 8)}, data...)))
	f.replies <- report
}

// Close simulates hid_close: any read or write inside the handle at this moment, or after it, is a use after free
func (f *fakeHID) Close() {
	f.closed.Store(true)
	if f.reading.Load() != 0 || f.writing.Load() != 0 {
		f.misuse.Add(1)
	}
}

func (f *fakeHID) Write(p []byte) (int, error) {
	f.writing.Add(1)
	defer f.writing.Add(-1)
	if f.closed.Load() {
		f.misuse.Add(1)
		return 0, hid.ErrTimeout
	}
	raw := p[1:]
	end := bytes.IndexByte(raw[2:], 0)
	fr, err := parseFrame(raw[:2+end])
	if err != nil || len(fr.payload) < 2 {
		return 0, err
	}
	cmd := uint16(fr.payload[0]) | uint16(fr.payload[1])<<8
	args := append([]byte{}, fr.payload[2:]...)
	f.mu.Lock()
	f.sent = append(f.sent, sentCommand{target: fr.target, cmd: cmd, args: args})
	status := byte(0)
	if f.refuse[cmd] {
		status = 1
	}
	answer, answered := f.answers[uint32(fr.target)<<16|uint32(cmd)]
	if answered {
		status = answer.status
	}
	silent := f.silent[cmd]
	f.mu.Unlock()
	if silent {
		return len(p), nil
	}
	reply := []byte{byte(cmd), byte(cmd >> 8), status}
	if cmd == cmdOpenSession && status == 0 {
		reply = append(reply, 1)
		reply = append(reply, args...)
	}
	if answered && cmd != cmdOpenSession {
		reply = append(reply, answer.data...)
	}
	report := make([]byte, reportSize)
	copy(report, encodeFrame(addrHost, fr.target, fr.session, typeReply, reply))
	f.replies <- report
	return len(p), nil
}

func (f *fakeHID) ReadWithTimeout(p []byte, timeout time.Duration) (int, error) {
	f.reading.Add(1)
	defer f.reading.Add(-1)
	if f.closed.Load() {
		f.misuse.Add(1)
	}
	select {
	case r := <-f.replies:
		return copy(p, r), nil
	case <-time.After(timeout):
		return 0, hid.ErrTimeout
	}
}

// commands returns the commands sent with this id
func (f *fakeHID) commands(cmd uint16) []sentCommand {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sentCommand
	for _, c := range f.sent {
		if c.cmd == cmd {
			out = append(out, c)
		}
	}
	return out
}

// newFakeController returns a connected controller whose transport runs against the fake handle
func newFakeController(t *testing.T) (*Device, *fakeHID) {
	t.Helper()
	f := newFakeHID()
	tr := newTransport(f, nil)
	tr.start()
	d := &Device{Product: productController, Serial: "faketest", Connected: true, ProfileCount: 3, EffectTypes: []int{0, 1, 2, 3, 4, 5, 6, 7},
		Template: templateName, t: tr, stopChan: make(chan struct{})}
	t.Cleanup(func() {
		if tr.shutdown() {
			f.Close()
		}
	})
	return d, f
}

// newFakeReceiver returns a receiver and the connected controller behind it; both talk over one transport that runs
// against the fake handle, like on the real device (the receiver is target 5, the controller target 4)
func newFakeReceiver(t *testing.T) (*Receiver, *Device, *fakeHID) {
	t.Helper()
	f := newFakeHID()
	r := &Receiver{Product: productReceiver, Serial: "fakerx", PollingRate: -1, ControllerConnected: true, IsReceiver: true,
		Template: templateName, stopChan: make(chan struct{})}
	tr := newTransport(f, r.onNotification)
	r.t = tr
	tr.start()
	d := &Device{Product: productController, Serial: "faketest", Connected: true, ProfileCount: 3, EffectTypes: []int{0, 1, 2, 3, 4, 5, 6, 7},
		ModeSwitch: -1, OsSwitch: -1, ReceiverPollingRate: -1, Pairing: newPairingState(), PlayStationLocked: []string{},
		Template: templateName, t: tr, stopChan: make(chan struct{})}
	r.Controller = d
	d.setReceiver(r)
	t.Cleanup(func() {
		if tr.shutdown() {
			f.Close()
		}
	})
	return r, d, f
}

// waitFor polls until the condition holds (notifications are handled on the reader goroutine)
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timeout: %s", what)
}
