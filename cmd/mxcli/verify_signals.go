// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// verify runs every stage as a child mxcli. A time limit on verify sends its
// SIGTERM to verify alone: the child — a `test --local` mid-build — never saw
// it, kept the project injected, and was orphaned when verify died
// (ako/mxcli#3361). So while a stage runs, a signal is passed on to it, verify
// waits for the child to restore what it changed, and then exits with the
// signal's status instead of starting the next stage.

// Seams for the tests.
var (
	verifyNotify = func(c chan<- os.Signal) { signal.Notify(c, syscall.SIGINT, syscall.SIGTERM) }
	verifyExit   = os.Exit
)

// runForwardingSignals runs c, passing SIGINT and SIGTERM on to it.
func runForwardingSignals(c *exec.Cmd) error {
	if err := c.Start(); err != nil {
		return err
	}
	sigCh := make(chan os.Signal, 1)
	verifyNotify(sigCh)
	defer signal.Stop(sigCh)
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err
	case sig := <-sigCh:
		_ = c.Process.Signal(sig)
		<-done // the child restores the project before it exits
		code := 1
		if s, ok := sig.(syscall.Signal); ok {
			code = 128 + int(s)
		}
		verifyExit(code)
		return errVerifyInterrupted
	}
}

// errVerifyInterrupted is returned only where verifyExit does not end the
// process (the tests).
var errVerifyInterrupted = errors.New("interrupted")
