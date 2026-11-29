package scufomega

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

// a start without the explicit confirmation sends nothing, whatever the state of the controller (aborting needs none)
func TestPairingNeedsConfirmation(t *testing.T) {
	d, f := newFakeController(t)
	if err := d.StartPairing(false); !errors.Is(err, ErrPairingNotConfirmed) {
		t.Fatalf("start without confirm: %v", err)
	}
	d.setConnected(false)
	if err := d.StartPairing(false); !errors.Is(err, ErrPairingNotConfirmed) {
		t.Fatalf("start without confirm, not connected: %v", err)
	}
	if n := len(f.commands(cmdPairingRequest)); n != 0 {
		t.Fatalf("%d pairing commands without confirmation", n)
	}
	if err := d.StartPairing(true); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("start with confirm, not connected: %v", err)
	}
	if n := len(f.commands(cmdPairingRequest)); n != 0 {
		t.Fatalf("%d pairing commands while not connected", n)
	}
}

// the pairing request goes to the controller (target 4): operation (0 start, 1 abort), type 0 (RF)
func TestPairingControlRequests(t *testing.T) {
	_, d, f := newFakeReceiver(t)
	if err := d.StartPairing(true); err != nil {
		t.Fatal(err)
	}
	if err := d.AbortPairing(true); err != nil {
		t.Fatal(err)
	}
	sent := f.commands(cmdPairingRequest)
	if len(sent) != 2 || sent[0].target != addrGamepad || sent[1].target != addrGamepad ||
		!bytes.Equal(sent[0].args, []byte{0, 0}) || !bytes.Equal(sent[1].args, []byte{1, 0}) {
		t.Fatalf("pairing commands %+v", sent)
	}
	for _, c := range sent {
		if c.target == addrReceiver {
			t.Fatal("pairing went to the receiver")
		}
	}
	if d.PairingSupported == nil || !*d.PairingSupported {
		t.Fatal("an accepted command did not mark pairing as supported")
	}
	// start shows "started" until the notification comes, abort turns a started pairing into "aborted"
	if st := d.PairingStatus(); st.Type != PairingTypeRF || st.State != PairingAborted || st.Since.IsZero() {
		t.Fatalf("state after abort %+v", st)
	}
	if err := d.StartPairing(true); err != nil {
		t.Fatal(err)
	}
	if st := d.PairingStatus(); st.State != PairingStarted {
		t.Fatalf("state after start %+v", st)
	}
}

// an abort with nothing in progress is sent but does not invent a state
func TestPairingAbortWithoutPairing(t *testing.T) {
	d, f := newFakeController(t)
	d.Pairing = newPairingState()
	if err := d.AbortPairing(true); err != nil {
		t.Fatal(err)
	}
	if n := len(f.commands(cmdPairingRequest)); n != 1 {
		t.Fatalf("%d commands", n)
	}
	if st := d.PairingStatus(); st.State != PairingIdle || st.Type != PairingTypeNone {
		t.Fatalf("state %+v", st)
	}
}

// a controller that does not take the command over this connection is reported cleanly and nothing else changes
func TestPairingRefusedByController(t *testing.T) {
	d, f := newFakeController(t)
	d.Pairing = newPairingState()

	f.answer(addrGamepad, cmdPairingRequest, statusUnsupported)
	if err := d.StartPairing(true); !errors.Is(err, ErrPairingUnsupported) {
		t.Fatalf("unsupported: %v", err)
	}
	if d.PairingSupported == nil || *d.PairingSupported {
		t.Fatal("pairing not marked as unsupported")
	}
	if st := d.PairingStatus(); st.State != PairingIdle {
		t.Fatalf("state after a refusal %+v", st)
	}

	f.answer(addrGamepad, cmdPairingRequest, 5) // a status other than success and unsupported
	err := d.StartPairing(true)
	if !errors.Is(err, ErrPairingRefused) || errors.Is(err, ErrPairingUnsupported) || !strings.Contains(err.Error(), "status 5") {
		t.Fatalf("refused: %v", err)
	}
	if err := d.AbortPairing(true); !errors.Is(err, ErrPairingRefused) {
		t.Fatalf("abort refused: %v", err)
	}
	if st := d.PairingStatus(); st.State != PairingIdle {
		t.Fatalf("state after refusals %+v", st)
	}
}

// no reply at all
func TestPairingNoAnswer(t *testing.T) {
	d, f := newFakeController(t)
	d.Pairing = newPairingState()
	f.mu.Lock()
	f.silent[cmdPairingRequest] = true
	f.mu.Unlock()
	if err := d.StartPairing(true); !errors.Is(err, ErrPairingNoAnswer) {
		t.Fatalf("no answer: %v", err)
	}
	if st := d.PairingStatus(); st.State != PairingIdle {
		t.Fatalf("state %+v", st)
	}
}

