package sabrev3pro

// License: GPL-3.0 or later

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	btnOpenFile      = 0x0d
	btnUnbind        = 0x05
	btnReadBuffer    = 0x08
	btnDescribe      = 0x09
	btnBeginWrite    = 0x06
	btnContinueWrite = 0x07
	btnBuffer        = 0
	keyMappingsFile  = 2
	assignmentFile   = 28000
	assignmentMagic  = 44093
	remapMagic       = 1902
	maxButtonFile    = 4096
)

type Button byte

const (
	Right Button = iota + 1
	Middle
	Back
	Forward
)

type ActionKind byte

const (
	Keyboard ActionKind = iota + 1
	MouseButton
	Consumer
	Internal
)

// Action is a native mouse remap. Codes are the device's HID/action codes.
// Keyboard accepts a key combination. Other kinds accept one code.
type Action struct {
	Kind       ActionKind
	Codes      []uint16
	DurationMS uint16
}

func (a Action) encode() ([]byte, error) {
	buf := binary.LittleEndian.AppendUint16(nil, remapMagic)
	buf = append(buf, byte(a.Kind))
	buf = binary.LittleEndian.AppendUint16(buf, a.DurationMS)
	buf = append(buf, 0, 0, 0)
	switch a.Kind {
	case Keyboard:
		if len(a.Codes) == 0 || len(a.Codes) > 16 {
			return nil, errors.New("keyboard remap requires 1–16 key codes")
		}
		buf = append(buf, byte(len(a.Codes)))
		for _, code := range a.Codes {
			if code == 0 || code > 255 {
				return nil, fmt.Errorf("invalid keyboard code %d", code)
			}
			buf = append(buf, byte(code))
		}
	case MouseButton, Consumer, Internal:
		if len(a.Codes) != 1 || a.Codes[0] == 0 {
			return nil, errors.New("remap requires one nonzero action code")
		}
		if a.Kind == MouseButton {
			if a.Codes[0] > 255 {
				return nil, errors.New("invalid mouse button code")
			}
			buf = append(buf, byte(a.Codes[0]))
		} else {
			buf = binary.LittleEndian.AppendUint16(buf, a.Codes[0])
		}
	default:
		return nil, fmt.Errorf("unsupported remap kind %d", a.Kind)
	}
	return buf, nil
}

// SetButton changes one button's onboard assignment. A nil action restores the
// button's native function. Left click is reserved so basic input stays usable.
func (d *Driver) SetButton(button Button, action *Action) error {
	if button < Right || button > Forward {
		return fmt.Errorf("unsupported remap button %d", button)
	}
	var actionData []byte
	if action != nil {
		var err error
		actionData, err = action.encode()
		if err != nil {
			return err
		}
	}
	return d.configure(true, func(address, session byte) error {
		actionFile := uint16(28000) + uint16(button)
		mappings, err := d.readButtonFile(address, session, keyMappingsFile)
		if err != nil {
			return err
		}
		if len(mappings) <= int(button) {
			return errors.New("short SABRE button mappings file")
		}
		assignments, err := d.readButtonFile(address, session, assignmentFile)
		if err != nil {
			return err
		}
		nextAssignments, err := replaceButtonAssignment(assignments, button, actionFile, action != nil)
		if err != nil {
			return err
		}
		nextMappings := bytes.Clone(mappings)
		if action == nil {
			nextMappings[button] |= 1
		} else {
			nextMappings[button] &^= 1
		}

		type change struct {
			file       uint16
			before, to []byte
		}
		var changes []change
		if action != nil {
			previous, err := d.readButtonFile(address, session, actionFile)
			if err != nil {
				return err
			}
			changes = append(changes, change{actionFile, previous, actionData})
		}
		changes = append(changes, change{assignmentFile, assignments, nextAssignments},
			change{keyMappingsFile, mappings, nextMappings})

		for i, c := range changes {
			if bytes.Equal(c.before, c.to) {
				continue
			}
			if err := d.writeButtonFile(address, session, c.file, c.to); err != nil {
				// An error can occur after a write has reached the device.
				for j := i; j >= 0; j-- {
					old := changes[j]
					if bytes.Equal(old.before, old.to) {
						continue
					}
					if restore := d.writeButtonFile(address, session, old.file, old.before); restore != nil {
						err = errors.Join(err, fmt.Errorf("restore file %d: %w", old.file, restore))
					}
				}
				return err
			}
		}
		return nil
	})
}

