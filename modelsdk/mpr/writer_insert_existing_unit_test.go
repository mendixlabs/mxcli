// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"os"
	"strings"
	"testing"
)

// insertUnit wrote the unit file before it inserted the row, and when the INSERT
// failed it removed "the file it had just written". With a UnitID that already
// had a row the INSERT fails on the primary key, but by then the existing unit's
// file had been overwritten, and the clean-up then deleted it: the row stayed and
// its file was gone. A failed insert has to leave the existing unit alone.

const (
	existingUnitID    = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	existingContainer = "22222222-2222-2222-2222-222222222222"
)

func TestInsertUnit_AnExistingUnitIDIsRefusedAndTheUnitIsLeftAlone(t *testing.T) {
	first := unitDoc(t, "First")
	w, unitPath := newV2WriterForCommitTest(t, existingUnitID, first)
	seedTransactionTable(t, w, "the-original-transaction")
	seedUnitRow(t, w, existingUnitID, existingContainer, "Documents")
	hashBefore := storedHash(t, w, existingUnitID)
	txBefore := transactionID(t, w)

	err := w.insertUnit(existingUnitID, existingContainer, "Documents", "Projects$Folder", unitDoc(t, "Second"))
	if err == nil {
		t.Fatal("inserting a UnitID that already has a row succeeded")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Errorf("error = %q, want it to say the unit already exists", err)
	}

	got, readErr := os.ReadFile(unitPath)
	if readErr != nil {
		t.Fatalf("the existing unit's file is gone after a refused insert: %v", readErr)
	}
	if string(got) != string(first) {
		t.Errorf("the existing unit's file was overwritten by a refused insert (%d bytes before, %d after)", len(first), len(got))
	}
	if h := storedHash(t, w, existingUnitID); h != hashBefore {
		t.Errorf("ContentsHash of the existing unit changed: %q -> %q", hashBefore, h)
	}
	if tx := transactionID(t, w); tx != txBefore {
		t.Errorf("a refused insert moved the transaction id: %q -> %q", txBefore, tx)
	}
}

// A new UnitID still inserts: row and file are both there afterwards.
func TestInsertUnit_ANewUnitIDStillInserts(t *testing.T) {
	const otherID = "bbbbbbbb-bbbb-cccc-dddd-eeeeeeeeeeee"
	w, _ := newV2WriterForCommitTest(t, existingUnitID, unitDoc(t, "First"))
	seedTransactionTable(t, w, "the-original-transaction")
	seedUnitRow(t, w, existingUnitID, existingContainer, "Documents")

	if err := w.insertUnit(otherID, existingContainer, "Documents", "Projects$Folder", unitDoc(t, "Other")); err != nil {
		t.Fatalf("insert of a new UnitID: %v", err)
	}
	if _, err := os.Stat(unitFilePath(w.reader.contentsDir, uuidToBlob(otherID))); err != nil {
		t.Errorf("the new unit's file is missing: %v", err)
	}
	var n int
	if err := w.reader.db.QueryRow(`SELECT COUNT(*) FROM Unit WHERE UnitID = ?`, uuidToBlob(otherID)).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows for the new unit = %d (err %v), want 1", n, err)
	}
}

// The race the up-front check cannot close: two writers pass it together. The
// loser of the INSERT must not have touched the file. writeNewUnitV2 is called
// directly for a UnitID whose row exists, as the loser's call would be.
func TestWriteNewUnitV2_TheLoserOfTheInsertNeverTouchesTheFile(t *testing.T) {
	first := unitDoc(t, "First")
	w, unitPath := newV2WriterForCommitTest(t, existingUnitID, first)
	seedTransactionTable(t, w, "the-original-transaction")
	seedUnitRow(t, w, existingUnitID, existingContainer, "Documents")
	hashBefore := storedHash(t, w, existingUnitID)

	second := unitDoc(t, "Second")
	err := w.writeNewUnitV2(uuidToBlob(existingUnitID), uuidToBlob(existingContainer), "Documents", unitPath, second, hashOf(second))
	if err == nil {
		t.Fatal("the second INSERT of one UnitID succeeded")
	}
	got, readErr := os.ReadFile(unitPath)
	if readErr != nil {
		t.Fatalf("the winner's file is gone: %v", readErr)
	}
	if string(got) != string(first) {
		t.Errorf("the loser of the INSERT overwrote the winner's file (%d bytes before, %d after)", len(first), len(got))
	}
	if h := storedHash(t, w, existingUnitID); h != hashBefore {
		t.Errorf("the winner's ContentsHash changed: %q -> %q", hashBefore, h)
	}
}

