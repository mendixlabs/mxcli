// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Optimistic unit writes (mendixlabs/mxcli#2015).
//
// The project write lock (.mxcli/write.lock) keeps two mxcli processes from
// writing at once. It does not stop a writer that does not take it (a second tool,
// a custom script, Studio Pro) from replacing a unit between the moment a script
// read it and the moment it writes it back, and the script's write then discards
// the other one without a word: measured on a copy of a small project, about a
// third of the writes two unlocked processes reported as done were gone from the
// unit afterwards.
//
// With Writer.SetOptimisticUnitWrites a rewrite of an MPR v2 unit is a
// compare-and-swap on the unit's ContentsHash: it succeeds only if the row still
// has the hash of the bytes the writer first read (reader_read_bases.go), and
// otherwise fails with a *UnitConflictError and writes nothing. Off by default;
// when off, none of this code runs and a write is exactly what it was.
//
// # Order of a write
//
//  1. BEGIN, then UPDATE Unit SET ContentsHash = <new> WHERE UnitID = ? AND
//     ContentsHash = <read>. SQLite takes the database's write lock for this
//     statement and keeps it to COMMIT, so another process doing the same waits
//     (busy_timeout) and then finds the hash changed. No rows changed: conflict.
//  2. Write the new bytes to a temp file of this writer's own and rename it over
//     the unit file (the old file stays reachable as a hard link until the end).
//  3. COMMIT.
//
// The rename comes before the commit, as in WriteTransaction.Commit, for the same
// reason: a failure at any step leaves nothing half-done that cannot be undone
// here (ROLLBACK, and the old file back if COMMIT itself fails). The alternative,
// claiming the row first in a statement of its own and renaming afterwards, closes
// the race just as well, but a process killed between the two leaves a row whose
// hash describes bytes that are not in the file: the write is neither done nor
// undone, and `mxcli fix hashes` can only settle it by discarding the write. Killed
// between the rename and the COMMIT, SQLite discards the uncommitted UPDATE and the
// project has the new bytes under the old hash: the whole write is on disk and only
// the index is stale, which `mxcli fix hashes` settles by keeping it. That is the
// same state the ordinary path (rename, then UPDATE) is left in by the same kill,
// over a shorter window. Either way the drift is reported by `exec` on its next run
// and by `mxcli fix hashes`, and the next optimistic write of that unit refuses
// rather than overwrite what it cannot account for.
//
// # What "read" means
//
// The base of the comparison is the hash of the bytes the reader FIRST returned
// for the unit since it last looked at the disk (reader_read_bases.go). It is not
// the latest read: a write reads the unit again to reconcile, and a base taken
// from that read would pass a change made between the script's read and its
// write. The price is that a write can be refused although it was built from
// bytes read later (a backend that reads the unit again itself, as the creation
// of an entity does): the check is conservative, a refused write is re-run and
// never lost. A write held by a deferred run keeps its base across the session's
// looks at the disk, since it is built on what was read before the hold.
//
// What it does not cover: MPR v1 (a unit write there is a single UPDATE and there
// is no recorded read to compare with; the option has no effect), the units a
// codec.Store writes through WriteTransaction, inserts, deletes and moves of
// units, and whether Studio Pro notices or honours a changed hash: not tested.

// OptimisticWritesEnv is the environment variable that turns optimistic unit
// writes on for the commands that connect through the model backend (exec, -c and
// the REPL): set it to 1. There is no command-line flag.
const OptimisticWritesEnv = "MXCLI_OPTIMISTIC_WRITES"

// OptimisticWritesRequested reports whether OptimisticWritesEnv asks for
// optimistic unit writes.
func OptimisticWritesRequested() bool { return os.Getenv(OptimisticWritesEnv) == "1" }

// UnitConflictError is a write refused because the unit was changed by another
// writer after this one read it. Nothing was written to the unit.
type UnitConflictError struct {
	UnitID string
	// Unit is "<$Type> <Name>" of the unit, when known.
	Unit string
	// ReadHash is the ContentsHash of the bytes this writer read; NowHash is the
	// one the Unit table has now ("" when the row is gone).
	ReadHash, NowHash string
}

func (e *UnitConflictError) Error() string {
	what := "unit " + e.UnitID
	if e.Unit != "" {
		what = fmt.Sprintf("unit %s (%s)", e.Unit, e.UnitID)
	}
	return what + " was changed by another writer since it was read; re-run the script. " +
		"If no other writer is active, the unit's stored hash may not match its file: " +
		"check with `mxcli fix hashes`"
}

// SetOptimisticUnitWrites makes every rewrite of an MPR v2 unit through this
// writer a compare-and-swap on its ContentsHash, failing with a
// *UnitConflictError when another writer has replaced the unit since this one
// read it. See the comment at the top of this file for what that covers.
//
// Call it before the first read. It has no effect on an MPR v1 project, and none
// for a unit whose bytes this writer never read (a write with nothing to compare
// is not refused). It does not replace the project write lock; it only makes a
// write that got past it, or never took it, fail loudly instead of discarding
// another writer's.
func (w *Writer) SetOptimisticUnitWrites(on bool) {
	w.optimisticUnits = on && w.reader.version == MPRVersionV2
	w.reader.trackReadBases(w.optimisticUnits)
}

// OptimisticUnitWritesActive reports whether unit writes through this writer are
// checked: the option is on and the project is one it applies to.
func (w *Writer) OptimisticUnitWritesActive() bool { return w.optimisticUnits }

