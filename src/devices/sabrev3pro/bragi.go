package sabrev3pro

// License: GPL-3.0 or later

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"strings"
	"syscall"
	"time"
)

const (
	VendorID uint16 = 0x1b1c
	MouseID  uint16 = 0x2b3f // SABRE v3 PRO PureVector Ultralight Ergo on its cable
	// SymmetricMouseID is the symmetrical SABRE v3 PRO PureVector on its cable: the same properties and button files
	SymmetricMouseID uint16 = 0x2b43
	ReceiverID       uint16 = 0x2b42
	Interface               = 1

	reportSize      = 64
	responseTimeout = 2 * time.Second
	getProperty     = 0x02
	sessionControl  = 0x1b

	propertyPollingRate = 1
	propertyBattery     = 15
	propertyFirmware    = 19
	propertyFirstDPI    = 24
	propertyActiveDPI   = 30
	propertyDPIEnabled  = 31
	propertyRadioSlots  = 54
	propertyVersion     = 261
	propertyProductID   = 18 // the model a mouse reports (also behind the receiver)
)

// Transport is the command interface on a SABRE v3 mouse or receiver.
type Transport interface {
	Write([]byte) (int, error)
	ReadWithTimeout([]byte, time.Duration) (int, error)
}

type Info struct {
	BragiMajor, BragiMinor byte
	Firmware               string
	PollingHz              int
	Mouse                  *MouseInfo
}

type MouseInfo struct {
	ProductID       uint16 // the model the mouse reports (MouseID, SymmetricMouseID ...), 0 when it does not tell
	Firmware        string
	BatteryPermille *uint32
	DPI             [6]uint32
	ActiveDPI       uint32
	DPIEnableMask   uint32
}

// Live is what changes while the mouse is in use: the monitor reads this every few seconds, ReadInfo only now and then.
type Live struct {
	Linked          bool    // a mouse answers: always true on the cable, behind a receiver only while the mouse is linked
	BatteryPermille *uint32 // behind a receiver only
	ActiveDPI       uint32
}

// ReadLive reads the small set the monitor polls: the active DPI stage (the mouse's own stage button changes it) and,
// behind a receiver, the battery. The receiver is asked which radio address the mouse has first, and a receiver
// without a linked mouse is not asked for anything else: nothing goes over the radio then. A read goes through a
// session like all others (only these properties, 3 exchanges on the cable, 3 + 4 behind a receiver of which only the
// 4 go over the radio). The caller must own the transport exclusively for the duration of this call.
func ReadLive(device Transport, productID uint16) (live Live, err error) {
	if device == nil {
		return live, errors.New("missing HID transport")
	}
	if !supported(productID) {
		return live, fmt.Errorf("unsupported SABRE v3 product %04x", productID)
	}
	var address byte
	if productID == ReceiverID {
		address, err = readRadioAddress(device)
		if err != nil || address == 0 {
			return live, err
		}
	}
	live.Linked = true
	err = withSession(device, address, func(session byte) error {
		if productID == ReceiverID {
			battery, err := readBattery(device, address, session)
			if err != nil {
				return err
			}
			live.BatteryPermille = &battery
		}
		active, err := readProperty(device, address, session, propertyActiveDPI)
		if err != nil {
			return err
		}
		live.ActiveDPI = binary.LittleEndian.Uint32(active)
		return nil
	})
	return live, err
}

// ReadLink tells whether a mouse is linked. A receiver is asked for its radio slots only (3 exchanges, all of them at
// the receiver: nothing goes over the radio); a mouse on the cable is always there and nothing is sent. The caller must
// own the transport exclusively for the duration of this call.
func ReadLink(device Transport, productID uint16) (linked bool, err error) {
	if device == nil {
		return false, errors.New("missing HID transport")
	}
	switch {
	case IsMouse(productID):
		return true, nil
	case productID == ReceiverID:
		address, err := readRadioAddress(device)
		return err == nil && address != 0, err
	}
	return false, fmt.Errorf("unsupported SABRE v3 product %04x", productID)
}

