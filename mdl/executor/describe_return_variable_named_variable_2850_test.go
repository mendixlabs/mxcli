// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2850 (mendixlabs/mxcli#2054): describe left out `as $Variable` —
// it treated the name "Variable" as a default not worth printing — but exec
// writes ReturnVariableName "" when `as` is absent, so re-executing the output
// cleared the stored name. Every describe path prints it: describe and the
// source-mapped variant behind diff-local, for microflows and nanoflows.
func TestDescribe_ReturnVariableNamedVariable_2850(t *testing.T) {
	mod := mkModule("MyModule")
	mf := mkMicroflow(mod.ID, "MF_Get")
	mf.ReturnType = &microflows.StringType{}
	mf.ReturnVariableName = "Variable"
	nf := mkNanoflow(mod.ID, "NF_Get")
	nf.ReturnType = &microflows.StringType{}
	nf.ReturnVariableName = "Variable"

	h := mkHierarchy(mod)
	withContainer(h, mf.ContainerID, mod.ID)
	withContainer(h, nf.ContainerID, mod.ID)
	mb := &mock.MockBackend{
		IsConnectedFunc:      func() bool { return true },
		ListMicroflowsFunc:   func() ([]*microflows.Microflow, error) { return []*microflows.Microflow{mf}, nil },
		ListNanoflowsFunc:    func() ([]*microflows.Nanoflow, error) { return []*microflows.Nanoflow{nf}, nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) { return nil, nil },
		ListModulesFunc:      func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
	}
	const want = "returns String as $Variable"

	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	mfName := ast.QualifiedName{Module: "MyModule", Name: "MF_Get"}
	assertNoError(t, describeMicroflow(ctx, mfName))
	assertContainsStr(t, buf.String(), want)
	out, _, err := describeMicroflowToString(ctx, mfName)
	assertNoError(t, err)
	assertContainsStr(t, out, want)

	ctx, buf = newMockCtx(t, withBackend(mb), withHierarchy(h))
	nfName := ast.QualifiedName{Module: "MyModule", Name: "NF_Get"}
	assertNoError(t, describeNanoflow(ctx, nfName))
	assertContainsStr(t, buf.String(), want)
	out, _, err = describeNanoflowToString(ctx, nfName)
	assertNoError(t, err)
	assertContainsStr(t, out, want)
}
