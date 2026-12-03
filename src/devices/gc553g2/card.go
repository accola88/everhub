package gc553g2

// The commands of the card. Every public method of Card is one explicit action: it opens one session (which takes the
// card away from the video driver, see usbfs.go), runs its commands and closes the session again. Nothing in this
// package talks to the card on its own, there is no polling.
//
// Settings are only written on SupportedWriteFirmware, and only after the firmware check of the same session: the
// session refuses to send a writing command before that (ErrNotGated). A setting is read first and written only when it
// differs; after a write it is read back and compared.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// Waiting for the card to come back after it restarted or switched its USB descriptor: it re-enumerates (new USB
// address) and the capture node reappears. 72 polls of 250 ms are 18 seconds.
const (
	reenumerationPolls = 72
	reenumerationPoll  = 250 * time.Millisecond
	edidModePolls      = 5
	acknowledgeIndex   = "a1 00 5f" // the answer to a descriptor switch
)

// readDelays are the waits before each try of a status read that gets no usable answer: the control endpoint can
// return stale data while the card settles
var readDelays = []time.Duration{0, 150 * time.Millisecond, 350 * time.Millisecond, 700 * time.Millisecond}

// Card is the command side of one capture card
type Card struct {
	tr        Transport
	loc       Locator
	mu        sync.Mutex // one session at a time
	abort     chan struct{}
	abortOnce sync.Once
	pause     func(time.Duration) bool // tests: replaces the real waiting; false means aborted
}

// NewCard returns the command side of a card behind a transport. loc tells where the card is on the bus.
func NewCard(tr Transport, loc Locator) *Card {
	return &Card{tr: tr, loc: loc, abort: make(chan struct{})}
}

// Abort makes a running action stop at its next wait (and refuses new ones). Sessions are always closed properly.
func (c *Card) Abort() { c.abortOnce.Do(func() { close(c.abort) }) }

func (c *Card) aborted() bool {
	select {
	case <-c.abort:
		return true
	default:
		return false
	}
}

func (c *Card) sleep(d time.Duration) error {
	if c.pause != nil {
		if !c.pause(d) {
			return ErrAborted
		}
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-c.abort:
		return ErrAborted
	}
}

// Find tells where the card is on the bus right now
func (c *Card) Find() (Identity, error) { return c.loc.Find() }

// session is the state of one open session
type session struct {
	card     *Card
	ch       Session
	firmware string // read once per session
	gated    bool   // the firmware was checked for writing in this session
}

// withSession runs fn in a session. The caller holds c.mu. The session is closed in every case.
func (c *Card) withSession(fn func(s *session) error) (err error) {
	if c.aborted() {
		return ErrAborted
	}
	ch, err := c.tr.Open()
	if err != nil {
		return err
	}
	s := &session{card: c, ch: ch}
	defer func() {
		if cerr := ch.Close(); cerr != nil && !IsGone(cerr) {
			err = errors.Join(err, fmt.Errorf("give the card back to the video driver: %w", cerr))
		}
	}()
	return fn(s)
}

// ---- the AT exchange ------------------------------------------------------------------------------------------------

type reply struct {
	status   []byte
	response []byte
}

func (s *session) control(requestType, request uint8, selector uint16, data []byte) (int, error) {
	n, err := s.ch.Control(requestType, request, selector<<8, extensionUnit<<8|commandInterface, data, controlTimeout)
	if err != nil {
		return n, &transportError{op: fmt.Sprintf("control transfer 0x%02x/0x%02x selector %d", requestType, request, selector), err: err}
	}
	return n, nil
}

// readControl reads from the unit: GET_CUR, GET_LEN or GET_INFO of one selector, 1 to 4096 bytes
func (s *session) readControl(selector uint16, request uint8, length int) ([]byte, error) {
	if (request != reqGetCur && request != reqGetLen && request != reqGetInfo) || length < 1 || length > maxControlLength {
		return nil, fmt.Errorf("control read of %d bytes is out of bounds", length)
	}
	buf := make([]byte, length)
	n, err := s.control(reqTypeIn, request, selector, buf)
	if err != nil {
		return nil, err
	}
	if n != length {
		return nil, fmt.Errorf("%w: %d of %d bytes", ErrShortReply, n, length)
	}
	return buf, nil
}

