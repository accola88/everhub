package k100

// EverHub: the first exchange with the keyboard when it starts (fork file, hook in Init, see docs/FORK.md).
//
// Upstream switches the keyboard to software mode, activates its LED ports and reads the firmware version with
// blocking reads and logger.Fatal on an error. A keyboard that does not answer (seen right after a service restart)
// then keeps its start waiting forever, and when it is unplugged the failed read ends the whole service with every
// other device. Here:
//   - the start first waits forkModePause before it switches the keyboard to software mode, so a stop (which switches it
//     to hardware mode) and the next start do not switch it back and forth within the same second;
//   - every answer has a time limit (forkReadLimit); answers still waiting from an earlier request are dropped before
//     every request (the answers carry nothing that matches them to their request);
//   - a firmware answer of 0.0.0 (no K100 has it; an earlier answer read in its place) waits for the next answer once,
//     and without a version in it the attempt failed;
//   - after a successful start answers still on the way are dropped, so upstream's transfers that follow read their own;
//   - a failed exchange is tried once more after forkRetryPause;
//   - a keyboard that still does not answer is switched back to hardware mode (best effort), closed and skipped.
//     Plugging it in again starts it again.
// The rest of the driver (and its operation after the start) is upstream's.

import (
	"OpenLinkHub/src/logger"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// forkHid is the part of the HID device the start uses (*hid.Device; a fake in the tests)
type forkHid interface {
	Write(p []byte) (int, error)
	ReadWithTimeout(p []byte, timeout time.Duration) (int, error)
	Close() error
}

var (
	forkModePause  = 1500 * time.Millisecond                           // wait before the switch to software mode
	forkReadLimit  = 2 * time.Second                                   // time limit of every answer
	forkRetryPause = time.Second                                       // before the second attempt
	forkLedSettle  = time.Duration(transferTimeout) * time.Millisecond // upstream's pause after activating the LED ports
	forkDrainLimit = 50 * time.Millisecond                             // a late answer still waiting is read within this
	forkStartTries = 2
)

// forkStart runs software mode, LED ports and firmware version (upstream's setSoftwareMode, initLeds and
// getDeviceFirmware). false: the keyboard did not answer and was closed; Init returns nil (no device).
func (d *Device) forkStart(dev forkHid) bool {
	time.Sleep(forkModePause)
	for try := 1; try <= forkStartTries; try++ {
		if try > 1 {
			time.Sleep(forkRetryPause)
			forkDrain(dev, forkDrainLimit) // an answer of the failed attempt may still arrive
		}
		err := d.forkHandshake(dev)
		if err == nil {
			forkDrain(dev, forkDrainLimit) // upstream's transfer reads the first report after its request
			return true
		}
		logger.Log(logger.Fields{"error": err, "serial": d.Serial, "attempt": try}).Warn("Keyboard did not answer while starting")
	}

	// back to hardware mode, so the keyboard works without the service
	_, _ = d.forkTransfer(dev, cmdHardwareMode)
	if err := dev.Close(); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial}).Error("Unable to close HID device")
	}
	logger.Log(logger.Fields{"serial": d.Serial, "product": d.Product}).Error("Keyboard did not answer while starting and was skipped. Plug it in again to retry")
	return false
}

// forkHandshake is one attempt of the start exchange
func (d *Device) forkHandshake(dev forkHid) error {
	if _, err := d.forkTransfer(dev, cmdSoftwareMode); err != nil {
		return fmt.Errorf("software mode: %w", err)
	}
	if _, err := d.forkTransfer(dev, cmdActivateLed); err != nil {
		return fmt.Errorf("LED ports: %w", err)
	}
	time.Sleep(forkLedSettle)
	fw, err := d.forkTransfer(dev, cmdGetFirmware)
	if err != nil {
		return fmt.Errorf("firmware: %w", err)
	}
	if forkNoVersion(fw) { // a late answer of an earlier request came first, the firmware answer may follow
		if fw, err = forkRead(dev); err != nil || forkNoVersion(fw) {
			return errors.New("firmware: no version in the answers")
		}
	}
	v1, v2, v3 := int(fw[3]), int(fw[4]), int(binary.LittleEndian.Uint16(fw[5:7]))
	d.Firmware = fmt.Sprintf("%d.%d.%d", v1, v2, v3)
	return nil
}

// forkNoVersion: the answer has no firmware version in it
func forkNoVersion(fw []byte) bool {
	return fw[3] == 0 && fw[4] == 0 && fw[5] == 0 && fw[6] == 0
}

// forkTransfer is upstream's transfer (same report, same lock) with a time limit for the answer
func (d *Device) forkTransfer(dev forkHid, endpoint []byte) ([]byte, error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()

	bufferW := make([]byte, bufferSizeWrite)
	bufferW[1] = 0x08
	copy(bufferW[headerSize:headerSize+len(endpoint)], endpoint)

	forkDrain(dev, 0)
	if _, err := dev.Write(bufferW); err != nil {
		return nil, err
	}
	return forkRead(dev)
}

// forkRead reads one answer within forkReadLimit
func forkRead(dev forkHid) ([]byte, error) {
	bufferR := make([]byte, bufferSize)
	n, err := dev.ReadWithTimeout(bufferR, forkReadLimit)
	if err != nil {
		return nil, err
	}
	if n < 7 {
		return nil, errors.New("answer too short")
	}
	return bufferR, nil
}

// forkDrain drops answers that arrived after their time limit, so the next answer read belongs to the next request
// (limit 0: only what is already there)
func forkDrain(dev forkHid, limit time.Duration) {
	buf := make([]byte, bufferSize)
	for i := 0; i < 16; i++ {
		if n, err := dev.ReadWithTimeout(buf, limit); err != nil || n == 0 {
			return
		}
	}
}
