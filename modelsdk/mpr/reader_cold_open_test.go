// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"fmt"
	"os"
	"testing"
)

// A cold open (no type index yet) has to open every unit file to learn its type
// and name. The files are read by several goroutines; the list it builds must
// be the one a serial read builds: the Unit table's order, each unit's own type
// and name, a unit whose file cannot be read left out.

func coldProject(t *testing.T, n int) (*v2Project, []string, map[string]string) {
	t.Helper()
	p := newV2Project(t)
	types := []string{"Projects$ModuleImpl", "Microflows$Microflow", "Pages$Page", "DomainModels$DomainModel"}
	wantType := map[string]string{}
	var ids []string
	for i := 0; i < n; i++ {
		typ := types[i%len(types)]
		id := p.add(t, i, typ)
		ids = append(ids, id)
		wantType[id] = typ
	}
	return p, ids, wantType
}

// tableOrder is the order buildUnitCache reads the Unit table in.
func tableOrder(t *testing.T, p *v2Project) []string {
	t.Helper()
	rows, err := p.db.Query(`SELECT UnitID, ContainerID, ContainmentName, COALESCE(ContentsHash, '') FROM Unit`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b, container []byte
		var containment, hash string
		if err := rows.Scan(&b, &container, &containment, &hash); err != nil {
			t.Fatal(err)
		}
		out = append(out, blobToUUID(b))
	}
	return out
}

func TestBuildUnitCache_ColdOpenListIsTheTablesOwnOrder(t *testing.T) {
	const n = 300
	p, ids, wantType := coldProject(t, n)
	r := p.reader()
	if err := r.buildUnitCache(); err != nil {
		t.Fatal(err)
	}
	order := tableOrder(t, p)
	if len(r.unitCache) != n || len(order) != n {
		t.Fatalf("list has %d units, table has %d, want %d", len(r.unitCache), len(order), n)
	}
	index := map[string]int{}
	for i, id := range ids {
		index[blobToUUID(uuidToBlob(id))] = i
	}
	for i, cu := range r.unitCache {
		if cu.ID != order[i] {
			t.Fatalf("position %d is %s, the table has %s there", i, cu.ID, order[i])
		}
		k := index[cu.ID]
		if cu.Type != wantType[ids[k]] {
			t.Errorf("unit %s: type %q, want %q", cu.ID, cu.Type, wantType[ids[k]])
		}
		if want := fmt.Sprintf("Unit%d", k); cu.Name != want {
			t.Errorf("unit %s: name %q, want %q", cu.ID, cu.Name, want)
		}
	}
	if got := r.UnitFileReads(); got != n {
		t.Errorf("a cold build read %d unit files, want %d (one each)", got, n)
	}
}

func TestBuildUnitCache_ColdOpenSkipsAnUnreadableUnitAndKeepsTheRest(t *testing.T) {
	const n = 120
	p, ids, _ := coldProject(t, n)
	gone := ids[37]
	if err := os.Remove(p.unitPath(gone)); err != nil {
		t.Fatal(err)
	}
	r := p.reader()
	if err := r.buildUnitCache(); err != nil {
		t.Fatal(err)
	}
	goneID := blobToUUID(uuidToBlob(gone))
	var want []string
	for _, id := range tableOrder(t, p) {
		if id != goneID {
			want = append(want, id)
		}
	}
	if len(r.unitCache) != len(want) {
		t.Fatalf("list has %d units, want %d", len(r.unitCache), len(want))
	}
	for i, cu := range r.unitCache {
		if cu.ID != want[i] {
			t.Fatalf("position %d is %s, want %s", i, cu.ID, want[i])
		}
	}
	if got := r.UnitFileReads(); got != n-1 {
		t.Errorf("read %d unit files, want %d", got, n-1)
	}
}

// What the cold build learnt is what the next process starts from: it opens no
// unit file at all.
func TestBuildUnitCache_ColdOpenTeachesTheIndexForTheNextProcess(t *testing.T) {
	const n = 80
	p, _, _ := coldProject(t, n)
	first := p.reader()
	if err := first.buildUnitCache(); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second := p.reader()
	if err := second.buildUnitCache(); err != nil {
		t.Fatal(err)
	}
	if got := second.UnitFileReads(); got != 0 {
		t.Errorf("the second process opened %d unit files, want 0", got)
	}
	if len(second.unitCache) != n {
		t.Errorf("second list has %d units, want %d", len(second.unitCache), n)
	}
	for i := range first.unitCache {
		if first.unitCache[i] != second.unitCache[i] {
			t.Fatalf("position %d differs between a cold and a warm build: %+v vs %+v", i, first.unitCache[i], second.unitCache[i])
		}
	}
}