// A file that cannot be written rolls the row back: no row without its file.
func TestWriteNewUnitV2_AFileThatCannotBeWrittenLeavesNoRow(t *testing.T) {
	const otherID = "bbbbbbbb-bbbb-cccc-dddd-eeeeeeeeeeee"
	w, _ := newV2WriterForCommitTest(t, existingUnitID, unitDoc(t, "First"))
	seedTransactionTable(t, w, "the-original-transaction")

	// A directory where the file should go makes WriteFile fail.
	blocked := unitFilePath(w.reader.contentsDir, uuidToBlob(otherID))
	if err := os.MkdirAll(blocked, 0755); err != nil {
		t.Fatal(err)
	}
	doc := unitDoc(t, "Other")
	err := w.writeNewUnitV2(uuidToBlob(otherID), uuidToBlob(existingContainer), "Documents", blocked, doc, hashOf(doc))
	if err == nil || !strings.Contains(err.Error(), "failed to write unit file") {
		t.Fatalf("error = %v, want a failed-to-write error", err)
	}
	var n int
	if qerr := w.reader.db.QueryRow(`SELECT COUNT(*) FROM Unit WHERE UnitID = ?`, uuidToBlob(otherID)).Scan(&n); qerr != nil || n != 0 {
		t.Errorf("rows for the unit whose file could not be written = %d (err %v), want 0", n, qerr)
	}
}

// WriteTransaction.WriteUnit updates the row of a unit. For a unit with no row the
// UPDATE changed nothing and the write was still reported, with the unit file
// renamed into place at commit: a file no row points at.
func TestWriteUnit_AUnitWithNoRowIsRefusedAndNoFileIsLeftBehind(t *testing.T) {
	const ghostID = "cccccccc-bbbb-cccc-dddd-eeeeeeeeeeee"
	w, _ := newV2WriterForCommitTest(t, existingUnitID, unitDoc(t, "First"))
	seedTransactionTable(t, w, "the-original-transaction")

	wt, err := w.BeginWriteTransaction()
	if err != nil {
		t.Fatal(err)
	}
	err = wt.WriteUnit(ghostID, unitDoc(t, "Ghost"))
	if err == nil || !strings.Contains(err.Error(), "has no row") {
		_ = wt.Rollback()
		t.Fatalf("WriteUnit of a unit with no row: error = %v, want a has-no-row error", err)
	}
	if rerr := wt.Rollback(); rerr != nil {
		t.Fatalf("rollback: %v", rerr)
	}
	if _, serr := os.Stat(unitFilePath(w.reader.contentsDir, uuidToBlob(ghostID))); serr == nil {
		t.Error("a unit file was left behind for a unit with no row")
	}
}

// A unit that has a row is written as before.
func TestWriteUnit_AUnitWithARowStillWrites(t *testing.T) {
	w, unitPath := newV2WriterForCommitTest(t, existingUnitID, unitDoc(t, "First"))
	seedTransactionTable(t, w, "the-original-transaction")
	next := unitDoc(t, "Next")

	wt, err := w.BeginWriteTransaction()
	if err != nil {
		t.Fatal(err)
	}
	if err := wt.WriteUnit(existingUnitID, next); err != nil {
		_ = wt.Rollback()
		t.Fatalf("WriteUnit of a unit with a row: %v", err)
	}
	if err := wt.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	got, rerr := os.ReadFile(unitPath)
	if rerr != nil || string(got) == string(unitDoc(t, "First")) {
		t.Errorf("the unit file was not rewritten (err %v)", rerr)
	}
}