// readRadioAddress asks the receiver for the radio address of the linked mouse, 0 = no mouse linked
func readRadioAddress(device Transport) (address byte, err error) {
	err = withSession(device, 0, func(session byte) (err error) {
		address, err = radioAddress(device, session)
		return err
	})
	return address, err
}

func readBattery(device Transport, address, session byte) (uint32, error) {
	battery, err := readProperty(device, address, session, propertyBattery)
	if err != nil {
		return 0, err
	}
	level := binary.LittleEndian.Uint32(battery)
	if level > 1000 {
		return 0, fmt.Errorf("unexpected battery level %d", level)
	}
	return level, nil
}

// ReadInfo requests the current device information and closes its Bragi session.
// The caller must own the transport exclusively for the duration of this call.
func ReadInfo(device Transport, productID uint16) (info Info, err error) {
	return readInfoWith(device, productID, false)
}

// readInfoWith is ReadInfo that also asks the mouse for its model (one exchange more; the driver asks once per mouse)
func readInfoWith(device Transport, productID uint16, model bool) (info Info, err error) {
	if device == nil {
		return info, errors.New("missing HID transport")
	}
	if !supported(productID) {
		return info, fmt.Errorf("unsupported SABRE v3 product %04x", productID)
	}

	var address byte
	err = withSession(device, 0, func(session byte) error {
		info, err = readInfo(device, session)
		if err != nil {
			return err
		}
		if productID == ReceiverID {
			address, err = radioAddress(device, session)
			return err
		}
		info.Mouse, err = readMouseInfo(device, 0, session, info.Firmware, false, model)
		return err
	})
	if err != nil || address == 0 {
		return info, err
	}
	err = withSession(device, address, func(session byte) error {
		firmware, err := readProperty(device, address, session, propertyFirmware)
		if err != nil {
			return err
		}
		info.Mouse, err = readMouseInfo(device, address, session, firmwareVersion(firmware), true, model)
		return err
	})
	return info, err
}

func readInfo(device Transport, session byte) (info Info, err error) {
	version, err := readProperty(device, 0, session, propertyVersion)
	if err != nil {
		return info, err
	}
	info.BragiMajor, info.BragiMinor = version[0], version[1]
	if info.BragiMajor != 1 || info.BragiMinor != 5 {
		return info, fmt.Errorf("unsupported Bragi version %d.%d", info.BragiMajor, info.BragiMinor)
	}
	firmware, err := readProperty(device, 0, session, propertyFirmware)
	if err != nil {
		return info, err
	}
	info.Firmware = firmwareVersion(firmware)
	rate, err := readProperty(device, 0, session, propertyPollingRate)
	if err != nil {
		return info, err
	}
	index := binary.LittleEndian.Uint32(rate)
	if index == 0 || index >= uint32(len(pollingRates)) {
		return info, fmt.Errorf("unknown SABRE polling rate code %d", index)
	}
	info.PollingHz = pollingRates[index]

	return info, nil
}

func readMouseInfo(device Transport, address, session byte, firmware string, wireless, model bool) (*MouseInfo, error) {
	mouse := &MouseInfo{Firmware: firmware}
	if wireless {
		level, err := readBattery(device, address, session)
		if err != nil {
			return nil, err
		}
		mouse.BatteryPermille = &level
	}
	for stage := range mouse.DPI {
		value, err := readProperty(device, address, session, propertyFirstDPI+uint16(stage))
		if err != nil {
			return nil, err
		}
		mouse.DPI[stage] = binary.LittleEndian.Uint32(value)
	}
	active, err := readProperty(device, address, session, propertyActiveDPI)
	if err != nil {
		return nil, err
	}
	mouse.ActiveDPI = binary.LittleEndian.Uint32(active)
	enabled, err := readProperty(device, address, session, propertyDPIEnabled)
	if err != nil {
		return nil, err
	}
	mouse.DPIEnableMask = binary.LittleEndian.Uint32(enabled)
	if !model {
		return mouse, nil
	}
	// the model is optional: a mouse that does not report it is driven the same way
	if pid, err := readProperty(device, address, session, propertyProductID); err == nil {
		mouse.ProductID = uint16(binary.LittleEndian.Uint32(pid))
	} else if !isReplyStatus(err) {
		return nil, err
	}
	return mouse, nil
}

