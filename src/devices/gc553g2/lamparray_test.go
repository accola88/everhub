package gc553g2

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// fakeLamp is an emulated LampArray: it answers the feature reports the way the HID descriptor says and records every
// report that is set
type fakeLamp struct {
	descriptor []byte
	lamps      []lampAttrs
	kind       uint32
	minUpdate  uint32
	requested  int // the lamp whose attributes the next report 3 returns
	sets       [][]byte
	gets       []byte // report ids fetched
	failSet    map[int]error
	shortSet   map[int]bool
	wrongID    bool
	closed     int
	bounding   [3]uint32
}

func newFakeLamp(n int) *fakeLamp {
	l := &fakeLamp{descriptor: []byte("lamparray descriptor"), kind: 4, minUpdate: 33000, failSet: map[int]error{}, shortSet: map[int]bool{}}
	for i := 0; i < n; i++ {
		l.lamps = append(l.lamps, lampAttrs{red: 255, green: 255, blue: 255, intensity: 1, programmable: true})
	}
	return l
}

// trust makes the driver accept the descriptor of the fake
func (l *fakeLamp) trust(t *testing.T) {
	old := lampDescriptorSHA256
	sum := sha256.Sum256(l.descriptor)
	lampDescriptorSHA256 = hex.EncodeToString(sum[:])
	t.Cleanup(func() { lampDescriptorSHA256 = old })
}

func (l *fakeLamp) GetReportDescriptor(p []byte) (int, error) { return copy(p, l.descriptor), nil }
func (l *fakeLamp) Close() error                              { l.closed++; return nil }

func (l *fakeLamp) SendFeatureReport(p []byte) (int, error) {
	n := len(l.sets)
	l.sets = append(l.sets, append([]byte(nil), p...))
	if err := l.failSet[n]; err != nil {
		return -1, err
	}
	if l.shortSet[n] {
		return len(p) - 1, nil
	}
	if p[0] == reportRequest {
		l.requested = int(binary.LittleEndian.Uint16(p[1:]))
	}
	return len(p), nil
}

func (l *fakeLamp) GetFeatureReport(p []byte) (int, error) {
	l.gets = append(l.gets, p[0])
	switch p[0] {
	case reportAttributes:
		if len(p) != 23 {
			return -1, fmt.Errorf("report 1 has %d bytes", len(p))
		}
		binary.LittleEndian.PutUint16(p[1:], uint16(len(l.lamps)))
		binary.LittleEndian.PutUint32(p[15:], l.kind)
		binary.LittleEndian.PutUint32(p[19:], l.minUpdate)
	case reportResponse:
		if len(p) != 29 {
			return -1, fmt.Errorf("report 3 has %d bytes", len(p))
		}
		id := l.requested
		if l.wrongID {
			id++
		}
		binary.LittleEndian.PutUint16(p[1:], uint16(id))
		a := l.lamps[l.requested]
		binary.LittleEndian.PutUint32(p[3:], a.x)
		p[23], p[24], p[25], p[26] = a.red, a.green, a.blue, a.intensity
		if a.programmable {
			p[27] = 1
		}
	default:
		return -1, fmt.Errorf("unknown report %d", p[0])
	}
	return len(p), nil
}

func openFake(t *testing.T, l *fakeLamp) (*LampArray, *[]time.Duration) {
	t.Helper()
	l.trust(t)
	a, err := OpenLampArray(l)
	if err != nil {
		t.Fatal(err)
	}
	pauses := &[]time.Duration{}
	a.pause = func(d time.Duration) { *pauses = append(*pauses, d) }
	return a, pauses
}

func TestLampArrayOpenReadsAttributes(t *testing.T) {
	l := newFakeLamp(10)
	a, _ := openFake(t, l)
	if a.Count() != 10 || a.kind != 4 || a.minUpdateUs != 33000 {
		t.Fatalf("%+v", a)
	}
	if !reflect.DeepEqual(l.gets, []byte{reportAttributes}) || len(l.sets) != 0 {
		t.Fatalf("opening read %v and set %d reports", l.gets, len(l.sets))
	}
	info, err := a.Info()
	if err != nil || info != (LampInfo{Lamps: 10, Kind: 4, MinUpdateUs: 33000}) {
		t.Fatalf("%+v %v", info, err)
	}
	if len(l.sets) != 0 {
		t.Fatal("reading the attributes sent a report")
	}
}

