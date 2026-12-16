// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"os"
	"path/filepath"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stale unit files (ako/mxcli#1350).
//
// In MPR v2 a document is a row in the .mpr's Unit table and a file under
// mprcontents/. Revert the .mpr alone — `git checkout -- App.mpr`, a restored
// backup — and the files of documents created since stay on disk with no row:
// Studio Pro reads the table, so they are ignored, but they are untracked
// clutter, and `diag --check-units` reports them as stale. Re-creating such a
// document writes it under a new ID, so the project then holds two files for
// one document.
//
// An insert removes the stale file of the same document: same $Type and Name.
// A nameless unit — a module's domain model, settings or security — has
// nothing to match on but its type, so it goes only with its module: when the
// insert's container is a unit that replaced a stale one, and exactly one stale
// file of that type is left. Anything less certain stays for
// `diag --check-units --fix`, which asks no such question.

type staleUnitFile struct {
	path, typ, name string
}

// staleUnitFiles lists the unit files with no Unit row, once per writer.
func (w *Writer) staleUnitFiles() []staleUnitFile {
	if w.staleScanned {
		return w.stale
	}
	w.staleScanned = true
	rows, err := w.reader.db.Query(`SELECT UnitID FROM Unit`)
	if err != nil {
		return nil
	}
	known := map[string]bool{}
	for rows.Next() {
		var id []byte
		if rows.Scan(&id) == nil {
			known[strings.ToLower(blobToUUIDSwapped(id))] = true
		}
	}
	rows.Close()
	_ = filepath.WalkDir(w.reader.contentsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".mxunit") {
			return nil
		}
		if known[strings.ToLower(strings.TrimSuffix(d.Name(), ".mxunit"))] {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		typ, name := staleKeyOf(b)
		if typ != "" {
			w.stale = append(w.stale, staleUnitFile{path: p, typ: typ, name: name})
		}
		return nil
	})
	return w.stale
}

func staleKeyOf(contents []byte) (typ, name string) {
	raw := bson.Raw(contents)
	if v, err := raw.LookupErr("$Type"); err == nil {
		typ, _ = v.StringValueOK()
	}
	if v, err := raw.LookupErr("Name"); err == nil {
		name, _ = v.StringValueOK()
	}
	return typ, name
}

// removeStaleCopies removes the stale file of the document just inserted, if
// there is one. Best effort: a file that cannot be removed stays for diag.
func (w *Writer) removeStaleCopies(unitID, containerID string, contents []byte) {
	stale := w.staleUnitFiles()
	if len(stale) == 0 {
		return
	}
	typ, name := staleKeyOf(contents)
	if typ == "" {
		return
	}
	match := -1
	if name != "" {
		for i, f := range stale {
			if f.typ == typ && f.name == name {
				match = i
				break
			}
		}
	} else if w.replacedStale[containerID] {
		for i, f := range stale {
			if f.typ != typ || f.name != "" {
				continue
			}
			if match >= 0 {
				return // two candidates: not certain whose
			}
			match = i
		}
	}
	if match < 0 {
		return
	}
	f := stale[match]
	if journalFile(f.path) != nil || os.Remove(f.path) != nil {
		return
	}
	w.stale = append(stale[:match], stale[match+1:]...)
	if w.replacedStale == nil {
		w.replacedStale = map[string]bool{}
	}
	w.replacedStale[unitID] = true
}
