package scufomega

import (
	"bytes"
	"errors"
	"testing"
)

// the polling rate write and read of the receiver go to target 5 (never to the controller), with the
// code of the rate as the only argument; the rate is read back and published to the receiver and to the controller
func TestReceiverPollingRateRequests(t *testing.T) {
	for code, name := range ReceiverPollingRates {
		r, d, f := newFakeReceiver(t)
		f.answer(addrReceiver, cmdGetPollRate, 0, byte(code))
		f.answer(addrGamepad, cmdGetPollRate, 0, 3) // the controller keeps its own rate
		if err := d.SetReceiverPollingRate(code); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		w := f.commands(cmdSetPollRate)
		if len(w) != 1 || w[0].target != addrReceiver || !bytes.Equal(w[0].args, []byte{byte(code)}) {
			t.Fatalf("%s: write sent as %+v", name, w)
		}
		rd := f.commands(cmdGetPollRate)
		if len(rd) != 1 || rd[0].target != addrReceiver || len(rd[0].args) != 0 {
			t.Fatalf("%s: read sent as %+v", name, rd)
		}
		if r.PollingRate != code || d.ReceiverPollingRate != code || d.PollingRate != 0 {
			t.Fatalf("%s: receiver %d, controller's view %d, controller rate %d", name, r.PollingRate, d.ReceiverPollingRate, d.PollingRate)
		}
	}
	if len(ReceiverPollingRates) != 4 || ReceiverPollingRates[0] != "125 Hz" || ReceiverPollingRates[3] != "1000 Hz" {
		t.Fatalf("offered rates %v", ReceiverPollingRates)
	}
	// the codes are the ones of the controller's rates
	for code, name := range ReceiverPollingRates {
		if PollingRates[code] != name {
			t.Fatalf("code %d: %q is %q for the controller", code, name, PollingRates[code])
		}
	}
}

// the same through the receiver object
func TestReceiverSetPollingRate(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	f.answer(addrReceiver, cmdGetPollRate, 0, 1)
	if err := r.SetPollingRate(1); err != nil {
		t.Fatal(err)
	}
	if w := f.commands(cmdSetPollRate); len(w) != 1 || w[0].target != addrReceiver || !bytes.Equal(w[0].args, []byte{1}) {
		t.Fatalf("write sent as %+v", w)
	}
	if r.PollingRate != 1 || d.ReceiverPollingRate != 1 {
		t.Fatalf("receiver %d, controller's view %d", r.PollingRate, d.ReceiverPollingRate)
	}
}

// rates the receiver is not offered are refused before anything is sent
func TestReceiverPollingRateValidation(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	for _, rate := range []int{-1, 4, 5, 6, 7, 255, 1000} { // 2000, 4000 and 8000 Hz are for the controller only
		if err := d.SetReceiverPollingRate(rate); !errors.Is(err, ErrReceiverPollingRate) {
			t.Fatalf("device, rate %d: %v", rate, err)
		}
		if err := r.SetPollingRate(rate); !errors.Is(err, ErrReceiverPollingRate) {
			t.Fatalf("receiver, rate %d: %v", rate, err)
		}
	}
	if n := len(f.commands(cmdSetPollRate)); n != 0 {
		t.Fatalf("%d writes for invalid rates", n)
	}
	if r.PollingRate != -1 || d.ReceiverPollingRate != -1 {
		t.Fatal("state changed by a refused write")
	}
}

// a write the receiver refuses, does not answer, or reads back differently is reported and changes nothing
func TestReceiverPollingRateWriteFailures(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	r.setPollingRate(3)

	f.answer(addrReceiver, cmdSetPollRate, 1) // refused
	if err := d.SetReceiverPollingRate(0); !errors.Is(err, ErrReceiverWrite) {
		t.Fatalf("refused write: %v", err)
	}
	f.answer(addrReceiver, cmdSetPollRate, 0)
	f.answer(addrReceiver, cmdGetPollRate, 0, 3) // reports the old rate: not taken
	if err := d.SetReceiverPollingRate(0); !errors.Is(err, ErrReceiverWrite) {
		t.Fatalf("read back differs: %v", err)
	}
	if r.PollingRate != 3 || d.ReceiverPollingRate != 3 {
		t.Fatalf("state changed: receiver %d, controller's view %d", r.PollingRate, d.ReceiverPollingRate)
	}
}

