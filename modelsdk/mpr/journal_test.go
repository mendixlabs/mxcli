// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"database/sql"
	"os"
	"testing"
)

// The write journal had no test of its own. These cover what a batch of scripts
// relies on: Rollback puts the whole run back, and RollbackToSavepoint puts back
// only what was written since the mark.

const journalNewUnit = "bbbbbbbb-cccc-dddd-eeee-ffffffffffff"

func openJournal(t *testing.T) *Journal {
	t.Helper()
	j, err := BeginJournal()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cur := currentJournal(); cur != nil {
			cur.close()
		}
	})
	return j
}

// rowHash reads a unit's ContentsHash over a fresh connection ("" when no row).
func rowHash(t *testing.T, mprPath, unitID string) string {
	t.Helper()
	db, err := sql.Open("sqlite", mprPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var h sql.NullString
	err = db.QueryRow(`SELECT ContentsHash FROM Unit WHERE UnitID = ?`, uuidToBlob(unitID)).Scan(&h)
	if err == sql.ErrNoRows {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return h.String
}

func fileOrEmpty(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newUnitDoc(t *testing.T) []byte {
	t.Helper()
	return unitDoc(t, "Brand new")
}

func TestJournalRollbackRestoresUnitFileAndIndex(t *testing.T) {
	orig := unitDoc(t, "Stored")
	w, unitPath := newV2WriterForCommitTest(t, hashTestUnit, orig)
	mpr := w.reader.path
	j := openJournal(t)

	if err := w.UpdateRawUnit(hashTestUnit, unitDoc(t, "Changed")); err != nil {
		t.Fatal(err)
	}
	if string(fileOrEmpty(t, unitPath)) == string(orig) {
		t.Fatal("the write did not change the unit file")
	}
	if !j.Touched() {
		t.Fatal("journal reports nothing written")
	}
	_ = w.reader.db.Close() // the .mpr is replaced underneath SQLite
	if err := j.Rollback(); err != nil {
		t.Fatal(err)
	}
	if string(fileOrEmpty(t, unitPath)) != string(orig) {
		t.Fatal("unit file was not restored")
	}
	if got := rowHash(t, mpr, hashTestUnit); got != hashOf(orig) {
		t.Fatalf("index row hash = %q, want the original %q", got, hashOf(orig))
	}
}

func TestJournalRollbackRemovesAUnitTheRunCreated(t *testing.T) {
	w, _ := newV2WriterForCommitTest(t, hashTestUnit, unitDoc(t, "Stored"))
	mpr := w.reader.path
	j := openJournal(t)

	if err := w.InsertUnit(journalNewUnit, hashTestUnit, "Documents", "Projects$Folder", newUnitDoc(t)); err != nil {
		t.Fatal(err)
	}
	newPath := unitFilePath(w.reader.contentsDir, uuidToBlob(journalNewUnit))
	if fileOrEmpty(t, newPath) == nil {
		t.Fatal("the insert did not write the unit file")
	}
	_ = w.reader.db.Close()
	if err := j.Rollback(); err != nil {
		t.Fatal(err)
	}
	if fileOrEmpty(t, newPath) != nil {
		t.Fatal("created unit file survived the rollback")
	}
	if got := rowHash(t, mpr, journalNewUnit); got != "" {
		t.Fatalf("created unit still indexed (hash %q)", got)
	}
}

func TestJournalRollbackToSavepointKeepsWhatCameBefore(t *testing.T) {
	orig := unitDoc(t, "Stored")
	first := unitDoc(t, "FirstScript")
	w, unitPath := newV2WriterForCommitTest(t, hashTestUnit, orig)
	mpr := w.reader.path
	j := openJournal(t)

	// Script 1 rewrites the unit and stays.
	j.Savepoint()
	if err := w.UpdateRawUnit(hashTestUnit, first); err != nil {
		t.Fatal(err)
	}
	afterFirst := fileOrEmpty(t, unitPath)
	hashAfterFirst := rowHash(t, mpr, hashTestUnit)

	// Script 2 rewrites it again and creates another unit; it is undone alone.
	j.Savepoint()
	if err := w.UpdateRawUnit(hashTestUnit, unitDoc(t, "SecondScript")); err != nil {
		t.Fatal(err)
	}
	if err := w.InsertUnit(journalNewUnit, hashTestUnit, "Documents", "Projects$Folder", newUnitDoc(t)); err != nil {
		t.Fatal(err)
	}
	newPath := unitFilePath(w.reader.contentsDir, uuidToBlob(journalNewUnit))
	if !j.TouchedSinceSavepoint() {
		t.Fatal("savepoint layer reports nothing written")
	}
	_ = w.reader.db.Close()
	if err := j.RollbackToSavepoint(); err != nil {
		t.Fatal(err)
	}
	if string(fileOrEmpty(t, unitPath)) != string(afterFirst) {
		t.Fatal("script 1's version of the unit was not what came back")
	}
	if got := rowHash(t, mpr, hashTestUnit); got != hashAfterFirst {
		t.Fatalf("index hash = %q, want script 1's %q", got, hashAfterFirst)
	}
	if fileOrEmpty(t, newPath) != nil || rowHash(t, mpr, journalNewUnit) != "" {
		t.Fatal("the unit script 2 created is still there")
	}
	if j.TouchedSinceSavepoint() {
		t.Fatal("the layer was not emptied after rolling back to the savepoint")
	}

	// A full rollback afterwards still reaches the state the run began from.
	db, err := sql.Open("sqlite", mpr)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err := j.Rollback(); err != nil {
		t.Fatal(err)
	}
	if string(fileOrEmpty(t, unitPath)) != string(orig) {
		t.Fatal("a full rollback after a savepoint rollback did not reach the original")
	}
	if got := rowHash(t, mpr, hashTestUnit); got != hashOf(orig) {
		t.Fatalf("index hash after full rollback = %q, want the original", got)
	}
}

func TestJournalCommitKeepsTheWrites(t *testing.T) {
	orig := unitDoc(t, "Stored")
	w, unitPath := newV2WriterForCommitTest(t, hashTestUnit, orig)
	j := openJournal(t)
	j.Savepoint()
	if err := w.UpdateRawUnit(hashTestUnit, unitDoc(t, "Kept")); err != nil {
		t.Fatal(err)
	}
	j.Commit()
	if string(fileOrEmpty(t, unitPath)) == string(orig) {
		t.Fatal("commit undid the write")
	}
	if currentJournal() != nil {
		t.Fatal("journal still open after commit")
	}
}
