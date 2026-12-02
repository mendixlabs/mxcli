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

// A new UnitID still inserts, and an orphan file left by a crashed insert (a file
// with no row) is replaced, as before.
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

// The fallback when the row appears between the check and the INSERT (another
// writer got there first): the INSERT fails, and the file must not be removed,
// because the row that won points at it.
func TestInsertUnit_AFailedInsertDoesNotRemoveTheFileOfARowThatExists(t *testing.T) {
	first := unitDoc(t, "First")
	w, unitPath := newV2WriterForCommitTest(t, existingUnitID, first)
	seedTransactionTable(t, w, "the-original-transaction")
	seedUnitRow(t, w, existingUnitID, existingContainer, "Documents")

	// The up-front check cannot be skipped from outside, so the clean-up decision
	// is called directly: with a row for the unit it must leave the file alone,
	// with no row it must remove the orphan.
	if !w.unitRowExists(uuidToBlob(existingUnitID)) {
		t.Fatal("unitRowExists does not see the seeded row")
	}
	w.removeFileOfFailedInsert(uuidToBlob(existingUnitID), unitPath)
	if _, err := os.Stat(unitPath); err != nil {
		t.Errorf("the file of an existing row was removed by the clean-up: %v", err)
	}
	orphan := unitPath + ".orphan"
	if err := os.WriteFile(orphan, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	w.removeFileOfFailedInsert(uuidToBlob("cccccccc-bbbb-cccc-dddd-eeeeeeeeeeee"), orphan)
	if _, err := os.Stat(orphan); err == nil {
		t.Error("the clean-up kept a file that no row points at")
	}
}
