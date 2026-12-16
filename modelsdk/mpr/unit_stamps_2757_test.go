// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"testing"
)

// ako/mxcli#2757: UnitStamps describes every unit from the Unit table and the
// unit index, without opening a unit file once the index is warm, and what it
// says is what the unit's bytes say.
func TestUnitStampsDescribeTheBytesWithoutReadingThem_2757(t *testing.T) {
	warm, dir := openPedAppReader(t)
	if _, err := warm.UnitStamps(); err != nil { // builds and persists the index
		t.Fatal(err)
	}

	r, err := Open(dir + "/PedApp.mpr")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	stamps, err := r.UnitStamps()
	if err != nil {
		t.Fatal(err)
	}
	if n := unitReads(r); n != 0 {
		t.Errorf("UnitStamps read %d unit files with a warm index; want 0", n)
	}
	units, err := r.ListUnits()
	if err != nil {
		t.Fatal(err)
	}
	if len(stamps) != len(units) {
		t.Fatalf("%d stamps for %d units", len(stamps), len(units))
	}
	hashed := 0
	for _, s := range stamps {
		b, err := r.GetRawUnitBytes(s.ID)
		if err != nil {
			t.Fatal(err)
		}
		e := unitIndexEntryOf(b)
		if s.Type != e.Type || s.Name != e.Name {
			t.Errorf("unit %s: stamp says %s %q, bytes say %s %q", s.ID, s.Type, s.Name, e.Type, e.Name)
		}
		if s.Hash != "" {
			hashed++
			if s.Hash != contentsHash(b) {
				t.Errorf("unit %s: stamp hash %s does not describe its bytes", s.ID, s.Hash)
			}
		}
	}
	if hashed == 0 {
		t.Error("no stamp carries a row hash")
	}
}
