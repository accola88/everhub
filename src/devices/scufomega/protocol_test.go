package scufomega

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
)

func hx(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// reference frames: a session request to the receiver and a device info request to the controller
func TestEncodeReferenceFrames(t *testing.T) {
	// open a session on the receiver from source 1
	got := encodeFrame(addrReceiver, addrHostBle, 0, typeCommand, append([]byte{0, 0}, sessionToken...))
	want := hx(t, "a4 01 01 01 07 4f 4c 48 42 86 3e 00")
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}
	// device info request to the controller from source 3 in session 4
	got = encodeFrame(addrGamepad, addrHost, 4, typeCommand, []byte{11, 0})
	want = hx(t, "8c 41 02 0b 03 ad e0 00")
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}
}

func TestParseSessionReply(t *testing.T) {
	f, err := parseFrame(hx(t, "34 02 01 01 01 08 01 4f 4c 48 42 fc b3"))
	if err != nil {
		t.Fatal(err)
	}
	if f.target != 1 || f.source != addrReceiver || f.kind != typeReply || f.session != 0 {
		t.Fatalf("unexpected header %+v", f)
	}
	if !bytes.Equal(f.payload, hx(t, "00 00 00 01 4f 4c 48 42")) {
		t.Fatalf("payload % x", f.payload)
	}
}

// sample device info reply of a controller (frame built with encodeFrame from the data below)
func TestParseControllerDeviceInfoSample(t *testing.T) {
	raw := hx(t, "70 42 02 0b 01 0a 1c 1b 28 3a 55 44 33 22 11 09 02 12 b2 01 aa aa aa aa 03 01 53 04 ff ff ff 01 01 14 10 30 31 32 33 34 35 36 37 38 39 41 42 43 44 45 46 d0 bb")
	f, err := parseFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	if f.target != addrHost || f.source != addrGamepad || f.session != 4 || f.kind != typeReply {
		t.Fatalf("unexpected header %+v", f)
	}
	if f.payload[0] != 11 || f.payload[1] != 0 || f.payload[2] != statusOK {
		t.Fatalf("unexpected reply head % x", f.payload[:3])
	}
	info, err := parseDeviceInfo(f.payload[3:])
	if err != nil {
		t.Fatal(err)
	}
	if info.VendorId != 0x1b1c || info.ProductId != 0x3a28 {
		t.Fatalf("ids %04x:%04x", info.VendorId, info.ProductId)
	}
	if info.Serial != "0123456789ABCDEF" || info.Firmware != "2.18.434" || info.SecondaryFirmware != "0.1.83" {
		t.Fatalf("unexpected info %+v", info)
	}
	if info.BluetoothAddress != "00:11:22:33:44:55" || info.Bootloader != "" {
		t.Fatalf("unexpected info %+v", info)
	}
}

// sample device info reply of a receiver
func TestParseReceiverDeviceInfoSample(t *testing.T) {
	raw := hx(t, "34 12 02 0b 01 0e 1c 1b 2a 3a ff ff ff ff ff ff 02 12 e2 04 01 02 03 01 03 01 53 04 ff ff ff 01 01 14 10 46 45 44 43 42 41 39 38 37 36 35 34 33 32 31 30 1e cb")
	f, err := parseFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	info, err := parseDeviceInfo(f.payload[3:])
	if err != nil {
		t.Fatal(err)
	}
	if info.ProductId != 0x3a2a || info.Serial != "FEDCBA9876543210" || info.Firmware != "2.18.226" || info.BluetoothAddress != "" || info.Bootloader != "1.2.3" {
		t.Fatalf("unexpected info %+v", info)
	}
}

func TestParseBattery(t *testing.T) {
	f, err := parseFrame(hx(t, "70 42 02 1d 01 02 62 03 97 dc"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseBattery(f.payload[3:])
	if err != nil {
		t.Fatal(err)
	}
	if b.Level != 98 || b.Charging != 0 {
		t.Fatalf("battery %+v", b)
	}
}

func TestCRCMismatchRejected(t *testing.T) {
	raw := hx(t, "70 42 02 1d 01 02 62 03 97 dd")
	if _, err := parseFrame(raw); err == nil {
		t.Fatal("corrupt frame accepted")
	}
}

func TestCobsRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for n := 0; n < 600; n += 7 {
		data := make([]byte, n)
		for i := range data {
			if r.Intn(4) > 0 {
				data[i] = byte(r.Intn(255) + 1)
			}
		}
		if n > 300 {
			for i := 0; i < 260 && i < n; i++ {
				data[i] = 0x55 // a run longer than 254 bytes without zero
			}
		}
		enc := cobsEncode(data)
		if bytes.IndexByte(enc, 0) >= 0 {
			t.Fatalf("n=%d: encoded data contains zero", n)
		}
		dec, ok := cobsUnpack(enc)
		if !ok || !bytes.Equal(dec, data) {
			t.Fatalf("n=%d: round trip failed", n)
		}
	}
}

// the API and the UI read the Go field names, like for every other driver
func TestJSONUsesGoFieldNames(t *testing.T) {
	buf, err := json.Marshal(&Device{BatteryLevel: 98, Connected: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"BatteryLevel":98`, `"Connected":true`, `"Serial":`, `"Firmware":`} {
		if !strings.Contains(string(buf), key) {
			t.Fatalf("%s missing in %s", key, buf)
		}
	}
	buf, _ = json.Marshal(&Receiver{IsReceiver: true})
	if !strings.Contains(string(buf), `"IsReceiver":true`) || strings.Contains(string(buf), `"Controller"`) {
		t.Fatalf("unexpected receiver JSON %s", buf)
	}
}