// PlayStation mode: refused, nothing is sent (device and receiver path)
func TestReceiverPollingRateRefusedInPlayStationMode(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPlayStation))
	d.readSwitches()
	if err := d.SetReceiverPollingRate(2); !errors.Is(err, ErrPlayStationMode) {
		t.Fatalf("device: %v", err)
	}
	if err := r.SetPollingRate(2); !errors.Is(err, ErrPlayStationMode) {
		t.Fatalf("receiver: %v", err)
	}
	if n := len(f.commands(cmdSetPollRate)); n != 0 {
		t.Fatalf("%d writes in PlayStation mode", n)
	}
	// back in PC mode
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPC))
	f.answer(addrReceiver, cmdGetPollRate, 0, 2)
	d.readSwitches()
	if err := d.SetReceiverPollingRate(2); err != nil {
		t.Fatalf("PC mode: %v", err)
	}
}

// a controller on the cable has no receiver; one that is not connected is refused; a receiver without a controller
// does not know the platform switch, so its write goes out (and is read back)
func TestReceiverPollingRateWithoutReceiverOrController(t *testing.T) {
	wired, f := newFakeController(t)
	if err := wired.SetReceiverPollingRate(1); !errors.Is(err, ErrNoReceiver) {
		t.Fatalf("wired: %v", err)
	}
	if n := len(f.commands(cmdSetPollRate)); n != 0 {
		t.Fatalf("%d writes without a receiver", n)
	}
	wired.readReceiverPolling() // nothing to read on the cable
	if n := len(f.commands(cmdGetPollRate)); n != 0 {
		t.Fatalf("%d reads without a receiver", n)
	}

	r, d, f := newFakeReceiver(t)
	d.setConnected(false)
	if err := d.SetReceiverPollingRate(1); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("disconnected: %v", err)
	}
	r.mutex.Lock()
	r.ControllerConnected = false
	r.mutex.Unlock()
	f.answer(addrReceiver, cmdGetPollRate, 0, 1)
	if err := r.SetPollingRate(1); err != nil {
		t.Fatalf("receiver without controller: %v", err)
	}
	if r.PollingRate != 1 {
		t.Fatalf("receiver rate %d", r.PollingRate)
	}
}

// the receiver's rate is read from target 5 and published to the controller object
func TestReadReceiverPollingRate(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	f.answer(addrReceiver, cmdGetPollRate, 0, 2)
	r.readPollingRate()
	if r.PollingRate != 2 || d.ReceiverPollingRate != 2 {
		t.Fatalf("receiver %d, controller's view %d", r.PollingRate, d.ReceiverPollingRate)
	}
	// the receiver may report a rate it is not offered; it is shown as read
	f.answer(addrReceiver, cmdGetPollRate, 0, 5)
	d.readReceiverPolling()
	if r.PollingRate != 5 || d.ReceiverPollingRate != 5 {
		t.Fatalf("receiver %d, controller's view %d", r.PollingRate, d.ReceiverPollingRate)
	}
	// no answer or no data: unchanged
	f.answer(addrReceiver, cmdGetPollRate, 3)
	r.readPollingRate()
	f.answer(addrReceiver, cmdGetPollRate, 0)
	r.readPollingRate()
	if r.PollingRate != 5 {
		t.Fatalf("receiver %d", r.PollingRate)
	}
	for _, c := range f.commands(cmdGetPollRate) {
		if c.target != addrReceiver {
			t.Fatalf("read went to target %d", c.target)
		}
	}
	// a controller that connects later takes over what the receiver knows
	late := &Device{ReceiverPollingRate: -1}
	late.setReceiver(r)
	if late.ReceiverPollingRate != 5 || late.rx != r {
		t.Fatalf("late controller: rate %d", late.ReceiverPollingRate)
	}
}

// a refresh reads the receiver's rate, the switches and the pairing state
func TestRefreshInfoReadsNewValues(t *testing.T) {
	r, d, f := newFakeReceiver(t)
	f.answer(addrReceiver, cmdGetPollRate, 0, 1)
	f.answer(addrGamepad, cmdGetPlatformSwitch, 0, byte(OsPlayStation))
	if d.RefreshInfo() != 1 {
		t.Fatal("refresh refused")
	}
	if r.PollingRate != 1 || !d.PlayStationMode || len(f.commands(cmdGetPairingState)) != 1 {
		t.Fatalf("receiver %d, ps %v", r.PollingRate, d.PlayStationMode)
	}
}
