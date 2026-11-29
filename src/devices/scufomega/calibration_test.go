package scufomega

import (
	"bytes"
	"errors"
	"testing"
)

// the steps of an apply input are the ones the UI uses
func TestCalibrationInputsMatchSteps(t *testing.T) {
	want := map[int][]int{2: {4, 5}, 3: {6, 7}, 0: {0, 2}, 1: {1, 3}}
	if len(CalibrationInputs) != len(want) {
		t.Fatalf("inputs %v", CalibrationInputs)
	}
	for in, steps := range want {
		got := CalibrationInputs[in]
		if len(got) != 2 || got[0] != steps[0] || got[1] != steps[1] {
			t.Fatalf("input %d: steps %v, want %v", in, got, steps)
		}
		for _, s := range got {
			if _, ok := CalibrationSteps[s]; !ok {
				t.Fatalf("step %d is not a measuring step", s)
			}
		}
	}
}

// measure runs a step the way the UI does: start it, the controller reports "measuring", then the final status
func measure(t *testing.T, d *Device, step, finalStatus int) {
	t.Helper()
	if d.CalibrationControl(false, step) != 1 {
		t.Fatalf("step %d refused", step)
	}
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{byte(step), 0, 1})
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{byte(step), byte(finalStatus), 0})
}

func TestApplyCalibrationNeedsMeasuring(t *testing.T) {
	d, f := newFakeController(t)

	// nothing measured
	if err := d.ApplyCalibration([]int{2}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply without measuring: %v", err)
	}
	// a notification for a step nobody started does not count
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{4, 1, 0})
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{5, 1, 0})
	if err := d.ApplyCalibration([]int{2}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply after stray notifications: %v", err)
	}
	// one of two steps
	measure(t, d, 4, 1)
	if err := d.ApplyCalibration([]int{2}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply after one step: %v", err)
	}
	// a failed second step
	measure(t, d, 5, 2)
	if err := d.ApplyCalibration([]int{2}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply after a failed step: %v", err)
	}
	if n := len(f.commands(cmdCalibrationStore)); n != 0 {
		t.Fatalf("%d apply commands were sent for refused requests", n)
	}

	// the retry of the second step succeeds: now it goes out, once
	measure(t, d, 5, 1)
	if err := d.ApplyCalibration([]int{2}); err != nil {
		t.Fatalf("apply after both steps: %v", err)
	}
	sent := f.commands(cmdCalibrationStore)
	if len(sent) != 1 || !bytes.Equal(sent[0].args, []byte{1, 2}) || sent[0].target != addrGamepad {
		t.Fatalf("apply sent %+v", sent)
	}
	// one apply per measurement
	if err := d.ApplyCalibration([]int{2}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("second apply: %v", err)
	}
	if n := len(f.commands(cmdCalibrationStore)); n != 1 {
		t.Fatalf("%d apply commands", n)
	}
}

func TestApplyCalibrationInputs(t *testing.T) {
	d, f := newFakeController(t)
	for _, in := range [][]int{nil, {}, {4}, {-1}, {2, 9}, make([]int, maxCalibrationInputs+1)} {
		if err := d.ApplyCalibration(in); !errors.Is(err, ErrCalibrationInput) {
			t.Fatalf("inputs %v: %v", in, err)
		}
	}

	// duplicates count once, the order of the request does not matter, inputs that were not measured are refused
	for _, step := range []int{6, 7, 0, 2} {
		measure(t, d, step, 1)
	}
	if err := d.ApplyCalibration([]int{3, 0, 3, 0, 1}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply with an unmeasured input: %v", err)
	}
	if err := d.ApplyCalibration([]int{3, 0, 3, 0}); err != nil {
		t.Fatalf("apply of two inputs: %v", err)
	}
	sent := f.commands(cmdCalibrationStore)
	if len(sent) != 1 || !bytes.Equal(sent[0].args, []byte{2, 0, 3}) {
		t.Fatalf("apply sent %+v", sent)
	}
}

