// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2733 (upstream mendixlabs/mxcli#2007). A handler whose body ends in
// an IF with one terminating branch used to be wired as a retry loop: the other
// branch looped back to a merge placed in front of the call, so the call ran
// again for as long as it kept failing. Nothing in the source asked for a loop;
// the syntax help says a handler that does not end in RETURN/RAISE ERROR
// rejoins at the statement after the failing activity, and a retry is written
// with `merge`/`join` (TestMergeJoin_BackwardReferenceBuildsRetryLoop). One
// statement after the `end if` already switched the loop off.
func TestErrorHandlerEndingInOneSidedIfRejoinsAfterTheActivity(t *testing.T) {
	for name, terminator := range map[string]ast.MicroflowStatement{
		"raise error":  &ast.RaiseErrorStmt{},
		"return false": &ast.ReturnStmt{Value: &ast.LiteralExpr{Kind: ast.LiteralBoolean, Value: false}},
	} {
		t.Run(name, func(t *testing.T) {
			fb := &flowBuilder{
				spacing:      HorizontalSpacing,
				measurer:     &layoutMeasurer{},
				declaredVars: map[string]string{"R": "String", "RetryCount": "Integer"},
			}
			oc := fb.buildFlowGraph([]ast.MicroflowStatement{
				&ast.DeclareStmt{
					Variable:     "RetryCount",
					Type:         ast.DataType{Kind: ast.TypeInteger},
					InitialValue: &ast.LiteralExpr{Kind: ast.LiteralInteger, Value: "0"},
				},
				&ast.CallMicroflowStmt{
					MicroflowName:  ast.QualifiedName{Module: "M", Name: "Fetch"},
					OutputVariable: "R",
					ErrorHandling: &ast.ErrorHandlingClause{
						Type: ast.ErrorHandlingCustomWithoutRollback,
						Body: []ast.MicroflowStatement{
							&ast.IfStmt{
								Condition: &ast.BinaryExpr{
									Operator: "<",
									Left:     &ast.VariableExpr{Name: "RetryCount"},
									Right:    &ast.LiteralExpr{Kind: ast.LiteralInteger, Value: "3"},
								},
								ThenBody: []ast.MicroflowStatement{
									&ast.MfSetStmt{
										Target: "RetryCount",
										Value:  &ast.LiteralExpr{Kind: ast.LiteralInteger, Value: "1"},
									},
								},
								ElseBody: []ast.MicroflowStatement{terminator},
							},
						},
					},
				},
				&ast.LogStmt{Level: ast.LogInfo, Message: &ast.LiteralExpr{Kind: ast.LiteralString, Value: "ok"}},
				&ast.ReturnStmt{Value: &ast.LiteralExpr{Kind: ast.LiteralBoolean, Value: true}},
			}, nil)

			var callID, setID, logID model.ID
			kind := map[model.ID]string{}
			for _, obj := range oc.Objects {
				switch o := obj.(type) {
				case *microflows.ActionActivity:
					switch o.Action.(type) {
					case *microflows.MicroflowCallAction:
						callID = o.ID
					case *microflows.ChangeVariableAction:
						setID = o.ID
					case *microflows.LogMessageAction:
						logID = o.ID
					}
				case *microflows.ExclusiveMerge:
					kind[o.ID] = "merge"
				}
			}
			if callID == "" || setID == "" || logID == "" {
				t.Fatalf("missing activity: call %q set %q log %q", callID, setID, logID)
			}
			next := map[model.ID][]model.ID{}
			for _, f := range oc.Flows {
				next[f.OriginID] = append(next[f.OriginID], f.DestinationID)
				if f.DestinationID == callID && kind[f.OriginID] == "merge" {
					t.Errorf("a merge feeds the call: the handler loops back and retries it")
				}
			}
			// The continuing branch reaches the statement after the call.
			seen := map[model.ID]bool{}
			var reaches func(model.ID) bool
			reaches = func(id model.ID) bool {
				if id == logID {
					return true
				}
				if seen[id] || id == callID {
					return false
				}
				seen[id] = true
				for _, n := range next[id] {
					if reaches(n) {
						return true
					}
				}
				return false
			}
			if !reaches(setID) {
				t.Errorf("the handler's continuing branch does not reach the statement after the call")
			}
		})
	}
}

// Non-retry error handlers (both branches return, neither branch raises,
// or no trailing IF) must still use the forward-merge path.
func TestNonRetryErrorHandlerUsesForwardMerge(t *testing.T) {
	fb := &flowBuilder{
		spacing:      HorizontalSpacing,
		measurer:     &layoutMeasurer{},
		declaredVars: map[string]string{"R": "String"},
	}

	oc := fb.buildFlowGraph([]ast.MicroflowStatement{
		&ast.CallMicroflowStmt{
			MicroflowName:  ast.QualifiedName{Module: "M", Name: "Fetch"},
			OutputVariable: "R",
			ErrorHandling: &ast.ErrorHandlingClause{
				Type: ast.ErrorHandlingCustomWithoutRollback,
				Body: []ast.MicroflowStatement{
					// Single log — no trailing IF, no retry shape.
					&ast.LogStmt{Level: ast.LogError, Message: &ast.LiteralExpr{Kind: ast.LiteralString, Value: "failed"}},
				},
			},
		},
		&ast.LogStmt{Level: ast.LogInfo, Message: &ast.LiteralExpr{Kind: ast.LiteralString, Value: "ok"}},
		&ast.ReturnStmt{},
	}, nil)

	// The call should have an inbound flow from the previous activity (the
	// StartEvent or a fb-generated start), NOT via a merge. If a merge were
	// incorrectly inserted, every such non-retry microflow would gain an
	// extra unnecessary node.
	var callID model.ID
	for _, obj := range oc.Objects {
		if a, ok := obj.(*microflows.ActionActivity); ok {
			if _, isCall := a.Action.(*microflows.MicroflowCallAction); isCall {
				callID = a.ID
			}
		}
	}
	if callID == "" {
		t.Fatal("no call activity")
	}
	for _, f := range oc.Flows {
		if f.DestinationID == callID && !f.IsErrorHandler {
			// Origin should be a non-merge (StartEvent or a plain activity).
			for _, obj := range oc.Objects {
				if obj.GetID() == f.OriginID {
					if _, isMerge := obj.(*microflows.ExclusiveMerge); isMerge {
						t.Errorf("non-retry handler unexpectedly inserted a merge before call")
					}
				}
			}
		}
	}
}

func shortID(id model.ID) string {
	s := string(id)
	if len(s) > 8 {
		return s[:8]
	}
	return s
}
