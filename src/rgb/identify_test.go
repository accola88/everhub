package rgb

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

func TestIdentifyRestoresLatestFrameWhenSwitchingPortsAndReleasing(t *testing.T) {
	start, end, total := IdentifyRange(1, map[int]int{1: 2, 4: 1, 2: 1}, func(id int) bool { return id == 4 })
	if start != 3 || end != 9 || total != 12 {
		t.Fatalf("wrong offset for external-first order: %d:%d of %d", start, end, total)
	}

	var state Identify
	var lock sync.Mutex
	lock.Lock()
	defer lock.Unlock()
	first := bytes.Repeat([]byte{5}, total)
	second := bytes.Repeat([]byte{7}, 6)
	state.Frame(0, first)
	state.Frame(1, second)
	writes := make(map[byte][]byte)
	write := func(port byte, frame []byte) { writes[port] = append([]byte(nil), frame...) }
	stopped := func() bool { return false }

	if !state.Start(&lock, 0, start, end, total, write, stopped) {
		t.Fatal("first marker refused")
	}
	if got := writes[0]; bytes.Equal(got, first) || !bytes.Equal(got[:start], first[:start]) || !bytes.Equal(got[end:], first[end:]) {
		t.Fatalf("marker changes the wrong LEDs: %v", got)
	}
	latest := bytes.Repeat([]byte{9}, total)
	state.Frame(0, latest)
	if !state.Start(&lock, 1, 0, 3, len(second), write, stopped) {
		t.Fatal("second marker refused")
	}
	if !bytes.Equal(writes[0], latest) {
		t.Fatal("switching ports did not restore the latest frame")
	}
	state.Stop(write)
	if !bytes.Equal(writes[1], second) {
		t.Fatal("release did not restore the second port")
	}
}

func TestIdentifyBlinksRegularlyByTickCount(t *testing.T) {
	original := bytes.Repeat([]byte{5}, 6)
	var state Identify
	state.Frame(0, original)
	state.port, state.start, state.end = 0, 0, 3
	// The deadline is far away: only the tick counter decides the phase.
	state.until = time.Now().Add(time.Hour)

	var last []byte
	write := func(_ byte, frame []byte) { last = append([]byte(nil), frame...) }
	var seen []byte
	for tick := 0; tick < identifyTicks; tick++ {
		if tick > 0 {
			if state.advance(0, write) {
				t.Fatalf("ended early at tick %d", tick)
			}
		}
		seen = append(seen, last0(state.overlay(0, original)))
		if tick > 0 && last0(last) != seen[tick] {
			t.Fatalf("tick %d wrote %d but the overlay says %d", tick, last0(last), seen[tick])
		}
	}
	for tick, level := range seen {
		want := byte(48)
		if tick%2 == 1 {
			want = 0
		}
		if level != want {
			t.Fatalf("tick %d: level %d, want %d (all: %v)", tick, level, want, seen)
		}
	}
	if !state.advance(0, write) || !bytes.Equal(last, original) || !state.until.IsZero() {
		t.Fatalf("final tick did not restore the original frame: %v", last)
	}
}

func TestIdentifyEndsWhenTickerStalls(t *testing.T) {
	original := bytes.Repeat([]byte{5}, 6)
	var state Identify
	state.Frame(0, original)
	state.port, state.start, state.end = 0, 0, 3
	state.until = time.Now().Add(-time.Millisecond)
	if got := state.overlay(0, original); !bytes.Equal(got, original) {
		t.Fatalf("expired marker still changes LEDs: %v", got)
	}
	var last []byte
	if !state.advance(0, func(_ byte, frame []byte) { last = append([]byte(nil), frame...) }) || !bytes.Equal(last, original) {
		t.Fatal("expired marker was not ended with the original frame")
	}
}

func last0(frame []byte) byte { return frame[0] }
