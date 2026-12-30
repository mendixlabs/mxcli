// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// ako/mxcli#3361: a time limit on `verify --stages test` sent SIGTERM to verify
// only; its `test --local` child kept running with the project injected. The
// signal is passed on, verify waits for the child's cleanup, and exits with
// the signal's status.
func TestVerifyPassesTheSignalOnToItsStage_3361(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	// A stage that restores on SIGTERM, as `test --local` now does.
	c := exec.Command("sh", "-c", `trap 'sleep 0.2; echo yes > "$0"; exit 143' TERM; while :; do sleep 0.05; done`, marker)

	var notified chan<- os.Signal
	ready := make(chan struct{})
	exitCode := -1
	oldNotify, oldExit := verifyNotify, verifyExit
	verifyNotify = func(ch chan<- os.Signal) { notified = ch; close(ready) }
	verifyExit = func(code int) { exitCode = code }
	t.Cleanup(func() { verifyNotify, verifyExit = oldNotify, oldExit })

	go func() {
		<-ready
		time.Sleep(200 * time.Millisecond) // let the shell install its trap
		notified <- syscall.SIGTERM
	}()
	_ = runForwardingSignals(c)

	b, err := os.ReadFile(marker)
	if err != nil || strings.TrimSpace(string(b)) != "yes" {
		t.Fatalf("the stage did not get to restore before verify went on: %v %q", err, b)
	}
	if exitCode != 143 {
		t.Errorf("verify exit = %d, want 143", exitCode)
	}
}
