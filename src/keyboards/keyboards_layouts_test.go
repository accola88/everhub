package keyboards

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Every layout file in database/keyboard must parse into Keyboard (as Init does), name its layout and be the only
// file for its key + layout (Init stores them under "<key>-<layout>"; a second file would silently replace the first).
// Across the languages of one model, a key position (keyData) must always drive the same LEDs (packetIndex):
// languages differ in legends (and upstream sometimes in key ids), never in what a key position lights.
func TestLayoutFiles(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "database", "keyboard", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no layout files: %v", err)
	}
	seen := map[string]string{}
	leds := map[string]map[string]string{} // model -> keyData -> packetIndex
	ledFile := map[string]map[string]string{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var kb Keyboard
		if err := json.Unmarshal(raw, &kb); err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if kb.Layout == "" {
			t.Errorf("%s: no layout", f)
			continue
		}
		id := kb.Key + "-" + kb.Layout
		if other, ok := seen[id]; ok {
			t.Errorf("%s and %s both define %s", other, f, id)
		}
		seen[id] = f

		var generic struct {
			Row map[string]struct {
				Keys map[string]struct {
					PacketIndex []int `json:"packetIndex"`
					KeyData     []int `json:"keyData"`
				} `json:"keys"`
			} `json:"row"`
		}
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if leds[kb.Key] == nil {
			leds[kb.Key], ledFile[kb.Key] = map[string]string{}, map[string]string{}
		}
		for _, row := range generic.Row {
			for _, v := range row.Keys {
				// LED-only entries carry no key position (keyData missing or the placeholder [0])
				if len(v.KeyData) == 0 || len(v.PacketIndex) == 0 || (len(v.KeyData) == 1 && v.KeyData[0] == 0) {
					continue
				}
				d, _ := json.Marshal(v.KeyData)
				p, _ := json.Marshal(v.PacketIndex)
				// a wide key may list more LEDs in one file (k70pro.json space [132], k70pro-be.json [420,132,423]):
				// fine as long as one set contains the other
				if prev, ok := leds[kb.Key][string(d)]; ok && prev != string(p) && !nested(prev, string(p)) {
					t.Errorf("%s: key position %s lights %s, in %s it lights %s", f, d, p, ledFile[kb.Key][string(d)], prev)
				} else if !ok {
					leds[kb.Key][string(d)], ledFile[kb.Key][string(d)] = string(p), f
				}
			}
		}
	}
}

// nested reports whether one JSON int list contains every value of the other
func nested(a, b string) bool {
	var x, y []int
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return false
	}
	in := func(small, big []int) bool {
		set := map[int]bool{}
		for _, v := range big {
			set[v] = true
		}
		for _, v := range small {
			if !set[v] {
				return false
			}
		}
		return true
	}
	return in(x, y) || in(y, x)
}
