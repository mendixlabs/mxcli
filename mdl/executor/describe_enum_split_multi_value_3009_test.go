// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3009: a flow Studio Pro drew with several enumeration values
// selected is printed with every value, not the first alone — a rebuild from
// describe's output lost the others, and `check` only noticed a lost
// `(empty)`.
func TestDescribeEnumSplit_EveryValueOfAMultiValueFlow_3009(t *testing.T) {
	e := newTestExecutor()
	log := func(id string) *microflows.ActionActivity {
		return &microflows.ActionActivity{
			BaseActivity: microflows.BaseActivity{BaseMicroflowObject: mkObj(id)},
			Action:       &microflows.LogMessageAction{LogLevel: "Info", MessageTemplate: &model.Text{Translations: map[string]string{"en_US": id}}},
		}
	}
	activityMap := map[model.ID]microflows.MicroflowObject{
		mkID("split"): &microflows.ExclusiveSplit{
			BaseMicroflowObject: mkObj("split"),
			SplitCondition:      &microflows.ExpressionSplitCondition{Expression: "$Token/DataType"},
		},
		mkID("number"): log("number"),
		mkID("text"):   log("text"),
		mkID("yesno"):  log("yesno"),
		mkID("merge"):  &microflows.ExclusiveMerge{BaseMicroflowObject: mkObj("merge")},
	}
	numbers := mkBranchFlow("split", "number", &microflows.EnumerationCase{Value: "WHOLE_NUMBER"})
	numbers.ExtraCaseValues = []microflows.CaseValue{&microflows.EnumerationCase{Value: "DECIMAL_NUMBER"}}
	texts := mkBranchFlow("split", "text", &microflows.EnumerationCase{Value: "TEXT"})
	texts.ExtraCaseValues = []microflows.CaseValue{
		&microflows.EnumerationCase{Value: "DATE"},
		&microflows.EnumerationCase{Value: "ENUMERATION"},
		&microflows.EnumerationCase{Value: ""},
	}
	flowsByOrigin := map[model.ID][]*microflows.SequenceFlow{
		mkID("split"):  {numbers, texts, mkBranchFlow("split", "yesno", &microflows.EnumerationCase{Value: "YES_NO"})},
		mkID("number"): {mkFlow("number", "merge")},
		mkID("text"):   {mkFlow("text", "merge")},
		mkID("yesno"):  {mkFlow("yesno", "merge")},
	}
	splitMergeMap := map[model.ID]model.ID{mkID("split"): mkID("merge")}

	var lines []string
	e.traverseFlow(mkID("split"), activityMap, flowsByOrigin, splitMergeMap, map[model.ID]bool{}, nil, nil, &lines, 1, nil, 0, nil)

	assertContainsAny(t, lines, "when WHOLE_NUMBER, DECIMAL_NUMBER then")
	assertContainsAny(t, lines, "when TEXT, DATE, ENUMERATION, (empty) then")
	assertContainsAny(t, lines, "when YES_NO then")
}
