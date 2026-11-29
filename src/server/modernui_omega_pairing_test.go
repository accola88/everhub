package server

import (
	"OpenLinkHub/src/devices/scufomega"
	"OpenLinkHub/src/language"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func omegaPost(t *testing.T, handler http.HandlerFunc, path, body string) map[string]interface{} {
	t.Helper()
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	out := map[string]interface{}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%q: no JSON answer: %v", body, err)
	}
	return out
}

// messageOf is the message of an answer ("" when it has none: the language files are not loaded in tests, so the
// generic texts are empty there)
func messageOf(out map[string]interface{}) string {
	m, _ := out["message"].(string)
	return m
}

// requests the pairing endpoint must refuse; a start without "confirm": true says so, whatever the device is
func TestUiOmegaPairingRefuses(t *testing.T) {
	notConfirmed := omegaErrorMessage(scufomega.ErrPairingNotConfirmed)
	noDevice := language.GetValue("txtNonExistingDevice")
	invalid := language.GetValue("txtUnableToValidateRequest")
	if !strings.Contains(notConfirmed, "confirm") {
		t.Fatalf("message for a missing confirmation %q", notConfirmed)
	}
	for _, c := range []struct{ body, message string }{
		{`not json`, invalid},
		{`{"deviceId":"NOSUCHDEVICE"}`, invalid}, // no action
		{`{"deviceId":"NOSUCHDEVICE","action":"pair","confirm":true}`, invalid},
		{`{"deviceId":"NOSUCHDEVICE","action":"START","confirm":true}`, invalid},
		{`{"deviceId":"NOSUCHDEVICE","action":"start","confirm":"true"}`, invalid}, // not a boolean
		{`{"deviceId":"NOSUCHDEVICE","action":"start","confirm":1}`, invalid},
		{`{"deviceId":"NOSUCHDEVICE","action":"start"}`, notConfirmed},
		{`{"deviceId":"NOSUCHDEVICE","action":"start","confirm":false}`, notConfirmed},
		{`{"deviceId":"NOSUCHDEVICE","action":"abort"}`, noDevice}, // aborting needs no confirmation
		{`{"deviceId":"","action":"start"}`, notConfirmed},
		{`{"deviceId":"NOSUCHDEVICE","action":"start","confirm":true}`, noDevice},
		{`{"deviceId":"NOSUCHDEVICE","action":"abort","confirm":true}`, noDevice},
		{`{"deviceId":"NOSUCHDEVICE","action":"state"}`, noDevice}, // a read needs no confirmation
		{`{"deviceId":"","action":"start","confirm":true}`, noDevice},
		{`{"deviceId":"../etc","action":"start","confirm":true}`, noDevice},
		{`{"deviceId":"a b","action":"abort","confirm":true}`, noDevice},
		{`{"deviceId":"X","action":"start","confirm":true,"pad":"` + strings.Repeat("a", 5000) + `"}`, invalid},
	} {
		out := omegaPost(t, setUiOmegaPairing, "/api/ui/omega/pairing", c.body)
		if out["status"] != float64(0) || messageOf(out) != c.message {
			t.Fatalf("%.60q: %v, want message %q", c.body, out, c.message)
		}
	}
}

// stands in for a controller: records the calls and answers what it is told to
type pairerStub struct {
	calls   []string
	confirm []bool
	err     error
	state   scufomega.PairingState
}

func (p *pairerStub) StartPairing(confirm bool) error {
	p.calls, p.confirm = append(p.calls, "start"), append(p.confirm, confirm)
	return p.err
}
func (p *pairerStub) AbortPairing(confirm bool) error {
	p.calls, p.confirm = append(p.calls, "abort"), append(p.confirm, confirm)
	return p.err
}
func (p *pairerStub) RefreshPairing() (scufomega.PairingState, error) {
	p.calls = append(p.calls, "state")
	return p.state, p.err
}
func (p *pairerStub) PairingStatus() scufomega.PairingState { return p.state }

