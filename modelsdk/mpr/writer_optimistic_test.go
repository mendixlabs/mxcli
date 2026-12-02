// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Optimistic unit writes (mendixlabs/mxcli#2015): two writers that have both read
// a unit, then both rewrite it. The second one's contents were built from bytes
// the first has since replaced, and without the option the second write silently
// discards the first.

// twoWritersOnOneUnit is two writers, each with its own connection to the same
// project. They are not yet reading anything: a test reads through
// readUnit so the read is what the check is based on.
func twoWritersOnOneUnit(t *testing.T, optimistic bool) (a, b *Writer, unitPath string) {
	t.Helper()
	a, unitPath = newV2WriterForCommitTest(t, cacheTestUnit, unitDoc(t, "Stored"))
	db2, err := sql.Open("sqlite", a.reader.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db2.Close() })
	r2 := &Reader{path: a.reader.path, db: db2, version: MPRVersionV2, contentsDir: a.reader.contentsDir}
	t.Cleanup(func() { _ = r2.Close() })
	b = NewWriterWithReader(r2)
	if optimistic {
		a.SetOptimisticUnitWrites(true)
		b.SetOptimisticUnitWrites(true)
	}
	return a, b, unitPath
}

func readUnit(t *testing.T, w *Writer) {
	t.Helper()
	if _, err := w.reader.GetRawUnitBytes(cacheTestUnit); err != nil {
		t.Fatalf("read unit: %v", err)
	}
}

func storedName(t *testing.T, path string) string {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ByA", "ByB", "Stored", "ByB again"} {
		if bytes.Equal(got, unitDoc(t, name)) {
			return name
		}
	}
	return "(other)"
}

func rowHashOf(t *testing.T, w *Writer) string {
	t.Helper()
	var h string
	if err := w.reader.db.QueryRow(`SELECT ContentsHash FROM Unit`).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

// leftovers lists what is in the unit's directory besides the unit file.
func leftovers(t *testing.T, unitPath string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(unitPath))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.Name() != filepath.Base(unitPath) {
			out = append(out, e.Name())
		}
	}
	return out
}

// Control: with the option off the second write wins and nothing says the first
// was lost. The premise of every test below.
func TestOptimisticUnitWrites_ControlWithoutTheOptionTheSecondSilentlyReplacesTheFirst(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, false)
	readUnit(t, a)
	readUnit(t, b)
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	if err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB")); err != nil {
		t.Fatalf("control: the second write failed (%v); the premise of this test is gone", err)
	}
	if got := storedName(t, path); got != "ByB" {
		t.Errorf("control: the unit holds %q, want the second writer's", got)
	}
}

func TestOptimisticUnitWrites_TheSecondWriterIsRefusedAndTheFirstKept(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, true)
	readUnit(t, a)
	readUnit(t, b)
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB"))
	var conflict *UnitConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("second write: err = %v, want a UnitConflictError", err)
	}
	if conflict.UnitID != cacheTestUnit {
		t.Errorf("the conflict names unit %q, want %q", conflict.UnitID, cacheTestUnit)
	}
	for _, want := range []string{"was changed by another writer since it was read", "re-run the script", "Projects$Folder ByB"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if got := storedName(t, path); got != "ByA" {
		t.Errorf("after the refused write the unit holds %q, want the first writer's", got)
	}
	if got := rowHashOf(t, a); got != hashOf(unitDoc(t, "ByA")) {
		t.Errorf("the row's hash was changed by the refused write")
	}
	if left := leftovers(t, path); len(left) != 0 {
		t.Errorf("the refused write left %v behind", left)
	}
}

// The writer that was refused looks at the disk again, and its next write lands.
func TestOptimisticUnitWrites_AfterLookingAgainTheWriterCanWrite(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, true)
	readUnit(t, a)
	readUnit(t, b)
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	if err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB")); err == nil {
		t.Fatal("the stale write was not refused")
	}
	b.reader.dropReadBases() // what Reader.SyncWithDisk does on a foreign change
	if err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB again")); err != nil {
		t.Fatalf("write after looking again: %v", err)
	}
	if got := storedName(t, path); got != "ByB again" {
		t.Errorf("unit holds %q, want %q", got, "ByB again")
	}
}

