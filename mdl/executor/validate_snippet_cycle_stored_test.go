// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// storedSnippet is a snippet document as the project stores it: a
// Forms$SnippetCallWidget per call, holding the target by name in
// FormCall.Form, nested in a container so the walk has to descend.
func storedSnippet(t *testing.T, calls map[string]string) []byte {
	t.Helper()
	var widgets bson.A
	for name, target := range calls {
		widgets = append(widgets, bson.D{
			{Key: "$Type", Value: "Forms$SnippetCallWidget"},
			{Key: "Name", Value: name},
			{Key: "FormCall", Value: bson.D{
				{Key: "$Type", Value: "Forms$SnippetCall"},
				{Key: "Form", Value: target},
			}},
		})
	}
	doc := bson.D{
		{Key: "$Type", Value: "Forms$Snippet"},
		{Key: "Widgets", Value: bson.A{int32(2), bson.D{
			{Key: "$Type", Value: "Forms$DivContainer"},
			{Key: "Name", Value: "box"},
			{Key: "Widgets", Value: append(bson.A{int32(2)}, widgets...)},
		}}},
	}
	b, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// storedSnippets is a project holding the given snippets (name -> its calls).
// reads counts the documents the validator asked for.
func storedSnippets(t *testing.T, snippets map[string]map[string]string, reads *int) func() backend.FullBackend {
	t.Helper()
	b := &mock.MockBackend{
		GetRawUnitByNameFunc: func(objectType, qn string) (*types.RawUnitInfo, error) {
			*reads++
			if objectType != "snippet" {
				return nil, nil
			}
			for name, calls := range snippets {
				if strings.EqualFold(name, qn) {
					return &types.RawUnitInfo{QualifiedName: name, Contents: storedSnippet(t, calls)}, nil
				}
			}
			return nil, nil
		},
	}
	return func() backend.FullBackend { return b }
}

func storedCycleViolations(t *testing.T, src string, project func() backend.FullBackend) []string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateSnippetCycles(prog, project) {
		out = append(out, v.Location.DocumentName)
	}
	return out
}

// TestSnippetCycleClosedAgainstStoredSnippet is ako/mxcli#3242: MDL133 saw
// only the script's own snippets, so a call that closes a loop through a
// snippet already in the project passed check and exec, and mx check reported
// CE0534 on every snippet of the loop (measured on 11.18.0, ako/mxcli-sudoku).
func TestSnippetCycleClosedAgainstStoredSnippet(t *testing.T) {
	const closeLoop = "mdl 1;\nalter snippet Sudoku.SnipB { insert after t { snippetcall sa (snippet: Sudoku.SnipA) } };\n"
	reads := 0
	project := storedSnippets(t, map[string]map[string]string{
		"Sudoku.SnipA": {"sb": "Sudoku.SnipB"},
		"Sudoku.SnipB": {},
	}, &reads)
	got := storedCycleViolations(t, closeLoop, project)
	if strings.Join(got, ",") != "Sudoku.SnipA,Sudoku.SnipB" {
		t.Errorf("got %q, want both snippets of the loop, as mx check reports CE0534 on each", got)
	}

	// The loop through a snippet the script never names: B -> C (script),
	// stored C -> D -> B.
	reads = 0
	far := storedSnippets(t, map[string]map[string]string{
		"M.B": {}, "M.C": {"cd": "M.D"}, "M.D": {"db": "M.B"},
	}, &reads)
	got = storedCycleViolations(t, "mdl 1;\nalter snippet M.B { insert after t { snippetcall sc (snippet: M.C) } };\n", far)
	if strings.Join(got, ",") != "M.B,M.C,M.D" {
		t.Errorf("indirect stored loop: got %q, want M.B,M.C,M.D", got)
	}
}

// TestSnippetCycleStoredControls: what the project adds must not invent a
// cycle the script does not make, because MDL133 is an error and exec refuses.
func TestSnippetCycleStoredControls(t *testing.T) {
	cases := map[string]struct {
		src    string
		stored map[string]map[string]string
	}{
		// A chain into the project is fine.
		"chain": {"mdl 1;\nalter snippet M.A { insert after t { snippetcall sb (snippet: M.B) } };\n",
			map[string]map[string]string{"M.A": {}, "M.B": {"bc": "M.C"}, "M.C": {}}},
		// The script drops the stored call that would have closed the loop.
		"dropped": {"mdl 1;\nalter snippet M.B { drop sa; insert after t { snippetcall sc (snippet: M.C) } };\n",
			map[string]map[string]string{"M.B": {"sa": "M.A"}, "M.C": {"ca": "M.A"}, "M.A": {}}},
		// Replacing the snippet drops what it stored.
		"replaced": {"mdl 1;\ncreate or replace snippet M.B { snippetcall sc (snippet: M.C) };\n",
			map[string]map[string]string{"M.B": {}, "M.C": {"cd": "M.D"}, "M.D": {}}},
		// A loop that was already in the project is not this script's doing:
		// mx check already fails on it, and refusing an unrelated edit helps no one.
		"pre-existing": {"mdl 1;\nalter snippet M.A { insert after t { snippetcall sc (snippet: M.C) } };\n",
			map[string]map[string]string{"M.A": {"ab": "M.B"}, "M.B": {"ba": "M.A"}, "M.C": {}}},
	}
	for name, c := range cases {
		reads := 0
		if got := storedCycleViolations(t, c.src, storedSnippets(t, c.stored, &reads)); len(got) != 0 {
			t.Errorf("%s: unexpected MDL133 on %q", name, got)
		}
	}

	// A script with no snippet call never reads the project (#2984).
	reads := 0
	opened := false
	project := func() backend.FullBackend { opened = true; return nil }
	_ = storedCycleViolations(t, "mdl 1;\ncreate snippet M.S { dynamictext t (content: 'x') };\n", project)
	if opened || reads != 0 {
		t.Errorf("a script with no snippet call opened the project")
	}

	// No project: the script-only behaviour is unchanged.
	got := storedCycleViolations(t, "mdl 1;\ncreate snippet M.B { dynamictext t (content: 'b') };\n"+
		"create snippet M.A { snippetcall sb (snippet: M.B) };\n"+
		"alter snippet M.B { insert after t { snippetcall sa (snippet: M.A) } };\n",
		func() backend.FullBackend { return nil })
	if strings.Join(got, ",") != "M.A,M.B" {
		t.Errorf("script-only loop: got %q, want M.A,M.B", got)
	}
}
