package scufomega

import (
	"testing"

	"OpenLinkHub/src/common"
)

func TestReceiverPublishesBeforeReadingControllerSettings(t *testing.T) {
	r, _, f := newFakeReceiver(t)
	t.Cleanup(func() {
		r.StopDirty()
		r.stateRefresh.Lock()
		r.stateRefresh.Unlock()
	})
	r.setControllerConnected(false)
	info := &deviceInfo{Serial: "0123456789ABCDEF"}
	f.mu.Lock()
	f.silent[cmdGetBattery] = true
	f.mu.Unlock()

	called := false
	r.register = func(*common.Device) {
		called = true
		if r.ControllerDevice() == nil {
			t.Error("controller was registered while disconnected")
		}
		if len(f.commands(cmdGetBattery)) != 0 {
			t.Error("registration waited for the battery read")
		}
	}
	if !r.controllerFound(info, r.linkRevision) || !called {
		t.Fatal("controller was not registered")
	}
	waitFor(t, "background battery read", func() bool { return len(f.commands(cmdGetBattery)) == 1 })
	ctrl := r.ControllerDevice()
	ctrl.mutex.Lock()
	loading := ctrl.StateLoading
	ctrl.mutex.Unlock()
	if !loading {
		t.Fatal("controller settings should still be loading")
	}
}

func TestReceiverRetriesAfterFirstWakeWithoutSecondLinkEvent(t *testing.T) {
	for _, failure := range []struct {
		name string
		cmd  uint16
		// the probe of the wake asks once; "no free session" makes it end the old sessions and ask once more
		wakeOpens, opens int
	}{
		{"session refused", cmdOpenSession, 2, 3},
		{"device info refused", cmdGetDeviceInfo, 1, 2},
	} {
		t.Run(failure.name, func(t *testing.T) { checkReceiverWakeRetry(t, failure.cmd, failure.wakeOpens, failure.opens) })
	}
}

func checkReceiverWakeRetry(t *testing.T, firstFailure uint16, wakeOpens, wantOpens int) {
	t.Helper()
	r, _, f := newFakeReceiver(t)
	r.linkChanged = make(chan struct{}, 1)
	r.setControllerConnected(false)
	r.Controller = nil
	r.register = func(*common.Device) {}
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.monitor()
	}()
	t.Cleanup(func() {
		r.StopDirty()
		<-done
	})

	f.answer(addrGamepad, firstFailure, 32)
	f.notify(addrReceiver, evtLinkChanged)
	// waitFor is shorter than the regular monitor interval, so the first
	// probe must have been caused by the notification. Wait for its reply to
	// be processed before making the controller reachable on the same wake.
	waitFor(t, "wake produced a controller probe", func() bool {
		return len(f.commands(firstFailure)) == wakeOpens
	})
	info, err := parseFrame(hx(t, "70 42 02 0b 01 0a 1c 1b 28 3a 55 44 33 22 11 09 02 12 b2 01 aa aa aa aa 03 01 53 04 ff ff ff 01 01 14 10 30 31 32 33 34 35 36 37 38 39 41 42 43 44 45 46 d0 bb"))
	if err != nil {
		t.Fatal(err)
	}
	f.answer(addrGamepad, cmdGetDeviceInfo, statusOK, info.payload[3:]...)
	f.answer(addrGamepad, cmdOpenSession, statusOK)
	waitFor(t, "receiver linked after retry without another notification", func() bool {
		controller := r.ControllerDevice()
		return controller != nil && controller.isConnected()
	})
	opens := 0
	for _, command := range f.commands(cmdOpenSession) {
		if command.target == addrGamepad {
			opens++
		}
	}
	if opens != wantOpens {
		t.Fatalf("asked %d times for a controller session, want %d (the wake, then one fresh retry)", opens, wantOpens)
	}
}
