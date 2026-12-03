// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// ako/mxcli#2771 (upstream mendixlabs/mxcli#2032): callers, callees, refs and
// impact looked a document up by qualified name only. Sales.Order_Revoke is a
// page and a microflow; ACT_Order_RevokeStart opens the page, the page's
// button calls ACT_Order_RevokeConfirm, which calls the microflow. `callers
// Sales.Order_Revoke --transitive` reported RevokeStart as a direct caller of
// the microflow. A reference names its source's and target's types; the walk
// follows them.

func sameNameRefsCtx(t *testing.T) *ExecContext {
	t.Helper()
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	if _, err := cat.CatalogDB().Exec(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ProjectId, SnapshotId) VALUES
		('MICROFLOW', '', 'Sales.ACT_Order_RevokeStart', 'PAGE', '', 'Sales.Order_Revoke', 'show_page', 'p', 's'),
		('PAGE', '', 'Sales.Order_Revoke', 'MICROFLOW', '', 'Sales.ACT_Order_RevokeConfirm', 'action', 'p', 's'),
		('MICROFLOW', '', 'Sales.ACT_Order_RevokeConfirm', 'MICROFLOW', '', 'Sales.Order_Revoke', 'call', 'p', 's'),
		('MICROFLOW', '', 'Sales.Order_Revoke', 'MICROFLOW', '', 'Sales.SUB_Log', 'call', 'p', 's')`); err != nil {
		t.Fatal(err)
	}
	ctx, _ := newMockCtx(t)
	ctx.Catalog = cat
	return ctx
}

func runShow(t *testing.T, ctx *ExecContext, fn func(*ExecContext, string, bool) error, transitive bool) string {
	t.Helper()
	if err := fn(ctx, "Sales.Order_Revoke", transitive); err != nil {
		t.Fatal(err)
	}
	return ctx.Output.(interface{ String() string }).String()
}

// block returns the lines of out from the heading containing marker up to
// the next heading.
func block(out, marker string) string {
	var b []string
	in := false
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "Callers of") {
			in = strings.Contains(l, marker)
			continue
		}
		if in {
			b = append(b, l)
		}
	}
	return strings.Join(b, "\n")
}

func TestShowCallers_PageAndMicroflowOfOneName_2771(t *testing.T) {
	out := runShow(t, sameNameRefsCtx(t), showCallers, false)
	mf := block(out, "MICROFLOW")
	if !strings.Contains(mf, "ACT_Order_RevokeConfirm") || strings.Contains(mf, "ACT_Order_RevokeStart") {
		t.Errorf("the microflow's direct callers are RevokeConfirm alone:\n%s", out)
	}
	if pg := block(out, "PAGE"); !strings.Contains(pg, "ACT_Order_RevokeStart") {
		t.Errorf("the page's callers are listed under it:\n%s", out)
	}
}

func TestShowCallers_TransitiveFollowsTypes_2771(t *testing.T) {
	out := runShow(t, sameNameRefsCtx(t), showCallers, true)
	mf := block(out, "MICROFLOW")
	// The microflow: RevokeConfirm (1), the page's button (2), the flow
	// opening the page (3) — never RevokeStart at depth 1.
	for _, l := range strings.Split(mf, "\n") {
		if strings.Contains(l, "ACT_Order_RevokeStart") && !strings.Contains(l, "| 3") {
			t.Errorf("RevokeStart reaches the microflow at depth 3, through the page: %q\n%s", l, out)
		}
	}
	if !strings.Contains(mf, "ACT_Order_RevokeStart") {
		t.Errorf("the chain through the page is lost:\n%s", out)
	}
}

func TestShowCallees_FollowsTypes_2771(t *testing.T) {
	out := runShow(t, sameNameRefsCtx(t), showCallees, true)
	// The microflow calls SUB_Log; the page calls nothing by `call`.
	if !strings.Contains(out, "SUB_Log") {
		t.Errorf("callees of the microflow lost SUB_Log:\n%s", out)
	}
}

func TestShowImpact_NameOfTwoDocumentKinds_2771(t *testing.T) {
	ctx := sameNameRefsCtx(t)
	if err := showImpact(ctx, "Sales.Order_Revoke"); err != nil {
		t.Fatal(err)
	}
	out := ctx.Output.(interface{ String() string }).String()
	if !strings.Contains(out, "TargetType") {
		t.Errorf("impact does not say which document each reference is to:\n%s", out)
	}
}
