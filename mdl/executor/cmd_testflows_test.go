// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

type testflowCapture struct {
	created, updated *microflows.Testflow
	stored           []*microflows.Testflow
}

func testflowCtx(t *testing.T, stored ...*microflows.Testflow) (*ExecContext, *testflowCapture, *model.Module) {
	t.Helper()
	mod := mkModule("Shop")
	h := mkHierarchy(mod)
	got := &testflowCapture{stored: stored}
	mb := &mock.MockBackend{
		IsConnectedFunc:      func() bool { return true },
		ListModulesFunc:      func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) { return nil, nil },
		ListMicroflowsFunc:   func() ([]*microflows.Microflow, error) { return nil, nil },
		ListNanoflowsFunc:    func() ([]*microflows.Nanoflow, error) { return nil, nil },
		ListRulesFunc:        func() ([]*microflows.Rule, error) { return nil, nil },
		ListTestflowsFunc:    func() ([]*microflows.Testflow, error) { return got.stored, nil },
		CreateTestflowFunc:   func(tf *microflows.Testflow) error { got.created = tf; return nil },
		UpdateTestflowFunc:   func(tf *microflows.Testflow) error { got.updated = tf; return nil },
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	return ctx, got, mod
}

func execTestflowScript(t *testing.T, ctx *ExecContext, src string) error {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs, src)
	}
	return execCreateTestflow(ctx, prog.Statements[0].(*ast.CreateTestflowStmt))
}

func testflowAsserts(tf *microflows.Testflow) []*microflows.AssertAction {
	var out []*microflows.AssertAction
	if tf == nil || tf.ObjectCollection == nil {
		return nil
	}
	for _, obj := range tf.ObjectCollection.Objects {
		if aa, ok := obj.(*microflows.ActionActivity); ok {
			if a, ok := aa.Action.(*microflows.AssertAction); ok {
				out = append(out, a)
			}
		}
	}
	return out
}

func TestCreateTestflow_BuildsBodyWithAsserts(t *testing.T) {
	ctx, got, mod := testflowCtx(t)
	err := execTestflowScript(t, ctx, `create testflow Shop.TF_Total begin
  declare $Total Decimal = 10.5;
  assert $Total = 10.5 (FailureMessage: 'Expected 10.5, got {1}' with ({1} = toString($Total)));
end;`)
	if err != nil {
		t.Fatal(err)
	}
	tf := got.created
	if tf == nil || tf.Name != "TF_Total" || tf.ContainerID != mod.ID {
		t.Fatalf("created %+v", tf)
	}
	asserts := testflowAsserts(tf)
	if len(asserts) != 1 || asserts[0].Expression != "$Total = 10.5" {
		t.Fatalf("asserts %+v", asserts)
	}
	// Defaults are the writer's (API, WorksAsExpected): nothing is invented here.
	if tf.ExportLevel != "" || tf.ReturnVariableName != "" {
		t.Errorf("new testflow carried %q / %q, want the writer's defaults", tf.ExportLevel, tf.ReturnVariableName)
	}
}

// A rewrite carries what the script cannot spell, and refuses a plain create.
func TestCreateTestflow_RewriteCarriesStoredState(t *testing.T) {
	stored := &microflows.Testflow{BaseElement: model.BaseElement{ID: "tf-1"}, Name: "TF",
		ExportLevel: "Hidden", ReturnVariableName: "Custom", MarkAsUsed: true, ApplyEntityAccess: true, Documentation: "kept"}
	ctx, got, mod := testflowCtx(t, stored)
	stored.ContainerID = mod.ID
	if err := execTestflowScript(t, ctx, "create testflow Shop.TF begin assert true; end;"); err == nil ||
		!strings.Contains(err.Error(), "already exists") {
		t.Fatalf("plain create over an existing testflow: %v", err)
	}
	if err := execTestflowScript(t, ctx, "create or modify testflow Shop.TF begin assert false; end;"); err != nil {
		t.Fatal(err)
	}
	u := got.updated
	if u == nil || u.ID != "tf-1" {
		t.Fatalf("updated %+v", u)
	}
	if u.ExportLevel != "Hidden" || u.ReturnVariableName != "Custom" || !u.MarkAsUsed || !u.ApplyEntityAccess || u.Documentation != "kept" {
		t.Errorf("rewrite lost stored state: %+v", u)
	}
}

// TestCreateTestflow_AssertInLoopIsAllowed: a loop body is built by a nested
// builder, which must know it is still inside a testflow — without isTestflow
// inherited, the assert in the loop was refused as MDL-ASSERT01.
func TestCreateTestflow_AssertInLoopIsAllowed(t *testing.T) {
	ctx, got, _ := testflowCtx(t)
	src := `create testflow Shop.TF_Loop
begin
  declare $Count Integer = 0;
  while $Count < 3
  begin
    set $Count = $Count + 1;
    assert $Count > 0;
  end while;
  assert $Count = 3;
end;`
	if err := execTestflowScript(t, ctx, src); err != nil {
		t.Fatalf("an assert inside a testflow's loop was refused: %v", err)
	}
	if got.created == nil {
		t.Fatal("no testflow created")
	}
}
