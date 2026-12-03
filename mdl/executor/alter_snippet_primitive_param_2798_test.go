// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// primitiveParamMutator is a stored snippet with one primitive parameter.
type primitiveParamMutator struct {
	*mock.MockPageMutator
	names []string
}

func (m primitiveParamMutator) PrimitiveParameterNames() []string { return m.names }

// ako/mxcli#2798 (upstream mendixlabs/mxcli#2047). `alter snippet … replace x
// with { dynamictext (… contentparams: ({1} = $Title)) }` on a snippet whose
// $Title is a String parameter (11.17+) wrote the new text's parameter unbound:
// describe printed `{1} = <unbound>` and mx check 11.17.0 reported CE0402 "No
// value specified." on it. CREATE knows the document's primitive parameters;
// the builder ALTER seeds from the stored document did not.
func TestAlterBuilderBindsAPrimitiveSnippetParameter(t *testing.T) {
	ctx, _ := newMockCtx(t)
	mut := primitiveParamMutator{
		MockPageMutator: &mock.MockPageMutator{
			ContainerTypeFunc: func() backend.ContainerKind { return backend.ContainerSnippet },
		},
		names: []string{"Title"},
	}
	pb := newAlterPageBuilder(ctx, "M", "", "", mut)

	param := &pages.ClientTemplateParameter{}
	pb.resolveTemplateAttributePathFull("$Title", param)
	if param.SourceVariable != "Title" || param.SourceVariableKind != "snippet" {
		t.Errorf("$Title bound as {SourceVariable %q, Kind %q, AttributeRef %q}, want the SnippetParameter slot naming Title",
			param.SourceVariable, param.SourceVariableKind, param.AttributeRef)
	}
}