// A writer that reads the unit after the other one wrote it is not stale.
func TestOptimisticUnitWrites_AReadAfterTheOthersWriteIsNotStale(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, true)
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	readUnit(t, b)
	if err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB")); err != nil {
		t.Fatalf("write over a unit read after the other write: %v", err)
	}
	if got := storedName(t, path); got != "ByB" {
		t.Errorf("unit holds %q, want ByB", got)
	}
}

// A writer is not in conflict with itself: its own earlier write moves the hash
// it expects.
func TestOptimisticUnitWrites_ASingleWritersSuccessiveWritesAreNotConflicts(t *testing.T) {
	a, _, path := twoWritersOnOneUnit(t, true)
	readUnit(t, a)
	for _, name := range []string{"ByA", "ByB", "ByA"} {
		if err := a.updateUnit(cacheTestUnit, unitDoc(t, name)); err != nil {
			t.Fatalf("write %q: %v", name, err)
		}
	}
	if got := storedName(t, path); got != "ByA" {
		t.Errorf("unit holds %q, want ByA", got)
	}
	if left := leftovers(t, path); len(left) != 0 {
		t.Errorf("writes left %v behind", left)
	}
}

// The base is the FIRST read, not the latest: a write reads the unit again to
// reconcile, and a base taken from that read would let a change between the
// script's read and its write through.
func TestOptimisticUnitWrites_TheFirstReadIsTheBaseNotTheReconcileRead(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, true)
	readUnit(t, b)
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	readUnit(t, b) // a second read, of A's bytes, must not become the base
	if err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB")); err == nil {
		t.Fatalf("the write built from the first read was not refused (unit holds %q)", storedName(t, path))
	}
}

// With nothing recorded of what the writer read, there is nothing to compare and
// the write goes through (its reconciliation read is its first read). The limit
// of the option, stated.
func TestOptimisticUnitWrites_ANeverReadUnitIsNotRefused(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, true)
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	if err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB")); err != nil {
		t.Fatalf("write of a unit this writer never read before: %v", err)
	}
	if got := storedName(t, path); got != "ByB" {
		t.Errorf("unit holds %q, want ByB", got)
	}
}

// A write held by a deferred run (what a script of `create entity` statements
// does to its module's domain model) is built on what was read before it was
// held. The session looks at the disk before each statement and drops what it
// read when another writer has committed; the held unit's base must survive
// that, or the flush takes the disk's current hash as the base of bytes built on
// an older one and writes over what the other writer saved in between. Found with
// two real processes (cmd/mxcli TestOptimisticBinary_ExecAgainstAnUnlockedWriter).
func TestOptimisticUnitWrites_AHeldWriteKeepsItsBaseWhenTheSessionLooksAtTheDisk(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, true)
	b.DeferUnitWrites()
	readUnit(t, b)
	if err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB")); err != nil {
		t.Fatal(err)
	}
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	b.reader.dropDiskViews() // the session saw the other writer's commit
	err := b.FlushDeferredWrites()
	var conflict *UnitConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("flush: err = %v, want a UnitConflictError", err)
	}
	if got := storedName(t, path); got != "ByA" {
		t.Errorf("unit holds %q, want the other writer's", got)
	}
}

// A unit another writer deleted is a conflict too, and no file is written for it.
func TestOptimisticUnitWrites_AUnitDeletedByAnotherWriterIsAConflict(t *testing.T) {
	a, b, path := twoWritersOnOneUnit(t, true)
	readUnit(t, b)
	if _, err := a.reader.db.Exec(`DELETE FROM Unit`); err != nil {
		t.Fatal(err)
	}
	err := b.updateUnit(cacheTestUnit, unitDoc(t, "ByB"))
	var conflict *UnitConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("err = %v, want a UnitConflictError", err)
	}
	if conflict.NowHash != "" {
		t.Errorf("NowHash = %q for a deleted row, want empty", conflict.NowHash)
	}
	if got := storedName(t, path); got != "Stored" {
		t.Errorf("unit file holds %q, want it untouched", got)
	}
}

