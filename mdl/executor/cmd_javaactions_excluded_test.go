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

// The Java action half of ako/mxcli#3160: Studio Pro can exclude a Java action,
// but `@excluded` on CREATE JAVA ACTION was refused (MDL059), and DESCRIBE
// printed the stored exclusion as a `-- EXCLUDED: true` comment that
// re-executing dropped. The JavaScript action half shipped in PR 3184.

// javaActionWriteBackend captures what a create or a modify writes.
func javaActionWriteBackend(mod *model.Module, stored []*types.JavaAction, captured **javaactions.JavaAction) *mock.MockBackend {
	return &mock.MockBackend{
		IsConnectedFunc:     func() bool { return true },
		ListModulesFunc:     func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListJavaActionsFunc: func() ([]*types.JavaAction, error) { return stored, nil },
		ReadJavaActionByNameFunc: func(string) (*javaactions.JavaAction, error) {
			if len(stored) == 0 {
				return nil, nil
			}
			return &javaactions.JavaAction{
				BaseElement: model.BaseElement{ID: stored[0].ID},
				ContainerID: stored[0].ContainerID,
				Name:        stored[0].Name,
				Excluded:    stored[0].Excluded,
			}, nil
		},
		CreateJavaActionFunc: func(ja *javaactions.JavaAction) error {
			*captured = ja
			return nil
		},
		UpdateJavaActionFunc: func(ja *javaactions.JavaAction) error {
			*captured = ja
			return nil
		},
		WriteJavaSourceFileFunc: func(string, string, string, []*javaactions.JavaActionParameter,
			javaactions.CodeActionReturnType, []string, *string, string) error {
			return nil
		},
	}
}

func TestCreateJavaAction_ExcludedIsWritten(t *testing.T) {
	for _, tc := range []struct {
		name     string
		excluded bool
	}{
		{"@excluded writes Excluded", true},
		{"control: no annotation, not excluded", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mod := mkModule("MyModule")
			h := mkHierarchy(mod)
			var captured *javaactions.JavaAction
			ctx, _ := newMockCtx(t, withBackend(javaActionWriteBackend(mod, nil, &captured)), withHierarchy(h))
			assertNoError(t, execCreateJavaAction(ctx, &ast.CreateJavaActionStmt{
				Name:       ast.QualifiedName{Module: "MyModule", Name: "JA_Ping"},
				ReturnType: ast.DataType{Kind: ast.TypeBoolean},
				JavaCode:   "return true;",
				Excluded:   tc.excluded,
			}))
			if captured == nil {
				t.Fatal("CreateJavaAction was not called")
			}
			if captured.Excluded != tc.excluded {
				t.Errorf("Excluded = %v, want %v", captured.Excluded, tc.excluded)
			}
		})
	}
}

// An absent @excluded on CREATE OR MODIFY preserves the stored exclusion (#914,
// as for a microflow), and a present one excludes a live action.
func TestModifyJavaAction_Excluded(t *testing.T) {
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
			mod := mkModule("MyModule")
			h := mkHierarchy(mod)
			stored := &types.JavaAction{
				BaseElement: model.BaseElement{ID: nextID("ja")},
				ContainerID: mod.ID,
				Name:        "JA_Ping",
				Excluded:    tc.storedExcluded,
			}
			withContainer(h, stored.ContainerID, mod.ID)
			var captured *javaactions.JavaAction
			ctx, _ := newMockCtx(t, withBackend(javaActionWriteBackend(mod, []*types.JavaAction{stored}, &captured)), withHierarchy(h))
			assertNoError(t, execCreateJavaAction(ctx, &ast.CreateJavaActionStmt{
				Name:           ast.QualifiedName{Module: "MyModule", Name: "JA_Ping"},
				ReturnType:     ast.DataType{Kind: ast.TypeBoolean},
				JavaCode:       "return true;",
				CreateOrModify: true,
				Excluded:       tc.stmtExcluded,
			}))
			if captured == nil {
				t.Fatal("UpdateJavaAction was not called")
			}
			if captured.Excluded != tc.want {
				t.Errorf("Excluded = %v, want %v", captured.Excluded, tc.want)
			}
		})
	}
}

// DESCRIBE prints an excluded action's exclusion as `@excluded` before the
// statement, so its output re-executes to the same state.
func TestDescribeJavaAction_ExcludedRoundTrips(t *testing.T) {
	for _, excluded := range []bool{true, false} {
		mod := mkModule("MyModule")
		mb := &mock.MockBackend{
			IsConnectedFunc: func() bool { return true },
			ReadJavaActionByNameFunc: func(string) (*javaactions.JavaAction, error) {
				return &javaactions.JavaAction{
					BaseElement: model.BaseElement{ID: nextID("ja")},
					ContainerID: mod.ID,
					Name:        "JA_Ping",
					Excluded:    excluded,
				}, nil
			},
		}
		ctx, buf := newMockCtx(t, withBackend(mb))
		assertNoError(t, describeJavaAction(ctx, ast.QualifiedName{Module: "MyModule", Name: "JA_Ping"}))
		out := buf.String()
		hasAnn := strings.Contains(out, "@excluded\ncreate or modify java action")
		if hasAnn != excluded {
			t.Errorf("excluded=%v: @excluded before create = %v\n%s", excluded, hasAnn, out)
		}
		if strings.Contains(out, "-- EXCLUDED") {
			t.Errorf("excluded=%v: the exclusion is still a comment re-execution drops\n%s", excluded, out)
		}
	}
}
