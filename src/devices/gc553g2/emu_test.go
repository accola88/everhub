package gc553g2

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// An emulated card: it takes the control transfers a session sends, checks every packet the way the card would (checksum,
// announced length, header form) and answers from a table. Nothing here touches a USB device.

type emuSent struct {
	command uint32
	data    []byte
}

type emuCard struct {
	t  *testing.T
	mu sync.Mutex

	// answers: the payload the card returns for a status command; long marks the commands it answers in the long form
	values map[uint32][]byte
	long   map[uint32]bool
	// handlers override values: they return the complete response packet (or an error from the collect step)
	handlers map[uint32]func(data []byte) ([]byte, error)

	sent     []emuSent
	log      []string // every control transfer
	events   []string // open and close
	opens    int
	closes   int
	openErr  error
	closeErr error

	failControl  map[int]error // by number of the control transfer (1 based, over the whole life of the card)
	shortControl map[int]int   // IN transfer that returns fewer bytes
	controls     int

	announced int
	status    []byte
	response  []byte
	pending   error // an error to return when the response is read
}

func newEmuCard(t *testing.T) *emuCard {
	return &emuCard{
		t: t, values: map[uint32][]byte{}, long: map[uint32]bool{}, handlers: map[uint32]func([]byte) ([]byte, error){},
		failControl: map[int]error{}, shortControl: map[int]int{},
	}
}

// ack is the answer without payload
func ack() []byte { return []byte{0xA1, 0x00, 0x5F} }

// responsePacket builds an answer with payload in the short or the long form
func responsePacket(payload []byte, long bool) []byte {
	var p []byte
	if !long && len(payload) <= 120 {
		p = append([]byte{0xA1, byte(len(payload) + 2), 0, 0}, payload...)
	} else {
		n := len(payload) + 1
		p = append([]byte{0xA1, byte(0x80 | n>>8), byte(n & 255), 0}, payload...)
	}
	return append(p, byte(-checksumSum(p)))
}

func (e *emuCard) set(command uint32, payload []byte) { e.values[command] = payload }
func (e *emuCard) setLong(command uint32, payload []byte) {
	e.values[command], e.long[command] = payload, true
}

// Open (Transport)
func (e *emuCard) Open() (Session, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.openErr != nil {
		return nil, e.openErr
	}
	e.opens++
	e.events = append(e.events, "open")
	return &emuSession{e: e}, nil
}

type emuSession struct {
	e      *emuCard
	closed bool
}

func (s *emuSession) Close() error {
	s.e.mu.Lock()
	defer s.e.mu.Unlock()
	if s.closed {
		s.e.t.Errorf("session closed twice")
	}
	s.closed = true
	s.e.closes++
	s.e.events = append(s.e.events, "close")
	return s.e.closeErr
}

func hexBytes(b []byte) string { return hexSpaced(b) }

func (s *emuSession) Control(rt, req uint8, value, index uint16, data []byte, _ time.Duration) (int, error) {
	e := s.e
	e.mu.Lock()
	e.controls++
	n := e.controls
	selector := value >> 8
	if rt&0x80 == 0 {
		e.log = append(e.log, fmt.Sprintf("OUT %02x %02x %04x %04x %s", rt, req, value, index, hexBytes(data)))
	} else {
		e.log = append(e.log, fmt.Sprintf("IN %02x %02x %04x %04x %d", rt, req, value, index, len(data)))
	}
	if err := e.failControl[n]; err != nil {
		e.mu.Unlock()
		return 0, err
	}
	if index != 0x0400 {
		e.t.Errorf("control transfer to index %#04x, want unit 4 on interface 0 (0x0400)", index)
	}
	if rt&0x80 == 0 {
		defer e.mu.Unlock()
		if rt != 0x21 || req != 0x01 {
			e.t.Errorf("OUT transfer %#02x/%#02x, want SET_CUR 0x21/0x01", rt, req)
		}
		switch selector {
		case 2:
			e.announced = int(binary.LittleEndian.Uint16(data))
		case 1:
			e.takePacket(data)
		default:
			e.t.Errorf("unknown selector %d", selector)
		}
		return len(data), nil
	}
	if rt != 0xA1 {
		e.t.Errorf("IN transfer type %#02x, want 0xA1", rt)
	}
	short, hasShort := e.shortControl[n]
	var out []byte
	var pending error
	switch {
	case req == 0x85 && selector == 2:
		out = []byte{byte(len(e.status)), byte(len(e.status) >> 8)}
	case req == 0x81 && selector == 2:
		out = e.status
	case req == 0x85 && selector == 1:
		out = []byte{byte(len(e.response)), byte(len(e.response) >> 8)}
		pending = e.pending
	case req == 0x81 && selector == 1:
		out = e.response
	default:
		e.t.Errorf("unexpected IN request %#02x selector %d", req, selector)
	}
	e.mu.Unlock()
	if pending != nil {
		return 0, pending
	}
	if len(out) != len(data) {
		e.t.Errorf("read of %d bytes, the card has %d to give (request %#02x selector %d)", len(data), len(out), req, selector)
	}
	copy(data, out)
	if hasShort {
		return short, nil
	}
	return len(out), nil
}

