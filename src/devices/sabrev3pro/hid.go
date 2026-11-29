package sabrev3pro

// License: GPL-3.0 or later

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sstallion/go-hid"
)

type hidConnection struct {
	productID  uint16
	serial     string
	device     *hid.Device
	generation string
}

// Open finds the Sabre command interface. Pass the serial to select one
// specific unit, or leave it empty when only one matching device is connected.
// The returned driver owns the HID handle and reopens it after polling changes.
func Open(productID uint16, serial string) (*Driver, error) {
	if productID != MouseID && productID != ReceiverID {
		return nil, fmt.Errorf("unsupported SABRE v3 product %04x", productID)
	}
	connection := &hidConnection{productID: productID, serial: serial}
	if err := connection.open(); err != nil {
		return nil, err
	}
	return &Driver{transport: connection.device, productID: productID, owned: connection}, nil
}

func (c *hidConnection) open() error {
	var matches []hid.DeviceInfo
	err := hid.Enumerate(VendorID, c.productID, func(info *hid.DeviceInfo) error {
		if info.InterfaceNbr == Interface && (c.serial == "" || info.SerialNbr == c.serial) {
			matches = append(matches, *info)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(matches) != 1 {
		return fmt.Errorf("expected one SABRE %04x command interface, found %d", c.productID, len(matches))
	}
	if matches[0].SerialNbr == "" {
		return errors.New("SABRE command interface has no USB serial for safe reconnect")
	}
	dev, err := hid.OpenPath(matches[0].Path)
	if err != nil {
		return err
	}
	c.device, c.serial = dev, matches[0].SerialNbr
	c.generation = usbGeneration(matches[0].Path)
	return nil
}

func usbGeneration(path string) string {
	// For the Linux hidraw backend the USB device is two parents above
	// the resolved HID device. devnum changes on USB re-enumeration.
	if filepath.Dir(path) != "/dev" || !strings.HasPrefix(filepath.Base(path), "hidraw") {
		return ""
	}
	hidDevice, err := filepath.EvalSymlinks(filepath.Join("/sys/class/hidraw", filepath.Base(path), "device"))
	if err != nil {
		return ""
	}
	value, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(hidDevice)), "devnum"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(value))
}

// Close releases an owned HID handle. A transport supplied to New remains
// the caller's responsibility.
func (d *Driver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.transport = nil
	if d.owned == nil || d.owned.device == nil {
		return nil
	}
	dev := d.owned.device
	d.owned.device = nil
	return dev.Close()
}

func (d *Driver) pollingCodeAfterReconnect() (int, error) {
	if d.owned.device != nil {
		_ = d.owned.device.Close()
		d.owned.device = nil
	}
	d.transport = nil
	start := time.Now()
	deadline := start.Add(5 * time.Second)
	oldGeneration := d.owned.generation
	var err error
	for time.Now().Before(deadline) {
		err = d.owned.open()
		if err == nil {
			if d.productID == MouseID && time.Since(start) < time.Second &&
				(d.owned.generation == "" || d.owned.generation == oldGeneration) {
				_ = d.owned.device.Close()
				d.owned.device = nil
				time.Sleep(100 * time.Millisecond)
				continue
			}
			d.transport = d.owned.device
			var code int
			err = withSession(d.transport, 0, func(session byte) error {
				rate, err := readProperty(d.transport, 0, session, propertyPollingRate)
				if err == nil {
					code = int(binary.LittleEndian.Uint32(rate))
				}
				return err
			})
			if err == nil {
				return code, nil
			}
			_ = d.owned.device.Close()
			d.owned.device = nil
			d.transport = nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return 0, fmt.Errorf("read SABRE polling after reconnect: %w", err)
}
