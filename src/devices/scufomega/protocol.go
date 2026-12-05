package scufomega

// Package: SCUF OMEGA (wireless receiver, wired controller)
// License: GPL-3.0 or later
//
// Frame:  [target<<5 | source<<2] [session<<4 | type] COBS(payload + CRC-16 LE) 0x00
// Payload of a command: command id (u16 LE) + arguments.
// Payload of a reply:   command id (u16 LE) + status (u8) + data.
// Payload of a notification: notification id (u16 LE) + data.
// Over USB the frame sits at offset 0 of the 64 byte HID report (report id 0), zero padded;
// long frames continue in the next reports until the 0x00 frame end.

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/logger"
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sstallion/go-hid"
)

// addresses inside the protocol
const (
	addrHostBle  = byte(1) // BLE host; the receiver answers its own commands from this source too
	addrHost     = byte(3) // USB host; the receiver forwards to the controller only from this source
	addrGamepad  = byte(4)
	addrReceiver = byte(5)
)

// frame types
const (
	typeCommand      = byte(1)
	typeReply        = byte(2)
	typeNotification = byte(3)
)

// command ids of the session handling and of the reads done on every connect
const (
	cmdOpenSession   = uint16(0)
	cmdCloseSession  = uint16(1)
	cmdKeepAlive     = uint16(2)
	cmdGetDeviceInfo = uint16(11)
	cmdGetBattery    = uint16(29)
)

// notification ids that are handled here
const (
	evtLinkChanged       = uint16(0)
	evtProfileChanged    = uint16(1)
	evtEffectChanged     = uint16(2)
	evtKeyMapChanged     = uint16(10)
	evtBrightnessChanged = uint16(24)
	evtSessionEnded      = uint16(12)
	evtBatteryChanged    = uint16(16)
)

// reply status codes
const (
	statusOK           = byte(0)
	statusSessionLost  = byte(2)
	statusUnsupported  = byte(3)  // the device does not support the command
	statusNotConnected = byte(5)  // the target is not connected (a controller that is off, asleep or out of range)
	statusSessionLimit = byte(32) // the device has no free session: sessions opened earlier are still open
)

const (
	reportSize   = 64
	maxPayload   = 504
	replyTimeout = 1500 * time.Millisecond
	readTimeout  = 200 * time.Millisecond
	// read errors in a row before the reader slows down to one read per readFailPause (device gone)
	readFailRetries = 5
	readFailPause   = 500 * time.Millisecond
	// a keep-alive goes out after 60 s without a command (and is given up 3 s later)
	keepAliveIdle = 60 * time.Second
	// how long a stopping owner waits for the reader before it leaves the HID handle open (a read lasts readTimeout)
	shutdownWait = 2 * time.Second
	// longest serial accepted for device ids and file names (the controller reports 16 characters)
	maxSerialLen = 64
	// highest session number (the frame header has four bits for it) and how often every session of a target may be
	// ended when the device reports that no session is free
	maxSessionId = 15
	sweepEvery   = time.Minute
)

var (
	sessionToken      = []byte{0x4f, 0x4c, 0x48, 0x42} // 4 byte client token sent when a session is opened ("OLHB")
	errNoReply        = errors.New("no reply")
	errNotConnected   = errors.New("not connected")
	errInvalidSession = errors.New("invalid session")
)

// statusError is the error of a command whose reply carries a status other than success; callers that need to tell
// "unsupported" from "refused" read the status with errors.As
type statusError struct {
	cmd    uint16
	status byte
}

func (e *statusError) Error() string {
	return fmt.Sprintf("command %d failed with status %d", e.cmd, e.status)
}

// sessionError is the error of a command that ran in a session: no answer, or a status other than success. It names the
// session, so the caller can give up exactly that one (dropFailed), not one another command opened meanwhile.
type sessionError struct {
	session byte
	err     error
}

func (e *sessionError) Error() string { return e.err.Error() }
func (e *sessionError) Unwrap() error { return e.err }

// frame is one parsed protocol frame
type frame struct {
	target  byte
	source  byte
	session byte
	kind    byte
	payload []byte
}

// encodeFrame builds the bytes of one frame (without the HID report id)
func encodeFrame(target, source, session, kind byte, payload []byte) []byte {
	header := []byte{target<<5 | (source&7)<<2, (session&0x0f)<<4 | kind&0x0f}
	crc := crc16(append(append([]byte{}, header...), payload...))
	body := append(append([]byte{}, payload...), byte(crc), byte(crc>>8))
	out := append(header, cobsEncode(body)...)
	return append(out, 0x00)
}