func TestLampArrayRefusesOtherDevices(t *testing.T) {
	l := newFakeLamp(10) // its descriptor is not the known one
	if _, err := OpenLampArray(l); !errors.Is(err, ErrNotLampArray) {
		t.Fatalf("error %v", err)
	}
	if len(l.sets) != 0 || len(l.gets) != 0 {
		t.Fatal("a device with another descriptor got feature reports")
	}
	// the hash is the one of the card's descriptor
	if lampDescriptorSHA256 != "82475fa450cf24b689ecebcf0b342470412c19ac4f1970ff6a4fad66840b6d39" {
		t.Fatal("expected descriptor hash changed")
	}
	// lamp counts out of range
	for _, n := range []int{0, 257} {
		l := newFakeLamp(1)
		l.lamps = make([]lampAttrs, n)
		l.trust(t)
		if _, err := OpenLampArray(l); err == nil {
			t.Errorf("%d lamps accepted", n)
		}
	}
}

// the reports of a solid colour, worked out from the colour formula (component * levels * brightness + 12750) / 25500
func TestLampArraySetColorReports(t *testing.T) {
	l := newFakeLamp(10)
	a, pauses := openFake(t, l)
	if err := a.SetColor(0x00, 0xa0, 0xff, 30); err != nil {
		t.Fatal(err)
	}
	// 10 x (request lamp i, read its attributes), then host mode, then one update for all ten
	if len(l.sets) != 10+1+1 {
		t.Fatalf("%d reports set", len(l.sets))
	}
	for i := 0; i < 10; i++ {
		if got := hexSpaced(l.sets[i]); got != fmt.Sprintf("02 %02x 00", i) {
			t.Errorf("request %d: %s", i, got)
		}
	}
	if hexSpaced(l.sets[10]) != "06 00" {
		t.Errorf("host mode report %s", hexSpaced(l.sets[10]))
	}
	upd := l.sets[11]
	if len(upd) != 63 || upd[0] != reportMultiUpdate || upd[1] != 10 || upd[2] != 1 {
		t.Fatalf("update header % x", upd[:3])
	}
	for i := 0; i < 10; i++ {
		if id := binary.LittleEndian.Uint16(upd[3+2*i:]); int(id) != i {
			t.Errorf("lamp id %d at %d", id, i)
		}
		px := upd[23+4*i : 27+4*i]
		// green: (160*255*30+12750)/25500 = 48, blue: (255*255*30+12750)/25500 = 77
		if !reflect.DeepEqual(px, []byte{0, 48, 77, 1}) {
			t.Errorf("lamp %d: % x", i, px)
		}
	}
	if len(*pauses) != 0 {
		t.Fatalf("one update needs no pause: %v", *pauses)
	}

	// the lamps are read once, a second colour only sets
	l.sets, l.gets = nil, nil
	if err := a.SetColor(255, 255, 255, 100); err != nil {
		t.Fatal(err)
	}
	if len(l.sets) != 2 || len(l.gets) != 0 {
		t.Fatalf("sets %d gets %v", len(l.sets), l.gets)
	}
	if px := l.sets[1][23:27]; !reflect.DeepEqual(px, []byte{255, 255, 255, 1}) {
		t.Fatalf("white: % x", px)
	}
	// black: no intensity
	l.sets = nil
	if err := a.SetColor(10, 20, 30, 0); err != nil {
		t.Fatal(err)
	}
	if px := l.sets[1][23:27]; !reflect.DeepEqual(px, []byte{0, 0, 0, 0}) {
		t.Fatalf("brightness 0: % x", px)
	}
}

