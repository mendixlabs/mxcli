// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"os"
	"path/filepath"
	"testing"
)

// ako/mxcli#2788 (upstream mendixlabs/mxcli#2036). insertUnit on MPR v2 wrote
// the unit file first and inserted the row second. When the UnitID already had a
// row, the INSERT failed on the primary key — after os.WriteFile had replaced the
// existing unit's file — and the "orphan" clean-up then removed that file. The
// existing row stayed and pointed at nothing: a project missing a document.
func TestInsertUnitOfAnExistingIDLeavesTheExistingUnitIntact(t *testing.T) {
	const unitID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	const containerID = "22222222-2222-2222-2222-222222222222"

	stored := recreatedDoc(t, "Existing", "33333333-3333-3333-3333-333333333333")
	other := recreatedDoc(t, "Intruder", "44444444-4444-4444-4444-444444444444")

	w, unitPath := newV2WriterForCommitTest(t, unitID, stored)
	seedTransactionTable(t, w, "tx")
	seedUnitRow(t, w, unitID, containerID, "Documents")

	if err := w.insertUnit(unitID, containerID, "Documents", "Rest$ConsumedRestService", other); err == nil {
		t.Fatal("inserting a UnitID that already has a row succeeded; want an error")
	}

	got, err := os.ReadFile(unitPath)
	if err != nil {
		t.Fatalf("the existing unit's file is gone after a failed insert of the same UnitID: %v "+
			"(row kept, file deleted — ako/mxcli#2788)", err)
	}
	if string(got) != string(stored) {
		t.Errorf("a failed insert overwrote the existing unit's file (%d bytes differ)", differingBytes(got, stored))
	}
	var n int
	if err := w.reader.db.QueryRow(`SELECT COUNT(*) FROM Unit WHERE UnitID = ?`, uuidToBlob(unitID)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("Unit rows for the ID = %d, want 1", n)
	}
	if left := leftoverTempFiles(t, filepath.Dir(unitPath)); len(left) > 0 {
		t.Errorf("a failed insert left temporary files behind: %v", left)
	}
}

// CONTROL: an insert of a fresh UnitID still writes its file and its row, and
// leaves no temporary file behind.
func TestInsertUnitOfAFreshIDStillLands(t *testing.T) {
	const existingID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	const freshID = "bbbbbbbb-bbbb-cccc-dddd-eeeeeeeeeeee"
	const containerID = "22222222-2222-2222-2222-222222222222"

	w, _ := newV2WriterForCommitTest(t, existingID, recreatedDoc(t, "Existing", "33333333-3333-3333-3333-333333333333"))
	seedTransactionTable(t, w, "tx")

	doc := recreatedDoc(t, "Fresh", "44444444-4444-4444-4444-444444444444")
	if err := w.insertUnit(freshID, containerID, "Documents", "Rest$ConsumedRestService", doc); err != nil {
		t.Fatalf("insert fresh unit: %v", err)
	}
	swapped := blobToUUIDSwapped(uuidToBlob(freshID))
	path := filepath.Join(w.reader.contentsDir, swapped[0:2], swapped[2:4], swapped+".mxunit")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("fresh unit file missing: %v", err)
	}
	if len(got) == 0 {
		t.Error("fresh unit file is empty")
	}
	var n int
	if err := w.reader.db.QueryRow(`SELECT COUNT(*) FROM Unit WHERE UnitID = ?`, uuidToBlob(freshID)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("Unit rows for the fresh ID = %d, want 1", n)
	}
	if left := leftoverTempFiles(t, filepath.Dir(path)); len(left) > 0 {
		t.Errorf("insert left temporary files behind: %v", left)
	}
}

func leftoverTempFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".mxunit" {
			out = append(out, e.Name())
		}
	}
	return out
}