// parseFrame reads one frame: two header bytes followed by the COBS part (without the 0x00 end)
func parseFrame(raw []byte) (*frame, error) {
	if len(raw) < 3 {
		return nil, fmt.Errorf("frame too short (%d bytes)", len(raw))
	}
	header := raw[:2]
	body, ok := cobsUnpack(raw[2:])
	if !ok || len(body) < 2 {
		return nil, errors.New("invalid COBS data")
	}
	payload := body[:len(body)-2]
	crc := uint16(body[len(body)-2]) | uint16(body[len(body)-1])<<8
	if crc16(append(append([]byte{}, header...), payload...)) != crc {
		return nil, errors.New("CRC mismatch")
	}
	return &frame{
		target:  header[0] >> 5,
		source:  header[0] >> 2 & 7,
		session: header[1] >> 4,
		kind:    header[1] & 0x0f,
		payload: payload,
	}, nil
}

// crc16 is CRC-16/CCITT-FALSE: poly 0x1021, init 0xFFFF, no reflection, no final xor
func crc16(data []byte) uint16 {
	crc := uint16(0xffff)
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// cobsEncode is plain COBS without the trailing delimiter
func cobsEncode(data []byte) []byte {
	out := []byte{0}
	code, codeAt := byte(1), 0
	for _, b := range data {
		if b == 0 {
			out[codeAt] = code
			out = append(out, 0)
			code, codeAt = 1, len(out)-1
			continue
		}
		out = append(out, b)
		code++
		if code == 0xff {
			out[codeAt] = code
			out = append(out, 0)
			code, codeAt = 1, len(out)-1
		}
	}
	out[codeAt] = code
	return out
}

// cobsUnpack reverses cobsEncode (input without the trailing delimiter)
func cobsUnpack(data []byte) ([]byte, bool) {
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); {
		code := int(data[i])
		if code == 0 || i+code > len(data) {
			return nil, false
		}
		out = append(out, data[i+1:i+code]...)
		i += code
		if code < 0xff && i < len(data) {
			out = append(out, 0)
		}
	}
	return out, true
}

// reply is a parsed reply to one command
type reply struct {
	status byte
	data   []byte
}

// hidIO is what the transport needs from the HID handle (*hid.Device; a stand-in in tests)
type hidIO interface {
	ReadWithTimeout(p []byte, timeout time.Duration) (int, error)
	Write(p []byte) (int, error)
}

// transport owns the HID handle of one command channel: it writes commands, reads every report in one
// goroutine, joins frames that span several reports, hands replies to the waiting command and
// notifications to the callback. Sessions are opened on demand per target and kept alive.
//
// Lifecycle: newTransport, start, ... , shutdown, and only after shutdown returned true the owner closes the HID
// handle. shutdown guarantees that neither the reader nor a command is inside the handle any more.
type transport struct {
	dev      hidIO
	writeMu  sync.Mutex // one command at a time (the protocol has no request ids); also guards the handle against close
	waitMu   sync.Mutex
	waiting  chan *frame
	waitKey  uint32
	openMu   sync.Mutex // one session request at a time, so two commands never open two sessions for one target
	sessMu   sync.Mutex
	sessions map[byte]byte
	stale    map[byte][]byte    // sessions given up here that the device may still hold, per target (see dropSession)
	swept    map[byte]time.Time // when every session of a target was last ended after "no free session"
	sources  map[byte]byte      // source id that works per target
	lastOK   map[byte]time.Time // last answer per target (keep-alive only after 60 s of silence)
	// targets reached through the receiver: it forwards commands only from the USB host id, so a session is asked for
	// from that id alone (the BLE host id would only add a second wait for a controller that is asleep). Set before
	// start, read-only afterwards.
	viaReceiver map[byte]bool
	notify      func(f *frame)
	closed      chan struct{}
	done        chan struct{} // closed when the reader goroutine has ended
	once        sync.Once
	started     atomic.Bool
	debug       bool
}

