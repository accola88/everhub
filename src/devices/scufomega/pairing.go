package scufomega

// Pairing of the controller with a receiver (RF). cmdPairingRequest goes to the controller (target 4) with the
// arguments operation (0 start, 1 abort) and pairing type (0 RF); cmdGetPairingState (no arguments) answers the
// pairing type that is in progress (255 = none); evtPairingChanged carries the type (u8) and the state (u8) of a
// pairing.
//
// A pairing replaces the link of the controller, so the driver only starts one on an explicit, confirmed request (the
// confirm flag is part of the call, not only of the API). The command may not be available over every connection (cable,
// receiver): a controller that answers with a status other than success is reported as such (ErrPairingUnsupported for
// the unsupported status, ErrPairingRefused for the others) and nothing else is changed. Pairing of other types
// (Bluetooth) is not offered; notifications of other types are ignored.

import (
	"OpenLinkHub/src/logger"
	"errors"
	"fmt"
	"time"
)

const (
	cmdPairingRequest  = uint16(34)
	cmdGetPairingState = uint16(35)

	evtPairingChanged = uint16(18)

	pairingOpStart = byte(0)
	pairingOpAbort = byte(1)

	// PairingTypeRF is the receiver pairing; PairingTypeNone is what the pairing state read reports when nothing is pairing
	PairingTypeRF   = 0
	PairingTypeNone = 255
)

// PairingStates are the states a pairing reports, by value
var PairingStates = map[int]string{0: "Started", 1: "Paired", 2: "Aborted", 3: "Failed", 4: "Timed out"}

// pairing states
const (
	PairingStarted  = 0
	PairingPaired   = 1
	PairingAborted  = 2
	PairingFailed   = 3
	PairingTimedOut = 4
	// PairingIdle is the state while no pairing was started or reported
	PairingIdle = -1
)

// PairingState is the last state of the receiver pairing. A published PairingState is never changed in place.
type PairingState struct {
	Type  int       // PairingTypeRF, PairingTypeNone when nothing is pairing
	State int       // PairingStates, PairingIdle when no state was reported yet
	Since time.Time // when it changed
}

// Reasons a pairing request is not carried out; the UI shows their text
var (
	// ErrPairingNotConfirmed: the request did not carry the explicit confirmation (nothing was sent)
	ErrPairingNotConfirmed = errors.New("pairing needs an explicit confirmation")
	// ErrPairingUnsupported: the controller answers that it does not support the command here
	ErrPairingUnsupported = errors.New("the controller does not support pairing over this connection")
	// ErrPairingRefused: the controller answered with another status than success
	ErrPairingRefused = errors.New("the controller refused the pairing command")
	// ErrPairingNoAnswer: the controller did not answer the command
	ErrPairingNoAnswer = errors.New("the controller did not answer the pairing command")
)

// ErrNotConnected: the controller is not reachable
var ErrNotConnected = errors.New("controller not connected")

// newPairingState is the state of a controller that was not paired in this session
func newPairingState() *PairingState {
	return &PairingState{Type: PairingTypeNone, State: PairingIdle}
}

// handlePairingNotification stores evtPairingChanged; only the RF pairing is tracked
func (d *Device) handlePairingNotification(data []byte) {
	if len(data) < 2 {
		return
	}
	typ, state := int(data[0]), int(data[1])
	if typ != PairingTypeRF || !inMap(PairingStates, state) {
		return
	}
	d.mutex.Lock()
	d.Pairing = &PairingState{Type: typ, State: state, Since: time.Now()}
	d.mutex.Unlock()
}

// readPairing reads which pairing is in progress (on connect and on a refresh). A pairing that was shown as started
// but is not in progress any more is cleared; the state of a finished one stays.
func (d *Device) readPairing() {
	data, err := d.t.command(addrGamepad, cmdGetPairingState)
	if err != nil {
		var se *statusError
		if errors.As(err, &se) && se.status == statusUnsupported {
			d.setPairingSupported(false)
		}
		return
	}
	if len(data) < 1 {
		return
	}
	d.mutex.Lock()
	defer d.mutex.Unlock()
	switch typ := int(data[0]); {
	case typ == PairingTypeRF:
		if d.Pairing == nil || d.Pairing.State != PairingStarted {
			d.Pairing = &PairingState{Type: typ, State: PairingStarted, Since: time.Now()}
		}
	case d.Pairing != nil && d.Pairing.State == PairingStarted:
		d.Pairing = newPairingState()
	}
}

func (d *Device) setPairingSupported(v bool) {
	d.mutex.Lock()
	d.PairingSupported = &v
	d.mutex.Unlock()
}

// PairingStatus returns the current pairing state
func (d *Device) PairingStatus() PairingState {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if d.Pairing == nil {
		return *newPairingState()
	}
	return *d.Pairing
}

// RefreshPairing reads the pairing state from the controller (read only) and returns it
func (d *Device) RefreshPairing() (PairingState, error) {
	if !d.isConnected() {
		return d.PairingStatus(), ErrNotConnected
	}
	d.readPairing()
	return d.PairingStatus(), nil
}

// StartPairing starts the RF pairing of the controller. confirm must be true: without it nothing is sent.
func (d *Device) StartPairing(confirm bool) error {
	return d.pairingControl(pairingOpStart, confirm)
}

// AbortPairing aborts the RF pairing that is in progress. Aborting is the safe direction and needs no confirmation (the
// parameter only keeps the signature of StartPairing).
func (d *Device) AbortPairing(_ bool) error {
	return d.pairingControl(pairingOpAbort, true)
}

func (d *Device) pairingControl(op byte, confirm bool) error {
	if !confirm {
		return ErrPairingNotConfirmed
	}
	if !d.isConnected() {
		return ErrNotConnected
	}
	sent := time.Now()
	if _, err := d.t.write(addrGamepad, cmdPairingRequest, op, byte(PairingTypeRF)); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial, "operation": op}).Warn("Pairing command not accepted")
		var se *statusError
		if errors.As(err, &se) {
			if se.status == statusUnsupported {
				d.setPairingSupported(false)
				return ErrPairingUnsupported
			}
			return fmt.Errorf("%w (status %d)", ErrPairingRefused, se.status)
		}
		return ErrPairingNoAnswer
	}
	d.setPairingSupported(true)
	// the controller accepted the command: show the state until its notification arrives (a notification that came
	// in between is newer and stays)
	d.mutex.Lock()
	defer d.mutex.Unlock()
	fresh := d.Pairing == nil || d.Pairing.Since.Before(sent)
	switch {
	case op == pairingOpStart && fresh:
		d.Pairing = &PairingState{Type: PairingTypeRF, State: PairingStarted, Since: time.Now()}
	case op == pairingOpAbort && fresh && d.Pairing != nil && d.Pairing.State == PairingStarted:
		d.Pairing = &PairingState{Type: PairingTypeRF, State: PairingAborted, Since: time.Now()}
	}
	return nil
}
