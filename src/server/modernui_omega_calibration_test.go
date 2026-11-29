package server

import (
	"OpenLinkHub/src/devices/scufomega"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// an apply that the driver refuses because nothing was measured tells the UI why; other errors stay generic
func TestOmegaCalibrationMessage(t *testing.T) {
	for _, err := range []error{scufomega.ErrCalibrationNotMeasured, fmt.Errorf("wrapped: %w", scufomega.ErrCalibrationBusy)} {
		msg := omegaCalibrationMessage(err)
		if msg == "" || msg == omegaCalibrationMessage(scufomega.ErrCalibrationInput) {
			t.Fatalf("%v: message %q does not say why", err, msg)
		}
	}
	// the English fallback is the text of the error
	if msg := omegaCalibrationMessage(scufomega.ErrCalibrationNotMeasured); !strings.Contains(msg, "measur") {
		t.Fatalf("message %q", msg)
	}
}

func TestOmegaCalibrationApplyRefusedWithoutDevice(t *testing.T) {
	for _, body := range []string{`{"deviceId":"NOSUCHDEVICE","action":"apply","inputs":[2]}`, `{"deviceId":"NOSUCHDEVICE","action":"apply"}`} {
		rec := httptest.NewRecorder()
		setUiOmegaCalibration(rec, httptest.NewRequest(http.MethodPost, "/api/ui/omega/calibration", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), `"status":0`) {
			t.Fatalf("%q: accepted: %s", body, rec.Body.String())
		}
	}
}