// newTransport prepares the transport; start launches the reader. The two steps are separate so the owner can store
// the transport in its fields before the notification callback (which usually reads them) can run.
func newTransport(dev hidIO, notify func(f *frame)) *transport {
	return &transport{
		dev:      dev,
		sessions: make(map[byte]byte),
		stale:    make(map[byte][]byte),
		swept:    make(map[byte]time.Time),
		sources:  make(map[byte]byte),
		lastOK:   make(map[byte]time.Time),
		notify:   notify,
		closed:   make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// newReceiverTransport prepares the transport of a receiver: the receiver itself and the controller behind it
func newReceiverTransport(dev hidIO, notify func(f *frame)) *transport {
	t := newTransport(dev, notify)
	t.viaReceiver = map[byte]bool{addrGamepad: true}
	return t
}

// start launches the reader (once)
func (t *transport) start() {
	if t.started.CompareAndSwap(false, true) {
		go t.readLoop()
	}
}

// close tells the reader and every command to stop; the HID handle is closed by the owner after shutdown
func (t *transport) close() {
	t.once.Do(func() { close(t.closed) })
}

// shutdown closes the transport and waits until the reader has left the HID handle and no command is writing to it.
// Only when it returns true may the owner close the handle: hid_close frees the handle, which must not happen
// under a running read or write. On false (the reader did not end in time) the owner leaves the handle open.
func (t *transport) shutdown() bool {
	t.close()
	// a command that is writing finishes first (it wakes up at once through closed), later ones see closed
	t.writeMu.Lock()
	t.writeMu.Unlock()
	if !t.started.Load() {
		return true
	}
	select {
	case <-t.done:
		return true
	case <-time.After(shutdownWait):
		return false
	}
}

// isClosed tells whether close was called
func (t *transport) isClosed() bool {
	select {
	case <-t.closed:
		return true
	default:
		return false
	}
}

// readLoop reads reports until the transport is closed
func (t *transport) readLoop() {
	defer close(t.done)
	buf := make([]byte, reportSize)
	var acc []byte
	fails := 0
	for {
		if t.isClosed() {
			return
		}
		n, err := t.dev.ReadWithTimeout(buf, readTimeout)
		if err != nil || n == 0 {
			// a read interrupted by a signal (EINTR: Go's runtime interrupts the poll of HIDAPI with its own signals, on a
			// busy controller several times a second) is read again at once; it used to cost a 500 ms pause each time,
			// which the live view showed as the stick freezing and jumping
			if err != nil && !errors.Is(err, hid.ErrTimeout) && !interrupted(err) {
				// another read error: retry a few times at once, then slowly (the device is gone; the owner notices)
				if fails++; fails >= readFailRetries {
					select {
					case <-t.closed:
						return
					case <-time.After(readFailPause):
					}
				}
			} else if err != nil && errors.Is(err, hid.ErrTimeout) {
				fails = 0
			}
			continue
		}
		fails = 0
		acc = append(acc, buf[:n]...)
		if len(acc) < 3 {
			continue
		}
		end := bytes.IndexByte(acc[2:], 0)
		if end < 0 {
			if len(acc) > 4*reportSize+reportSize {
				acc = nil // runaway frame, drop it
			}
			continue
		}
		raw := acc[:2+end]
		acc = nil
		f, err := parseFrame(raw)
		if err != nil {
			continue
		}
		t.dispatch(f)
	}
}

// dispatch routes one frame to the waiting command or to the notification callback
func (t *transport) dispatch(f *frame) {
	switch f.kind {
	case typeReply:
		if len(f.payload) < 2 {
			return
		}
		key := uint32(f.source)<<16 | uint32(f.payload[0]) | uint32(f.payload[1])<<8
		t.waitMu.Lock()
		ch := t.waiting
		match := ch != nil && t.waitKey == key
		if match {
			t.waiting = nil
		}
		t.waitMu.Unlock()
		if match {
			ch <- f
		}
	case typeNotification:
		if t.notify != nil {
			t.notify(f)
		}
	}
}

// exchange sends one command and waits for its reply
func (t *transport) exchange(target, session byte, cmd uint16, args []byte) (*reply, error) {
	payload := append([]byte{byte(cmd), byte(cmd >> 8)}, args...)
	if len(payload) > maxPayload {
		return nil, errors.New("payload too long")
	}
	t.sessMu.Lock()
	source, ok := t.sources[target]
	t.sessMu.Unlock()
	if !ok {
		source = addrHost
	}
	return t.exchangeFrom(target, source, session, cmd, payload)
}

// exchangeFrom sends one command from a given source id and waits for its reply
func (t *transport) exchangeFrom(target, source, session byte, cmd uint16, payload []byte) (*reply, error) {
	raw := encodeFrame(target, source, session, typeCommand, payload)
	out := make([]byte, reportSize+1)
	if len(raw) > reportSize {
		return nil, errors.New("multi report commands are not supported")
	}
	copy(out[1:], raw)

	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	if t.isClosed() {
		return nil, errNoReply // the owner is about to close the HID handle
	}

	ch := make(chan *frame, 1)
	t.waitMu.Lock()
	t.waiting, t.waitKey = ch, uint32(target)<<16|uint32(cmd)
	t.waitMu.Unlock()

	if err := writeRetry(t.dev, out); err != nil {
		t.waitMu.Lock()
		t.waiting = nil
		t.waitMu.Unlock()
		return nil, err
	}

	select {
	case f := <-ch:
		if len(f.payload) < 3 {
			return nil, errors.New("short reply")
		}
		t.sessMu.Lock()
		t.lastOK[target] = time.Now()
		t.sessMu.Unlock()
		return &reply{status: f.payload[2], data: f.payload[3:]}, nil
	case <-time.After(replyTimeout):
		t.waitMu.Lock()
		t.waiting = nil
		t.waitMu.Unlock()
		return nil, errNoReply
	case <-t.closed:
		return nil, errNoReply
	}
}

// session returns the session of a target, requesting one if needed
func (t *transport) session(target byte) (byte, error) {
	if s, ok := t.current(target); ok {
		return s, nil
	}
	t.openMu.Lock()
	defer t.openMu.Unlock()
	if s, ok := t.current(target); ok {
		return s, nil // another command opened it meanwhile
	}
	r, err := t.openSession(target)
	if err == nil && r.status == statusSessionLimit {
		// the device still holds sessions that were given up here (the link broke, the service was stopped while the
		// controller was away): end the known ones, else all of the target's, and when that freed one, ask once more
		ended := t.releaseStale(target, -1)
		if ended == 0 {
			ended = t.sweep(target)
		}
		if ended > 0 {
			logger.Log(logger.Fields{"target": target, "sessions": ended}).Info("SCUF OMEGA: ended sessions that were still open")
			r, err = t.openSession(target)
		}
	}
	if err != nil {
		return 0, err
	}
	if r.status != statusOK || len(r.data) < 1 {
		switch r.status {
		case statusSessionLimit:
			return 0, fmt.Errorf("session refused: no free session (status %d)", r.status)
		case statusNotConnected:
			return 0, fmt.Errorf("session refused (status %d): %w", r.status, errNotConnected)
		}
		return 0, fmt.Errorf("session refused (status %d)", r.status)
	}
	s := r.data[0]
	t.sessMu.Lock()
	t.sessions[target] = s
	t.sessMu.Unlock()
	// the target answers again: end the sessions given up before, so they do not use up the device's sessions
	t.releaseStale(target, int(s))
	return s, nil
}

// current returns the open session of a target
func (t *transport) current(target byte) (byte, bool) {
	t.sessMu.Lock()
	defer t.sessMu.Unlock()
	s, ok := t.sessions[target]
	return s, ok
}

// openSession requests a session: the USB host id first, the BLE host id as fallback (not for a target behind the
// receiver, see viaReceiver); the one that answers is kept for the target
func (t *transport) openSession(target byte) (*reply, error) {
	var r *reply
	var err error
	sources := []byte{addrHost, addrHostBle}
	if t.viaReceiver[target] {
		sources = sources[:1]
	}
	for _, source := range sources {
		r, err = t.exchangeFrom(target, source, 0, cmdOpenSession, append([]byte{byte(cmdOpenSession), 0}, sessionToken...))
		if err == nil {
			t.sessMu.Lock()
			t.sources[target] = source
			t.sessMu.Unlock()
			return r, nil
		}
	}
	return nil, err
}

// dropSession gives up the session of a target here, when the receiver reports that the link changed. The device may
// still hold the session, so its number is kept and the session is ended as soon as the target answers again
// (releaseStale); otherwise every broken link would use up one of the device's sessions until none is left.
func (t *transport) dropSession(target byte) {
	t.sessMu.Lock()
	defer t.sessMu.Unlock()
	if s, ok := t.sessions[target]; ok {
		t.giveUp(target, s)
	}
}

// dropFailed gives up the session a failed command ran in (see dropSession), but only while it is still the session of
// the target: another command may have opened a new one meanwhile. A command that failed before it had a session
// (the request for one failed) gives nothing up.
func (t *transport) dropFailed(target byte, err error) {
	var se *sessionError
	if !errors.As(err, &se) {
		return
	}
	t.sessMu.Lock()
	defer t.sessMu.Unlock()
	if s, ok := t.sessions[target]; ok && s == se.session {
		t.giveUp(target, s)
	}
}

// giveUp moves the open session s of a target to the stale list; sessMu is held
func (t *transport) giveUp(target, s byte) {
	delete(t.sessions, target)
	if !slices.Contains(t.stale[target], s) && len(t.stale[target]) < maxSessionId {
		t.stale[target] = append(t.stale[target], s)
	}
}

// sessionEnded forgets session s of a target that the device ended itself or no longer knows (nothing to end). The
// frame header carries only the low four bits of a session. The target's current session is forgotten only when it is
// that one: the end of a session given up before must not take the new one with it.
func (t *transport) sessionEnded(target, s byte) {
	t.sessMu.Lock()
	defer t.sessMu.Unlock()
	if cur, ok := t.sessions[target]; ok && cur&0x0f == s&0x0f {
		delete(t.sessions, target)
	}
	t.stale[target] = slices.DeleteFunc(t.stale[target], func(id byte) bool { return id&0x0f == s&0x0f })
}

// releaseStale ends the sessions of a target that were given up here. keep (-1 for none) is the session just granted:
// the device may hand out the number of an old session again, and then it is the new one. Releasing stops at the
// first request without an answer; the rest is tried again the next time. It returns how many sessions the device
// ended.
func (t *transport) releaseStale(target byte, keep int) int {
	t.sessMu.Lock()
	ids := t.stale[target]
	delete(t.stale, target)
	t.sessMu.Unlock()
	var left []byte
	ended := 0
	for i, id := range ids {
		if int(id) == keep {
			continue
		}
		// "ended" or "not known" (the device dropped it already) settle it; no answer or another status ("not
		// connected": the controller went away meanwhile) leaves it for the next time
		r, err := t.exchange(target, id&0x0f, cmdCloseSession, []byte{id})
		if err != nil || (r.status != statusOK && r.status != statusSessionLost) {
			left = ids[i:]
			break
		}
		if r.status == statusOK {
			ended++
		}
	}
	if len(left) == 0 {
		return ended
	}
	t.sessMu.Lock()
	defer t.sessMu.Unlock()
	for _, id := range left {
		if int(id) != keep && !slices.Contains(t.stale[target], id) && len(t.stale[target]) < maxSessionId {
			t.stale[target] = append(t.stale[target], id)
		}
	}
	return ended
}

// sweep ends every session of a target; after a restart of the service the numbers of the sessions left open are not
// known. It runs at most once per sweepEvery and target and stops at the first request
// without an answer. It returns how many sessions the device ended.
func (t *transport) sweep(target byte) int {
	t.sessMu.Lock()
	if time.Since(t.swept[target]) < sweepEvery {
		t.sessMu.Unlock()
		return 0
	}
	t.swept[target] = time.Now()
	t.sessMu.Unlock()
	ended := 0
	// no session of the target is open here: sweep runs inside session() under openMu, after current() found none
	for id := byte(1); id <= maxSessionId; id++ {
		r, err := t.exchange(target, id, cmdCloseSession, []byte{id})
		if err != nil {
			break
		}
		if r.status == statusOK {
			ended++
		}
	}
	return ended
}

// command sends a command in the session of a target; one retry with a fresh session
func (t *transport) command(target byte, cmd uint16, args ...byte) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		s, err := t.session(target)
		if err != nil {
			return nil, err
		}
		r, err := t.exchange(target, s&0x0f, cmd, args)
		if err != nil {
			return nil, &sessionError{session: s, err: err}
		}
		switch r.status {
		case statusOK:
			return r.data, nil
		case statusSessionLost:
			t.sessionEnded(target, s) // the device no longer knows it
			continue
		default:
			return nil, &sessionError{session: s, err: &statusError{cmd: cmd, status: r.status}}
		}
	}
	return nil, errInvalidSession
}

