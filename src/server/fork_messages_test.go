package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

// German and English have the same keys, and every text is filled in
func TestForkMessagesHaveBothLanguages(t *testing.T) {
	de, en := forkMessages["de"], forkMessages["en"]
	if len(en) != 39 {
		t.Errorf("%d English texts, the fork has 39 message keys", len(en))
	}
	for key, text := range en {
		if text == "" {
			t.Errorf("%s: empty English text", key)
		}
		if de[key] == "" {
			t.Errorf("%s: no German text", key)
		}
	}
	for key := range de {
		if _, ok := en[key]; !ok {
			t.Errorf("%s: German text without English text", key)
		}
	}
}

// every message key the fork's Go code asks for is in the tables (a key typed wrong would silently give the English fallback)
func TestForkMessageKeysUsedInCodeExist(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	other, _ := filepath.Glob("../devices/scufomega/*.go")
	re := regexp.MustCompile(`"(txt(?:Omega|Sabre|Capture)[A-Za-z]*)"`)
	found := map[string]bool{}
	for _, f := range append(files, other...) {
		if filepath.Base(f) == "fork_messages.go" || filepath.Ext(f) != ".go" || regexp.MustCompile(`_test\.go$`).MatchString(f) {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			found[m[1]] = true
		}
	}
	if len(found) == 0 {
		t.Fatal("no message key found in the code: the pattern is out of date")
	}
	for key := range found {
		if forkMessages["en"][key] == "" || forkMessages["de"][key] == "" {
			t.Errorf("%s is used in the code but is not in both tables", key)
		}
	}
	// and the other way round: a text nobody asks for is a leftover
	var unused []string
	for key := range forkMessages["en"] {
		if !found[key] {
			unused = append(unused, key)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Errorf("texts no code asks for: %v", unused)
	}
}

// the fork keeps its texts out of upstream's language files (they stay exactly as upstream has them)
func TestForkMessagesAreNotInUpstreamLanguageFiles(t *testing.T) {
	files, _ := filepath.Glob("../../database/language/*.json")
	if len(files) == 0 {
		t.Skip("no language files next to the sources")
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var lang struct {
			Values map[string]string `json:"values"`
		}
		if err := json.Unmarshal(raw, &lang); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for key := range forkMessages["en"] {
			if _, ok := lang.Values[key]; ok {
				t.Errorf("%s: contains the fork key %s; the fork's texts belong in fork_messages.go", f, key)
			}
		}
	}
}

func TestForkMessageLanguageChoice(t *testing.T) {
	const key = "txtSabreSettingSaved"
	for code, want := range map[string]string{
		"de_DE": "Einstellung gespeichert",
		"de":    "Einstellung gespeichert",
		"DE_de": "Einstellung gespeichert",
		"en_US": "Setting saved",
		"":      "Setting saved",
		// languages without a table get the English text
		"fr_FR": "Setting saved",
		"se_SV": "Setting saved",
		"pt_BR": "Setting saved",
	} {
		if got := forkMessageFor(code, key, "fallback"); got != want {
			t.Errorf("language %q: %q, want %q", code, got, want)
		}
	}
	if got := forkMessageFor("de_DE", "txtNoSuchKey", "fallback"); got != "fallback" {
		t.Errorf("unknown key: %q, want the fallback of the caller", got)
	}
	// without a loaded language (as in the tests) the answer is English
	if got := forkMessage(key, "fallback"); got != "Setting saved" {
		t.Errorf("current language: %q, want the English text", got)
	}
	if got := omegaMessage("txtOmegaNotConnected", "x"); got != "Controller not connected." {
		t.Errorf("omegaMessage: %q", got)
	}
	if got := sabreMessage("txtSabreStageRequired", "x"); got != "At least one DPI stage must stay enabled" {
		t.Errorf("sabreMessage: %q", got)
	}
	if got := captureMessage("txtCaptureBusy", "x"); got != "Another command to the card is still running" {
		t.Errorf("captureMessage: %q", got)
	}
}