func TestCalibrationAbortAndDisconnectVoidMeasurements(t *testing.T) {
	d, f := newFakeController(t)
	measure(t, d, 0, 1)
	measure(t, d, 2, 1)
	if d.CalibrationControl(true, 2) != 1 {
		t.Fatal("abort refused")
	}
	if err := d.ApplyCalibration([]int{0}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply after abort: %v", err)
	}
	if ops := f.commands(cmdCalibrationRun); len(ops) != 3 || ops[2].args[0] != calibrationAbort {
		t.Fatalf("control commands %+v", ops)
	}

	measure(t, d, 0, 1)
	measure(t, d, 2, 1)
	d.setConnected(false)
	d.setConnected(true)
	if err := d.ApplyCalibration([]int{0}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply after a lost connection: %v", err)
	}
	if n := len(f.commands(cmdCalibrationStore)); n != 0 {
		t.Fatalf("%d apply commands", n)
	}
}

// a step that was started again voids its earlier result; one that is still running blocks an apply
func TestCalibrationRestartAndBusy(t *testing.T) {
	d, f := newFakeController(t)
	measure(t, d, 1, 1)
	measure(t, d, 3, 1)
	if d.CalibrationControl(false, 3) != 1 { // measuring again
		t.Fatal("restart refused")
	}
	if err := d.ApplyCalibration([]int{1}); !errors.Is(err, ErrCalibrationBusy) {
		t.Fatalf("apply while a step runs: %v", err)
	}
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{3, 2, 0}) // fails
	if err := d.ApplyCalibration([]int{1}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply after the restarted step failed: %v", err)
	}
	if n := len(f.commands(cmdCalibrationStore)); n != 0 {
		t.Fatalf("%d apply commands", n)
	}
}

// a start the controller refuses leaves nothing measured for that step, and what the other steps measured stays
func TestCalibrationStartRefused(t *testing.T) {
	d, f := newFakeController(t)
	measure(t, d, 0, 1)
	f.refuse[cmdCalibrationRun] = true
	if d.CalibrationControl(false, 2) != 0 {
		t.Fatal("refused start accepted")
	}
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{2, 1, 0}) // would complete the step
	delete(f.refuse, cmdCalibrationRun)
	if err := d.ApplyCalibration([]int{0}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("apply with a refused step: %v", err)
	}
	measure(t, d, 2, 1)
	if err := d.ApplyCalibration([]int{0}); err != nil {
		t.Fatalf("apply after step 0 stayed measured: %v", err)
	}
}

// the controller's answer to an apply does not keep the measurement alive
func TestApplyCalibrationRefusedByController(t *testing.T) {
	d, f := newFakeController(t)
	measure(t, d, 4, 1)
	measure(t, d, 5, 1)
	f.refuse[cmdCalibrationStore] = true
	if err := d.ApplyCalibration([]int{2}); err == nil {
		t.Fatal("refusal of the controller not reported")
	}
	delete(f.refuse, cmdCalibrationStore)
	if err := d.ApplyCalibration([]int{2}); !errors.Is(err, ErrCalibrationNotMeasured) {
		t.Fatalf("retry without measuring again: %v", err)
	}
}

func TestApplyCalibrationOffline(t *testing.T) {
	d, f := newFakeController(t)
	measure(t, d, 4, 1)
	measure(t, d, 5, 1)
	d.mutex.Lock()
	d.Connected = false // lost without setConnected: the measurement is still known
	d.mutex.Unlock()
	if err := d.ApplyCalibration([]int{2}); !errors.Is(err, ErrCalibrationOffline) {
		t.Fatalf("offline apply: %v", err)
	}
	if n := len(f.commands(cmdCalibrationStore)); n != 0 {
		t.Fatalf("%d apply commands", n)
	}
}

// the status the UI polls is replaced, not edited
func TestCalibrationStatusIsNotEditedInPlace(t *testing.T) {
	d := &Device{}
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{4, 0, 1})
	published := d.Calibration
	d.handleCalibrationNotification(evtCalibrationProgress, []byte{4, 1, 0})
	d.handleCalibrationNotification(evtCalibrationStored, []byte{1, 2})
	if published.Status != 0 || published.SubStep != 1 || published.Applied != nil {
		t.Fatalf("published status was changed: %+v", published)
	}
	if d.Calibration.Status != 1 || len(d.Calibration.Applied) != 1 || d.Calibration.Applied[0] != 2 {
		t.Fatalf("current status %+v", d.Calibration)
	}
}
