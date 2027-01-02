// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#3175. One script wrote a page whose snippet call passes
// `L = $L`, and only AFTER it the `create or modify snippet` that adds $L.
// exec builds the call against the snippet as it is when the page statement
// runs — without $L — and dropped the argument silently; check read the
// snippet's signature as the whole script leaves it and passed. mx check:
// CE1571 "No argument has been selected for parameter 'L' and no default is
// available." at Snippet call 'scHead'.

// exec: an argument naming no parameter of the snippet is refused, not dropped.
func TestSnippetCall3175_ArgumentForAnUndeclaredParameterIsRefused(t *testing.T) {
	pb := newSnippetCallTestBuilder(t, "")
	sc := &pages.SnippetCallWidget{}
	err := pb.buildSnippetCallParams(sc, "S868.OrderActions", []ast.SnippetCallParam{
		{ParamName: "Order", Variable: "$Order"},
		{ParamName: "L", Variable: "$L"},
	})
	if err == nil {
		t.Fatalf("an argument for a parameter the snippet lacks was dropped silently: %+v", sc.ParameterMappings)
	}
	if !strings.Contains(err.Error(), "$L") || !strings.Contains(err.Error(), "before") {
		t.Errorf("message does not name $L and the ordering fix: %v", err)
	}
	// Control: the declared argument alone still maps.
	sc = &pages.SnippetCallWidget{}
	if err := pb.buildSnippetCallParams(sc, "S868.OrderActions",
		[]ast.SnippetCallParam{{ParamName: "Order", Variable: "$Order"}}); err != nil || len(sc.ParameterMappings) != 1 {
		t.Errorf("declared argument: err=%v mappings=%+v", err, sc.ParameterMappings)
	}
}

func snippetOrder3175Ctx(t *testing.T) *ExecContext {
	mod := mkModule("MyFirstModule")
	snp := mkSnippet(mod.ID, "SNIP_Head")
	snp.Parameters = []*pages.SnippetParameter{{BaseElement: model.BaseElement{ID: nextID("sp")}, Name: "A", EntityName: "MyFirstModule.Assignment"}}
	mb := &mock.MockBackend{
		IsConnectedFunc:  func() bool { return true },
		ListModulesFunc:  func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListFoldersFunc:  func() ([]*types.FolderInfo, error) { return nil, nil },
		ListSnippetsFunc: func() ([]*pages.Snippet, error) { return []*pages.Snippet{snp}, nil },
	}
	h := mkHierarchy(mod)
	withContainer(h, snp.ContainerID, mod.ID)
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	return ctx
}

const page3175 = `create or modify page MyFirstModule.Page_Head (Title: 'Head', Layout: Atlas_Core.PopupLayout, Params: ( $A: MyFirstModule.Assignment, $L: MyFirstModule.Log )) {
  snippetcall scHead (Snippet: MyFirstModule.SNIP_Head, Params: (A = $A, L = $L))
};
`
const snippet3175 = `create or modify snippet MyFirstModule.SNIP_Head (Params: ( $A: MyFirstModule.Assignment, $L: MyFirstModule.Log )) {
  dynamictext textA (Content: 'A')
};
`

// check follows the script in order, as exec does.
func TestSnippetCall3175_CheckFollowsScriptOrder(t *testing.T) {
	ctx := snippetOrder3175Ctx(t)
	got := validateSnippetCallArgumentOrder(ctx, parseMDL(t, "mdl 1;\n"+page3175+snippet3175))
	if len(got) != 1 || !strings.Contains(got[0].Error(), "$L") {
		t.Fatalf("got %v, want one error naming $L", got)
	}
	// Control: snippet first, then the page — what exec builds clean.
	if got := validateSnippetCallArgumentOrder(ctx, parseMDL(t, "mdl 1;\n"+snippet3175+page3175)); len(got) != 0 {
		t.Errorf("snippet-first order was reported: %v", got)
	}
}

// ako/mxcli#3393: the check decoded every snippet of the project on every
// exec, also for a script without a single snippet call — 13% of a one-
// microflow exec on a real app. With no snippet call there is nothing to judge.
func TestSnippetCall3393_NoSnippetCallListsNoSnippets(t *testing.T) {
	ctx := snippetOrder3175Ctx(t)
	mb := ctx.Backend.(*mock.MockBackend)
	calls := 0
	list := mb.ListSnippetsFunc
	mb.ListSnippetsFunc = func() ([]*pages.Snippet, error) { calls++; return list() }

	const mf = "create or modify microflow MyFirstModule.MF_X ()\nbegin\n  declare $x integer = 1;\nend;\n"
	if got := validateSnippetCallArgumentOrder(ctx, parseMDL(t, "mdl 1;\n"+mf)); len(got) != 0 {
		t.Fatalf("unexpected errors: %v", got)
	}
	if calls != 0 {
		t.Errorf("a script without a snippet call listed the snippets %d time(s)", calls)
	}
	// Control: a script that calls a snippet still lists them and is judged.
	if got := validateSnippetCallArgumentOrder(ctx, parseMDL(t, "mdl 1;\n"+page3175)); len(got) != 1 {
		t.Errorf("snippet call against the stored snippet: got %v, want one error naming $L", got)
	}
	if calls != 1 {
		t.Errorf("a script with a snippet call listed the snippets %d time(s), want 1", calls)
	}
}
