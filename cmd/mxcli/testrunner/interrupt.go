// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
)

// A run that is stopped — Ctrl-C, or the SIGTERM of a time limit an agent or CI
// put on it — has to get the project back first. Only the --watch loop handled
// the signals, so a one-shot `test --local` stopped during the build died with
// the MxTest module, the generated test microflows and an after-startup naming
// the endpoint still in the project, and mxbuild --serve still on its port; the
// next run refused on both (ako/mxcli#3361).
//
// The guard is installed right before the first injection. On the first signal
// it stops the build server and the runtime (they lead their own process
// groups, so the signal never reached them), which makes whatever the run is
// blocked on fail fast and reach its cleanup; it then waits for that cleanup
// and exits with the signal's status. A second signal, or a cleanup that does
// not finish in time, exits at once: the restore record written before the
// injection lets the next run repair what is left.

// errInterrupted is the run's error once a signal has arrived.
var errInterrupted = errors.New("interrupted: the run was stopped before it finished")

// interruptCleanupWait bounds how long a stopped run waits for its own cleanup.
var interruptCleanupWait = 2 * time.Minute

// repeatSignalWindow is how soon after the first a second signal is taken for a
// copy of it rather than a demand to exit at once.
var repeatSignalWindow = 2 * time.Second

// Seams for the tests.
var (
	notifySignals = func(c chan<- os.Signal) { signal.Notify(c, syscall.SIGINT, syscall.SIGTERM) }
	stopSignals   = func(c chan<- os.Signal) { signal.Stop(c) }
	stopChildren  = docker.StopChildren
	exitProcess   = os.Exit
)

type interruptGuard struct {
	sigCh       chan os.Signal
	quit        chan struct{}
	restored    chan struct{}
	restoreOnce sync.Once
	interrupted atomic.Bool
	// done is closed once the handler has exited the process (or a test's
	// stand-in for that has returned).
	done chan struct{}
	w    io.Writer
}

// guardInterrupts installs the guard. Call release when the run returns and
// restored once its cleanup has run.
func guardInterrupts(w io.Writer) *interruptGuard {
	g := &interruptGuard{
		sigCh:    make(chan os.Signal, 2),
		quit:     make(chan struct{}),
		restored: make(chan struct{}),
		done:     make(chan struct{}),
		w:        w,
	}
	notifySignals(g.sigCh)
	go g.wait()
	return g
}

func (g *interruptGuard) wait() {
	defer close(g.done)
	var sig os.Signal
	select {
	case sig = <-g.sigCh:
	case <-g.quit:
		return
	}
	g.interrupted.Store(true)
	fmt.Fprintf(g.w, "\n%s: stopping the build server and the runtime, then restoring the project...\n", signalName(sig))
	first := time.Now()
	stopChildren()
	deadline := time.After(interruptCleanupWait)
wait:
	for {
		select {
		case <-g.restored:
			break wait
		case again := <-g.sigCh:
			// One stop often arrives twice: `timeout` signals the whole process
			// group, and `verify` passes the same signal on to its stage. Only a
			// signal sent once the cleanup is visibly under way means "now".
			if time.Since(first) < repeatSignalWindow {
				continue
			}
			fmt.Fprintf(g.w, "%s again: exiting without waiting for the cleanup; the next run repairs the project\n", signalName(again))
			break wait
		case <-deadline:
			fmt.Fprintln(g.w, "the cleanup did not finish in time; the next run repairs the project")
			break wait
		}
	}
	exitProcess(signalExitCode(sig))
}

// stopped reports whether a signal has arrived: the run must not start a step.
func (g *interruptGuard) stopped() bool { return g != nil && g.interrupted.Load() }

// markRestored tells a waiting handler that the cleanup has run.
func (g *interruptGuard) markRestored() {
	if g != nil {
		g.restoreOnce.Do(func() { close(g.restored) })
	}
}

// release uninstalls the guard of a run that finished without a signal. After
// a signal the handler owns the exit, with the signal's status: release waits
// for it rather than let the caller exit first with its own.
func (g *interruptGuard) release() {
	if g == nil {
		return
	}
	if g.stopped() {
		g.markRestored()
		<-g.done
		return
	}
	stopSignals(g.sigCh)
	close(g.quit)
}

func signalName(sig os.Signal) string {
	switch sig {
	case syscall.SIGINT:
		return "Interrupted"
	case syscall.SIGTERM:
		return "Terminated"
	}
	return fmt.Sprint(sig)
}

// signalExitCode is the shell's status for a process ended by sig: 128 + its
// number (130 for SIGINT, 143 for SIGTERM).
func signalExitCode(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}
	return 1
}
