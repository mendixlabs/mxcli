// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"errors"
	"os"
	"testing"
)

// What a writer killed in the middle of an optimistic write leaves, and what the
// tools make of it. A write is the unit file and the row's ContentsHash, and a
// kill can fall between them in two ways; the order of writer_optimistic.go
// (rename, then COMMIT) leaves the first, the alternative (claim the row, then
// rename) the second:
//
//	bytes new, hash old    the whole write is on disk; the index is stale
//	hash new, bytes old    the index describes a write that is not on disk
//
// The states are made directly, not by killing a process: what matters is what
// is found afterwards.

func crashedWrite(t *testing.T, bytesNew bool) (*Writer, string) {
	t.Helper()
	w, path := newV2WriterForCommitTest(t, cacheTestUnit, unitDoc(t, "Stored"))
	if bytesNew {
		if err := os.WriteFile(path, unitDoc(t, "ByA"), 0o644); err != nil {
			t.Fatal(err)
		}
		return w, path
	}
	if _, err := w.reader.db.Exec(`UPDATE Unit SET ContentsHash = ?`, hashOf(unitDoc(t, "ByA"))); err != nil {
		t.Fatal(err)
	}
	return w, path
}

func TestCrashedWrite_BytesNewHashOld_IsFoundAndRepairKeepsTheWrite(t *testing.T) {
	w, path := crashedWrite(t, true)
	rep, err := w.reader.VerifyContentsHashes()
	if err != nil || len(rep.Mismatches) != 1 {
		t.Fatalf("verify: %v, %+v; want one mismatch", err, rep)
	}
	if _, n, err := w.RepairContentsHashes(); err != nil || n != 1 {
		t.Fatalf("repair: %d, %v", n, err)
	}
	if got := storedName(t, path); got != "ByA" {
		t.Errorf("after the repair the unit holds %q: the write on disk was kept", got)
	}
}

func TestCrashedWrite_HashNewBytesOld_IsFoundAndRepairLosesTheWrite(t *testing.T) {
	w, path := crashedWrite(t, false)
	rep, err := w.reader.VerifyContentsHashes()
	if err != nil || len(rep.Mismatches) != 1 {
		t.Fatalf("verify: %v, %+v; want one mismatch", err, rep)
	}
	if _, n, err := w.RepairContentsHashes(); err != nil || n != 1 {
		t.Fatalf("repair: %d, %v", n, err)
	}
	if got := storedName(t, path); got != "Stored" {
		t.Errorf("after the repair the unit holds %q: the file is the truth and the write is gone", got)
	}
}

// Both states are refused by the next optimistic write of the unit, because what
// it reads (the file) is not what the row says. After the repair it writes.
func TestCrashedWrite_EitherStateIsRefusedUntilRepaired(t *testing.T) {
	for _, bytesNew := range []bool{true, false} {
		w, path := crashedWrite(t, bytesNew)
		w.SetOptimisticUnitWrites(true)
		readUnit(t, w)
		err := w.updateUnit(cacheTestUnit, unitDoc(t, "ByB"))
		var conflict *UnitConflictError
		if !errors.As(err, &conflict) {
			t.Fatalf("bytesNew=%v: err = %v, want a UnitConflictError (the unit's file and hash disagree)", bytesNew, err)
		}
		if _, _, err := w.RepairContentsHashes(); err != nil {
			t.Fatal(err)
		}
		w.reader.dropReadBases()
		readUnit(t, w)
		if err := w.updateUnit(cacheTestUnit, unitDoc(t, "ByB")); err != nil {
			t.Fatalf("bytesNew=%v: write after the repair: %v", bytesNew, err)
		}
		if got := storedName(t, path); got != "ByB" {
			t.Errorf("bytesNew=%v: unit holds %q", bytesNew, got)
		}
	}
}
