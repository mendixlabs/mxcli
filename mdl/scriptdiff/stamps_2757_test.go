// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"bytes"
	"fmt"
	"testing"
)

// ako/mxcli#2757: diff read every unit of the project twice, before and after
// exec, to find the few a script wrote. The Unit table's ContentsHash tells
// which units did; the snapshots read only those, and must report exactly what
// comparing every unit's bytes reports.
const stampScript = `mdl 1;
create persistent entity MyFirstModule.Stamp2757 (Name: String(50));
move microflow Administration.NewAccount to folder 'Elsewhere2757';
drop microflow FeedbackModule.ConvertUUIDToURL;
`

func TestStampsCompareAsBytesDo_2757(t *testing.T) {
	src := pedAppCopy(t)
	sc, err := NewScratch(src)
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Close()

	eagerBefore := snap(t, sc.Mpr)
	stampBefore, err := takeStamps(sc.Mpr, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sc.Apply(parse(t, stampScript), Options{NewBackend: fileEngine}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	eagerAfter := snap(t, sc.Mpr)
	stampAfter, err := takeStamps(sc.Mpr, sc.Mpr)
	if err != nil {
		t.Fatal(err)
	}

	wantU, wantF := eagerBefore.Compare(eagerAfter)
	gotU, gotF, err := stampBefore.compare(stampAfter)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, u := range wantU {
		k := string(u.Kind)
		if u.Kind == Modified && !u.Rewritten {
			k = "moved"
		}
		kinds[k] = true
	}
	for _, k := range []string{"added", "modified", "removed", "moved"} {
		if !kinds[k] {
			t.Fatalf("the script was meant to produce a %s unit; byte comparison found %v", k, changeLines(wantU))
		}
	}
	sameChanges(t, "stamps", wantU, gotU)
	if fmt.Sprint(wantF) != fmt.Sprint(gotF) {
		t.Errorf("file changes = %v, want %v", gotF, wantF)
	}
	if reads, most := stampBefore.reads+stampAfter.reads, 2*len(wantU); reads > most {
		t.Errorf("stamps read %d units for %d changes; want at most %d", reads, len(wantU), most)
	}
	t.Logf("%d units, %d changes, %d unit reads", len(stampAfter.units), len(wantU), stampBefore.reads+stampAfter.reads)

	// Control: with no row hash every unit is compared by its bytes, and the
	// answer is the same.
	for _, s := range []*Snapshot{stampBefore, stampAfter} {
		for id, u := range s.units {
			u.Hash = ""
			if !u.loaded {
				if err := s.loadUnits([]string{id}); err != nil {
					t.Fatal(err)
				}
				u = s.units[id]
			}
			s.units[id] = u
		}
	}
	gotU, _, err = stampBefore.compare(stampAfter)
	if err != nil {
		t.Fatal(err)
	}
	sameChanges(t, "no hashes", wantU, gotU)
}

func changeLines(us []UnitChange) []string {
	var out []string
	for _, u := range us {
		out = append(out, fmt.Sprintf("%s %s %s %s moved=%q rewritten=%v churn=%v", u.Kind, u.ID, u.Type, u.Name, u.Moved, u.Rewritten, u.IDChurnOnly))
	}
	return out
}

func sameChanges(t *testing.T, label string, want, got []UnitChange) {
	t.Helper()
	if fmt.Sprint(changeLines(want)) != fmt.Sprint(changeLines(got)) {
		t.Errorf("%s: changes\n got %v\nwant %v", label, changeLines(got), changeLines(want))
		return
	}
	for i := range want {
		if !bytes.Equal(want[i].before, got[i].before) || !bytes.Equal(want[i].after, got[i].after) {
			t.Errorf("%s: %s %s: bytes differ from byte comparison's", label, want[i].Kind, want[i].Name)
		}
	}
}
