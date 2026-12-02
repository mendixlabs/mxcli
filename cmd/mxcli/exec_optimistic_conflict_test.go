// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/mpr"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// mendixlabs/mxcli#2015: with MXCLI_OPTIMISTIC_WRITES=1 a unit another writer
// changed after the script read it is not overwritten, and exec does not roll the
// project back over the other writer's save.
//
// The interfering writer is a second connection that commits a change to the
// project's domain model between the executor's read of it and its write: the
// backend is wrapped so the change lands on the way into the second
// CreateEntity call, which is the second `create entity` of the script.
//
// There is no control here that shows the change lost without the variable:
// CreateEntity reads the domain model again itself, so a change that lands before
// that read is merged, not lost (the loss without the variable is measured by
// modelsdk/mpr TestOptimisticAcrossProcesses, on writers that write what they
// read). With the variable on, the write is still refused, because the unit
// changed after the FIRST read of it: the check is conservative, and a refused
// write is re-run, never lost.

const conflictMarker = "ZzOtherWriter"

type interferingBackend struct {
	backend.FullBackend
	mprPath string
	calls   atomic.Int32
	t       *testing.T
}

func (b *interferingBackend) CreateEntity(domainModelID model.ID, entity *domainmodel.Entity) error {
	if b.calls.Add(1) == 2 {
		b.otherWriterChanges(string(domainModelID))
	}
	return b.FullBackend.CreateEntity(domainModelID, entity)
}

// otherWriterChanges is another process: its own connection, its own commit.
func (b *interferingBackend) otherWriterChanges(unitID string) {
	b.t.Helper()
	w, err := mpr.NewWriter(b.mprPath)
	if err != nil {
		b.t.Fatalf("other writer: %v", err)
	}
	defer w.Close()
	raw, err := w.Reader().GetRawUnitBytes(unitID)
	if err != nil {
		b.t.Fatalf("other writer reads the domain model: %v", err)
	}
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		b.t.Fatal(err)
	}
	doc = append(doc, bson.E{Key: conflictMarker, Value: int32(1)})
	out, err := bson.Marshal(doc)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := w.UpdateRawUnit(unitID, out); err != nil {
		b.t.Fatalf("other writer writes: %v", err)
	}
}

const conflictScript = "create module Opt2015;\n" +
	"create persistent entity Opt2015.First (Name: String(100));\n" +
	"create persistent entity Opt2015.Second (Name: String(100));\n"

func runWithInterference(t *testing.T, mprPath string) error {
	t.Helper()
	exec := executor.New(io.Discard)
	factory := newBackendFactory()
	exec.SetBackendFactory(func() backend.FullBackend {
		return &interferingBackend{FullBackend: factory(), mprPath: mprPath, t: t}
	})
	defer exec.Close()
	conn, _ := visitor.Build("connect local '" + visitor.QuoteString(mprPath) + "';")
	if err := exec.ExecuteProgram(conn); err != nil {
		t.Fatalf("connect: %v", err)
	}
	prog, errs := visitor.Build(conflictScript)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	return runScriptAtomically(exec, prog)
}

// bsonString is how a string value is stored in a BSON document: length
// (counting the terminator), bytes, terminator. Matching on it keeps "First"
// from matching "MyFirstModule".
func bsonString(s string) []byte {
	n := len(s) + 1
	return append(append([]byte{byte(n), byte(n >> 8), 0, 0}, s...), 0)
}

// domainModelHolds reports whether the project's Opt2015 domain model unit has
// the other writer's marker, and which entities it lists.
func domainModelHolds(t *testing.T, mprPath string) (marker bool, entities string) {
	t.Helper()
	r, err := mpr.Open(mprPath)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	units, err := r.ListUnitsByType("DomainModels$DomainModel")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range units {
		if !bytes.Contains(u.Contents, bsonString("First")) {
			continue
		}
		var doc bson.D
		if err := bson.Unmarshal(u.Contents, &doc); err != nil {
			t.Fatal(err)
		}
		for _, e := range doc {
			if e.Key == conflictMarker {
				marker = true
			}
		}
		for _, name := range []string{"First", "Second"} {
			if bytes.Contains(u.Contents, bsonString(name)) {
				entities += name + " "
			}
		}
	}
	return marker, strings.TrimSpace(entities)
}

func TestExecWithOptimisticWritesRefusesAndKeepsTheOtherWritersChange(t *testing.T) {
	t.Setenv(mpr.OptimisticWritesEnv, "1")
	dir := copyFixtureTree(t, "../../testdata/testapp-views")
	path := filepath.Join(dir, "TestApp.mpr")

	err := runWithInterference(t, path)
	if err == nil {
		t.Fatal("exec reported success over a unit another writer had changed")
	}
	if !isUnitConflict(err) {
		t.Fatalf("error is not a unit conflict: %v", err)
	}
	for _, want := range []string{"was changed by another writer since it was read", "re-run the script", "Not rolled back", "statement"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if strings.Contains(err.Error(), "Nothing was written") {
		t.Errorf("error claims the project was rolled back:\n%v", err)
	}
	if got := exitCodeForRunError(err); got != 75 {
		t.Errorf("exit code = %d, want 75", got)
	}

	marker, entities := domainModelHolds(t, path)
	if !marker {
		t.Error("the other writer's change is gone")
	}
	if entities != "First" {
		t.Errorf("entities in the domain model = %q: the first statement stays applied and the second wrote nothing", entities)
	}

	// The refusal and the kept statement left an index that matches the files.
	r, err2 := mpr.Open(path)
	if err2 != nil {
		t.Fatal(err2)
	}
	defer r.Close()
	rep, err2 := r.VerifyContentsHashes()
	if err2 != nil {
		t.Fatal(err2)
	}
	if !rep.Clean() {
		t.Errorf("ContentsHash index disagrees with the files after a conflict: %+v", rep)
	}
}

func TestExitCodeForRunError(t *testing.T) {
	if got := exitCodeForRunError(io.EOF); got != 1 {
		t.Errorf("an ordinary error exits %d, want 1", got)
	}
	if got := exitCodeForRunError(&mpr.UnitConflictError{UnitID: "x"}); got != 75 {
		t.Errorf("a conflict exits %d, want 75", got)
	}
}
