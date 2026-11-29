package sabrev3pro

// License: GPL-3.0 or later

import (
	"errors"
	"syscall"
	"testing"
	"time"
)

type flakyWriter struct {
	fails, writes int
	err           error
}

func (f *flakyWriter) Write(b []byte) (int, error) {
	f.writes++
	if f.writes <= f.fails {
		return -1, f.err
	}
	return len(b), nil
}

func (f *flakyWriter) ReadWithTimeout([]byte, time.Duration) (int, error) { return 0, nil }

func TestRetryTransportRepeatsInterruptedWrites(t *testing.T) {
	// HIDAPI reports errno as text
	f := &flakyWriter{fails: 2, err: errors.New("hid_write: Interrupted system call")}
	if n, err := (retryTransport{f}).Write(make([]byte, 65)); err != nil || n != 65 || f.writes != 3 {
		t.Fatalf("n %d err %v writes %d", n, err, f.writes)
	}
	f = &flakyWriter{fails: 1, err: syscall.EINTR}
	if _, err := (retryTransport{f}).Write(make([]byte, 65)); err != nil || f.writes != 2 {
		t.Fatalf("EINTR: err %v writes %d", err, f.writes)
	}
	// other errors are not repeated, endless interrupts give up
	f = &flakyWriter{fails: 1, err: errors.New("hid_write: No such device")}
	if _, err := (retryTransport{f}).Write(make([]byte, 65)); err == nil || f.writes != 1 {
		t.Fatalf("other error: err %v writes %d", err, f.writes)
	}
	f = &flakyWriter{fails: 100, err: syscall.EINTR}
	if _, err := (retryTransport{f}).Write(make([]byte, 65)); err == nil || f.writes != writeAttempts {
		t.Fatalf("endless EINTR: err %v writes %d", err, f.writes)
	}
}

type flakyReader struct {
	fails, reads int
}

func (f *flakyReader) Write(b []byte) (int, error) { return len(b), nil }

func (f *flakyReader) ReadWithTimeout(b []byte, _ time.Duration) (int, error) {
	f.reads++
	if f.reads <= f.fails {
		return -1, errors.New("hid_read_timeout: Interrupted system call")
	}
	return len(b), nil
}

func TestRetryTransportWaitsAgainAfterInterruptedReads(t *testing.T) {
	f := &flakyReader{fails: 3}
	if n, err := (retryTransport{f}).ReadWithTimeout(make([]byte, 64), time.Second); err != nil || n != 64 || f.reads != 4 {
		t.Fatalf("n %d err %v reads %d", n, err, f.reads)
	}
	// interrupted until the time is up: no error, like a read without a report
	f = &flakyReader{fails: 1 << 30}
	if n, err := (retryTransport{f}).ReadWithTimeout(make([]byte, 64), 20*time.Millisecond); err != nil || n != 0 {
		t.Fatalf("timeout: n %d err %v", n, err)
	}
}
