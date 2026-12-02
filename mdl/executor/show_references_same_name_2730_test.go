// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// ako/mxcli#2730: `show references to Lib.Overview`, where Lib holds a
// microflow and a snippet of that name, listed the menu item calling the
// microflow beside the page placing the snippet with nothing to tell them
// apart, which reads as both using one document. When the name names more
// than one kind of document, each row says which one it refers to.
func TestShowReferences_NameOfTwoDocumentKinds_2730(t *testing.T) {
	run := func(seed string) string {
		cat, err := catalog.New()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cat.Close() })
		if _, err := cat.CatalogDB().Exec(seed); err != nil {
			t.Fatal(err)
		}
		ctx, _ := newMockCtx(t)
		ctx.Catalog = cat
		if err := showReferences(ctx, "Lib.Overview"); err != nil {
			t.Fatal(err)
		}
		return ctx.Output.(interface{ String() string }).String()
	}
	out := run(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ProjectId, SnapshotId) VALUES
		('NAVIGATION', '', 'Navigation.Responsive', 'MICROFLOW', '', 'Lib.Overview', 'menu_item', 'p', 's'),
		('PAGE', '', 'App.OverviewForm', 'SNIPPET', '', 'Lib.Overview', 'snippet_call', 'p', 's')`)
	for _, row := range []string{"menu_item", "snippet_call"} {
		var line string
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, row) {
				line = l
			}
		}
		want := map[string]string{"menu_item": "MICROFLOW", "snippet_call": "SNIPPET"}[row]
		if !strings.Contains(line, want) {
			t.Errorf("the %s row does not say it refers to the %s:\n%s", row, want, out)
		}
	}

	// Control: one kind of document, and the output is as it was.
	out = run(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ProjectId, SnapshotId) VALUES
		('NAVIGATION', '', 'Navigation.Responsive', 'MICROFLOW', '', 'Lib.Overview', 'menu_item', 'p', 's'),
		('PAGE', '', 'App.Button', 'MICROFLOW', '', 'Lib.Overview', 'action', 'p', 's')`)
	if strings.Contains(out, "TargetType") {
		t.Errorf("a name of one document kind gained a TargetType column:\n%s", out)
	}
}
