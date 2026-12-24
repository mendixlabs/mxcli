// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"os"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/authentications"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3230: authentication documents (Authentication$Authentication,
// Mendix 11.18) are catalogued, and each constant one reads is an edge — so a
// constant used only by an authentication document has a reader, and
// `show references to` a constant names the document.

const authModuleID = model.ID("mod-auth")

func buildAuthenticationsForTest(t *testing.T) *Catalog {
	t.Helper()
	var units []*types.RawUnit
	for i, f := range []string{"AuthDoc.AuthExample1.11_18.bson", "AuthDoc.AuthExample2.11_18.bson"} {
		raw, err := os.ReadFile("../authentications/testdata/" + f)
		if err != nil {
			t.Fatal(err)
		}
		units = append(units, &types.RawUnit{
			ID: model.ID([]string{"auth-1", "auth-2"}[i]), ContainerID: authModuleID,
			Type: authentications.TypeName, Contents: raw,
		})
	}
	cat, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	tx, err := cat.CatalogDB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	b := &Builder{
		catalog: cat,
		reader: &mock.MockBackend{
			ListRawUnitsByTypeFunc: func(prefix string) ([]*types.RawUnit, error) {
				var out []*types.RawUnit
				for _, u := range units {
					if strings.HasPrefix(u.Type, prefix) {
						out = append(out, u)
					}
				}
				return out, nil
			},
		},
		snapshot: &Snapshot{ID: "snap-1"},
		hierarchy: &hierarchy{
			moduleIDs:       map[model.ID]bool{authModuleID: true},
			moduleNames:     map[model.ID]string{authModuleID: "AuthDoc"},
			containerParent: map[model.ID]model.ID{},
			folderNames:     map[model.ID]string{},
		},
		tx:       wrapTx(tx),
		fullMode: true,
	}
	if err := b.buildAuthentications(); err != nil {
		t.Fatalf("buildAuthentications: %v", err)
	}
	stmt, err := b.tx.Prepare(`
		INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ModuleName, ProjectId, SnapshotId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	projectID, snapshotID := b.snapshotMeta()
	b.extractAuthenticationRefs(stmt, projectID, snapshotID)
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestAuthenticationsAreCatalogued(t *testing.T) {
	cat := buildAuthenticationsForTest(t)

	res, err := cat.Query(`SELECT QualifiedName, AuthenticationType, Scopes FROM authentications ORDER BY QualifiedName`)
	if err != nil {
		t.Fatalf("authentications view: %v", err)
	}
	want := [][]string{
		{"AuthDoc.AuthExample1", "Basic", ""},
		{"AuthDoc.AuthExample2", "OAuthClientCredentials", "scope1 scope2"},
	}
	if res.Count != len(want) {
		t.Fatalf("authentications has %d rows, want %d", res.Count, len(want))
	}
	for i, w := range want {
		for j := range w {
			if got, _ := res.Rows[i][j].(string); got != w[j] {
				t.Errorf("row %d column %d = %q, want %q", i, j, got, w[j])
			}
		}
	}

	res, err = cat.Query(`SELECT ObjectType FROM objects WHERE QualifiedName = 'AuthDoc.AuthExample1'`)
	if err != nil || res.Count != 1 || res.Rows[0][0] != "AUTHENTICATION" {
		t.Errorf("objects row: %v, %+v", err, res)
	}
}

func TestAuthenticationReadsItsConstants(t *testing.T) {
	cat := buildAuthenticationsForTest(t)
	res, err := cat.Query(`SELECT SourceName, TargetName FROM refs
		WHERE SourceType = 'AUTHENTICATION' AND TargetType = 'CONSTANT' AND RefKind = 'read'
		ORDER BY SourceName, TargetName`)
	if err != nil {
		t.Fatal(err)
	}
	// Basic reads two, client credentials four.
	if res.Count != 6 {
		t.Fatalf("got %d read edges, want 6: %v", res.Count, res.Rows)
	}
	for _, r := range res.Rows {
		if target, _ := r[1].(string); !strings.Contains(target, ".") {
			t.Errorf("edge %v: target is not a qualified constant name", r)
		}
	}
}
