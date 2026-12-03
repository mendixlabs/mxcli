// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"fmt"
	"os"
	"testing"
)

// UnitStamps gives a caller the name and ContentsHash of every unit without
// opening a unit file: what a script diff needs to know which units a run
// changed. The hash is the unit's row's, which is the SHA-256 of its file.
func TestUnitStamps_NameAndHashOfEveryUnitWithoutOpeningFiles(t *testing.T) {
	const n = 60
	p := newV2Project(t)
	var ids []string
	for i := 0; i < n; i++ {
		ids = append(ids, p.add(t, i, "Microflows$Microflow"))
	}
	warm(t, p, ids)

	r := p.reader()
	stamps, err := r.UnitStamps()
	if err != nil {
		t.Fatal(err)
	}
	if len(stamps) != n {
		t.Fatalf("%d stamps, want %d", len(stamps), n)
	}
	if got := r.UnitFileReads(); got != 0 {
		t.Errorf("stamps from a warm index opened %d unit files, want 0", got)
	}
	for i, id := range ids {
		st, ok := stamps[blobToUUID(uuidToBlob(id))]
		if !ok {
			t.Fatalf("no stamp for %s", id)
		}
		if want := fmt.Sprintf("Unit%d", i); st.Name != want {
			t.Errorf("%s: name %q, want %q", id, st.Name, want)
		}
		file, err := os.ReadFile(p.unitPath(id))
		if err != nil {
			t.Fatal(err)
		}
		if want := contentsHash(file); st.ContentsHash != want {
			t.Errorf("%s: hash %q is not the SHA-256 of its file (%q)", id, st.ContentsHash, want)
		}
	}
}

// A project that is not MPR v2 keeps its units in the .mpr; it has no stamps, and
// the caller reads what it needs.
func TestUnitStamps_NoneWithoutAUnitFilePerUnit(t *testing.T) {
	r := &Reader{version: MPRVersionV1}
	stamps, err := r.UnitStamps()
	if err != nil {
		t.Fatal(err)
	}
	if stamps != nil {
		t.Errorf("got %d stamps for an MPR v1 reader, want none", len(stamps))
	}
}
