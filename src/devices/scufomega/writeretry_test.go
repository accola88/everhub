package scufomega

import (
	"errors"
	"testing"
	"time"
)

type interruptedWriter struct{ fails, writes int }

func (w *interruptedWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes <= w.fails {
		return -1, errors.New("hid_write: Interrupted system call")
	}
	return len(p), nil
}

func (w *interruptedWriter) ReadWithTimeout([]byte, time.Duration) (int, error) { return 0, nil }

func TestWriteRetryRepeatsInterruptedWrites(t *testing.T) {
	w := &interruptedWriter{fails: 2}
	if err := writeRetry(w, make([]byte, 64)); err != nil || w.writes != 3 {
		t.Fatalf("err %v writes %d", err, w.writes)
	}
	w = &interruptedWriter{fails: 100}
	if err := writeRetry(w, make([]byte, 64)); err == nil || w.writes != 5 {
		t.Fatalf("endless: err %v writes %d", err, w.writes)
	}
}
