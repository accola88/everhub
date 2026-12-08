package sabrev3pro

// License: GPL-3.0 or later

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"sync"
)

const (
	setProperty           = 0x01
	propertyOperatingMode = 3
	selfOperated          = 1
	hostControlled        = 2
)

var pollingRates = [...]int{0, 125, 250, 500, 1000, 2000, 4000, 8000}

// Driver controls one wired mouse or one receiver via its command interface.
// Use one Driver per device and close the caller-owned transport after use.
type Driver struct {
	mu        sync.Mutex
	transport Transport
	productID uint16
	owned     *hidConnection
	modelRead bool // the model of the current mouse was asked (guarded by mu)
}

func New(transport Transport, productID uint16) (*Driver, error) {
	if !supported(productID) {
		return nil, fmt.Errorf("unsupported SABRE v3 product %04x", productID)
	}
	if transport == nil {
		return nil, errors.New("missing HID transport")
	}
	return &Driver{transport: transport, productID: productID}, nil
}

// ReadInfo reads the device information. The model of a mouse is asked once, when it appears (again after it was gone
// from the receiver, another mouse may have been paired).
func (d *Driver) ReadInfo() (Info, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	info, err := readInfoWith(d.transport, d.productID, !d.modelRead)
	if err == nil {
		d.modelRead = info.Mouse != nil
	}
	return info, err
}

// ReadLive reads what changes on its own (active DPI stage, battery) and whether the mouse is linked: the monitor's
// poll, much smaller than ReadInfo
func (d *Driver) ReadLive() (Live, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return ReadLive(d.transport, d.productID)
}

// ReadLink tells whether a mouse is linked: for a receiver one session at the receiver itself, nothing over the radio
func (d *Driver) ReadLink() (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return ReadLink(d.transport, d.productID)
}

// SetDPI changes the stored value for a stage. Stages 0–4 are regular and
// stage 5 is sniper. The stage enable mask and colors are preserved.
func (d *Driver) SetDPI(stage int, dpi uint32) error {
	if stage < 0 || stage > 5 || dpi < 100 || dpi > 42000 {
		return errors.New("DPI requires stage 0–5 and value 100–42000")
	}
	return d.configure(true, func(address, session byte) error {
		return d.writeAndVerify(address, session, propertyFirstDPI+uint16(stage), dpi)
	})
}

// SetActiveDPI selects an enabled regular stage (0–4).
func (d *Driver) SetActiveDPI(stage int) error {
	if stage < 0 || stage > 4 {
		return errors.New("active DPI stage must be 0–4")
	}
	return d.configure(true, func(address, session byte) error {
		mask, err := readProperty(d.transport, address, session, propertyDPIEnabled)
		if err != nil {
			return err
		}
		if binary.LittleEndian.Uint32(mask)&(1<<stage) == 0 {
			return fmt.Errorf("DPI stage %d is disabled", stage)
		}
		return d.writeAndVerify(address, session, propertyActiveDPI, uint32(stage))
	})
}

