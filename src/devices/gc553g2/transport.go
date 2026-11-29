package gc553g2

import (
	"errors"
	"fmt"
	"syscall"
	"time"
)

// Channel is an open command channel to the card: control transfers on the default pipe of the USB device. The
// direction comes from bit 7 of requestType: an IN transfer fills data and returns the number of bytes received.
type Channel interface {
	Control(requestType, request uint8, value, index uint16, data []byte, timeout time.Duration) (int, error)
}

// Session is a Channel the driver owns exclusively. Close gives the card back to the kernel drivers. It is called once
// per session, also after errors, and must not fail only because the card has meanwhile gone away.
type Session interface {
	Channel
	Close() error
}

// Transport opens sessions. The real one (UsbfsTransport) takes the card away from the video driver for the time of a
// session: while a session is open there is no /dev/video node of the card. Tests use an emulated transport.
type Transport interface {
	Open() (Session, error)
}

// Identity says where the card is on the USB bus right now. The address changes whenever the card re-enumerates.
type Identity struct {
	Port        string  `json:"Port"`    // USB topology path, e.g. 2-1
	Bus         int     `json:"Bus"`     //
	Address     int     `json:"Address"` // changes after a re-enumeration
	SpeedMbps   float64 `json:"SpeedMbps"`
	TenGbps     bool    `json:"TenGbpsOrFaster"` // the 4K120/144 modes are only tested at 10 Gbit/s and above
	VideoDevice string  `json:"VideoDevice"`     // /dev/videoN of the capture node, empty while there is none
}

// Locator finds the card on the bus. Used to tell that the card re-enumerated (its address changed).
type Locator interface {
	Find() (Identity, error)
}

var (
	// ErrShortReply: the card sent fewer bytes than it announced. The channel can do that while the card settles;
	// the status reads try again.
	ErrShortReply = errors.New("short reply")
	// ErrAborted: the driver was stopped while a command ran
	ErrAborted = errors.New("aborted")
	// ErrNoCard: no card (or more than one) matches
	ErrNoCard = errors.New("no matching capture card")
	// ErrNotGated: a setting was about to be written without the firmware check of the session. This is a bug guard.
	ErrNotGated = errors.New("write attempted without the firmware check")
)

// FirmwareError: a setting is only written on SupportedWriteFirmware
type FirmwareError struct{ Firmware string }

func (e *FirmwareError) Error() string {
	return fmt.Sprintf("settings are only written on firmware %s, this card has %q", SupportedWriteFirmware, e.Firmware)
}

// transportError marks an error of the channel itself (not of the command protocol on top of it)
type transportError struct {
	op  string
	err error
}

func (e *transportError) Error() string { return e.op + ": " + e.err.Error() }
func (e *transportError) Unwrap() error { return e.err }

// IsGone tells that the card has left the bus (or is just re-enumerating): the device is gone, the transfer was
// cancelled because of it, or the node does not exist any more
func IsGone(err error) bool {
	return errors.Is(err, syscall.ENODEV) || errors.Is(err, syscall.ESHUTDOWN) || errors.Is(err, syscall.ENOENT)
}

// IsTransport tells that an error comes from the channel (the USB transfer failed), not from a command that the card
// answered unexpectedly
func IsTransport(err error) bool {
	var t *transportError
	return errors.As(err, &t)
}
