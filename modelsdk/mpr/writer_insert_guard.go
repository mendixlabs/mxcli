// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"database/sql"
	"fmt"
	"os"
)

// requireUnitRow turns an UPDATE of a unit that matched no row into an error.
// WriteTransaction.WriteUnit updates the row of a unit it was given; for a unit
// with no row the UPDATE changed nothing, silently, while the unit file was
// still renamed into place at commit: a file no row points at, reported as
// written.
func requireUnitRow(res sql.Result, unitID string) error {
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("unit %s has no row in the Unit table; nothing was written", unitID)
	}
	return nil
}

// unitRowExists reports whether the Unit table already has a row for the unit.
func (w *Writer) unitRowExists(unitIDBlob []byte) bool {
	var n int
	if err := w.reader.db.QueryRow(`SELECT COUNT(*) FROM Unit WHERE UnitID = ?`, unitIDBlob).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// refuseExistingUnit is the up-front check of insertUnit: a UnitID that already
// has a row cannot be inserted, and is refused before anything is written, with
// a message that says so. writeNewUnitV2 is what holds when two writers pass
// this check together.
func (w *Writer) refuseExistingUnit(unitID string, unitIDBlob []byte) error {
	if w.unitRowExists(unitIDBlob) {
		return fmt.Errorf("unit %s already exists; nothing was written", unitID)
	}
	return nil
}

// writeNewUnitV2 inserts the row of a new MPR v2 unit and writes its file as one
// step: BEGIN; INSERT; write the file; COMMIT.
//
// The INSERT comes before the write because the primary key is what says whether
// the UnitID is free. A writer that loses the race fails here, with nothing
// written, so it can no longer overwrite (and then delete) the file of the unit
// that won. Once the INSERT has succeeded this transaction holds SQLite's write
// lock, so no other writer can claim the UnitID, or write the file at this path,
// until the COMMIT.
//
// A crash leaves what the old order left: before the COMMIT the row is rolled
// back and at worst the file is an orphan that no row points at (which an insert
// of the same UnitID replaces); there is never a row whose file was not written.
func (w *Writer) writeNewUnitV2(unitIDBlob, containerIDBlob []byte, containmentName, filePath string, contents []byte, hash string) error {
	tx, err := w.reader.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO Unit (UnitID, ContainerID, ContainmentName, TreeConflict, ContentsHash, ContentsConflicts)
		VALUES (?, ?, ?, 0, ?, '')
	`, unitIDBlob, containerIDBlob, containmentName, hash); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := os.WriteFile(filePath, contents, 0644); err != nil {
		// No row points at this path (the INSERT is ours and uncommitted), so
		// whatever was written is an orphan. Remove it while the lock is held.
		os.Remove(filePath)
		_ = tx.Rollback()
		return fmt.Errorf("failed to write unit file: %w", err)
	}
	if err := tx.Commit(); err != nil {
		os.Remove(filePath)
		return err
	}
	return nil
}
