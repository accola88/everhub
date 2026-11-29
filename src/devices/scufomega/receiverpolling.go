package scufomega

// Polling rate of the receiver. The receiver has a polling rate of its own (how often it reports the controller to the
// PC), separate from the one of the controller on the cable: cmdGetPollRate and cmdSetPollRate are the same commands,
// sent to the receiver (target 5) instead of the controller (target 4). The codes are the ones of the
// controller (PollingRates); the receiver is offered 125 / 250 / 500 / 1000 Hz. Like the controller's rate it can only
// be changed in PC mode.
//
// A controller that sits behind the receiver reaches it through the shared transport; a controller on the cable has no
// receiver (ErrNoReceiver).

import (
	"OpenLinkHub/src/logger"
	"errors"
)

// ReceiverPollingRates are the polling rates offered for the receiver, by value (the codes of PollingRates)
var ReceiverPollingRates = map[int]string{0: "125 Hz", 1: "250 Hz", 2: "500 Hz", 3: "1000 Hz"}

// Reasons the receiver's polling rate is not changed; the UI shows their text
var (
	// ErrReceiverPollingRate: the rate is not one of ReceiverPollingRates
	ErrReceiverPollingRate = errors.New("invalid receiver polling rate")
	// ErrNoReceiver: the controller is not reached through a receiver
	ErrNoReceiver = errors.New("the controller is not connected through a receiver")
	// ErrReceiverWrite: the receiver did not take the rate (no answer, refused, or it reports another value)
	ErrReceiverWrite = errors.New("the receiver did not accept the polling rate")
)

// readPollingRate reads the polling rate of the receiver and publishes it (also to the controller behind it)
func (r *Receiver) readPollingRate() {
	data, err := r.t.command(addrReceiver, cmdGetPollRate)
	if err != nil || len(data) < 1 {
		return
	}
	r.setPollingRate(int(data[0]))
}

// setPollingRate stores the receiver's polling rate and tells the controller object that uses the receiver
func (r *Receiver) setPollingRate(rate int) {
	r.mutex.Lock()
	r.PollingRate = rate
	ctrl := r.Controller
	r.mutex.Unlock()
	if ctrl != nil {
		ctrl.mutex.Lock()
		ctrl.ReceiverPollingRate = rate
		ctrl.mutex.Unlock()
	}
}

// writePollingRate sends the rate to the receiver and reads it back; nothing is checked about the controller's mode
func (r *Receiver) writePollingRate(rate int) error {
	if !inMap(ReceiverPollingRates, rate) {
		return ErrReceiverPollingRate
	}
	if r.exit.Load() {
		return ErrReceiverWrite
	}
	if !writeVerifiedOn(r.t, addrReceiver, r.Serial, cmdSetPollRate, cmdGetPollRate, nil, []byte{byte(rate)}) {
		return ErrReceiverWrite
	}
	r.setPollingRate(rate)
	return nil
}

// SetPollingRate changes the polling rate of the receiver and reads it back. It is refused while the linked controller
// is in PlayStation mode (nothing is sent); without a linked controller the platform switch is not known and the
// write goes out, the read-back tells whether it took effect.
func (r *Receiver) SetPollingRate(rate int) error {
	if !inMap(ReceiverPollingRates, rate) {
		return ErrReceiverPollingRate
	}
	r.mutex.Lock()
	ctrl, linked := r.Controller, r.ControllerConnected
	r.mutex.Unlock()
	if linked && ctrl != nil {
		if err := ctrl.Locked("receiverPollingRate"); err != nil {
			logger.Log(logger.Fields{"serial": r.Serial}).Warn("Receiver polling rate refused: controller is in PlayStation mode")
			return err
		}
	}
	return r.writePollingRate(rate)
}

// SetReceiverPollingRate changes the polling rate of the receiver this controller is connected through; refused in
// PlayStation mode and on the cable
func (d *Device) SetReceiverPollingRate(rate int) error {
	if !inMap(ReceiverPollingRates, rate) {
		return ErrReceiverPollingRate
	}
	d.mutex.Lock()
	rx := d.rx
	d.mutex.Unlock()
	if rx == nil {
		return ErrNoReceiver
	}
	if !d.isConnected() {
		return ErrNotConnected
	}
	if err := d.Locked("receiverPollingRate"); err != nil {
		logger.Log(logger.Fields{"serial": d.Serial}).Warn("Receiver polling rate refused: controller is in PlayStation mode")
		return err
	}
	return rx.writePollingRate(rate)
}

// readReceiverPolling reads the polling rate of the receiver behind this controller (nothing on the cable)
func (d *Device) readReceiverPolling() {
	d.mutex.Lock()
	rx := d.rx
	d.mutex.Unlock()
	if rx != nil {
		rx.readPollingRate()
	}
}

// setReceiver ties the controller object to the receiver it is reached through and takes over what the receiver
// knows of its polling rate
func (d *Device) setReceiver(r *Receiver) {
	r.mutex.Lock()
	rate := r.PollingRate
	r.mutex.Unlock()
	d.mutex.Lock()
	d.rx = r
	d.ReceiverPollingRate = rate
	d.mutex.Unlock()
}