// submit sends a packet: first the length on selector 2, then the packet on selector 1
func (s *session) submit(payload []byte) error {
	steps := []struct {
		selector uint16
		content  []byte
	}{{selectorLength, le(len(payload), 2)}, {selectorData, payload}}
	for _, step := range steps {
		n, err := s.control(reqTypeOut, reqSetCur, step.selector, append([]byte(nil), step.content...))
		if err != nil {
			return err
		}
		if n != len(step.content) {
			return fmt.Errorf("short command transfer: %d/%d", n, len(step.content))
		}
	}
	return nil
}

// collect reads the status and the response of the card
func (s *session) collect() (*reply, error) {
	statusLen, err := s.readControl(selectorLength, reqGetLen, 2)
	if err != nil {
		return nil, err
	}
	status, err := s.readControl(selectorLength, reqGetCur, leInt(statusLen, false))
	if err != nil {
		return nil, err
	}
	length, err := s.readControl(selectorData, reqGetLen, 2)
	if err != nil {
		return nil, err
	}
	response, err := s.readControl(selectorData, reqGetCur, leInt(length, false))
	if err != nil {
		return nil, err
	}
	return &reply{status: status, response: response}, nil
}

func (s *session) exchange(payload []byte, settle time.Duration) (*reply, error) {
	if err := s.submit(payload); err != nil {
		return nil, err
	}
	if err := s.card.sleep(settle); err != nil {
		return nil, err
	}
	return s.collect()
}

// send sends a command from the allowlists; a writing command only after the firmware check of this session
func (s *session) send(command uint32, data []byte) (*reply, error) {
	switch {
	case readCommands[command]:
	case writeCommands[command]:
		if !s.gated {
			return nil, ErrNotGated
		}
	default:
		return nil, fmt.Errorf("command 0x%02x is not one this driver sends", command)
	}
	return s.exchange(requestPacket(command, data), settleAfterSubmit)
}

// status sends a read command without data
func (s *session) status(command uint32) (*reply, error) {
	if !readCommands[command] || command == cmdEdidBlockRead || command == cmdHdmiRxEdidRead {
		return nil, fmt.Errorf("command 0x%02x is not a status query", command)
	}
	return s.send(command, nil)
}

// readAt is a status read that tries again while the answer is short, invalid or empty
func (s *session) readAt(command uint32, allowShort bool) ([]byte, error) {
	var lastErr error
	var lastResponse []byte
	haveResponse := false
	for _, delay := range readDelays {
		if delay > 0 {
			if err := s.card.sleep(delay); err != nil {
				return nil, err
			}
		}
		r, err := s.status(command)
		if err != nil {
			if !errors.Is(err, ErrShortReply) {
				return nil, err
			}
			lastErr, haveResponse = err, false
			continue
		}
		lastResponse, haveResponse = r.response, true
		data, err := parseResponse(r.response, allowShort)
		if err == nil && len(data) == 0 {
			err = errors.New("missing response payload")
		}
		if err == nil {
			return data, nil
		}
		lastErr = err
	}
	detail := ""
	if haveResponse {
		detail = fmt.Sprintf(" (response: %s)", hexSpaced(lastResponse))
	}
	return nil, fmt.Errorf("AT query 0x%02x: %w%s", command, lastErr, detail)
}

// readSetting reads a value of size bytes through readAt (short form allowed)
func (s *session) readSetting(command uint32, size int, signed bool) (int, error) {
	data, err := s.readAt(command, true)
	if err != nil {
		return 0, err
	}
	if len(data) < size {
		return 0, fmt.Errorf("AT query 0x%02x returned an incomplete response: %s", command, hexSpaced(data))
	}
	return leInt(data[:size], signed), nil
}

// hdmiQuery is a status read without retry whose answer has to carry at least minimum bytes
func (s *session) hdmiQuery(command uint32, minimum int) ([]byte, error) {
	r, err := s.status(command)
	if err != nil {
		return nil, err
	}
	data, err := parseResponse(r.response, true)
	if err == nil && len(data) < minimum {
		err = fmt.Errorf("expected at least %d payload bytes, got %d", minimum, len(data))
	}
	if err != nil {
		return nil, fmt.Errorf("HDMI query 0x%02x: %w (response: %s)", command, err, hexSpaced(r.response))
	}
	return data, nil
}