// takePacket checks a command packet like the card and prepares the answer. The lock is held.
func (e *emuCard) takePacket(p []byte) {
	if len(p) != e.announced {
		e.t.Errorf("packet of %d bytes after announcing %d", len(p), e.announced)
	}
	if len(p) < 9 || p[0] != 0xA1 || checksumSum(p) != 0 {
		e.t.Fatalf("invalid packet header/checksum: %s", hexBytes(p))
	}
	var body []byte
	if p[1]&0x80 != 0 {
		if n := int(p[1]&0x7f)<<8 | int(p[2]); n != len(p)-4 || p[3] != 0 {
			e.t.Fatalf("long form length %d does not match the packet: %s", n, hexBytes(p))
		}
		body = p[4 : len(p)-1]
	} else {
		if int(p[1]) != len(p)-3 || p[2] != 0 || p[3] != 0 {
			e.t.Fatalf("short form length does not match the packet: %s", hexBytes(p))
		}
		body = p[4 : len(p)-1]
	}
	command := binary.LittleEndian.Uint32(body)
	data := append([]byte(nil), body[4:]...)
	e.sent = append(e.sent, emuSent{command: command, data: data})
	e.status = []byte{0x00, 0x01}
	e.pending = nil
	if h := e.handlers[command]; h != nil {
		e.mu.Unlock()
		resp, err := h(data)
		e.mu.Lock()
		e.response, e.pending = resp, err
		if err != nil {
			e.response = ack()
		}
		return
	}
	v, ok := e.values[command]
	if !ok {
		e.t.Fatalf("emulated card: no answer for command %#04x (data %s)", command, hexBytes(data))
	}
	e.response = responsePacket(v, e.long[command])
}

// commands returns the numbers of the commands received, in order
func (e *emuCard) commands() []uint32 {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]uint32, len(e.sent))
	for i, s := range e.sent {
		out[i] = s.command
	}
	return out
}

func (e *emuCard) sentData(command uint32) [][]byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out [][]byte
	for _, s := range e.sent {
		if s.command == command {
			out = append(out, s.data)
		}
	}
	return out
}

func (e *emuCard) writes() []uint32 {
	var out []uint32
	for _, c := range e.commands() {
		if writeCommands[c] {
			out = append(out, c)
		}
	}
	return out
}

func (e *emuCard) reset() {
	e.mu.Lock()
	e.sent, e.log, e.events = nil, nil, nil
	e.mu.Unlock()
}

// emuLocator answers Find from a script; the last identity repeats
type emuLocator struct {
	mu    sync.Mutex
	ids   []Identity
	calls int
	err   error
}

func (l *emuLocator) Find() (Identity, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.err != nil {
		return Identity{}, l.err
	}
	i := min(l.calls-1, len(l.ids)-1)
	return l.ids[i], nil
}

func card5() Identity {
	return Identity{Port: "2-1", Bus: 2, Address: 5, SpeedMbps: 10000, TenGbps: true, VideoDevice: "/dev/video0"}
}

// testCard returns a Card over the emulated card; waiting is recorded, not done
func testCard(t *testing.T, e *emuCard, ids ...Identity) (*Card, *emuLocator, *[]time.Duration) {
	t.Helper()
	if len(ids) == 0 {
		ids = []Identity{card5()}
	}
	loc := &emuLocator{ids: ids}
	c := NewCard(e, loc)
	sleeps := &[]time.Duration{}
	var mu sync.Mutex
	c.pause = func(d time.Duration) bool {
		mu.Lock()
		*sleeps = append(*sleeps, d)
		mu.Unlock()
		return !c.aborted()
	}
	return c, loc, sleeps
}

func ms(v ...int) []time.Duration {
	out := make([]time.Duration, len(v))
	for i, x := range v {
		out[i] = time.Duration(x) * time.Millisecond
	}
	return out
}

func equalDurations(a, b []time.Duration) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func fromHex(t *testing.T, s string) []byte {
	t.Helper()
	var out []byte
	for _, f := range strings.Fields(s) {
		var v byte
		if _, err := fmt.Sscanf(f, "%02x", &v); err != nil {
			t.Fatalf("bad hex %q", f)
		}
		out = append(out, v)
	}
	return out
}

func equalBytes(a, b []byte) bool { return bytes.Equal(a, b) }

// a card with the answers of a healthy one on the supported firmware
func healthyCard(t *testing.T) *emuCard {
	e := newEmuCard(t)
	e.setLong(cmdFirmware, append([]byte(SupportedWriteFirmware), 0))
	e.set(cmdHdmiStable, le(1, 4))
	timing := make([]byte, 40)
	timing[6], timing[7] = byte(2160&255), byte(2160>>8)
	timing[8], timing[9] = byte(3840&255), byte(3840>>8)
	refresh := 11988
	timing[14], timing[15] = byte(refresh&255), byte(refresh>>8)
	e.set(cmdHdmiTiming, timing)
	e.set(cmdEdidModeGet, []byte{4})
	e.set(cmdHdmiPresetGet, []byte{0})
	e.set(cmdHdrToSdrGet, le(0, 4))
	e.set(cmdAudioHdmiGet, le(0, 2))
	e.set(cmdAudioHeadphoneGet, le(-6, 2))
	e.set(cmdAudioMicGet, le(10, 2))
	e.set(cmdAudioControlGet, le(-100, 2))
	e.set(cmdHdmiAudioFormat, []byte{2})
	e.set(cmdHdmiSamplingRate, []byte{7})
	e.set(cmdNonPcmGet, []byte{0})
	e.set(cmdHdcpDetectionGet, []byte{1})
	index := make([]byte, 132)
	copy(index, []byte{1, 0, 0, 0})
	index[4] = 1
	e.setLong(cmdUsbDescriptorGet, index)
	hdr := make([]byte, 29)
	copy(hdr, []byte{0x87, 0x01, 0x1a, 2, 0})
	e.set(cmdHdrMetadata, hdr)
	return e
}
