// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"os"
	"path/filepath"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#1350: with the .mpr index reverted and a new document's .mxunit
// left on disk, re-creating the document wrote a second file for it. The first
// stayed behind, in no Unit row: one document, two files, until someone ran
// `diag --check-units --fix`.

func typedUnit(t *testing.T, id, typ, name string) []byte {
	t.Helper()
	doc := bson.D{
		{Key: "$ID", Value: bson.Binary{Subtype: 0x00, Data: uuidToBlob(id)}},
		{Key: "$Type", Value: typ},
	}
	if name != "" {
		doc = append(doc, bson.E{Key: "Name", Value: name})
	}
	b, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// leaveStaleFile writes a unit file with no Unit row, as a reverted index leaves it.
func leaveStaleFile(t *testing.T, w *Writer, id, typ, name string) string {
	t.Helper()
	swapped := blobToUUIDSwapped(uuidToBlob(id))
	p := filepath.Join(w.reader.contentsDir, swapped[0:2], swapped[2:4], swapped+".mxunit")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, typedUnit(t, id, typ, name), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestInsertReplacesTheStaleFileOfTheSameDocument_1350(t *testing.T) {
	t.Setenv(AllowStudioProOpenEnv, "")
	const folder = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	w, _ := newV2WriterForCommitTest(t, folder, typedUnit(t, folder, "Projects$Folder", "Docs"))

	staleNF := leaveStaleFile(t, w, "11111111-0000-0000-0000-000000000001", "Microflows$Nanoflow", "NF_A")
	otherNF := leaveStaleFile(t, w, "11111111-0000-0000-0000-000000000002", "Microflows$Nanoflow", "NF_B")
	sameNameOtherType := leaveStaleFile(t, w, "11111111-0000-0000-0000-000000000003", "Microflows$Microflow", "NF_A")

	const nf = "22222222-0000-0000-0000-000000000001"
	if err := w.InsertUnit(nf, folder, "Documents", "Microflows$Nanoflow", typedUnit(t, nf, "Microflows$Nanoflow", "NF_A")); err != nil {
		t.Fatalf("InsertUnit: %v", err)
	}
	if exists(staleNF) {
		t.Error("the stale file of the re-created NF_A is still on disk")
	}
	if !exists(otherNF) || !exists(sameNameOtherType) {
		t.Error("a stale file of another document was removed")
	}
}

// A module's domain model, settings and security have no name. They go with
// their module: only once a re-created module has replaced a stale one, and
// only when that leaves no doubt which file is whose.
func TestInsertReplacesTheStaleNamelessUnitsOfAReCreatedModule_1350(t *testing.T) {
	t.Setenv(AllowStudioProOpenEnv, "")
	const project = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	w, _ := newV2WriterForCommitTest(t, project, typedUnit(t, project, "Projects$Folder", "Root"))

	staleMod := leaveStaleFile(t, w, "11111111-0000-0000-0000-000000000001", "Projects$ModuleImpl", "Repro")
	staleDM := leaveStaleFile(t, w, "11111111-0000-0000-0000-000000000002", "DomainModels$DomainModel", "")
	staleSec := leaveStaleFile(t, w, "11111111-0000-0000-0000-000000000003", "Security$ModuleSecurity", "")

	// A nameless unit in a container that replaced nothing leaves them alone.
	const otherDM = "33333333-0000-0000-0000-000000000001"
	if err := w.InsertUnit(otherDM, project, "DomainModel", "DomainModels$DomainModel", typedUnit(t, otherDM, "DomainModels$DomainModel", "")); err != nil {
		t.Fatal(err)
	}
	if !exists(staleDM) {
		t.Fatal("a nameless unit outside a re-created module removed a stale file")
	}

	const mod, dm, sec = "22222222-0000-0000-0000-000000000001", "22222222-0000-0000-0000-000000000002", "22222222-0000-0000-0000-000000000003"
	if err := w.InsertUnit(mod, project, "Modules", "Projects$ModuleImpl", typedUnit(t, mod, "Projects$ModuleImpl", "Repro")); err != nil {
		t.Fatal(err)
	}
	if err := w.InsertUnit(dm, mod, "DomainModel", "DomainModels$DomainModel", typedUnit(t, dm, "DomainModels$DomainModel", "")); err != nil {
		t.Fatal(err)
	}
	if err := w.InsertUnit(sec, mod, "ModuleSecurity", "Security$ModuleSecurity", typedUnit(t, sec, "Security$ModuleSecurity", "")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{staleMod, staleDM, staleSec} {
		if exists(p) {
			t.Errorf("stale %s is still on disk after its module was re-created", filepath.Base(p))
		}
	}
}