// With the option on and no conflict the result is what the ordinary path
// leaves: the same bytes in the unit file, the same hash in the row.
func TestOptimisticUnitWrites_NoConflictLeavesWhatTheOrdinaryPathLeaves(t *testing.T) {
	var files, hashes [2]string
	for i, optimistic := range []bool{false, true} {
		a, _, path := twoWritersOnOneUnit(t, optimistic)
		readUnit(t, a)
		if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[i], hashes[i] = string(got), rowHashOf(t, a)
	}
	if files[0] != files[1] || hashes[0] != hashes[1] {
		t.Errorf("optimistic write left different bytes or hash than the ordinary one")
	}
}

// The temp file is the writer's own: one a different writer left under the
// shared name of the ordinary path is not touched, and nothing of this write is
// left behind.
func TestOptimisticUnitWrites_TheTempFileIsNotTheSharedOne(t *testing.T) {
	a, _, path := twoWritersOnOneUnit(t, true)
	readUnit(t, a)
	shared := path + ".tmp"
	if err := os.WriteFile(shared, []byte("another writer's half-written bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(shared)
	if err != nil || string(got) != "another writer's half-written bytes" {
		t.Errorf("the shared temp file was used or removed: %q, %v", got, err)
	}
	if left := leftovers(t, path); len(left) != 1 || left[0] != filepath.Base(shared) {
		t.Errorf("directory holds %v besides the unit, want only the other writer's temp file", left)
	}
	p1, p2 := uniqueTempPath(path), uniqueTempPath(path)
	if p1 == p2 || p1 == shared || !strings.HasSuffix(p1, ".tmp") {
		t.Errorf("temp paths %q and %q are not distinct from each other and from %q", p1, p2, shared)
	}
}

// Temp and kept-old files of writers that died are removed once they are old;
// recent ones (a write in progress elsewhere) and other files are not.
func TestOptimisticUnitWrites_StaleTempFilesAreSweptAndFreshOnesKept(t *testing.T) {
	a, _, path := twoWritersOnOneUnit(t, true)
	readUnit(t, a)
	old := time.Now().Add(-2 * staleTempAge)
	mk := func(name string, mod time.Time) string {
		p := filepath.Join(filepath.Dir(path), name)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
		return p
	}
	base := filepath.Base(path)
	staleTmp := mk(base+".4242-7.tmp", old)
	staleOld := mk(base+".4242-8.old", old)
	freshTmp := mk(base+".4243-1.tmp", time.Now())
	otherUnit := mk("zzzzzzzz-0000-0000-0000-000000000000.mxunit.4242-7.tmp", old)
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{staleTmp, staleOld} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("stale %s was not removed", filepath.Base(p))
		}
	}
	for _, p := range []string{freshTmp, otherUnit} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", filepath.Base(p), err)
		}
	}
}

// A rename that fails undoes the whole write: the row keeps its hash, the unit
// file is untouched, no temp file is left, and the writer can try again.
func TestOptimisticUnitWrites_ARenameThatFailsLeavesTheUnitAsItWas(t *testing.T) {
	a, _, path := twoWritersOnOneUnit(t, true)
	readUnit(t, a)
	before := rowHashOf(t, a)

	// Make the final path impossible to replace: a non-empty directory.
	stored, _ := os.ReadFile(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA"))
	if err == nil || !strings.Contains(err.Error(), "rename") {
		t.Fatalf("err = %v, want a rename failure", err)
	}
	if got := rowHashOf(t, a); got != before {
		t.Errorf("row hash is %q after the failed write, want %q", got, before)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Errorf("directory holds %v, want only the unit's (placeholder) entry", entries)
	}

	// Put the file back: the writer, which is not wedged, writes it.
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, stored, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatalf("write after the failure: %v", err)
	}
	if got := storedName(t, path); got != "ByA" {
		t.Errorf("unit holds %q, want ByA", got)
	}
}