// updateUnitOptimistic is the v2 branch of updateUnit with the option on.
func (w *Writer) updateUnitOptimistic(unitID string, unitIDBlob []byte, filePath string, contents []byte) error {
	r := w.reader
	key := blobToUUID(unitIDBlob)
	base, known := r.readBase(key)
	hash := contentsHashOf(contents)

	if err := journalFile(filePath); err != nil {
		return err
	}
	removeStaleTemps(filePath)

	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("begin write of unit %s: %w", unitID, err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()

	// The compare-and-swap. The statement is the first of the transaction and a
	// write, so SQLite holds the write lock before it looks at the row.
	if known {
		res, err := tx.Exec(`UPDATE Unit SET ContentsHash = ? WHERE UnitID = ? AND COALESCE(ContentsHash, '') = ?`,
			hash, unitIDBlob, base)
		if err != nil {
			return fmt.Errorf("update ContentsHash of unit %s: %w", unitID, err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			var now string
			if err := tx.QueryRow(`SELECT COALESCE(ContentsHash, '') FROM Unit WHERE UnitID = ?`, unitIDBlob).Scan(&now); err != nil &&
				!errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("check unit %s: %w", unitID, err)
			}
			return &UnitConflictError{UnitID: unitID, Unit: unitTypeAndName(contents), ReadHash: base, NowHash: now}
		}
	} else if _, err := tx.Exec(`UPDATE Unit SET ContentsHash = ? WHERE UnitID = ?`, hash, unitIDBlob); err != nil {
		return fmt.Errorf("update ContentsHash of unit %s: %w", unitID, err)
	}
	// Studio Pro reads this to see that something changed; in the same
	// transaction, so the two move together. Best effort, as updateTransactionID.
	_, _ = tx.Exec(`UPDATE _Transaction SET LastTransactionID = ?`, generateUUID())

	// A temp file of this writer's own: the shared <unit>.mxunit.tmp of the
	// ordinary path is where two processes writing the same unit would overwrite
	// each other's bytes before either renamed them.
	tmpPath := uniqueTempPath(filePath)
	if err := os.WriteFile(tmpPath, contents, 0644); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to write unit temp file: %w", err)
	}
	oldPath := keepOldFile(filePath)
	if err := renameReplacing(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		if oldPath != "" {
			_ = os.Remove(oldPath)
		}
		return fmt.Errorf("failed to rename unit file: %w", err)
	}

	done = true
	if err := tx.Commit(); err != nil {
		// The row still has the old hash; put the old bytes back with it.
		if oldPath != "" {
			if rerr := os.Rename(oldPath, filePath); rerr != nil {
				log.Printf("mpr.restore_failed: path=%s error=%s", filePath, rerr.Error())
				return fmt.Errorf("commit hash of unit %s: %w (its previous file could not be put back: %v; "+
					"run `mxcli fix hashes`)", unitID, err, rerr)
			}
			return fmt.Errorf("commit hash of unit %s: %w (the unit was left as it was)", unitID, err)
		}
		return fmt.Errorf("commit hash of unit %s: %w (the unit file was replaced; run `mxcli fix hashes`)", unitID, err)
	}
	if oldPath != "" {
		_ = os.Remove(oldPath)
	}
	r.noteUnitWritten(unitIDBlob, nil, "", contents, hash, false)
	r.setReadBase(key, hash)
	return nil
}

// renameReplacing is os.Rename that tries again for a moment. On Windows a rename
// over a file another process has open (a second mxcli reading the same unit)
// fails with "Access is denied" until that process closes it, which takes
// milliseconds; the write lock of SQLite is held meanwhile, so the wait is short
// and bounded.
func renameReplacing(from, to string) (err error) {
	for attempt := 0; attempt < renameAttempts; attempt++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(renameBackoff)
	}
	return err
}

const (
	renameAttempts = 20
	renameBackoff  = 5 * time.Millisecond
)

var tempSeq atomic.Uint64

// uniqueTempPath is a temp path for finalPath that no other writer uses: the
// process id and a counter keep two processes, and two writers in one, apart.
func uniqueTempPath(finalPath string) string {
	return fmt.Sprintf("%s.%d-%d.tmp", finalPath, os.Getpid(), tempSeq.Add(1))
}

// keepOldFile makes the file about to be replaced reachable under another name
// (a hard link: the rename that follows replaces the directory entry and leaves
// the old bytes in place), for a COMMIT that fails. "" when that is not possible,
// which only costs the undo.
func keepOldFile(finalPath string) string {
	p := fmt.Sprintf("%s.%d-%d.old", finalPath, os.Getpid(), tempSeq.Add(1))
	if err := os.Link(finalPath, p); err != nil {
		return ""
	}
	return p
}

// staleTempAge is how old a temp or kept-old file of a writer that died has to be
// before removeStaleTemps removes it. A live write holds one for milliseconds.
var staleTempAge = time.Hour

// removeStaleTemps removes the leftovers of writers that were killed mid-write
// from a unit's directory: `<unit>.mxunit.<pid>-<n>.tmp` and `.old` files older
// than staleTempAge. Nothing reads them (they do not end in .mxunit), so a
// failure to remove one is ignored.
func removeStaleTemps(finalPath string) {
	dir, base := filepath.Dir(finalPath), filepath.Base(finalPath)+"."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || len(name) <= len(base)+len(".tmp") || name[:len(base)] != base {
			continue
		}
		if ext := filepath.Ext(name); ext != ".tmp" && ext != ".old" {
			continue
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > staleTempAge {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}
