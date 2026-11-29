// Package shimrand replaces math/rand in the copy of src/rgb that fxcheck builds (see ../setup.sh).
// Everything draws from the mulberry32 stream of check.mjs / static/ui/js/fxengine.js, so Go and JS see
// identical "random" numbers: the package functions (Intn, Float32, Float64) use one stream seeded per
// case with Seed, rand.New(rand.NewSource(seed)) a private stream per seed (GenerateRandomColorSeeded;
// the preview does not reproduce Go's own seeded generator, only that its colours are deterministic).
// License: GPL-3.0 or later
package shimrand

type stream struct{ state uint32 }

// next is mulberry32 as in check.mjs, a float64 in [0, 1).
func (s *stream) next() float64 {
	s.state += 0x6D2B79F5
	t := s.state
	t = (t ^ (t >> 15)) * (1 | t)
	t = (t + (t^(t>>7))*(61|t)) ^ t
	return float64(t^(t>>14)) / 4294967296
}

type Source struct{ stream }
type Rand struct{ s *stream }

func NewSource(seed int64) *Source { return &Source{stream{uint32(seed)}} }
func New(src *Source) *Rand        { return &Rand{&src.stream} }

func (r *Rand) Intn(n int) int {
	if n <= 0 {
		panic("invalid argument to Intn")
	}
	return int(r.s.next() * float64(n))
}

var shared stream

// Seed restarts the shared stream (same seed as the JS case).
func Seed(s uint32) { shared.state = s }

func Float64() float64 { return shared.next() }
func Float32() float32 { return float32(shared.next()) }
func Intn(n int) int {
	if n <= 0 {
		panic("invalid argument to Intn")
	}
	return int(shared.next() * float64(n))
}
