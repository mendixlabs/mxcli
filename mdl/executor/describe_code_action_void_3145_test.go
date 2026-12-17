// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/javaactions"
)

// ako/mxcli#3145: an action that returns nothing was described with no
// `returns` clause, and a missing clause is Boolean on create (Studio Pro's
// default for a new action). Rewriting the action from its own DESCRIBE turned
// it into a Boolean action and rewrote its .java file.
func TestDescribeCodeAction_VoidReturn_3145(t *testing.T) {
	mod := mkModule("MyModule")
	h := mkHierarchy(mod)

	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ReadJavaActionByNameFunc: func(qn string) (*javaactions.JavaAction, error) {
			return &javaactions.JavaAction{
				BaseElement:             model.BaseElement{ID: nextID("ja")},
				ContainerID:             mod.ID,
				Name:                    "JA_Void",
				ActionDefaultReturnName: "ReturnValueName",
			}, nil
		},
		ReadJavaScriptActionByNameFunc: func(qn string) (*types.JavaScriptAction, error) {
			return &types.JavaScriptAction{
				BaseElement:             model.BaseElement{ID: nextID("jsa")},
				ContainerID:             mod.ID,
				Name:                    "JS_Void",
				ActionDefaultReturnName: "ReturnValueName",
			}, nil
		},
	}

	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	assertNoError(t, describeJavaAction(ctx, ast.QualifiedName{Module: "MyModule", Name: "JA_Void"}))
	if out := buf.String(); !strings.Contains(out, "returns Void as $ReturnValueName") {
		t.Fatalf("java action: want `returns Void as $ReturnValueName`, got:\n%s", out)
	}

	ctx, buf = newMockCtx(t, withBackend(mb), withHierarchy(h))
	assertNoError(t, describeJavaScriptAction(ctx, ast.QualifiedName{Module: "MyModule", Name: "JS_Void"}))
	if out := buf.String(); !strings.Contains(out, "returns Void as $ReturnValueName") {
		t.Fatalf("javascript action: want `returns Void as $ReturnValueName`, got:\n%s", out)
	}
}