// SetPollingRate configures the USB polling rate of a wired mouse or the
// wireless polling rate via a receiver. A USB reconnect can interrupt the
// acknowledgement. In that case reopen the device and use ReadInfo to verify.
func (d *Driver) SetPollingRate(hz int) error {
	code := slices.Index(pollingRates[:], hz)
	if code <= 0 {
		return fmt.Errorf("unsupported polling rate %d Hz", hz)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	previous, attempted, err := d.setPollingCode(code)
	if !attempted || d.owned == nil || (err == nil && !IsMouse(d.productID)) {
		return err
	}
	actual, reconnectErr := d.pollingCodeAfterReconnect()
	if reconnectErr != nil {
		return errors.Join(err, reconnectErr)
	}
	if actual == code {
		return nil
	}
	if actual != previous {
		return errors.Join(fmt.Errorf("SABRE polling rate changed to unexpected code %d after reconnect", actual), err)
	}

	// The wired mouse can disconnect before committing the write. Retry
	// once, and only after confirming the setting is still the old one.
	_, attempted, retryErr := d.setPollingCode(code)
	if !attempted || (retryErr == nil && !IsMouse(d.productID)) {
		return retryErr
	}
	actual, reconnectErr = d.pollingCodeAfterReconnect()
	if reconnectErr != nil {
		return errors.Join(retryErr, reconnectErr)
	}
	if actual != code {
		return errors.Join(fmt.Errorf("SABRE polling rate read back as code %d after retry", actual), retryErr)
	}
	return nil
}

func (d *Driver) setPollingCode(code int) (previous int, attempted bool, result error) {
	err := d.configureLocked(false, func(address, session byte) error {
		rate, err := readProperty(d.transport, address, session, propertyPollingRate)
		if err != nil {
			return err
		}
		previous = int(binary.LittleEndian.Uint32(rate))
		if previous == code {
			return nil
		}
		attempted = true
		if err := d.writeProperty(address, session, propertyPollingRate, uint32(code)); err != nil {
			return err
		}
		return d.verifyProperty(address, session, propertyPollingRate, uint32(code))
	})
	return previous, attempted, err
}

func (d *Driver) configure(mouse bool, run func(address, session byte) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.configureLocked(mouse, run)
}

func (d *Driver) configureLocked(mouse bool, run func(address, session byte) error) error {
	if d.transport == nil {
		return errors.New("SABRE driver is closed or disconnected")
	}
	var address byte
	if mouse && d.productID == ReceiverID {
		err := withSession(d.transport, 0, func(session byte) (err error) {
			address, err = radioAddress(d.transport, session)
			return err
		})
		if err != nil {
			return err
		}
		if address == 0 {
			return errors.New("no SABRE mouse connected to the receiver")
		}
	}
	return withSession(d.transport, address, func(session byte) (err error) {
		mode, err := readProperty(d.transport, address, session, propertyOperatingMode)
		if err != nil {
			return err
		}
		switch current := binary.LittleEndian.Uint32(mode); {
		case current == hostControlled && d.productID == ReceiverID && !mouse:
			// The receiver can already report host mode in a fresh session.
			return run(address, session)
		case current != selfOperated:
			return fmt.Errorf("SABRE configuration unavailable in operating mode %d; close other configuration tools", current)
		}
		if err = d.writeProperty(address, session, propertyOperatingMode, hostControlled); err != nil {
			return err
		}
		defer func() {
			if restore := d.writeProperty(address, session, propertyOperatingMode, selfOperated); restore != nil {
				err = errors.Join(err, fmt.Errorf("restore operating mode: %w", restore))
			}
		}()
		return run(address, session)
	})
}

func (d *Driver) writeProperty(address, session byte, property uint16, value uint32) error {
	var args [6]byte
	binary.LittleEndian.PutUint16(args[:2], property)
	binary.LittleEndian.PutUint32(args[2:], value)
	if _, err := exchange(d.transport, address, session, setProperty, args[:]); err != nil {
		return fmt.Errorf("set Bragi property %d at address %d: %w", property, address, err)
	}
	return nil
}

func (d *Driver) writeAndVerify(address, session byte, property uint16, value uint32) error {
	current, err := readProperty(d.transport, address, session, property)
	if err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(current) == value {
		return nil
	}
	if err := d.writeProperty(address, session, property, value); err != nil {
		return err
	}
	return d.verifyProperty(address, session, property, value)
}

func (d *Driver) verifyProperty(address, session byte, property uint16, value uint32) error {
	current, err := readProperty(d.transport, address, session, property)
	if err != nil {
		return err
	}
	if actual := binary.LittleEndian.Uint32(current); actual != value {
		return fmt.Errorf("Bragi property %d read back %d after writing %d", property, actual, value)
	}
	return nil
}
