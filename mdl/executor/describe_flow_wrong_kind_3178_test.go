// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3178 (mendixlabs/mxcli#2213): `describe microflow` on a
// nanoflow answered "microflow not found", and an agent concluded the flow
// did not exist. The refusal names the kind the document is.
func TestDescribeFlow_WrongKindNamesTheKind_3178(t *testing.T) {
	mod := mkModule("M")
	nf := &microflows.Nanoflow{BaseElement: model.BaseElement{ID: nextID("nf")}, ContainerID: mod.ID, Name: "NF_Parent"}
	mf := &microflows.Microflow{BaseElement: model.BaseElement{ID: nextID("mf")}, ContainerID: mod.ID, Name: "ACT_Go"}
	h := mkHierarchy(mod)
	withContainer(h, nf.ContainerID, mod.ID)
	withContainer(h, mf.ContainerID, mod.ID)
	mb := &mock.MockBackend{
		IsConnectedFunc:      func() bool { return true },
		ListModulesFunc:      func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListNanoflowsFunc:    func() ([]*microflows.Nanoflow, error) { return []*microflows.Nanoflow{nf}, nil },
		ListMicroflowsFunc:   func() ([]*microflows.Microflow, error) { return []*microflows.Microflow{mf}, nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) { return nil, nil },
	}
	for _, tc := range []struct {
		name, want string
		run        func(*ExecContext) error
	}{
		{"microflow on a nanoflow", "M.NF_Parent is a nanoflow; use describe nanoflow", func(ctx *ExecContext) error {
			return describeMicroflow(ctx, ast.QualifiedName{Module: "M", Name: "NF_Parent"})
		}},
		{"nanoflow on a microflow", "M.ACT_Go is a microflow; use describe microflow", func(ctx *ExecContext) error {
			return describeNanoflow(ctx, ast.QualifiedName{Module: "M", Name: "ACT_Go"})
		}},
		// Control: a name that is neither stays a plain not-found.
		{"neither", "microflow not found: M.NoSuch", func(ctx *ExecContext) error {
			return describeMicroflow(ctx, ast.QualifiedName{Module: "M", Name: "NoSuch"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
			err := tc.run(ctx)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		})
	}
}
