// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// ako/mxcli#3178 (mendixlabs/mxcli#2213): `callers` listed a nanoflow
// without saying it was one; an agent ran `describe microflow` on it, got
// "not found", and concluded the caller did not exist. Callers and callees
// name each row's document type, as refs does, also when the target's name
// is not shared with another document kind.
func TestShowCallersAndCallees_NameTheType_3178(t *testing.T) {
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	if _, err := cat.CatalogDB().Exec(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ProjectId, SnapshotId) VALUES
		('NANOFLOW', '', 'M.NF_Parent', 'NANOFLOW', '', 'M.NF_Child', 'call', 'p', 's'),
		('NANOFLOW', '', 'M.NF_Child', 'MICROFLOW', '', 'M.MF_Leaf', 'call', 'p', 's')`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		run        func(*ExecContext) error
		row, wantT string
	}{
		{"callers", func(ctx *ExecContext) error { return showCallers(ctx, "M.NF_Child", false) }, "M.NF_Parent", "NANOFLOW"},
		{"callers transitive", func(ctx *ExecContext) error { return showCallers(ctx, "M.NF_Child", true) }, "M.NF_Parent", "NANOFLOW"},
		{"callees", func(ctx *ExecContext) error { return showCallees(ctx, "M.NF_Child", false) }, "M.MF_Leaf", "MICROFLOW"},
		{"callees transitive", func(ctx *ExecContext) error { return showCallees(ctx, "M.NF_Parent", true) }, "M.MF_Leaf", "MICROFLOW"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := newMockCtx(t)
			ctx.Catalog = cat
			if err := tc.run(ctx); err != nil {
				t.Fatal(err)
			}
			out := ctx.Output.(interface{ String() string }).String()
			if !strings.Contains(out, "| Type") {
				t.Errorf("no Type column:\n%s", out)
			}
			for _, l := range strings.Split(out, "\n") {
				if strings.Contains(l, tc.row) && !strings.Contains(l, tc.wantT) {
					t.Errorf("row %q does not say it is a %s:\n%s", l, tc.wantT, out)
				}
			}
		})
	}
}
