// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3160: `@excluded` on CREATE JAVASCRIPT ACTION was refused (MDL059),
// so a script could not exclude one, and DESCRIBE printed the stored exclusion
// as a comment that re-executing then dropped.

// jsActionWriteBackend captures what a create or a modify writes.
func jsActionWriteBackend(mod *model.Module, stored []*types.JavaScriptAction, captured **types.JavaScriptAction) *mock.MockBackend {
	return &mock.MockBackend{
		IsConnectedFunc:           func() bool { return true },
		ListModulesFunc:           func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListJavaScriptActionsFunc: func() ([]*types.JavaScriptAction, error) { return stored, nil },
		CreateJavaScriptActionFunc: func(jsa *types.JavaScriptAction) error {
			*captured = jsa
			return nil
		},
		UpdateJavaScriptActionFunc: func(jsa *types.JavaScriptAction) error {
			*captured = jsa
			return nil
		},
		WriteJavaScriptSourceFileFunc: func(string, string, string, []*types.JavaActionParameter, types.CodeActionReturnType) error {
			return nil
		},
	}
}

func TestCreateJavaScriptAction_ExcludedIsWritten(t *testing.T) {
	for _, tc := range []struct {
		name     string
		excluded bool
	}{
		{"@excluded writes Excluded", true},
		{"control: no annotation, not excluded", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mod := mkModule("WebMod")
			h := mkHierarchy(mod)
			var captured *types.JavaScriptAction
			ctx, _ := newMockCtx(t, withBackend(jsActionWriteBackend(mod, nil, &captured)), withHierarchy(h))
			assertNoError(t, execCreateJavaScriptAction(ctx, &ast.CreateJavaScriptActionStmt{
				Name:           ast.QualifiedName{Module: "WebMod", Name: "JS_Ping"},
				ReturnType:     ast.DataType{Kind: ast.TypeBoolean},
				JavaScriptCode: "return Promise.resolve(true);",
				Excluded:       tc.excluded,
			}))
			if captured == nil {
				t.Fatal("CreateJavaScriptAction was not called")
			}
			if captured.Excluded != tc.excluded {
				t.Errorf("Excluded = %v, want %v", captured.Excluded, tc.excluded)
			}
		})
	}
}

// An absent @excluded on CREATE OR MODIFY preserves the stored exclusion (#914,
// as for a microflow), and a present one excludes a live action.
func TestModifyJavaScriptAction_Excluded(t *testing.T) {
	for _, tc := range []struct {
		name           string
		storedExcluded bool
		stmtExcluded   bool
		want           bool
	}{
		{"@excluded excludes a live action", false, true, true},
		{"absent @excluded keeps a stored exclusion", true, false, true},
		{"control: live stays live", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mod := mkModule("WebMod")
			h := mkHierarchy(mod)
			stored := &types.JavaScriptAction{
				BaseElement: model.BaseElement{ID: nextID("jsa")},
				ContainerID: mod.ID,
				Name:        "JS_Ping",
				Excluded:    tc.storedExcluded,
			}
			withContainer(h, stored.ContainerID, mod.ID)
			var captured *types.JavaScriptAction
			ctx, _ := newMockCtx(t, withBackend(jsActionWriteBackend(mod, []*types.JavaScriptAction{stored}, &captured)), withHierarchy(h))
			assertNoError(t, execCreateJavaScriptAction(ctx, &ast.CreateJavaScriptActionStmt{
				Name:           ast.QualifiedName{Module: "WebMod", Name: "JS_Ping"},
				ReturnType:     ast.DataType{Kind: ast.TypeBoolean},
				JavaScriptCode: "return Promise.resolve(true);",
				CreateOrModify: true,
				Excluded:       tc.stmtExcluded,
			}))
			if captured == nil {
				t.Fatal("UpdateJavaScriptAction was not called")
			}
			if captured.Excluded != tc.want {
				t.Errorf("Excluded = %v, want %v", captured.Excluded, tc.want)
			}
		})
	}
}

// DESCRIBE prints an excluded action's exclusion as `@excluded` before the
// statement, so its output re-executes to the same state.
func TestDescribeJavaScriptAction_ExcludedRoundTrips(t *testing.T) {
	for _, excluded := range []bool{true, false} {
		mod := mkModule("WebMod")
		mb := &mock.MockBackend{
			IsConnectedFunc: func() bool { return true },
			ReadJavaScriptActionByNameFunc: func(string) (*types.JavaScriptAction, error) {
				return &types.JavaScriptAction{
					BaseElement: model.BaseElement{ID: nextID("jsa")},
					ContainerID: mod.ID,
					Name:        "JS_Ping",
					Platform:    "Web",
					Excluded:    excluded,
				}, nil
			},
		}
		ctx, buf := newMockCtx(t, withBackend(mb))
		assertNoError(t, describeJavaScriptAction(ctx, ast.QualifiedName{Module: "WebMod", Name: "JS_Ping"}))
		out := buf.String()
		hasAnn := strings.Contains(out, "@excluded\ncreate or modify javascript action")
		if hasAnn != excluded {
			t.Errorf("excluded=%v: @excluded before create = %v\n%s", excluded, hasAnn, out)
		}
		if strings.Contains(out, "-- EXCLUDED") {
			t.Errorf("excluded=%v: the exclusion is still a comment re-execution drops\n%s", excluded, out)
		}
	}
}
