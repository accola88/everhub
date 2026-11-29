package sabrev3pro

// License: GPL-3.0 or later

import (
	"bytes"
	"syscall"
	"testing"
	"time"
)

type sessionTransport struct {
	request []byte
	reads   int
	writes  int
}

func (s *sessionTransport) Write(data []byte) (int, error) {
	s.request = bytes.Clone(data)
	s.writes++
	return len(data), nil
}

func (s *sessionTransport) ReadWithTimeout(data []byte, _ time.Duration) (int, error) {
	s.reads++
	if s.reads == 1 {
		return 0, syscall.EINTR
	}
	data[0], data[2], data[3] = s.request[1], s.request[3], s.request[4]
	if s.request[5] == 1 {
		copy(data[5:9], s.request[6:10])
		if s.reads == 2 {
			data[5] ^= 1 // A different client's session reply.
		}
		data[9] = 4
	}
	return len(data), nil
}

func TestSessionIgnoresInterruptedReadAndForeignReply(t *testing.T) {
	transport := &sessionTransport{}
	err := withSession(transport, 1, func(id byte) error {
		if id != 4 {
			t.Errorf("session = %d, want 4", id)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if transport.writes != 2 {
		t.Errorf("writes = %d, want one start and one close", transport.writes)
	}
	want := []byte{0, 1, 1, 4, sessionControl, 2, 0, 0, 0, 0, 4}
	if !bytes.Equal(transport.request[:len(want)], want) {
		t.Errorf("close frame = % x, want % x", transport.request[:len(want)], want)
	}
}

func TestReplaceButtonPreservesOtherAssignments(t *testing.T) {
	original := []byte{0x3d, 0xac, 0, 0, 3, 1, 0, 0, 0x63, 0x6d, 0x61, 0, 4, 1, 0, 0, 0x64, 0x6d, 0x61, 0}
	next, err := replaceButtonAssignment(original, Back, 28003, false)
	if err != nil {
		t.Fatal(err)
	}
	want := append(bytes.Clone(original[:4]), original[12:]...)
	if !bytes.Equal(next, want) {
		t.Errorf("assignment map = % x, want % x", next, want)
	}
	if _, err := replaceButtonAssignment(original[:len(original)-1], Back, 28003, true); err == nil {
		t.Error("truncated assignment accepted")
	}
}
