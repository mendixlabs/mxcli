// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/internal/projectlock"
	"github.com/mendixlabs/mxcli/mdl/repl"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#3127: the interactive REPL wrote the project without the write
// lock `exec`, `-c` and `fix` take. A REPL adding attributes to one entity
// while a loop of `-c` runs added attributes to another entity of the same
// module lost 2 of 30 changes on each side, each statement having reported
// success. A REPL write now takes the lock for that input: while another
// writer holds it the input waits, then runs against what that writer left.

func connectedSessionREPL(t *testing.T, mpr string) (*repl.REPL, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	r := newSessionREPL(strings.NewReader(""), &out, &out)
	t.Cleanup(func() { _ = r.Close() })
	if err := r.ExecuteString(fmt.Sprintf("CONNECT LOCAL '%s';", visitor.QuoteString(mpr))); err != nil {
		t.Fatalf("connect: %v\n%s", err, out.String())
	}
	return r, &out
}

func TestREPL_WriteWaitsForTheProjectWriteLock(t *testing.T) {
	mpr := copyPedApp(t)
	session, out := connectedSessionREPL(t, mpr)
	if err := session.ExecuteString("create module RaceMod;\n" +
		"create persistent entity RaceMod.R1 (Name: String(50));\n" +
		"create persistent entity RaceMod.C1 (Name: String(50));"); err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}

	// Another writer — an `exec` — holds the project.
	release, err := projectlock.Acquire(mpr, projectlock.Options{Purpose: "exec other.mdl"})
	if err != nil {
		t.Fatal(err)
	}
	released := false
	defer func() {
		if !released {
			release()
		}
	}()

	// Control: a read runs while the lock is held.
	readDone := make(chan error, 1)
	go func() { readDone <- session.ExecuteString("describe entity RaceMod.R1;") }()
	select {
	case err := <-readDone:
		if err != nil {
			t.Fatalf("describe while another writer held the lock: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a read-only statement waited for the write lock")
	}

	writeDone := make(chan error, 1)
	go func() { writeDone <- session.ExecuteString("alter entity RaceMod.R1 add attribute R_1: String(20);") }()
	select {
	case err := <-writeDone:
		t.Fatalf("the REPL wrote while another writer held the project's lock (err=%v)", err)
	case <-time.After(500 * time.Millisecond):
	}

	// The holder writes the same domain model, then lets go.
	var otherOut bytes.Buffer
	other := repl.New(strings.NewReader(""), &otherOut)
	if err := other.ExecuteString(fmt.Sprintf("CONNECT LOCAL '%s';\nalter entity RaceMod.C1 add attribute C_1: String(20);",
		visitor.QuoteString(mpr))); err != nil {
		t.Fatalf("other writer: %v\n%s", err, otherOut.String())
	}
	_ = other.Close()
	release()
	released = true

	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("REPL write after the lock was released: %v\n%s", err, out)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the REPL write did not run after the lock was released")
	}

	// Both changes landed: the REPL read the other writer's result.
	check, checkOut := connectedSessionREPL(t, mpr)
	checkOut.Reset()
	if err := check.ExecuteString("describe entity RaceMod.R1;\ndescribe entity RaceMod.C1;"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"R_1", "C_1"} {
		if !strings.Contains(checkOut.String(), want) {
			t.Errorf("attribute %s lost:\n%s", want, checkOut.String())
		}
	}
}

func TestREPL_WriteRefusedWhenTheLockStaysHeld(t *testing.T) {
	mpr := copyPedApp(t)
	session, out := connectedSessionREPL(t, mpr)
	holdProjectLock(t, mpr) // 200ms wait

	err := session.ExecuteString("create module LockedOut;")
	if err == nil || !strings.Contains(err.Error(), "another mxcli process") {
		t.Fatalf("write with the lock held throughout: err=%v, want the busy refusal\n%s", err, out)
	}
	out.Reset()
	if err := session.ExecuteString("show modules;"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "LockedOut") {
		t.Error("the refused input was written anyway")
	}
}