func TestLampArrayMoreThanTenLamps(t *testing.T) {
	l := newFakeLamp(12)
	l.lamps[3].programmable = false
	l.lamps[4] = lampAttrs{red: 100, green: 50, blue: 0, intensity: 255, programmable: true}
	a, pauses := openFake(t, l)
	if err := a.SetColor(255, 255, 255, 100); err != nil {
		t.Fatal(err)
	}
	sets := l.sets[12:] // after the requests
	if len(sets) != 3 || hexSpaced(sets[0]) != "06 00" {
		t.Fatalf("%d reports after the requests", len(sets))
	}
	first, second := sets[1], sets[2]
	if first[1] != 10 || first[2] != 0 || second[1] != 2 || second[2] != 1 {
		t.Fatalf("headers % x | % x", first[:3], second[:3])
	}
	if len(first) != 63 || len(second) != 63 {
		t.Fatalf("lengths %d %d", len(first), len(second))
	}
	ids := func(r []byte) []uint16 {
		var out []uint16
		for i := 0; i < 10; i++ {
			out = append(out, binary.LittleEndian.Uint16(r[3+2*i:]))
		}
		return out
	}
	if !reflect.DeepEqual(ids(first), []uint16{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}) || !reflect.DeepEqual(ids(second), []uint16{10, 11, 0, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("ids %v %v", ids(first), ids(second))
	}
	// lamp 3 cannot be programmed: black; lamp 4 has fewer levels: 255 * 100 / 255 -> 100, 50, 0 with intensity 255
	if px := first[23+4*3 : 27+4*3]; !reflect.DeepEqual(px, []byte{0, 0, 0, 0}) {
		t.Errorf("lamp 3 % x", px)
	}
	if px := first[23+4*4 : 27+4*4]; !reflect.DeepEqual(px, []byte{100, 50, 0, 255}) {
		t.Errorf("lamp 4 % x", px)
	}
	// the unused entries of the second report are zero
	for _, b := range second[23+8:] {
		if b != 0 {
			t.Fatalf("padding % x", second[23:])
		}
	}
	// the card's minimum update interval is kept between the two reports
	if !reflect.DeepEqual(*pauses, []time.Duration{33 * time.Millisecond}) {
		t.Fatalf("pauses %v", *pauses)
	}
}

func TestLampArrayAutonomous(t *testing.T) {
	l := newFakeLamp(10)
	a, _ := openFake(t, l)
	if err := a.Autonomous(); err != nil {
		t.Fatal(err)
	}
	if len(l.sets) != 1 || hexSpaced(l.sets[0]) != "06 01" {
		t.Fatalf("%v", l.sets)
	}
}

func TestLampArrayErrors(t *testing.T) {
	l := newFakeLamp(10)
	a, _ := openFake(t, l)
	for _, b := range []int{-1, 101} {
		if err := a.SetColor(1, 2, 3, b); err == nil {
			t.Errorf("brightness %d accepted", b)
		}
	}
	if len(l.sets) != 0 {
		t.Fatal("an invalid brightness reached the device")
	}

	// a short transfer
	l = newFakeLamp(10)
	a, _ = openFake(t, l)
	l.shortSet[0] = true
	if err := a.SetColor(1, 2, 3, 50); err == nil {
		t.Fatal("short feature report accepted")
	}
	// a failing transfer
	l = newFakeLamp(10)
	a, _ = openFake(t, l)
	l.failSet[10] = errors.New("pipe")
	if err := a.SetColor(1, 2, 3, 50); err == nil {
		t.Fatal("failing report accepted")
	}
	// attributes of another lamp
	l = newFakeLamp(10)
	l.wrongID = true
	a, _ = openFake(t, l)
	if err := a.SetColor(1, 2, 3, 50); err == nil {
		t.Fatal("mismatching lamp id accepted")
	}
	// nothing programmable
	l = newFakeLamp(3)
	for i := range l.lamps {
		l.lamps[i].programmable = false
	}
	a, _ = openFake(t, l)
	if err := a.SetColor(1, 2, 3, 50); err == nil {
		t.Fatal("array without programmable lamps accepted")
	}
	if len(l.sets) != 3 { // only the attribute requests
		t.Fatalf("%d reports set", len(l.sets))
	}
	// a failed read of the lamps is tried again on the next colour
	l = newFakeLamp(2)
	a, _ = openFake(t, l)
	l.failSet[1] = errors.New("pipe")
	if err := a.SetColor(1, 2, 3, 50); err == nil {
		t.Fatal("expected error")
	}
	delete(l.failSet, 1)
	if err := a.SetColor(1, 2, 3, 50); err != nil {
		t.Fatalf("retry: %v", err)
	}
}