// write sends a command that changes something on the controller, with a keep-alive right before it. The controller
// can switch itself off when a write comes after a pause without traffic; traffic right before the write avoids that.
func (t *transport) write(target byte, cmd uint16, args ...byte) ([]byte, error) {
	_ = t.keepAlive(target)
	return t.command(target, cmd, args...)
}

// idle tells how long a target has not answered
func (t *transport) idle(target byte) time.Duration {
	t.sessMu.Lock()
	defer t.sessMu.Unlock()
	last, ok := t.lastOK[target]
	if !ok {
		return time.Hour
	}
	return time.Since(last)
}

// keepAliveIfIdle sends a keep-alive only after the session was silent for keepAliveIdle
func (t *transport) keepAliveIfIdle(target byte) error {
	if t.idle(target) < keepAliveIdle {
		return nil
	}
	return t.keepAlive(target)
}

// keepAlive refreshes the session of a target; it fails when the target does not answer
func (t *transport) keepAlive(target byte) error {
	_, err := t.command(target, cmdKeepAlive)
	return err
}

// release ends the session of a target and the sessions given up before (best effort)
func (t *transport) release(target byte) {
	t.sessMu.Lock()
	s, ok := t.sessions[target]
	delete(t.sessions, target)
	t.sessMu.Unlock()
	if ok {
		if _, err := t.exchange(target, s&0x0f, cmdCloseSession, []byte{s}); err != nil {
			return // the target does not answer; the old sessions would not be ended either
		}
	}
	t.releaseStale(target, -1)
}