func replaceButtonAssignment(data []byte, button Button, file uint16, assigned bool) ([]byte, error) {
	if len(data) < 4 || binary.LittleEndian.Uint16(data) != assignmentMagic {
		return nil, errors.New("unknown SABRE button assignment format")
	}
	next := bytes.Clone(data[:4])
	// These flags match the onboard single-action records on this model.
	replacement := []byte{byte(button), 1, 0, 0, byte(file), byte(file >> 8), 0x61, 0}
	for offset := 4; offset < len(data); {
		entry := data[offset:]
		if len(entry) < 4 {
			return nil, errors.New("truncated SABRE button assignment header")
		}
		size := 4 + 4*int(entry[1])
		if size > len(entry) {
			return nil, errors.New("truncated SABRE button action list")
		}
		if entry[0] != byte(button) {
			next = append(next, entry[:size]...)
		} else if assigned {
			next = append(next, replacement...)
			assigned = false
		}
		offset += size
	}
	if assigned {
		next = append(next, replacement...)
	}
	return next, nil
}

func (d *Driver) buttonFile(address, session byte, file uint16, operation func() error) (err error) {
	args := []byte{btnBuffer, byte(file), byte(file >> 8)}
	if _, err := exchange(d.transport, address, session, btnOpenFile, args); err != nil {
		return fmt.Errorf("open SABRE button file %d: %w", file, err)
	}
	defer func() {
		if _, closeErr := exchange(d.transport, address, session, btnUnbind, []byte{1, btnBuffer}); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close SABRE button file %d: %w", file, closeErr))
		}
	}()
	return operation()
}

func (d *Driver) readButtonFile(address, session byte, file uint16) (data []byte, err error) {
	err = d.buttonFile(address, session, file, func() error {
		description, err := exchange(d.transport, address, session, btnDescribe, []byte{btnBuffer})
		if err != nil {
			return err
		}
		size := binary.LittleEndian.Uint32(description[2:6])
		if size > maxButtonFile {
			return fmt.Errorf("SABRE button file %d is too large: %d bytes", file, size)
		}
		data = make([]byte, 0, size)
		for len(data) < int(size) {
			chunk, err := exchange(d.transport, address, session, btnReadBuffer, []byte{btnBuffer})
			if err != nil {
				return err
			}
			data = append(data, chunk[:min(len(chunk), int(size)-len(data))]...)
		}
		return nil
	})
	return data, err
}

func (d *Driver) writeButtonFile(address, session byte, file uint16, data []byte) error {
	if len(data) > maxButtonFile {
		return fmt.Errorf("SABRE button file %d is too large", file)
	}
	err := d.buttonFile(address, session, file, func() error {
		first := min(len(data), reportSize-9)
		request := binary.LittleEndian.AppendUint32([]byte{btnBuffer}, uint32(len(data)))
		if _, err := exchange(d.transport, address, session, btnBeginWrite, append(request, data[:first]...)); err != nil {
			return err
		}
		remaining := data[first:]
		for len(remaining) > 0 {
			size := min(len(remaining), reportSize-5)
			if _, err := exchange(d.transport, address, session, btnContinueWrite, append([]byte{btnBuffer}, remaining[:size]...)); err != nil {
				return err
			}
			remaining = remaining[size:]
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("write SABRE button file %d: %w", file, err)
	}
	actual, err := d.readButtonFile(address, session, file)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, data) {
		return fmt.Errorf("SABRE button file %d did not match after write", file)
	}
	return nil
}
