package rgb

import (
	"sort"
	"sync"
	"time"
)

const (
	// identifyTicks half-seconds make up one marker: 5 s in total.
	identifyTicks = 10
)

// identifyStep is the length of one on or off phase.
var identifyStep = 500 * time.Millisecond

// Identify stores the original frames and temporarily overlays one LED range.
// All methods and the write callback use the controller's provided frame lock.
// The blink phase counts ticks, so on and off last equally long; the deadline
// only guards against a stalled ticker.
type Identify struct {
	frames     map[byte][]byte
	port       byte
	start, end int
	until      time.Time
	tick       int
	generation uint64
}

// IdentifyRange locates a channel using the controller's RGB frame order.
func IdentifyRange(id int, counts map[int]int, externalFirst func(int) bool) (start, end, total int) {
	keys := make([]int, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if externalFirst != nil && externalFirst(a) != externalFirst(b) {
			return externalFirst(a)
		}
		return a < b
	})
	for _, key := range keys {
		next := total + 3*counts[key]
		if key == id {
			start, end = total, next
		}
		total = next
	}
	return
}

// Frame remembers the latest unmodified colours, including changes while blinking.
func (s *Identify) Frame(port byte, frame []byte) []byte {
	if s.frames == nil {
		s.frames = make(map[byte][]byte)
	}
	if s.port == port && len(s.frames[port]) != len(frame) {
		s.until = time.Time{}
		s.generation++
	}
	s.frames[port] = append(s.frames[port][:0], frame...)
	return s.overlay(port, frame)
}

func (s *Identify) overlay(port byte, frame []byte) []byte {
	if s.port != port || !time.Now().Before(s.until) {
		return frame
	}
	out := append([]byte(nil), frame...)
	// Dim white also works on controllers that send BGR.
	level := byte(48)
	if s.tick%2 != 0 {
		level = 0
	}
	for i := s.start; i < s.end; i++ {
		out[i] = level
	}
	return out
}

// Start is called with lock held. The callback writes an already prepared frame.
func (s *Identify) Start(lock *sync.Mutex, port byte, start, end, total int, write func(byte, []byte), stopped func() bool) bool {
	if stopped() || start < 0 || end <= start || end > total || len(s.frames[port]) != total {
		return false
	}
	if !s.until.IsZero() && s.port != port {
		write(s.port, s.frames[s.port])
	}
	s.port, s.start, s.end = port, start, end
	s.until = time.Now().Add(identifyTicks * identifyStep)
	s.tick = 0
	s.generation++
	generation := s.generation
	write(port, s.overlay(port, s.frames[port]))
	step := identifyStep
	go func() {
		ticker := time.NewTicker(step)
		defer ticker.Stop()
		for range ticker.C {
			lock.Lock()
			if s.generation != generation || stopped() {
				lock.Unlock()
				return
			}
			done := s.advance(port, write)
			lock.Unlock()
			if done {
				return
			}
		}
	}()
	return true
}

// advance moves the marker to its next phase and writes the frame. The caller
// holds the lock. It reports true once the marker ended and the original frame
// was written.
func (s *Identify) advance(port byte, write func(byte, []byte)) bool {
	s.tick++
	done := s.tick >= identifyTicks || !time.Now().Before(s.until)
	if done {
		s.until = time.Time{}
	}
	write(port, s.overlay(port, s.frames[port]))
	return done
}

// Stop restores the latest frame for the active target.
func (s *Identify) Stop(write func(byte, []byte)) {
	if s.until.IsZero() {
		return
	}
	s.until = time.Time{}
	s.generation++
	write(s.port, s.frames[s.port])
}
