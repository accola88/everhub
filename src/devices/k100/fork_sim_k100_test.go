//go:build everhubsim

package k100

// Simulation of the K100 start with things that can go wrong (go test -tags everhubsim -run TestSimK100 -v ./src/devices/k100/).
// The keyboard is simulated with answer delays, lost answers, a hang that ends, foreign reports, slow writes and
// unplugging; the start runs with the real pauses and time limits (TestSimK100Random: all times divided by 20).

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sstallion/go-hid"
)

type simReport struct {
	at   time.Time
	data []byte
}

// simKeyboard: delay(cmd, n) is the answer time of the n-th request of a command (< 0: no answer)
type simKeyboard struct {
	mu         sync.Mutex
	begin      time.Time
	pending    []simReport
	count      map[string]int
	writes     []string
	delay      func(cmd string, n int, since time.Duration) time.Duration
	writeDelay time.Duration
	unplugAt   time.Duration
	shortAll   bool
	closed     bool
}

func newSimKeyboard(delay func(cmd string, n int, since time.Duration) time.Duration) *simKeyboard {
	return &simKeyboard{begin: time.Now(), count: map[string]int{}, delay: delay}
}

func (k *simKeyboard) gone() bool { return k.unplugAt > 0 && time.Since(k.begin) >= k.unplugAt }

func (k *simKeyboard) report(name string, fw [3]int) []byte {
	a := make([]byte, 64)
	a[1] = 0x08
	if name == "firmware" {
		a[3], a[4] = byte(fw[0]), byte(fw[1])
		binary.LittleEndian.PutUint16(a[5:7], uint16(fw[2]))
	}
	if name == "stray" {
		a[1], a[3], a[4], a[5] = 0x02, 7, 7, 7 // looks like a firmware 7.7.7 when read as one
	}
	return a
}

func (k *simKeyboard) push(at time.Time, data []byte) {
	k.pending = append(k.pending, simReport{at: at, data: data})
	sort.SliceStable(k.pending, func(i, j int) bool { return k.pending[i].at.Before(k.pending[j].at) })
}

func (k *simKeyboard) Write(p []byte) (int, error) {
	time.Sleep(k.writeDelay)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.gone() {
		return 0, errors.New("no such device")
	}
	name := (&fakeKeyboard{}).command(p)
	k.writes = append(k.writes, name)
	n := k.count[name]
	k.count[name]++
	if d := k.delay(name, n, time.Since(k.begin)); d >= 0 {
		data := k.report(name, [3]int{1, 20, 42})
		if k.shortAll {
			data = data[:3]
		}
		k.push(time.Now().Add(d), data)
	}
	return len(p), nil
}

func (k *simKeyboard) ReadWithTimeout(p []byte, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	for {
		k.mu.Lock()
		if k.gone() {
			k.mu.Unlock()
			return -1, errors.New("no such device")
		}
		if len(k.pending) > 0 && !k.pending[0].at.After(time.Now()) {
			r := k.pending[0]
			k.pending = k.pending[1:]
			k.mu.Unlock()
			return copy(p, r.data), nil
		}
		k.mu.Unlock()
		if !time.Now().Before(deadline) {
			return 0, hid.ErrTimeout
		}
		time.Sleep(time.Millisecond)
	}
}

func (k *simKeyboard) Close() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.closed = true
	return nil
}

func (k *simKeyboard) sent() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return strings.Join(k.writes, ",")
}

func simRun(k *simKeyboard) string {
	d := &Device{Serial: "sim-k100", Product: "K100"}
	start := time.Now()
	ok := d.forkStart(k)
	took := time.Since(start).Round(10 * time.Millisecond)
	if !ok {
		return fmt.Sprintf("skipped after %v (closed=%v), sent %s", took, k.closed, k.sent())
	}
	verdict := "firmware right"
	if d.Firmware != "1.20.42" {
		verdict = "FIRMWARE WRONG: " + d.Firmware
	}
	return fmt.Sprintf("started after %v, %s, sent %s", took, verdict, k.sent())
}

func fast(string, int, time.Duration) time.Duration { return 5 * time.Millisecond }

