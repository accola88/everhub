package scufomega

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"OpenLinkHub/src/common"
)

// A session given up here (the link broke) may still be held by the controller: a sleeping controller keeps its
// sessions. Without ending them, every sleep would use up one session until the controller refuses every new one.

// a controller that wakes again and again never runs out of sessions: the next session ends the one given up before
func TestGivenUpSessionsAreEndedWhenTheTargetAnswers(t *testing.T) {
	d, f := newFakeController(t)
	f.limitSessions(addrGamepad, 2)
	for wake := 0; wake < 6; wake++ {
		if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
			t.Fatalf("wake %d: %v", wake, err)
		}
		d.t.dropSession(addrGamepad) // the link broke
	}
	if n := f.openSessions(addrGamepad); n != 1 {
		t.Fatalf("the controller holds %d sessions, want only the one given up last", n)
	}
	if n := len(f.commands(cmdOpenSession)); n != 6 {
		t.Fatalf("asked %d times for a session, want once per wake", n)
	}
}

// sessions left open by an earlier run are unknown here: "no free session" ends all of the target's sessions, once a
// minute at most
func TestNoFreeSessionEndsLeftoverSessions(t *testing.T) {
	d, f := newFakeController(t)
	f.limitSessions(addrGamepad, 2)
	f.holdSession(addrGamepad, 3)
	f.holdSession(addrGamepad, 7)
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatalf("command after ending the leftovers: %v", err)
	}
	if n := f.openSessions(addrGamepad); n != 1 {
		t.Fatalf("the controller holds %d sessions, want only the new one", n)
	}

	// full again with sessions unknown here: within the minute the target is not asked to end them again
	cur, _ := d.t.current(addrGamepad)
	d.t.sessionEnded(addrGamepad, cur)
	f.holdSession(addrGamepad, 9)
	closes := len(f.commands(cmdCloseSession))
	_, err := d.t.command(addrGamepad, cmdKeepAlive)
	if err == nil || !strings.Contains(err.Error(), "no free session") {
		t.Fatalf("err = %v, want the session refused for lack of a free session", err)
	}
	if n := len(f.commands(cmdCloseSession)); n != closes {
		t.Fatalf("sent %d more session ends within the minute", n-closes)
	}
}

// a controller that was switched off forgot its sessions and may hand out an old number again: that one is the new
// session and must not be ended
func TestNewSessionWithAnOldNumberIsKept(t *testing.T) {
	d, f := newFakeController(t)
	f.limitSessions(addrGamepad, 2)
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	d.t.dropSession(addrGamepad)
	f.limitSessions(addrGamepad, 2) // switched off: no session left on the controller
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	if n := len(f.commands(cmdCloseSession)); n != 0 {
		t.Fatalf("ended %d sessions, want none (the old number is the new session)", n)
	}
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil || len(f.commands(cmdOpenSession)) != 2 {
		t.Fatalf("the new session does not work: err %v, %d session requests", err, len(f.commands(cmdOpenSession)))
	}
}

// two commands that find no session open only one
func TestConcurrentCommandsOpenOneSession(t *testing.T) {
	d, f := newFakeController(t)
	f.limitSessions(addrGamepad, 4)
	done := make(chan error)
	for i := 0; i < 8; i++ {
		go func() {
			_, err := d.t.command(addrGamepad, cmdKeepAlive)
			done <- err
		}()
	}
	for i := 0; i < 8; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if n := f.openSessions(addrGamepad); n != 1 {
		t.Fatalf("the controller holds %d sessions, want one", n)
	}
}

// the receiver finds the controller after every wake, however often it slept (the sessions it held stay open on the
// controller while it sleeps)
func TestReceiverReconnectsAfterEverySleep(t *testing.T) {
	r, _, f := newFakeReceiver(t)
	f.limitSessions(addrGamepad, 2)
	info, err := parseFrame(hx(t, "70 42 02 0b 01 0a 1c 1b 28 3a 55 44 33 22 11 09 02 12 b2 01 aa aa aa aa 03 01 53 04 ff ff ff 01 01 14 10 30 31 32 33 34 35 36 37 38 39 41 42 43 44 45 46 d0 bb"))
	if err != nil {
		t.Fatal(err)
	}
	f.answer(addrGamepad, cmdGetDeviceInfo, statusOK, info.payload[3:]...)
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
		r.stateRefresh.Lock()
		r.stateRefresh.Unlock()
	})

	for wake := 1; wake <= 5; wake++ {
		f.setAway(addrGamepad, false)
		f.notify(addrReceiver, evtLinkChanged)
		waitFor(t, fmt.Sprintf("controller connected after wake %d", wake), func() bool {
			c := r.ControllerDevice()
			return c != nil && c.isConnected()
		})
		f.setAway(addrGamepad, true) // asleep: the link breaks, the sessions stay on the controller
		f.notify(addrReceiver, evtLinkChanged)
		waitFor(t, fmt.Sprintf("controller away after sleep %d", wake), func() bool { return r.ControllerDevice() == nil })
	}
	if n := f.openSessions(addrGamepad); n > 1 {
		t.Fatalf("the controller holds %d sessions, want at most the one of the last wake", n)
	}
}

