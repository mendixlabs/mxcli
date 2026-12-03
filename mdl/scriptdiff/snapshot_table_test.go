// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"bytes"
	"path/filepath"
	"testing"
)

// A snapshot taken from the Unit table knows every unit's type, name, place and
// ContentsHash without reading a unit file, and reads the bytes of a unit only
// when Compare finds it changed. What Compare reports has to be what it reports
// for a snapshot that read every unit.

const tableSetup = `mdl 1;
create microflow MyFirstModule.Repro_Doomed () returns Boolean
begin
  return true;
end;
create microflow MyFirstModule.Repro_Mover () returns Boolean
begin
  return true;
end;
`

// tableProject is a project after tableSetup, and a pristine copy of it that
// stands for the project the scratch copy was made from.
func tableProject(t *testing.T) (work, src string) {
	t.Helper()
	work = pedAppCopy(t)
	if out, err := execScript(t, work, "", parse(t, tableSetup), false); err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	srcDir := filepath.Join(t.TempDir(), "src")
	if err := copyProject(filepath.Dir(work), srcDir); err != nil {
		t.Fatal(err)
	}
	return work, filepath.Join(srcDir, filepath.Base(work))
}

// tableChange touches every kind of change: a unit added, one removed, one
// rewritten, one moved to a folder.
func tableChange(t *testing.T, work string) {
	t.Helper()
	page := describe(t, work, "page MyFirstModule.Home_Web")
	script := defaultSpellings +
		"drop microflow MyFirstModule.Repro_Doomed;\n" +
		"move microflow MyFirstModule.Repro_Mover to folder 'Elsewhere';\n"
	if out, err := execScript(t, work, "", parse(t, script), false); err != nil {
		t.Fatalf("change: %v\n%s", err, out)
	}
	repointed := bytes.Replace([]byte(page), []byte("Layout: Atlas_Core.Atlas_TopBar"), []byte("Layout: Atlas_Core.Atlas_Default"), 1)
	if out, err := execScript(t, work, "", parse(t, string(repointed)), false); err != nil {
		t.Fatalf("repoint: %v\n%s", err, out)
	}
}

func tableSnap(t *testing.T, table, bytesFrom string) *Snapshot {
	t.Helper()
	s, err := takeSnapshotTable(table, bytesFrom)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestTableSnapshotKnowsEveryUnitWithoutReadingAnyFile(t *testing.T) {
	work, _ := tableProject(t)
	eager := snap(t, work)
	lazy := tableSnap(t, work, work)
	if len(lazy.units) != len(eager.units) {
		t.Fatalf("table snapshot has %d units, eager %d", len(lazy.units), len(eager.units))
	}
	for id, e := range eager.units {
		l, ok := lazy.units[id]
		if !ok {
			t.Fatalf("unit %s missing from the table snapshot", id)
		}
		if l.Type != e.Type || l.Name != e.Name || l.Container != e.Container || l.Containment != e.Containment {
			t.Errorf("unit %s: table %+v, eager %+v", id, l, e)
		}
	}
	if len(lazy.files) != len(eager.files) {
		t.Errorf("table snapshot hashed %d files, eager %d", len(lazy.files), len(eager.files))
	}
	if lazy.loaded != 0 {
		t.Errorf("the table snapshot read %d unit files, want 0", lazy.loaded)
	}
}

func sameChanges(t *testing.T, label string, got, want []UnitChange) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d changes, want %d\n got: %v\nwant: %v", label, len(got), len(want), got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.ID != w.ID || g.Kind != w.Kind || g.Type != w.Type || g.Name != w.Name || g.Moved != w.Moved ||
			g.Rewritten != w.Rewritten || g.IDChurnOnly != w.IDChurnOnly {
			t.Errorf("%s: change %d is %+v, want %+v", label, i, g, w)
		}
		if !bytes.Equal(g.before, w.before) || !bytes.Equal(g.after, w.after) {
			t.Errorf("%s: change %d (%s %s) carries other bytes than the eager one", label, i, w.Kind, w.Name)
		}
	}
}

func TestTableSnapshotCompareIsTheEagerCompare(t *testing.T) {
	work, src := tableProject(t)
	eagerBefore := snap(t, work)
	tableBefore := tableSnap(t, work, src)
	tableChange(t, work)
	eagerAfter := snap(t, work)
	tableAfter := tableSnap(t, work, work)

	wantUnits, wantFiles := eagerBefore.Compare(eagerAfter)
	gotUnits, gotFiles := tableBefore.Compare(tableAfter)

	sawKind := map[string]bool{}
	for _, u := range wantUnits {
		k := string(u.Kind)
		if u.Kind == Modified && !u.Rewritten {
			k = "moved"
		}
		sawKind[k] = true
	}
	for _, k := range []string{"added", "removed", "modified", "moved"} {
		if !sawKind[k] {
			t.Fatalf("the control change has no %q unit, so this proves too little: %v", k, wantUnits)
		}
	}
	sameChanges(t, "table", gotUnits, wantUnits)
	if len(gotFiles) != len(wantFiles) {
		t.Errorf("files: %v, want %v", gotFiles, wantFiles)
	}

	total := len(eagerBefore.units)
	read := tableBefore.loaded + tableAfter.loaded
	if read > 3*len(wantUnits) {
		t.Errorf("the table snapshots read %d unit files for %d changed units (of %d); want only the changed ones", read, len(wantUnits), total)
	}
	if read >= total {
		t.Errorf("read %d unit files of %d: nothing was saved", read, total)
	}
}

// A unit whose row has no hash is compared by its bytes, as before.
func TestTableSnapshotWithoutHashesFallsBackToBytes(t *testing.T) {
	work, src := tableProject(t)
	eagerBefore := snap(t, work)
	tableBefore := tableSnap(t, work, src)
	tableChange(t, work)
	eagerAfter := snap(t, work)
	tableAfter := tableSnap(t, work, work)
	for _, s := range []*Snapshot{tableBefore, tableAfter} {
		for id, u := range s.units {
			u.Hash = ""
			s.units[id] = u
		}
	}
	wantUnits, _ := eagerBefore.Compare(eagerAfter)
	gotUnits, _ := tableBefore.Compare(tableAfter)
	sameChanges(t, "no hashes", gotUnits, wantUnits)
}