// pairing notification: pairing type (u8), state (u8); only the RF pairing is tracked
func TestPairingNotification(t *testing.T) {
	d := &Device{Pairing: newPairingState()}
	for state, name := range PairingStates {
		before := time.Now()
		d.handleNotification(evtPairingChanged, []byte{PairingTypeRF, byte(state)})
		st := d.PairingStatus()
		if st.Type != PairingTypeRF || st.State != state || st.Since.Before(before) {
			t.Fatalf("%s: state %+v", name, st)
		}
	}
	if PairingStates[0] != "Started" || PairingStates[1] != "Paired" || PairingStates[2] != "Aborted" ||
		PairingStates[3] != "Failed" || PairingStates[4] != "Timed out" || len(PairingStates) != 5 {
		t.Fatalf("states %v", PairingStates)
	}

	d.handleNotification(evtPairingChanged, []byte{PairingTypeRF, PairingPaired})
	last := d.PairingStatus()
	for _, data := range [][]byte{nil, {0}, {1, PairingFailed}, {2, PairingFailed}, {255, PairingFailed}, {PairingTypeRF, 5}, {PairingTypeRF, 255}} {
		d.handleNotification(evtPairingChanged, data)
		if st := d.PairingStatus(); st != last {
			t.Fatalf("data % x changed the state to %+v", data, st)
		}
	}
}

// the notification reaches the controller through the transport, from the controller and from the receiver
func TestPairingNotificationThroughReceiver(t *testing.T) {
	_, d, f := newFakeReceiver(t)
	f.notify(addrGamepad, evtPairingChanged, PairingTypeRF, PairingStarted)
	waitFor(t, "started", func() bool { return d.PairingStatus().State == PairingStarted })
	f.notify(addrGamepad, evtPairingChanged, PairingTypeRF, PairingPaired)
	waitFor(t, "paired", func() bool { return d.PairingStatus().State == PairingPaired })
	f.notify(addrReceiver, evtPairingChanged, PairingTypeRF, PairingTimedOut)
	waitFor(t, "timed out", func() bool { return d.PairingStatus().State == PairingTimedOut })
	f.notify(addrGamepad, evtPairingChanged, 2, PairingFailed) // another pairing type: ignored
	f.notify(addrGamepad, evtPairingChanged, PairingTypeRF, PairingFailed)
	waitFor(t, "failed", func() bool { return d.PairingStatus().State == PairingFailed })
}

// the pairing state read (no arguments): data[0] = the pairing type in progress, 255 = none
func TestReadPairing(t *testing.T) {
	d, f := newFakeController(t)
	d.Pairing = newPairingState()

	f.answer(addrGamepad, cmdGetPairingState, 0, PairingTypeNone)
	d.readPairing()
	sent := f.commands(cmdGetPairingState)
	if len(sent) != 1 || sent[0].target != addrGamepad || len(sent[0].args) != 0 {
		t.Fatalf("read sent as %+v", sent)
	}
	if st := d.PairingStatus(); st.Type != PairingTypeNone || st.State != PairingIdle {
		t.Fatalf("nothing pairing: %+v", st)
	}

	f.answer(addrGamepad, cmdGetPairingState, 0, PairingTypeRF)
	d.readPairing()
	if st := d.PairingStatus(); st.Type != PairingTypeRF || st.State != PairingStarted {
		t.Fatalf("pairing in progress: %+v", st)
	}
	// a pairing that was shown as started and is not in progress any more is cleared
	f.answer(addrGamepad, cmdGetPairingState, 0, PairingTypeNone)
	d.readPairing()
	if st := d.PairingStatus(); st.State != PairingIdle {
		t.Fatalf("stale started state stays: %+v", st)
	}
	// the result of a finished pairing stays
	d.handlePairingNotification([]byte{PairingTypeRF, PairingPaired})
	d.readPairing()
	if st := d.PairingStatus(); st.State != PairingPaired {
		t.Fatalf("finished pairing lost: %+v", st)
	}
	// reading never marks pairing as supported, status 3 marks it as unsupported
	if d.PairingSupported != nil {
		t.Fatal("a read decided about support")
	}
	f.answer(addrGamepad, cmdGetPairingState, statusUnsupported)
	d.readPairing()
	if d.PairingSupported == nil || *d.PairingSupported {
		t.Fatal("status 3 did not mark pairing as unsupported")
	}
	// no data: nothing changes
	f.answer(addrGamepad, cmdGetPairingState, 0)
	d.readPairing()
	if st := d.PairingStatus(); st.State != PairingPaired {
		t.Fatalf("state %+v", st)
	}
}

func TestRefreshPairing(t *testing.T) {
	d, f := newFakeController(t)
	d.Pairing = newPairingState()
	f.answer(addrGamepad, cmdGetPairingState, 0, PairingTypeRF)
	st, err := d.RefreshPairing()
	if err != nil || st.State != PairingStarted {
		t.Fatalf("%+v %v", st, err)
	}
	d.setConnected(false)
	if _, err := d.RefreshPairing(); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("not connected: %v", err)
	}
}

// the state of a controller whose Pairing was never set reads as idle
func TestPairingStatusWithoutState(t *testing.T) {
	d := &Device{}
	if st := d.PairingStatus(); st.Type != PairingTypeNone || st.State != PairingIdle {
		t.Fatalf("%+v", st)
	}
}

// aborting is the safe direction: it is sent without a confirmation
func TestPairingAbortNeedsNoConfirmation(t *testing.T) {
	d, f := newFakeController(t)
	if err := d.AbortPairing(false); err != nil {
		t.Fatalf("abort without confirm: %v", err)
	}
	if n := len(f.commands(cmdPairingRequest)); n != 1 {
		t.Fatalf("%d pairing commands, want the abort", n)
	}
}