// the controller may announce the end of a session that was ended on request; that notice must not take the new
// session with it (it names the old one)
func TestSessionEndedNoticeKeepsTheNewSession(t *testing.T) {
	r, _, f := newFakeReceiver(t)
	f.limitSessions(addrGamepad, 2)
	f.mu.Lock()
	f.closeNotice = true
	f.mu.Unlock()
	for wake := 1; wake <= 4; wake++ {
		if _, err := r.t.command(addrGamepad, cmdKeepAlive); err != nil {
			t.Fatalf("wake %d: %v", wake, err)
		}
		time.Sleep(30 * time.Millisecond) // the notice of the ended old session arrives after the reply
		opens := len(f.commands(cmdOpenSession))
		if _, err := r.t.command(addrGamepad, cmdKeepAlive); err != nil || len(f.commands(cmdOpenSession)) != opens {
			t.Fatalf("wake %d: the new session was lost after the old one ended (err %v)", wake, err)
		}
		r.t.dropSession(addrGamepad) // the link broke
	}
	if n := f.openSessions(addrGamepad); n != 1 {
		t.Fatalf("the controller holds %d sessions, want only the one given up last", n)
	}
}

// a command that was still running in a session given up meanwhile fails in it; that must neither forget nor give up
// the session opened since
func TestFailedOldSessionLeavesTheNewOne(t *testing.T) {
	d, f := newFakeController(t)
	f.limitSessions(addrGamepad, 4)
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	old, _ := d.t.current(addrGamepad)
	d.t.dropSession(addrGamepad)
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	cur, _ := d.t.current(addrGamepad)
	if cur == old {
		t.Fatal("test setup: the new session has the old number")
	}
	d.t.sessionEnded(addrGamepad, old)                                        // "invalid session" for the command in the old one
	d.t.dropFailed(addrGamepad, &sessionError{session: old, err: errNoReply}) // or no answer in it
	if now, ok := d.t.current(addrGamepad); !ok || now != cur {
		t.Fatalf("session %d (ok %v), want the new session %d kept", now, ok, cur)
	}
	d.t.sessMu.Lock()
	stale := len(d.t.stale[addrGamepad])
	d.t.sessMu.Unlock()
	if stale != 0 {
		t.Fatalf("%d sessions on the stale list, want none", stale)
	}
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil || len(f.commands(cmdOpenSession)) != 2 {
		t.Fatalf("the new session does not work any more: err %v", err)
	}
}

// an old session whose end the controller did not confirm ("not connected": it went away meanwhile) is ended later
func TestUnconfirmedEndIsTriedAgain(t *testing.T) {
	d, f := newFakeController(t)
	f.limitSessions(addrGamepad, 2)
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	d.t.dropSession(addrGamepad)
	f.setAway(addrGamepad, true)
	d.t.releaseStale(addrGamepad, -1)
	d.t.sessMu.Lock()
	kept := len(d.t.stale[addrGamepad])
	d.t.sessMu.Unlock()
	if kept != 1 {
		t.Fatalf("%d sessions left to end, want the one the controller did not confirm", kept)
	}
	f.setAway(addrGamepad, false)
	if _, err := d.t.command(addrGamepad, cmdKeepAlive); err != nil {
		t.Fatal(err)
	}
	if n := f.openSessions(addrGamepad); n != 1 {
		t.Fatalf("the controller holds %d sessions, want only the new one", n)
	}
}

// a controller that is off answers the session request with "not connected": the receiver logs that as off or asleep
// (Info, like no answer at all), not as a warning
func TestAbsentControllerCountsAsOff(t *testing.T) {
	d, f := newFakeController(t)
	f.limitSessions(addrGamepad, 2)
	f.setAway(addrGamepad, true)
	_, err := d.t.command(addrGamepad, cmdKeepAlive)
	if !errors.Is(err, errNotConnected) {
		t.Fatalf("a controller that is not there gave %v, want an error that is errNotConnected", err)
	}
}
