// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"database/sql"
	"fmt"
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
