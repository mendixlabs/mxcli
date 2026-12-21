// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3222: from Mendix 11.18 an app module holds only API elements.
// Measured with mx convert 11.18.0 on an 11.17 project: every element of an
// app module (module settings ExportLevel "Source") became API, Hidden ones
// included; an add-on module ("Protected") kept Hidden and API as they were.
// ako/TestApp, saved by Studio Pro 11.18, has 1,293 elements in 28 app
// modules and not one Hidden. So the writer stores API for every element of
// an app module on 11.18+, whatever the encoder wrote.

const (
	elModuleID   = "a0000000-0000-0000-0000-000000000001"
	elSettingsID = "a0000000-0000-0000-0000-000000000002"
	elDocID      = "a0000000-0000-0000-0000-000000000003"
	elNewDocID   = "a0000000-0000-0000-0000-000000000004"
	elProjectID  = "a0000000-0000-0000-0000-0000000000ff"
)

type elProject struct {
	w           *Writer
	contentsDir string
}

func (p *elProject) path(id string) string {
	s := blobToUUIDSwapped(uuidToBlob(id))
	return filepath.Join(p.contentsDir, s[0:2], s[2:4], s+".mxunit")
}

func (p *elProject) exportLevels(t *testing.T, id string) []string {
	t.Helper()
	b, err := os.ReadFile(p.path(id))
	if err != nil {
		t.Fatal(err)
	}
	var d bson.D
	if err := bson.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case bson.D:
			for _, e := range x {
				if e.Key == "ExportLevel" {
					out = append(out, e.Value.(string))
				}
				walk(e.Value)
			}
		case bson.A:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(d)
	return out
}

func elDoc(t *testing.T, d bson.D) []byte {
	t.Helper()
	b, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func elID(id string) bson.Binary { return bson.Binary{Subtype: 0, Data: uuidToBlob(id)} }

// constantDoc is a document with an element-level export level of its own.
func constantDoc(t *testing.T, id, level string) []byte {
	return elDoc(t, bson.D{
		{Key: "$ID", Value: elID(id)},
		{Key: "$Type", Value: "Constants$Constant"},
		{Key: "ExportLevel", Value: level},
		{Key: "Name", Value: "C"},
	})
}

// newElProject is a module (with the given module-settings export level), its
// settings unit, and one stored constant whose level is Hidden.
func newElProject(t *testing.T, moduleLevel string, major, minor int) *elProject {
	t.Helper()
	root := t.TempDir()
	dbPath := filepath.Join(root, "app.mpr")
	p := &elProject{contentsDir: filepath.Join(root, "mprcontents")}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE Unit (UnitID BLOB PRIMARY KEY NOT NULL, ContainerID BLOB,
		ContainmentName TEXT, TreeConflict LONG, ContentsHash TEXT, ContentsConflicts TEXT)`); err != nil {
		t.Fatal(err)
	}
	put := func(id, container, containment string, doc []byte) {
		if err := os.MkdirAll(filepath.Dir(p.path(id)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.path(id), doc, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO Unit (UnitID, ContainerID, ContainmentName, ContentsHash) VALUES (?, ?, ?, ?)`,
			uuidToBlob(id), uuidToBlob(container), containment, hashOf(doc)); err != nil {
			t.Fatal(err)
		}
	}
	put(elModuleID, elProjectID, "Modules", elDoc(t, bson.D{
		{Key: "$ID", Value: elID(elModuleID)}, {Key: "$Type", Value: "Projects$ModuleImpl"}, {Key: "Name", Value: "M"},
	}))
	put(elSettingsID, elModuleID, "ModuleSettings", elDoc(t, bson.D{
		{Key: "$ID", Value: elID(elSettingsID)}, {Key: "$Type", Value: "Projects$ModuleSettings"},
		{Key: "ExportLevel", Value: moduleLevel}, {Key: "ProtectedModuleType", Value: "AddOn"},
	}))
	put(elDocID, elModuleID, "Documents", constantDoc(t, elDocID, "Hidden"))

	r := &Reader{path: dbPath, db: db, version: MPRVersionV2, contentsDir: p.contentsDir}
	t.Cleanup(func() { _ = r.Close() })
	r.projectVersion = pv(major, minor, 0)
	p.w = NewWriterWithReader(r)
	return p
}

func TestAppModuleElementsAreStoredAPIFrom1118(t *testing.T) {
	for _, tc := range []struct {
		name         string
		moduleLevel  string
		major, minor int
		want         string
	}{
		{"app module on 11.18", "Source", 11, 18, "API"},
		{"app module on 12.0", "Source", 12, 0, "API"},
		// The controls: an add-on keeps what was written, and so does
		// every module before 11.18.
		{"add-on module on 11.18", "Protected", 11, 18, "Hidden"},
		{"app module on 11.17", "Source", 11, 17, "Hidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newElProject(t, tc.moduleLevel, tc.major, tc.minor)

			// A rewrite of a stored document.
			if err := p.w.UpdateRawUnit(elDocID, constantDoc(t, elDocID, "Hidden")); err != nil {
				t.Fatal(err)
			}
			if got := p.exportLevels(t, elDocID); len(got) != 1 || got[0] != tc.want {
				t.Errorf("rewritten document: export levels %v, want [%s]", got, tc.want)
			}

			// A new document inserted into the module.
			if err := p.w.InsertUnit(elNewDocID, elModuleID, "Documents", "Constants$Constant", constantDoc(t, elNewDocID, "Hidden")); err != nil {
				t.Fatal(err)
			}
			if got := p.exportLevels(t, elNewDocID); len(got) != 1 || got[0] != tc.want {
				t.Errorf("new document: export levels %v, want [%s]", got, tc.want)
			}

			// The module's own export level is the module type, never an
			// element's: it must not be touched.
			if got := p.exportLevels(t, elSettingsID); len(got) != 1 || got[0] != tc.moduleLevel {
				t.Errorf("module settings: export level %v, want [%s]", got, tc.moduleLevel)
			}
		})
	}
}

// The transactional write (codec.Store's path) resolves the module through the
// transaction's own connection. The reader's pool has ONE connection
// (OpenWithOptions); a lookup through it while the transaction holds that
// connection would wait forever, so the pool is limited here as it is there.
func TestAppModuleExportLevelsInsideAWriteTransaction(t *testing.T) {
	p := newElProject(t, "Source", 11, 18)
	p.w.reader.db.SetMaxOpenConns(1)

	done := make(chan error, 1)
	go func() {
		wt, err := p.w.BeginWriteTransaction()
		if err != nil {
			done <- err
			return
		}
		if err := wt.WriteUnit(elDocID, constantDoc(t, elDocID, "Hidden")); err != nil {
			_ = wt.Rollback()
			done <- err
			return
		}
		done <- wt.Commit()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the transactional write hung: the module lookup read through the reader's single connection, which the transaction holds")
	}
	if got := p.exportLevels(t, elDocID); len(got) != 1 || got[0] != "API" {
		t.Errorf("export levels %v, want [API]", got)
	}
}
