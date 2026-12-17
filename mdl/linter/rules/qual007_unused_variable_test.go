// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/internal/testutil"
	mxbackend "github.com/mendixlabs/mxcli/mdl/backend/modelsdk"
	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// TestQUAL007MatchesStudioProCW0094 is the rule's ground truth. Studio Pro's own
// check, `mx check -w` (Mendix 11.14.0) on the committed testdata/testapp,
// reports CW0094 "Variable '…' is never used" for exactly these 14 variables:
// parameters (of microflows, rules and workflow event handlers alike), a loop's
// iterator, retrieve outputs and aggregate outputs. The rule must report the
// same set — a missing one is a read it saw that Studio Pro does not count, an
// extra one a read it missed.
func TestQUAL007MatchesStudioProCW0094(t *testing.T) {
	src := filepath.Join("..", "..", "..", "testdata", "testapp", "TestApp", "TestApp.mpr")
	if _, err := os.Stat(src); err != nil {
		testutil.SubmoduleMissing(t, "testdata/testapp", err)
	}
	be := mxbackend.New()
	if err := be.ConnectReadOnly(src); err != nil {
		t.Fatal(err)
	}
	defer be.Disconnect()
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	b := catalog.NewBuilder(cat, be)
	b.SetFullMode(true)
	if err := b.Build(nil); err != nil {
		t.Fatal(err)
	}
	ctx := linter.NewLintContext(cat, nil)

	var got []string
	for _, u := range unusedVariables(ctx, true) {
		got = append(got, u.Flow+"|"+u.Variable)
	}
	sort.Strings(got)
	want := []string{
		"Microflows.MicroflowReduce|CarList2",
		"Microflows.MicroflowReduce|CarList3",
		"Microflows.MicroflowReduce|CarList4",
		"MyFirstModule.RetrieveExamples|AccountListAll",
		"MyFirstModule.RetrieveExamples|AccountListFirst",
		"MyFirstModule.RetrieveExamples|AccountListOffset2Limit4",
		"MyFirstModule.ZzMxcliProbe_LoopSplit|User",
		"Rules.Rule2|pName",
		"Services.SaveOrder|Customer",
		"workflow.InvokeAgent|workfow1context",
		"workflow.UserTaskEventHandle|UserTask",
		"workflow.UserTaskEventHandle|workfow1context",
		"workflow.WorkflowEventHandle|WorkflowActivityRecord",
		"workflow.WorkflowEventHandle|WorkflowRecord",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("unused variables differ from Studio Pro's CW0094:\n got %d %q\nwant %d %q", len(got), got, len(want), want)
	}

	// Without parameters, only the variables the flow's objects define.
	var objs []string
	for _, u := range unusedVariables(ctx, false) {
		if u.IsParameter {
			t.Errorf("exclude_parameters still reports parameter %s|%s", u.Flow, u.Variable)
		}
		objs = append(objs, u.Variable)
	}
	if len(objs) != 8 {
		t.Errorf("without parameters: %d findings %q, want 8", len(objs), objs)
	}

	// The rule itself is off by default and reports through Check.
	r := NewUnusedVariableRule()
	if !r.OffByDefault() {
		t.Error("QUAL007 must be off by default")
	}
	if v := r.Check(ctx); len(v) != len(want) {
		t.Errorf("Check reported %d violations, want %d", len(v), len(want))
	} else if !strings.Contains(v[0].Message, "never used") || v[0].Location.DocumentName == "" {
		t.Errorf("violation: %+v", v[0])
	}
}