// deviceInfo is the parsed reply to the device info command
type deviceInfo struct {
	VendorId            uint16
	ProductId           uint16
	BluetoothAddress    string
	Firmware            string
	Bootloader          string
	SecondaryFirmware   string
	SecondaryBootloader string
	LeftMotor           bool
	RightMotor          bool
	Serial              string
}

// parseDeviceInfo reads the data of a device info reply (after command id and status)
func parseDeviceInfo(d []byte) (*deviceInfo, error) {
	if len(d) < 29 {
		return nil, fmt.Errorf("device info too short (%d bytes)", len(d))
	}
	info := &deviceInfo{
		VendorId:            uint16(d[0]) | uint16(d[1])<<8,
		ProductId:           uint16(d[2]) | uint16(d[3])<<8,
		Firmware:            version(d[10:14]),
		Bootloader:          version(d[14:18]),
		SecondaryFirmware:   version(d[18:22]),
		SecondaryBootloader: version(d[22:26]),
		LeftMotor:           d[26] != 0,
		RightMotor:          d[27] != 0,
	}
	if !bytes.Equal(d[4:10], []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}) {
		info.BluetoothAddress = fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", d[9], d[8], d[7], d[6], d[5], d[4])
	}
	n := int(d[28])
	if 29+n <= len(d) {
		info.Serial = cleanSerial(d[29 : 29+n])
	}
	return info, nil
}

