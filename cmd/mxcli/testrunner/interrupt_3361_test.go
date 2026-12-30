// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// guardSeams replaces the signal, child and exit seams for one test and returns
// the channel the guard listens on and what it did.
type guardRecord struct {
	mu       sync.Mutex
	stopped  int
	exitCode int
	exited   bool
}

func withGuardSeams(t *testing.T) (*lazySend, *guardRecord) {
	t.Helper()
	rec := &guardRecord{exitCode: -1}
	var ch chan<- os.Signal
	ready := make(chan struct{})
	oldNotify, oldStop, oldChildren, oldExit := notifySignals, stopSignals, stopChildren, exitProcess
	notifySignals = func(c chan<- os.Signal) { ch = c; close(ready) }
	stopSignals = func(chan<- os.Signal) {}
	stopChildren = func() { rec.mu.Lock(); rec.stopped++; rec.mu.Unlock() }
	exitProcess = func(code int) { rec.mu.Lock(); rec.exitCode, rec.exited = code, true; rec.mu.Unlock() }
	t.Cleanup(func() {
		notifySignals, stopSignals, stopChildren, exitProcess = oldNotify, oldStop, oldChildren, oldExit
	})
	return &lazySend{get: func() chan<- os.Signal { <-ready; return ch }}, rec
}

// lazySend forwards to the guard's channel once the guard has installed it.
type lazySend struct{ get func() chan<- os.Signal }

func (l *lazySend) send(sig os.Signal) { l.get() <- sig }

// ako/mxcli#3361: a one-shot `test --local` stopped with SIGTERM or Ctrl-C
// exited at once, leaving MxTest and the after-startup in the project and the
// build server on its port. The guard stops the children, waits for the run's
// cleanup, and only then exits — with the signal's status.
func TestInterruptGuard_StopsChildrenWaitsForCleanupThenExits_3361(t *testing.T) {
	for _, c := range []struct {
		sig  syscall.Signal
		code int
	}{{syscall.SIGTERM, 143}, {syscall.SIGINT, 130}} {
		send, rec := withGuardSeams(t)
		var out bytes.Buffer
		g := guardInterrupts(&out)
		send.send(c.sig)

		waitFor(t, func() bool { return g.stopped() })
		waitFor(t, func() bool { rec.mu.Lock(); defer rec.mu.Unlock(); return rec.stopped == 1 })
		time.Sleep(20 * time.Millisecond)
		rec.mu.Lock()
		early := rec.exited
		rec.mu.Unlock()
		if early {
			t.Fatalf("%v: exited before the cleanup ran", c.sig)
		}

		g.markRestored() // what finish does once the project is restored
		g.release()      // returns only once the handler has exited
		rec.mu.Lock()
		if !rec.exited || rec.exitCode != c.code {
			t.Errorf("%v: exited=%v code=%d, want exit %d", c.sig, rec.exited, rec.exitCode, c.code)
		}
		rec.mu.Unlock()
	}
}

// A run that finishes without a signal is left alone: no exit, no stop.
func TestInterruptGuard_QuietRun_3361(t *testing.T) {
	_, rec := withGuardSeams(t)
	g := guardInterrupts(&bytes.Buffer{})
	g.markRestored()
	g.release()
	time.Sleep(20 * time.Millisecond)
	if g.stopped() || rec.exited || rec.stopped != 0 {
		t.Errorf("a quiet run was interrupted: stopped=%v exited=%v children=%d", g.stopped(), rec.exited, rec.stopped)
	}
}

// The restore record a one-shot run writes before it injects is what lets the
// next run repair a SIGKILL. Its owner is the run, so while the run is alive
// nothing else removes it; once the run is gone RestoreAbandonedEndpoint does.
func TestRestoreRecordOfADeadTestRunIsRepaired_3361(t *testing.T) {
	dir := t.TempDir()
	mpr := filepath.Join(dir, "App.mpr")
	if err := os.WriteFile(mpr, []byte("mpr"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := projectState{afterStartup: "App.ASU_Startup", createdMxTest: true}
	if err := writeRestoreRecord(mpr, 4242, st); err != nil {
		t.Fatal(err)
	}

	var removed *projectState
	oldAlive, oldRemove := pidAlive, removeInstalled
	pidAlive = func(int) bool { return false }
	removeInstalled = func(_ string, s projectState, _ io.Writer) error { removed = &s; return nil }
	t.Cleanup(func() { pidAlive, removeInstalled = oldAlive, oldRemove })

	did, err := RestoreAbandonedEndpoint(mpr, &bytes.Buffer{})
	if err != nil || !did {
		t.Fatalf("RestoreAbandonedEndpoint = %v, %v", did, err)
	}
	if removed == nil || removed.afterStartup != "App.ASU_Startup" || !removed.createdMxTest {
		t.Errorf("repaired with %+v, want the recorded after-startup and createdMxTest", removed)
	}
	if rec, _, _ := readRestoreRecord(mpr); rec != nil {
		t.Error("the record outlived the repair")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// `timeout` signals the whole process group and `verify` passes the signal on
// too, so a stage under `timeout … mxcli verify` gets SIGTERM twice at once.
// Read as "again: exit now", that skipped the cleanup it was meant to wait for.
func TestInterruptGuard_ACopyOfTheSignalStillWaits_3361(t *testing.T) {
	send, rec := withGuardSeams(t)
	g := guardInterrupts(&bytes.Buffer{})
	send.send(syscall.SIGTERM)
	send.send(syscall.SIGTERM)
	waitFor(t, func() bool { rec.mu.Lock(); defer rec.mu.Unlock(); return rec.stopped == 1 })
	time.Sleep(50 * time.Millisecond)
	rec.mu.Lock()
	early := rec.exited
	rec.mu.Unlock()
	if early {
		t.Fatal("a duplicate signal skipped the cleanup")
	}
	g.release()
	if !rec.exited || rec.exitCode != 143 {
		t.Errorf("exit = %v/%d, want 143 after the cleanup", rec.exited, rec.exitCode)
	}
}