func TestRunOmegaPairing(t *testing.T) {
	stub := &pairerStub{state: scufomega.PairingState{Type: scufomega.PairingTypeRF, State: scufomega.PairingStarted}}
	for _, action := range []string{"start", "abort", "state"} {
		resp := runOmegaPairing(stub, action, true)
		st, ok := resp.Data.(scufomega.PairingState)
		if resp.Status != 1 || !ok || st.State != scufomega.PairingStarted {
			t.Fatalf("%s: %+v", action, resp)
		}
	}
	if strings.Join(stub.calls, ",") != "start,abort,state" || !stub.confirm[0] || !stub.confirm[1] {
		t.Fatalf("calls %v confirm %v", stub.calls, stub.confirm)
	}
	// the confirmation is handed on as it came
	stub.calls, stub.confirm = nil, nil
	runOmegaPairing(stub, "start", false)
	if len(stub.confirm) != 1 || stub.confirm[0] {
		t.Fatalf("confirm %v", stub.confirm)
	}
	// every refusal of the driver reaches the UI with its reason
	seen := map[string]bool{}
	for _, err := range []error{scufomega.ErrPairingNotConfirmed, scufomega.ErrPairingUnsupported, scufomega.ErrPairingRefused,
		fmt.Errorf("%w (status 5)", scufomega.ErrPairingRefused), scufomega.ErrPairingNoAnswer, scufomega.ErrNotConnected} {
		stub.err = err
		resp := runOmegaPairing(stub, "start", true)
		if resp.Status != 0 || resp.Message == "" || resp.Data != nil {
			t.Fatalf("%v: %+v", err, resp)
		}
		seen[resp.Message] = true
	}
	// the texts come from the message tables (fork_messages.go): the refusal that carries a status of the controller has the
	// text of the refusal, so five different messages remain
	if len(seen) != 5 {
		t.Fatalf("messages %v", seen)
	}
}

func TestUiOmegaReceiverPollingRefuses(t *testing.T) {
	for _, body := range []string{
		`not json`,
		`{"deviceId":"NOSUCHDEVICE"}`, // no rate: not silently 125 Hz
		`{"deviceId":"NOSUCHDEVICE","rate":null}`,
		`{"deviceId":"NOSUCHDEVICE","rate":"3"}`,
		`{"deviceId":"NOSUCHDEVICE","rate":-1}`,
		`{"deviceId":"NOSUCHDEVICE","rate":4}`, // 2000 Hz is for the controller only
		`{"deviceId":"NOSUCHDEVICE","rate":6}`,
		`{"deviceId":"NOSUCHDEVICE","rate":1000}`,
		`{"deviceId":"NOSUCHDEVICE","rate":0}`, // valid rates, no such device
		`{"deviceId":"NOSUCHDEVICE","rate":3}`,
		`{"deviceId":"","rate":2}`,
		`{"deviceId":"../etc","rate":2}`,
		`{"deviceId":"a/b","rate":2}`,
		`{"deviceId":"X","rate":2,"pad":"` + strings.Repeat("a", 5000) + `"}`,
	} {
		out := omegaPost(t, setUiOmegaReceiverPolling, "/api/ui/omega/receiver/polling", body)
		if out["status"] != float64(0) {
			t.Fatalf("%.60q: accepted: %v", body, out)
		}
	}
}

// the texts of the PlayStation lock and of the receiver and pairing refusals
func TestOmegaErrorMessage(t *testing.T) {
	generic := omegaErrorMessage(errors.New("something else"))
	seen := map[string]error{}
	for _, err := range []error{scufomega.ErrPlayStationMode, scufomega.ErrPairingNotConfirmed, scufomega.ErrPairingUnsupported,
		scufomega.ErrPairingRefused, scufomega.ErrPairingNoAnswer, scufomega.ErrNotConnected, scufomega.ErrNoReceiver, scufomega.ErrReceiverWrite} {
		msg := omegaErrorMessage(err)
		if msg == "" || msg == generic {
			t.Fatalf("%v: message %q does not say why", err, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Fatalf("%v and %v share the message %q", err, other, msg)
		}
		seen[msg] = err
		if wrapped := omegaErrorMessage(fmt.Errorf("%w (status 1)", err)); wrapped != msg && !strings.Contains(wrapped, msg) {
			t.Fatalf("wrapped %v: %q", err, wrapped)
		}
	}
	// the English fallback is the text of the error while the language files have no key
	if msg := omegaErrorMessage(scufomega.ErrPlayStationMode); !strings.Contains(msg, "PlayStation") {
		t.Fatalf("message %q", msg)
	}
	if omegaErrorMessage(scufomega.ErrReceiverPollingRate) != generic {
		t.Fatal("an invalid rate must stay generic")
	}
}

// the new endpoints are registered, as POST only
func TestOmegaRoutesRegistered(t *testing.T) {
	mux := http.NewServeMux()
	setModernUiOmegaRoutes(mux)
	for _, path := range []string{"/api/ui/omega/pairing", "/api/ui/omega/receiver/polling"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader("x")))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}