// cleanSerial returns a serial reported by the device when it is safe to use as device id and in file names
// (surrounding NULs and blanks removed, letters, digits and dashes only); empty when it is not
func cleanSerial(raw []byte) string {
	s := strings.Trim(string(raw), "\x00 \t\r\n")
	if len(s) == 0 || len(s) > maxSerialLen || !common.AlphanumericDashRegex.MatchString(s) {
		return ""
	}
	return s
}

// version formats four version bytes as major.minor.build (build u16 LE); empty when not present
func version(b []byte) string {
	if bytes.Equal(b, []byte{0xff, 0xff, 0xff, 0x00}) || bytes.Equal(b, []byte{0xaa, 0xaa, 0xaa, 0xaa}) {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", b[0], b[1], uint16(b[2])|uint16(b[3])<<8)
}

// battery is the parsed battery reply or battery notification
type battery struct {
	Level    int
	Charging int // 0 not charging, 1 charging, 2 fully charged
}

func parseBattery(d []byte) (*battery, error) {
	if len(d) < 2 {
		return nil, errors.New("battery status too short")
	}
	return &battery{Level: int(d[0]), Charging: int(d[1])}, nil
}

// writeRetry sends a report again when a signal interrupted the write (EINTR, which HIDAPI reports as the text
// "Interrupted system call"). On hidraw an interrupted write transfers nothing, so the repeat is safe; Go's runtime
// interrupts blocking system calls with its preemption signal.
func writeRetry(dev hidIO, out []byte) (err error) {
	for attempt := 0; attempt < 5; attempt++ {
		if _, err = dev.Write(out); err == nil || !interrupted(err) {
			return err
		}
		time.Sleep(time.Millisecond)
	}
	return err
}

func interrupted(err error) bool {
	return errors.Is(err, syscall.EINTR) || strings.HasSuffix(strings.ToLower(err.Error()), strings.ToLower(syscall.EINTR.Error()))
}
