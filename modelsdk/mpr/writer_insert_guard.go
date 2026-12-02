// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"fmt"
	"os"
)

// unitRowExists reports whether the Unit table already has a row for the unit.
func (w *Writer) unitRowExists(unitIDBlob []byte) bool {
	var n int
	if err := w.reader.db.QueryRow(`SELECT COUNT(*) FROM Unit WHERE UnitID = ?`, unitIDBlob).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// refuseExistingUnit is the up-front check of insertUnit: a UnitID that already
// has a row cannot be inserted, and must be refused before anything is written,
// because the unit file of that row lives at the very path the insert would write.
func (w *Writer) refuseExistingUnit(unitID string, unitIDBlob []byte) error {
	if w.unitRowExists(unitIDBlob) {
		return fmt.Errorf("unit %s already exists; nothing was written", unitID)
	}
	return nil
}

// removeFileOfFailedInsert removes the file an insert wrote when its INSERT then
// failed, so that it does not stay behind as an orphan. It leaves the file alone
// when a row for the unit exists now: that row (another writer's, which got in
// between the check and the INSERT) points at this path.
func (w *Writer) removeFileOfFailedInsert(unitIDBlob []byte, filePath string) {
	if w.unitRowExists(unitIDBlob) {
		return
	}
	os.Remove(filePath)
}
