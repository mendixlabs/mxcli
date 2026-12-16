// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2985 (upstream mendixlabs/mxcli#2090): output corrections to the
// ELK and module-overview descriptions.

// An annotation's text, a merge, and an author's caption on an activity or a
// decision were not the nodes' labels: an annotation and a merge both read
// "Activity", and a captioned node showed its generated text instead.
func TestMicroflowELKNodeLabels_2985(t *testing.T) {
	base := func(id string) microflows.BaseMicroflowObject {
		return microflows.BaseMicroflowObject{BaseElement: model.BaseElement{ID: model.ID(id)}}
	}
	act := &microflows.ActionActivity{Action: &microflows.CommitObjectsAction{CommitVariable: "Order"}}
	act.BaseMicroflowObject = base("a1")
	act.Caption = "Save the order"
	auto := &microflows.ActionActivity{Action: &microflows.CommitObjectsAction{CommitVariable: "Order"}}
	auto.BaseMicroflowObject = base("a2")
	auto.Caption = "Commit"
	auto.AutoGenerateCaption = true
	split := &microflows.ExclusiveSplit{BaseMicroflowObject: base("s1"), Caption: "Valid?",
		SplitCondition: &microflows.ExpressionSplitCondition{Expression: "$Order/Amount > 0"}}
	for _, tc := range []struct {
		obj  microflows.MicroflowObject
		want string
	}{
		{&microflows.Annotation{BaseMicroflowObject: base("n1"), Caption: "Check stock first"}, "Check stock first"},
		{&microflows.ExclusiveMerge{BaseMicroflowObject: base("m1")}, "Merge"},
		{act, "Save the order"},
		{split, "Valid?"},
		// Control: a generated caption keeps the generated label.
		{auto, "commit $Order"},
	} {
		node := buildMicroflowELKNode(tc.obj, nil, "en_US")
		if node.Label != tc.want {
			t.Errorf("%T label = %q, want %q", tc.obj, node.Label, tc.want)
		}
		if node.ID != "node-"+string(tc.obj.GetID()) {
			t.Errorf("%T id = %q changed", tc.obj, node.ID)
		}
	}
}

// An empty list was written as null, which a consumer iterating it breaks on.
func TestELKEmptyListsAreArrays_2985(t *testing.T) {
	var buf bytes.Buffer
	if err := emitDomainModelELK(&ExecContext{Output: &buf}, domainModelELKData{Format: "elk"}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"entities": []`, `"associations": []`, `"generalizations": []`} {
		if !strings.Contains(buf.String(), key) {
			t.Errorf("domain model ELK lacks %s:\n%s", key, buf.String())
		}
	}
	buf.Reset()
	if err := emitWireframe(&ExecContext{Output: &buf}, pageWireframeData{Format: "wireframe"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"root":[]`) {
		t.Errorf("wireframe root is not an empty array:\n%s", buf.String())
	}
}

// microflowCount counted nanoflows and rules too.
func TestModuleOverviewCountsMicroflowsOnly_2985(t *testing.T) {
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	if _, err := cat.CatalogDB().Exec(`INSERT INTO microflows_data (Id, Name, ModuleName, MicroflowType) VALUES
		('1', 'ACT_A', 'Sales', 'MICROFLOW'), ('2', 'ACT_B', 'Sales', 'MICROFLOW'),
		('3', 'NF_A', 'Sales', 'NANOFLOW'), ('4', 'RULE_A', 'Sales', 'RULE')`); err != nil {
		t.Fatal(err)
	}
	if got := moduleMicroflowCounts(cat)["Sales"]; got != 2 {
		t.Errorf("Sales microflowCount = %d, want 2 (nanoflows and rules are not microflows)", got)
	}
}
