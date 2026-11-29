package sabrev3pro

// License: GPL-3.0 or later

import (
	"errors"
	"strings"
	"syscall"
	"time"
)

// writeAttempts is how often a write interrupted by a signal is tried
const writeAttempts = 5

// retryTransport repeats HID calls that a signal interrupted (EINTR). Go's runtime interrupts blocking system calls
// with its preemption signal; without this a whole configuration access failed with "Interrupted system call"
// (as the SABRE v3 PRO behaves).
//   - Write: on hidraw an interrupted write transfers nothing, so sending it again is safe.
//   - ReadWithTimeout: waits again for the rest of the timeout. exchange in bragi.go means to do the same, but its
//     check compares Go's text "interrupted system call" with HIDAPI's strerror text "Interrupted system call"
//     case-sensitively, so it never matched.
type retryTransport struct {
	Transport
}

func (t retryTransport) Write(data []byte) (n int, err error) {
	for attempt := 0; attempt < writeAttempts; attempt++ {
		n, err = t.Transport.Write(data)
		if err == nil || !interrupted(err) {
			return n, err
		}
		time.Sleep(time.Millisecond)
	}
	return n, err
}

func (t retryTransport) ReadWithTimeout(data []byte, timeout time.Duration) (n int, err error) {
	deadline := time.Now().Add(timeout)
	for {
		n, err = t.Transport.ReadWithTimeout(data, timeout)
		if err == nil || !interrupted(err) {
			return n, err
		}
		if timeout = time.Until(deadline); timeout <= 0 {
			return 0, nil // the time is up: like a read without a report
		}
	}
}

// interrupted tells an EINTR, which HIDAPI reports as errno text ("Interrupted system call")
func interrupted(err error) bool {
	return errors.Is(err, syscall.EINTR) || strings.HasSuffix(strings.ToLower(err.Error()), strings.ToLower(syscall.EINTR.Error()))
}