// writeSetting sends a setting; the card answers with an acknowledgement or an echo of the value
func (s *session) writeSetting(command uint32, data []byte, echoes ...[]byte) error {
	r, err := s.send(command, data)
	if err != nil {
		return err
	}
	response, err := parseResponse(r.response, true)
	if err == nil && len(response) != 0 {
		matched := false
		for _, e := range echoes {
			matched = matched || bytes.Equal(response, e)
		}
		if !matched {
			err = errors.New("device acknowledgement did not match the requested setting")
		}
	}
	if err != nil {
		return fmt.Errorf("%w (response: %s)", err, hexSpaced(r.response))
	}
	return nil
}

// ---- firmware ---------------------------------------------------------------------------------------------------------

func (s *session) readFirmware() (string, error) {
	if s.firmware != "" {
		return s.firmware, nil
	}
	data, err := s.readAt(cmdFirmware, false)
	if err != nil {
		return "", err
	}
	if end := bytes.IndexByte(data, 0); end >= 0 {
		data = data[:end]
	}
	for _, b := range data {
		if b < 0x20 || b > 0x7e {
			return "", errors.New("the firmware version is not printable ASCII")
		}
	}
	if len(data) == 0 {
		return "", errors.New("the firmware version is empty")
	}
	s.firmware = string(data)
	return s.firmware, nil
}

// requireWriteFirmware is the gate in front of every write: the card must report SupportedWriteFirmware
func (s *session) requireWriteFirmware() error {
	firmware, err := s.readFirmware()
	if err != nil {
		return err
	}
	if firmware != SupportedWriteFirmware {
		return &FirmwareError{Firmware: firmware}
	}
	s.gated = true
	return nil
}

// ---- reading the whole card -------------------------------------------------------------------------------------------