func TestSimK100(t *testing.T) {
	scenarios := []struct {
		name  string
		setup func() *simKeyboard
	}{
		{"answers at once", func() *simKeyboard { return newSimKeyboard(fast) }},
		{"every answer after 1.9 s (just within the limit)", func() *simKeyboard {
			return newSimKeyboard(func(string, int, time.Duration) time.Duration { return 1900 * time.Millisecond })
		}},
		{"first firmware answer after 2.1 s (just too late)", func() *simKeyboard {
			return newSimKeyboard(func(c string, n int, _ time.Duration) time.Duration {
				if c == "firmware" && n == 0 {
					return 2100 * time.Millisecond
				}
				return 5 * time.Millisecond
			})
		}},
		{"first firmware answer after 3.5 s (during the second attempt)", func() *simKeyboard {
			return newSimKeyboard(func(c string, n int, _ time.Duration) time.Duration {
				if c == "firmware" && n == 0 {
					return 3500 * time.Millisecond
				}
				return 5 * time.Millisecond
			})
		}},
		{"first firmware answer lost, LED answer of the retry late", func() *simKeyboard {
			return newSimKeyboard(func(c string, n int, _ time.Duration) time.Duration {
				switch {
				case c == "firmware" && n == 0:
					return -1
				case c == "led" && n == 1:
					return 1500 * time.Millisecond
				}
				return 5 * time.Millisecond
			})
		}},
		{"keyboard hangs for the first 3 s, then answers", func() *simKeyboard {
			return newSimKeyboard(func(_ string, _ int, since time.Duration) time.Duration {
				if since < 3*time.Second {
					return -1
				}
				return 5 * time.Millisecond
			})
		}},
		{"keyboard hangs for good (the incident without unplugging)", func() *simKeyboard {
			return newSimKeyboard(func(string, int, time.Duration) time.Duration { return -1 })
		}},
		{"hangs, unplugged after 4 s (the incident)", func() *simKeyboard {
			k := newSimKeyboard(func(c string, _ int, _ time.Duration) time.Duration {
				if c == "firmware" {
					return -1
				}
				return 5 * time.Millisecond
			})
			k.unplugAt = 4 * time.Second
			return k
		}},
		{"unplugged during the pause before software mode", func() *simKeyboard {
			k := newSimKeyboard(fast)
			k.unplugAt = 700 * time.Millisecond
			return k
		}},
		{"unplugged while the LED ports settle", func() *simKeyboard {
			k := newSimKeyboard(fast)
			k.unplugAt = 1700 * time.Millisecond
			return k
		}},
		{"30 foreign reports waiting at the start", func() *simKeyboard {
			k := newSimKeyboard(fast)
			for i := 0; i < 30; i++ {
				k.push(time.Now(), k.report("stray", [3]int{}))
			}
			return k
		}},
		{"a foreign report every 20 ms", func() *simKeyboard {
			k := newSimKeyboard(fast)
			for at := time.Duration(0); at < 20*time.Second; at += 20 * time.Millisecond {
				k.push(time.Now().Add(at), k.report("stray", [3]int{}))
			}
			return k
		}},
		{"every write blocks 5 s (USB timeout), no answers", func() *simKeyboard {
			k := newSimKeyboard(func(string, int, time.Duration) time.Duration { return -1 })
			k.writeDelay = 5 * time.Second
			return k
		}},
		{"only answers too short", func() *simKeyboard {
			k := newSimKeyboard(fast)
			k.shortAll = true
			return k
		}},
	}
	var mu sync.Mutex
	results := make([]string, len(scenarios))
	var wg sync.WaitGroup
	for i, sc := range scenarios {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := simRun(sc.setup())
			mu.Lock()
			results[i] = fmt.Sprintf("%s:\n    %s", sc.name, r)
			mu.Unlock()
		}()
	}
	wg.Wait()
	t.Logf("\n%s", strings.Join(results, "\n"))
}

// random answer delays and lost answers, 400 starts (SIM_RUNS), all times divided by 20
func TestSimK100Random(t *testing.T) {
	const scale = 20
	mode, read, retry, settle, drain := forkModePause, forkReadLimit, forkRetryPause, forkLedSettle, forkDrainLimit
	forkModePause, forkReadLimit, forkRetryPause = forkModePause/scale, forkReadLimit/scale, forkRetryPause/scale
	forkLedSettle, forkDrainLimit = forkLedSettle/scale, forkDrainLimit/scale
	defer func() {
		forkModePause, forkReadLimit, forkRetryPause, forkLedSettle, forkDrainLimit = mode, read, retry, settle, drain
	}()

	var mu sync.Mutex
	counts := map[string]int{}
	var wrong []string
	var wg sync.WaitGroup
	runs := 400
	if n, err := strconv.Atoi(os.Getenv("SIM_RUNS")); err == nil && n > 0 {
		runs = n
	}
	for run := 0; run < runs; run++ {
		wg.Add(1)
		go func(seed int64) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(seed))
			var rmu sync.Mutex
			var plan []string
			k := newSimKeyboard(func(c string, n int, _ time.Duration) time.Duration {
				rmu.Lock()
				defer rmu.Unlock()
				var d time.Duration
				switch x := rng.Float64(); {
				case x < 0.15:
					d = -1 // lost
				case x < 0.45:
					d = time.Duration(rng.Int63n(int64(4 * time.Second / scale))) // up to twice the time limit
				default:
					d = time.Duration(rng.Int63n(int64(20 * time.Millisecond / scale)))
				}
				plan = append(plan, fmt.Sprintf("%s#%d:%v", c, n, d*scale))
				return d
			})
			d := &Device{Serial: "sim-k100", Product: "K100"}
			ok := d.forkStart(k)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case !ok:
				counts["skipped (keyboard back in hardware mode)"]++
			case d.Firmware == "1.20.42":
				counts["started, firmware right"]++
			default:
				counts["started, FIRMWARE WRONG"]++
				rmu.Lock()
				wrong = append(wrong, fmt.Sprintf("seed %d firmware %s: %s", seed, d.Firmware, strings.Join(plan, " ")))
				rmu.Unlock()
			}
		}(int64(run))
	}
	wg.Wait()
	var lines []string
	for k, v := range counts {
		lines = append(lines, fmt.Sprintf("  %-42s %d", k, v))
	}
	sort.Strings(lines)
	t.Logf("\n%d starts with random delays (15 %% lost, 30 %% slow up to twice the limit):\n%s", runs, strings.Join(lines, "\n"))
	for i, w := range wrong {
		if i == 5 {
			break
		}
		t.Logf("  %s", w)
	}
}
