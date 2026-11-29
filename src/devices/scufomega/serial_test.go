package scufomega

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/config"
	"errors"
	"os"
	"strings"
	"testing"
)

type fakeSerial struct {
	serial string
	err    error
}

func (f fakeSerial) GetSerialNbr() (string, error) { return f.serial, f.err }

// the id a device is registered under must be one the USB monitor can find (USB serial or product id) and one the
// API accepts
func TestUsbIdentity(t *testing.T) {
	cases := []struct {
		name string
		key  string
		dev  fakeSerial
		want string
	}{
		{"usb serial", "0123456789ABCDEF", fakeSerial{}, "0123456789ABCDEF"},
		{"product id when the device has no serial", "14888", fakeSerial{}, "14888"},
		{"hid path from the device list", "/dev/hidraw4", fakeSerial{serial: "FEDCBA9876543210"}, "FEDCBA9876543210"},
		{"empty key", "", fakeSerial{serial: "AB-12"}, "AB-12"},
		{"unusable key and handle serial", "../etc/passwd", fakeSerial{serial: "a b"}, "14890"},
		{"handle without serial", "", fakeSerial{err: errors.New("no")}, "14890"},
		{"too long", strings.Repeat("A", maxSerialLen+1), fakeSerial{}, "14890"},
	}
	for _, c := range cases {
		got := usbIdentity(c.key, 14890, c.dev)
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if !common.AlphanumericDashRegex.MatchString(got) {
			t.Errorf("%s: %q does not pass the id check", c.name, got)
		}
	}
	if got := usbIdentity("", 14888, nil); got != "14888" {
		t.Fatalf("without a handle: %q", got)
	}
}

func TestCleanSerial(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"0123456789ABCDEF", "0123456789ABCDEF"},
		{"0123456789ABCDEF\x00\x00", "0123456789ABCDEF"},
		{"\x00\x00ABC-12", "ABC-12"},
		{" ABC \r\n", "ABC"},
		{"", ""},
		{"\x00\x00\x00", ""},
		{"AB\x00CD", ""},
		{"../../etc/passwd", ""},
		{"a/b", ""},
		{"..", ""},
		{"AB CD", ""},
		{"AB_CD", ""},
		{"ÄBC", ""},
		{strings.Repeat("A", maxSerialLen), strings.Repeat("A", maxSerialLen)},
		{strings.Repeat("A", maxSerialLen+1), ""},
	}
	for _, c := range cases {
		if got := cleanSerial([]byte(c.raw)); got != c.want {
			t.Errorf("%q: %q, want %q", c.raw, got, c.want)
		}
	}
}

// a device info reply with a serial that must not become a device id or a file name
func TestParseDeviceInfoRejectsUnsafeSerial(t *testing.T) {
	build := func(serial string) []byte {
		d := make([]byte, 29)
		d[2], d[3] = 0x28, 0x3a
		d[28] = byte(len(serial))
		return append(d, serial...)
	}
	for _, serial := range []string{"../../../tmp/x", "a/b", "AB\x00CD", "\x00\x00\x00\x00", "AB CD", ""} {
		info, err := parseDeviceInfo(build(serial))
		if err != nil || info.Serial != "" {
			t.Errorf("%q: serial %q, %v", serial, info.Serial, err)
		}
	}
	info, err := parseDeviceInfo(build("0123456789ABCDEF\x00\x00"))
	if err != nil || info.Serial != "0123456789ABCDEF" {
		t.Fatalf("padded serial: %q, %v", info.Serial, err)
	}
	// a length that points beyond the data
	short := build("ABCD")
	short[28] = 40
	if info, err := parseDeviceInfo(short); err != nil || info.Serial != "" {
		t.Fatalf("serial beyond the data: %q, %v", info.Serial, err)
	}
}

// the registry id and the serial the controller reports are told apart; the profile file keeps the old name
func TestIdentityAndProfileFile(t *testing.T) {
	info := &deviceInfo{Serial: "0123456789ABCDEF"}
	wired := newControllerForTest(info, "USBSERIAL01", true)
	if wired.Serial != "USBSERIAL01" || wired.ReportedSerial != "0123456789ABCDEF" || wired.identity() != "0123456789ABCDEF" {
		t.Fatalf("wired: %q %q %q", wired.Serial, wired.ReportedSerial, wired.identity())
	}
	if wired.instance.Serial != "USBSERIAL01" {
		t.Fatalf("registry id %q", wired.instance.Serial)
	}
	// without a usable reported serial the registry id names the controller
	silent := newControllerForTest(&deviceInfo{}, "USBSERIAL01", true)
	if silent.identity() != "USBSERIAL01" {
		t.Fatalf("identity %q", silent.identity())
	}
	// behind the receiver the reported serial is the id; without one it is derived from the receiver's
	if id := controllerId("0123456789ABCDEF", "FEDCBA9876543210"); id != "0123456789ABCDEF" {
		t.Fatalf("controller id %q", id)
	}
	if id := controllerId("", "FEDCBA9876543210"); id != "FEDCBA9876543210-controller" || !common.AlphanumericDashRegex.MatchString(id) {
		t.Fatalf("controller id %q", id)
	}

	// the file of a controller that reports a serial carries that serial, whatever the USB serial is
	dir := config.GetConfig().ConfigPath + "/database/profiles/"
	for name, want := range map[string]bool{"0123456789ABCDEF.json": true, "USBSERIAL01.json": true} {
		if _, err := os.Stat(dir + name); (err == nil) != want {
			t.Errorf("profile file %s: %v", name, err)
		}
	}
	if wired.DeviceProfile == nil || !strings.HasSuffix(wired.DeviceProfile.Path, "/0123456789ABCDEF.json") || wired.DeviceProfile.Serial != "0123456789ABCDEF" {
		t.Fatalf("profile %+v", wired.DeviceProfile)
	}
	if silent.DeviceProfile == nil || !strings.HasSuffix(silent.DeviceProfile.Path, "/USBSERIAL01.json") {
		t.Fatalf("profile %+v", silent.DeviceProfile)
	}

	if p := profilePath("/cfg", "0123456789ABCDEF"); p != "/cfg/database/profiles/0123456789ABCDEF.json" {
		t.Fatalf("profile path %q", p)
	}
	for _, bad := range []string{"", "..", "../x", "a/b", "a b", "a\x00b", strings.Repeat("A", maxSerialLen+1)} {
		if p := profilePath("/cfg", bad); p != "" {
			t.Errorf("%q: profile path %q", bad, p)
		}
	}
}

// newControllerForTest is newController over a transport that is never started
func newControllerForTest(info *deviceInfo, id string, wired bool) *Device {
	return newController(newTransport(newFakeHID(), nil), nil, info, id, wired)
}