// IsMouse tells whether a USB product id is a SABRE v3 PRO this driver takes on the cable
func IsMouse(productID uint16) bool {
	return productID == MouseID || productID == SymmetricMouseID
}

// supported tells whether the driver takes a USB product id: a mouse on its cable or the receiver
func supported(productID uint16) bool {
	return IsMouse(productID) || productID == ReceiverID
}

// modelName is the name of a model for the log (the pages show the product name of the registration)
func modelName(productID uint16) string {
	switch productID {
	case MouseID:
		return "SABRE v3 PRO PureVector Ultralight Ergo"
	case SymmetricMouseID:
		return "SABRE v3 PRO PureVector (symmetrical)"
	}
	return fmt.Sprintf("unknown SABRE v3 model %04x", productID)
}

func withSession(device Transport, address byte, run func(byte) error) (err error) {
	var nonce [4]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	start := [6]byte{1}
	copy(start[1:], nonce[:])
	reply, err := exchange(device, address, 0, sessionControl, start[:])
	if err != nil {
		return fmt.Errorf("start Bragi session: %w", err)
	}
	if reply[4] == 0 {
		return errors.New("invalid Bragi session reply")
	}
	session := reply[4]
	defer func() {
		_, closeErr := exchange(device, address, session, sessionControl, []byte{2, 0, 0, 0, 0, session})
		if closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close Bragi session: %w", closeErr))
		}
	}()
	return run(session)
}

func radioAddress(device Transport, session byte) (byte, error) {
	slots, err := readProperty(device, 0, session, propertyRadioSlots)
	if err != nil {
		return 0, err
	}
	mask := binary.LittleEndian.Uint32(slots)
	if mask == 0 {
		return 0, nil
	}
	if mask == 1 || bits.OnesCount32(mask) != 1 {
		return 0, fmt.Errorf("unexpected SABRE radio slot mask %#x", mask)
	}
	return byte(bits.TrailingZeros32(mask)), nil
}

func readProperty(device Transport, address, session byte, property uint16) ([]byte, error) {
	var argument [2]byte
	binary.LittleEndian.PutUint16(argument[:], property)
	reply, err := exchange(device, address, session, getProperty, argument[:])
	if err != nil {
		return nil, fmt.Errorf("read Bragi property %d at address %d: %w", property, address, err)
	}
	return reply[:4], nil
}

func exchange(device Transport, address, session, command byte, argument []byte) ([]byte, error) {
	// HIDAPI expects an initial zero for an unnumbered output report.
	var request [reportSize + 1]byte
	request[1], request[2], request[3], request[4] = address, 1, session, command
	copy(request[5:], argument)
	if n, err := device.Write(request[:]); err != nil {
		return nil, err
	} else if n != len(request) {
		return nil, fmt.Errorf("short HID write: %d bytes", n)
	}

	deadline := time.Now().Add(responseTimeout)
	for remaining := time.Until(deadline); remaining > 0; remaining = time.Until(deadline) {
		var response [reportSize]byte
		n, err := device.ReadWithTimeout(response[:], remaining)
		if err != nil {
			// HIDAPI reports Linux errno as text. Keep waiting for this
			// command after an interrupted poll instead of resending it.
			if errors.Is(err, syscall.EINTR) || strings.HasSuffix(err.Error(), syscall.EINTR.Error()) {
				continue
			}
			return nil, err
		}
		if n == 0 {
			break
		}
		if n != len(response) {
			return nil, fmt.Errorf("unexpected HID response length: %d", n)
		}
		if response[0] != address || response[2] != session || response[3] != command {
			continue
		}
		if response[1] != 0 || response[4] != 0 {
			return nil, fmt.Errorf("Bragi reply flags %#02x, status %#02x", response[1], response[4])
		}
		if command == sessionControl && len(argument) == 6 && argument[0] == 1 &&
			!bytes.Equal(response[5:9], argument[1:5]) {
			continue
		}
		return response[5:], nil
	}
	return nil, errors.New("timed out waiting for Bragi reply")
}

func firmwareVersion(value []byte) string {
	return fmt.Sprintf("%d.%d.%d", value[0], value[1], binary.LittleEndian.Uint16(value[2:]))
}