// A COMMIT that fails after the rename puts the old file back: the row (not
// committed) and the file agree again. The failure is forced by another
// connection holding a read lock, which a commit in SQLite's rollback-journal
// mode cannot get past.
func TestOptimisticUnitWrites_ACommitThatFailsPutsTheOldFileBack(t *testing.T) {
	a, _, path := twoWritersOnOneUnit(t, true)
	readUnit(t, a)
	before := rowHashOf(t, a)

	other, err := sql.Open("sqlite", a.reader.path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	holder, err := other.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	var n int
	if err := holder.QueryRow(`SELECT COUNT(*) FROM Unit`).Scan(&n); err != nil {
		t.Fatal(err)
	}

	err = a.updateUnit(cacheTestUnit, unitDoc(t, "ByA"))
	if err == nil {
		t.Skip("this SQLite build committed past a reader's lock (WAL?); the failure cannot be forced here")
	}
	if !strings.Contains(err.Error(), "commit hash of unit") {
		t.Fatalf("err = %v, want a commit failure", err)
	}
	if got := storedName(t, path); got != "Stored" {
		t.Errorf("unit file holds %q after the failed commit, want the old bytes back", got)
	}
	_ = holder.Rollback()
	if got := rowHashOf(t, a); got != before {
		t.Errorf("row hash is %q after the failed commit, want %q", got, before)
	}
	if left := leftovers(t, path); len(left) != 0 {
		t.Errorf("failed commit left %v behind", left)
	}
}

// MPR v1: the option is accepted and has no effect — the write is the single
// UPDATE it always was.
func TestOptimisticUnitWrites_V1HasNoEffect(t *testing.T) {
	path := newV1ProjectFile(t, cacheTestUnit, v1TestUnit(t, "Stored"))
	w, err := NewWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	w.SetOptimisticUnitWrites(true)
	if w.OptimisticUnitWritesActive() {
		t.Fatal("optimistic writes report active on an MPR v1 project")
	}
	if err := w.UpdateRawUnit(cacheTestUnit, v1TestUnit(t, "Changed")); err != nil {
		t.Fatalf("v1 write with the option on: %v", err)
	}
	got, err := w.reader.GetRawUnitBytes(cacheTestUnit)
	if err != nil || !bytes.Equal(got, v1TestUnit(t, "Changed")) {
		t.Errorf("v1 unit not written: %v", err)
	}
}

func TestOptimisticWritesRequested(t *testing.T) {
	for val, want := range map[string]bool{"": false, "0": false, "1": true, "true": false} {
		t.Setenv(OptimisticWritesEnv, val)
		if got := OptimisticWritesRequested(); got != want {
			t.Errorf("%s=%q: %v, want %v", OptimisticWritesEnv, val, got, want)
		}
	}
}

// Read bases: only recorded when asked, first read wins, a write of this writer
// moves it, a drop clears it.
func TestReadBases(t *testing.T) {
	w, _ := newV2WriterForCommitTest(t, cacheTestUnit, unitDoc(t, "Stored"))
	key := blobToUUID(uuidToBlob(cacheTestUnit))

	readUnit(t, w)
	if _, ok := w.reader.readBase(key); ok {
		t.Fatal("a base was recorded without the option")
	}
	w.SetOptimisticUnitWrites(true)
	readUnit(t, w)
	if got, _ := w.reader.readBase(key); got != hashOf(unitDoc(t, "Stored")) {
		t.Errorf("base = %q, want the hash of the bytes read", got)
	}
	if err := w.updateUnit(cacheTestUnit, unitDoc(t, "ByA")); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.reader.readBase(key); got != hashOf(unitDoc(t, "ByA")) {
		t.Errorf("base after the writer's own write = %q, want the written bytes' hash", got)
	}
	w.reader.dropDiskViews()
	if _, ok := w.reader.readBase(key); ok {
		t.Error("a base survived dropDiskViews")
	}
	w.SetOptimisticUnitWrites(false)
	readUnit(t, w)
	if _, ok := w.reader.readBase(key); ok {
		t.Error("a base was recorded after the option was turned off")
	}
}