// ReadStatus reads everything the pages show in one session (one interruption of the video capture). A value that
// cannot be read is left out and named in Status.Errors; a failing USB transfer ends the read.
func (c *Card) ReadStatus() (*Status, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := &Status{Errors: map[string]string{}}
	if id, err := c.loc.Find(); err == nil {
		st.Usb = &id
	}
	err := c.withSession(func(s *session) error {
		steps := []struct {
			name string
			run  func() error
		}{
			{"firmware", func() error {
				fw, err := s.readFirmware()
				st.Firmware, st.WriteSupported = fw, fw == SupportedWriteFirmware
				return err
			}},
			{"hdmi", func() error { return s.readHdmi(st) }},
			{"edidMode", func() error {
				data, err := s.hdmiQuery(cmdEdidModeGet, 1)
				if err == nil {
					st.EdidMode = &EdidModeState{Code: int(data[0]), Name: edidModeName(int(data[0]))}
				}
				return err
			}},
			{"hdmiPreset", func() error {
				code, err := s.readPreset()
				if err == nil {
					st.HdmiPreset = &PresetState{Code: code, Name: hdmiPresetName(code)}
				}
				return err
			}},
			{"hdrToSdr", func() error {
				v, err := s.readHdrToSdr()
				if err == nil {
					st.HdrToSdr = &v
				}
				return err
			}},
			{"audio", func() error { return s.readAudio(st) }},
			{"hdcpDetection", func() error {
				v, err := s.readSetting(cmdHdcpDetectionGet, 1, false)
				if err == nil {
					on := v != 0
					st.HdcpDetection = &on
				}
				return err
			}},
			{"usbMode", func() error {
				if err := s.requireUsbModeFirmware(); err != nil {
					return err
				}
				index, err := s.readUsbIndex()
				if err == nil {
					st.UsbMode = &UsbModeState{Index: index, Mode: UsbModeName(index)}
				}
				return err
			}},
			{"hdrMetadata", func() error {
				if st.Hdmi == nil || !st.Hdmi.Stable {
					return nil // there is no InfoFrame without a signal
				}
				data, err := s.readAt(cmdHdrMetadata, true)
				if err == nil {
					st.HdrMetadata = parseHdrMetadata(data)
				}
				return err
			}},
		}
		for _, step := range steps {
			if err := step.run(); err != nil {
				st.Errors[step.name] = err.Error()
				if IsTransport(err) || errors.Is(err, ErrAborted) {
					return nil // the channel is broken: further reads would only fail the same way
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return st, nil
}

// readHdmi reads whether the HDMI input is stable and, if so, its timing
func (s *session) readHdmi(st *Status) error {
	data, err := s.hdmiQuery(cmdHdmiStable, 4)
	if err != nil {
		return err
	}
	input := &HdmiInput{Stable: leInt(data[:4], false) == 1}
	if input.Stable {
		timing, err := s.hdmiQuery(cmdHdmiTiming, 40)
		if err != nil {
			return err
		}
		if input.Timing, err = parseHdmiTiming(timing); err != nil {
			return err
		}
		hdr := hdrDetected(timing)
		input.HdrDetected = &hdr
	}
	st.Hdmi = input
	return nil
}

func (s *session) readAudio(st *Status) error {
	audio := &AudioState{Gains: map[string]Gain{}}
	for _, ch := range audioChannels {
		v, err := s.readSetting(ch.ReadCmd, 2, true)
		if err != nil {
			return fmt.Errorf("%s: %w", ch.Name, err)
		}
		audio.Gains[ch.Name] = Gain{Value: v, Min: ch.Min, Max: ch.Max}
	}
	format, err := s.readSetting(cmdHdmiAudioFormat, 1, false)
	if err != nil {
		return err
	}
	rate, err := s.readSetting(cmdHdmiSamplingRate, 1, false)
	if err != nil {
		return err
	}
	nonPcm, err := s.readSetting(cmdNonPcmGet, 1, false)
	if err != nil {
		return err
	}
	on := nonPcm != 0
	audio.HdmiFormatCode, audio.HdmiSamplingRateCode, audio.NonPcmUsb = &format, &rate, &on
	st.Audio = audio
	return nil
}

func (s *session) readPreset() (int, error) {
	data, err := s.readAt(cmdHdmiPresetGet, true)
	if err != nil {
		return 0, err
	}
	return int(data[0]), nil
}

func (s *session) readHdrToSdr() (bool, error) {
	data, err := s.readAt(cmdHdrToSdrGet, true)
	if err != nil {
		return false, err
	}
	if len(data) < 4 {
		return false, fmt.Errorf("HDR-to-SDR status is incomplete: %s", hexSpaced(data))
	}
	return leInt(data[:4], false) != 0, nil
}

// requireUsbModeFirmware: the USB descriptor index is only read and written on SupportedWriteFirmware
func (s *session) requireUsbModeFirmware() error {
	firmware, err := s.readFirmware()
	if err != nil {
		return err
	}
	if firmware != SupportedWriteFirmware {
		return &FirmwareError{Firmware: firmware}
	}
	return nil
}

// readUsbIndex reads the USB descriptor index (0 or 1) from the 132 byte answer
func (s *session) readUsbIndex() (int, error) {
	r, err := s.status(cmdUsbDescriptorGet)
	if err != nil {
		return 0, err
	}
	data, err := parseResponse(r.response, false)
	if err != nil || len(data) != 132 || !bytes.Equal(data[:4], []byte{1, 0, 0, 0}) || data[4] > 1 {
		return 0, fmt.Errorf("unexpected descriptor-index response (%d bytes): %s", len(r.response), hexSpaced(r.response[:min(len(r.response), 12)]))
	}
	return int(data[4]), nil
}

// ---- settings ---------------------------------------------------------------------------------------------------------

// EdidModeResult is what SetEdidMode did
type EdidModeResult struct {
	Firmware     string
	Changed      bool
	PreviousMode string
	Mode         string
	Code         int
}

// SetEdidMode selects what the card shows its HDMI source as display: merge, copy or internal
func (c *Card) SetEdidMode(mode string) (*EdidModeResult, error) {
	target, ok := edidModeCode(mode)
	if !ok {
		return nil, fmt.Errorf("unknown EDID mode %q", mode)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var res *EdidModeResult
	err := c.withSession(func(s *session) error {
		firmware, err := s.readFirmware()
		if err != nil {
			return err
		}
		data, err := s.hdmiQuery(cmdEdidModeGet, 1)
		if err != nil {
			return err
		}
		before := int(data[0])
		res = &EdidModeResult{Firmware: firmware, Changed: before != target, PreviousMode: edidModeName(before), Mode: mode, Code: target}
		if before == target {
			return nil
		}
		if err := s.requireWriteFirmware(); err != nil {
			return err
		}
		if edidModeName(before) == "" {
			return fmt.Errorf("unknown current EDID mode code %d", before)
		}
		modeData := le(target, 4)
		if err := s.writeSetting(cmdEdidModeSet, modeData, modeData); err != nil {
			return err
		}
		current := before
		for i := 0; i < edidModePolls; i++ {
			if err := c.sleep(settleAfterWrite); err != nil {
				return err
			}
			data, err := s.hdmiQuery(cmdEdidModeGet, 1)
			if err != nil {
				return err
			}
			if current = int(data[0]); current == target {
				return nil
			}
		}
		return fmt.Errorf("EDID readback was %d, expected %d", current, target)
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SwitchResult is what a setting that is on or off did
type SwitchResult struct {
	Firmware string
	Changed  bool
	Before   bool
	Value    bool
}

// setSwitch writes an on/off setting that is read with read and written with write
func (c *Card) setSwitch(read func(s *session) (bool, error), write func(s *session, on bool) error, target bool) (*SwitchResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var res *SwitchResult
	err := c.withSession(func(s *session) error {
		before, err := read(s)
		if err != nil {
			return err
		}
		res = &SwitchResult{Changed: before != target, Before: before, Value: before}
		if before == target {
			return nil
		}
		if err := s.requireWriteFirmware(); err != nil {
			return err
		}
		res.Firmware = s.firmware
		if err := write(s, target); err != nil {
			return err
		}
		if err := c.sleep(settleAfterWrite); err != nil {
			return err
		}
		after, err := read(s)
		if err != nil {
			return err
		}
		if after != target {
			return errors.New("readback differs from the requested setting")
		}
		res.Value = after
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func onOff4(on bool) []byte {
	if on {
		return le(1, 4)
	}
	return le(0, 4)
}

// SetHdrToSdr switches the card's HDR-to-SDR conversion
func (c *Card) SetHdrToSdr(on bool) (*SwitchResult, error) {
	return c.setSwitch(
		(*session).readHdrToSdr,
		func(s *session, on bool) error {
			data := []byte{0}
			if on {
				data[0] = 1
			}
			return s.writeSetting(cmdHdrToSdrSet, data, data, onOff4(on))
		}, on)
}

// SetAudioBitstream switches non-PCM (bitstream) audio on the USB side
func (c *Card) SetAudioBitstream(on bool) (*SwitchResult, error) {
	return c.setSwitch(
		func(s *session) (bool, error) { v, err := s.readSetting(cmdNonPcmGet, 1, false); return v != 0, err },
		func(s *session, on bool) error {
			data := onOff4(on)
			return s.writeSetting(cmdNonPcmSet, data, data, data[:1])
		}, on)
}

// SetHdcpDetection switches the card's HDCP detection of the HDMI source
func (c *Card) SetHdcpDetection(on bool) (*SwitchResult, error) {
	return c.setSwitch(
		func(s *session) (bool, error) {
			v, err := s.readSetting(cmdHdcpDetectionGet, 1, false)
			return v != 0, err
		},
		func(s *session, on bool) error {
			data := onOff4(on)
			return s.writeSetting(cmdHdcpDetectionSet, data, data, data[:1])
		}, on)
}

// AutoVrrResult is what SetAutoVrr did
type AutoVrrResult struct {
	Firmware string
	Value    bool // what the card acknowledged
}

// SetAutoVrr switches Automatic VRR. The card has no command to read the setting, so the value is always written (no
// comparison, no readback) and only the acknowledgement is checked: the answer must be the setting as 4 bytes little
// endian (the short form is fine, an answer without payload is not).
func (c *Card) SetAutoVrr(on bool) (*AutoVrrResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var res *AutoVrrResult
	err := c.withSession(func(s *session) error {
		if err := s.requireWriteFirmware(); err != nil {
			return err
		}
		value := 0
		if on {
			value = 1
		}
		r, err := s.send(cmdAutoVrrSet, []byte{byte(value)})
		if err != nil {
			return err
		}
		echo, err := parseResponse(r.response, true)
		if err != nil || !bytes.Equal(echo, le(value, 4)) {
			if err == nil {
				err = errors.New("the acknowledgement did not echo the requested setting")
			}
			return fmt.Errorf("auto-VRR: %w (response: %s)", err, hexSpaced(r.response))
		}
		res = &AutoVrrResult{Firmware: s.firmware, Value: on}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GainResult is what SetAudioGain did
type GainResult struct {
	Firmware string
	Changed  bool
	Channel  string
	Before   int
	Value    int
	Min      int
	Max      int
}

// SetAudioGain sets one mixer gain (channel hdmi, headphones, microphone or controller) in the range of that channel
func (c *Card) SetAudioGain(channel string, gain int) (*GainResult, error) {
	ch, ok := audioChannelByName(channel)
	if !ok {
		return nil, fmt.Errorf("unknown audio channel %q", channel)
	}
	if gain < ch.Min || gain > ch.Max {
		return nil, fmt.Errorf("%s gain must be between %d and %d", channel, ch.Min, ch.Max)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var res *GainResult
	err := c.withSession(func(s *session) error {
		before, err := s.readSetting(ch.ReadCmd, 2, true)
		if err != nil {
			return err
		}
		res = &GainResult{Changed: before != gain, Channel: channel, Before: before, Value: before, Min: ch.Min, Max: ch.Max}
		if before == gain {
			return nil
		}
		if err := s.requireWriteFirmware(); err != nil {
			return err
		}
		res.Firmware = s.firmware
		data := le(gain, ch.WriteSize)
		echoes := [][]byte{data, le(gain, 2)}
		if channel == "controller" {
			// the controller channel answers a write with a nonzero success byte
			echoes = append(echoes, []byte{1}, []byte{1, 0, 0, 0})
		}
		if err := s.writeSetting(ch.WriteCmd, data, echoes...); err != nil {
			return err
		}
		if err := c.sleep(settleAfterWrite); err != nil {
			return err
		}
		after, err := s.readSetting(ch.ReadCmd, 2, true)
		if err != nil {
			return err
		}
		if after != gain {
			return fmt.Errorf("%s gain readback was %d, expected %d", channel, after, gain)
		}
		res.Value = after
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ---- restart and USB mode: the card re-enumerates ------------------------------------------------------------------------

// PresetResult is what SetHdmiPreset did
type PresetResult struct {
	Firmware       string
	Changed        bool
	PreviousPreset string
	Preset         string
	Code           int
	Restarted      bool      // the card restarted and re-enumerated
	Usb            *Identity // the card after the restart
}

// SetHdmiPreset selects the HDMI compatibility preset (2.1-144, 2.1-120 or 2.0). The card has to restart for it to take
// effect: it leaves the USB bus for a few seconds, the capture node and the audio device disappear, and the preset is
// read back after it is back.
func (c *Card) SetHdmiPreset(name string) (*PresetResult, error) {
	base, ok := hdmiPresetBase(name)
	if !ok {
		return nil, fmt.Errorf("unknown HDMI preset %q", name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	before, err := c.loc.Find()
	if err != nil {
		return nil, err
	}
	var res *PresetResult
	var target int
	err = c.withSession(func(s *session) error {
		firmware, err := s.readFirmware()
		if err != nil {
			return err
		}
		code, err := s.readPreset()
		if err != nil {
			return fmt.Errorf("could not read the HDMI preset before switching: %w", err)
		}
		previous := hdmiPresetName(code)
		res = &PresetResult{Firmware: firmware, PreviousPreset: previous, Preset: previous, Code: code}
		if name == previous {
			return nil
		}
		if err := s.requireWriteFirmware(); err != nil {
			return err
		}
		if previous == "" || previous == "1.4" {
			return fmt.Errorf("cannot determine the compatible HDMI preset group from code %d", code)
		}
		target = base
		if code >= 4 {
			target += 4
		}
		data := []byte{byte(target)}
		if err := s.writeSetting(cmdHdmiPresetSet, data, data, le(target, 4)); err != nil {
			return err
		}
		res.Changed = true
		if err := c.sleep(settleAfterWrite); err != nil {
			return err
		}
		// the card can leave the bus before it answers the restart
		if err := s.writeSetting(cmdRestart, nil); err != nil && !IsGone(err) {
			return fmt.Errorf("the preset was written but the card could not be restarted: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !res.Changed {
		return res, nil
	}
	id, changed, err := c.waitReenumerated(before.Address)
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, errors.New("the capture device did not become ready after USB re-enumeration")
	}
	res.Restarted, res.Usb = true, &id
	err = c.withSession(func(s *session) error {
		actual, err := s.readPreset()
		if err != nil {
			return fmt.Errorf("could not verify the HDMI preset after the restart: %w", err)
		}
		if actual != target {
			return fmt.Errorf("HDMI preset readback was %d, expected %d", actual, target)
		}
		res.Code, res.Preset = actual, hdmiPresetName(actual)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// UsbModeResult is what ReadUsbMode and SetUsbMode did
type UsbModeResult struct {
	Firmware     string
	Changed      bool
	IndexBefore  int
	Index        int
	Mode         string // 4k60 or 4k144
	Reenumerated bool
	Usb          *Identity // the card after the switch
}

// ReadUsbMode reads the USB descriptor index. Like the switch it only works on SupportedWriteFirmware.
func (c *Card) ReadUsbMode() (*UsbModeResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readUsbMode()
}

func (c *Card) readUsbMode() (*UsbModeResult, error) {
	var res *UsbModeResult
	err := c.withSession(func(s *session) error {
		if err := s.requireUsbModeFirmware(); err != nil {
			return err
		}
		index, err := s.readUsbIndex()
		if err != nil {
			return err
		}
		res = &UsbModeResult{Firmware: s.firmware, IndexBefore: index, Index: index, Mode: UsbModeName(index)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SetUsbMode switches the USB descriptor the card presents: 4k60 (index 0) or 4k144 (index 1, the 4K120/144 modes).
// The card re-enumerates on the bus by itself; the new index is read back after it is back. Whether the capture
// formats really changed is not checked here.
func (c *Card) SetUsbMode(mode string) (*UsbModeResult, error) {
	target := -1
	for i, name := range UsbModeNames() {
		if name == mode {
			target = i
		}
	}
	if target < 0 {
		return nil, fmt.Errorf("unknown USB mode %q", mode)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	before, err := c.loc.Find()
	if err != nil {
		return nil, err
	}
	var res *UsbModeResult
	err = c.withSession(func(s *session) error {
		if err := s.requireWriteFirmware(); err != nil {
			return err
		}
		index, err := s.readUsbIndex()
		if err != nil {
			return err
		}
		res = &UsbModeResult{Firmware: s.firmware, IndexBefore: index, Index: index, Mode: UsbModeName(index)}
		if index == target {
			return nil
		}
		res.Changed = true
		// An accepted command can remove this USB device before the answer is read: that is the card re-enumerating
		if err := s.sendIndex(target); err != nil && !IsGone(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !res.Changed {
		return res, nil
	}
	id, changed, err := c.waitReenumerated(before.Address)
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, errors.New("the capture device did not become ready after USB re-enumeration")
	}
	verified, err := c.readUsbModeAfterReenumeration()
	if err != nil {
		return nil, fmt.Errorf("the mode switch could not be verified: %w", err)
	}
	if verified.Index != target {
		return nil, fmt.Errorf("descriptor-index readback was %d, expected %d", verified.Index, target)
	}
	res.Index, res.Mode, res.Reenumerated, res.Usb = verified.Index, verified.Mode, true, &id
	return res, nil
}

// A video node can appear before udev has finished assigning the new USB node's permissions.
// Retry the readback only: a second descriptor write would restart a card that has already switched.
func (c *Card) readUsbModeAfterReenumeration() (*UsbModeResult, error) {
	var err error
	for attempt := 0; attempt < reenumerationPolls; attempt++ {
		var mode *UsbModeResult
		mode, err = c.readUsbMode()
		if !errors.Is(err, os.ErrPermission) && !IsGone(err) && !errors.Is(err, ErrNoCard) {
			return mode, err
		}
		if attempt+1 < reenumerationPolls {
			if waitErr := c.sleep(reenumerationPoll); waitErr != nil {
				return nil, waitErr
			}
		}
	}
	return nil, err
}

// sendIndex asks the card to present descriptor 0 or 1
func (s *session) sendIndex(index int) error {
	if index != 0 && index != 1 {
		return errors.New("only descriptor index 0 or 1 is allowed")
	}
	if !s.gated {
		return ErrNotGated
	}
	packet := requestPacket(cmdUsbDescriptorSet, append(le(1, 4), le(index, 4)...))
	if err := s.submit(packet); err != nil {
		return err
	}
	if err := s.card.sleep(settleAfterWrite); err != nil {
		return err
	}
	r, err := s.collect()
	if err != nil {
		return err
	}
	if hexSpaced(r.response) != acknowledgeIndex {
		return fmt.Errorf("unexpected mode command reply: %s", hexSpaced(r.response))
	}
	return nil
}

// waitReenumerated waits for the card to show up with another USB address and its capture node. It returns the card's
// identity and whether the address changed at all.
func (c *Card) waitReenumerated(previous int) (Identity, bool, error) {
	var id Identity
	changed := false
	for i := 0; i < reenumerationPolls; i++ {
		if cur, err := c.loc.Find(); err == nil && cur.Address != previous {
			id, changed = cur, true
			if cur.VideoDevice != "" {
				return id, true, nil
			}
		}
		if err := c.sleep(reenumerationPoll); err != nil {
			return id, changed, err
		}
	}
	return id, changed, nil
}

// ---- EDID -------------------------------------------------------------------------------------------------------------

// readEdidBlock reads one 128 byte block of the EDID tables stored in the card
func (s *session) readEdidBlock(preset, block int, validate bool) ([]byte, error) {
	if preset < 0 || preset >= edidPresetSlots || block < 0 || block >= edidMaxBlocks {
		return nil, errors.New("EDID preset or block is out of range")
	}
	offset := preset*512 + block*edidBlockSize
	r, err := s.send(cmdEdidBlockRead, append(le(offset, 2), le(edidBlockSize, 2)...))
	if err != nil {
		return nil, err
	}
	data, err := parseResponse(r.response, true)
	if err == nil && len(data) < edidBlockSize {
		err = fmt.Errorf("expected %d EDID bytes, received %d", edidBlockSize, len(data))
	}
	if err == nil && validate && !validBlock(data[:edidBlockSize]) {
		err = errors.New("invalid EDID block checksum")
	}
	if err != nil {
		return nil, fmt.Errorf("EDID preset %d, block %d: %w", preset, block, err)
	}
	return data[:edidBlockSize], nil
}

// ReadEdidTable reads the EDID table stored in the card for a preset (0 to 6), or for the active preset with preset -1,
// and checks the checksum of every block. The table is the one stored before it is merged with the monitor's EDID.
func (c *Card) ReadEdidTable(preset int) (*EdidTable, error) {
	if preset < -1 || preset >= edidPresetSlots {
		return nil, errors.New("EDID preset is out of range")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var res *EdidTable
	err := c.withSession(func(s *session) error {
		slot := preset
		if slot < 0 {
			var err error
			if slot, err = s.readPreset(); err != nil {
				return err
			}
		}
		first, err := s.readEdidBlock(slot, 0, true)
		if err != nil {
			return err
		}
		if err := validBase(first); err != nil {
			return err
		}
		data := append([]byte(nil), first...)
		for block := 1; block <= int(first[126]); block++ {
			b, err := s.readEdidBlock(slot, block, true)
			if err != nil {
				return err
			}
			data = append(data, b...)
		}
		info, err := describeEdid(data)
		if err != nil {
			return err
		}
		res = &EdidTable{Preset: slot, PresetName: hdmiPresetName(slot), Info: info}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// readHdmiRxEdid reads blockCount blocks of the EDID the card offers its HDMI source
func (s *session) readHdmiRxEdid(blockCount int) ([]byte, error) {
	if blockCount < 1 || blockCount > edidMaxBlocks {
		return nil, errors.New("HDMI RX EDID must have between one and four blocks")
	}
	var out []byte
	for index := 0; index < blockCount; index++ {
		last := byte(0)
		if index+1 == blockCount {
			last = 1
		}
		request := append([]byte{last, 0}, le(edidBlockSize, 2)...)
		request = append(request, le(edidBlockSize*blockCount, 2)...)
		r, err := s.send(cmdHdmiRxEdidRead, request)
		if err != nil {
			return nil, err
		}
		data, err := parseResponse(r.response, true)
		if err == nil && (len(data) < edidBlockSize || !validBlock(data[:edidBlockSize])) {
			err = errors.New("invalid EDID block length or checksum")
		}
		if err != nil {
			return nil, fmt.Errorf("HDMI RX EDID block %d: %w (response: %s)", index, err, hexSpaced(r.response))
		}
		out = append(out, data[:edidBlockSize]...)
	}
	return out, nil
}

func (s *session) readLiveEdid() ([]byte, error) {
	first, err := s.readHdmiRxEdid(1)
	if err != nil {
		return nil, err
	}
	if err := validBase(first); err != nil {
		return nil, err
	}
	count := int(first[126]) + 1
	if count == 1 {
		return first, nil
	}
	data, err := s.readHdmiRxEdid(count)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(data[:edidBlockSize], first) {
		return nil, errors.New("HDMI RX EDID changed during the read")
	}
	return data, nil
}

// ReadEdidLive reads the EDID the card currently offers its HDMI source (it depends on the EDID mode)
func (c *Card) ReadEdidLive() (*EdidLive, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var res *EdidLive
	err := c.withSession(func(s *session) error {
		mode, err := s.hdmiQuery(cmdEdidModeGet, 1)
		if err != nil {
			return err
		}
		data, err := s.readLiveEdid()
		if err != nil {
			return err
		}
		info, err := describeEdid(data)
		if err != nil {
			return err
		}
		res = &EdidLive{Mode: edidModeName(int(mode[0])), ModeCode: int(mode[0]), Info: info}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
