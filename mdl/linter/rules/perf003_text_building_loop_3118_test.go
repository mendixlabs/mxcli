// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3118: a loop that appends a line per row to a String was reported
// as adding up a value the database could aggregate. No Aggregate list activity
// builds text; the loop needs every row. Only a numeric accumulation is an
// aggregate the database can take over.
func TestInMemoryAggregation_TextBuildingLoopIsSilent_3118(t *testing.T) {
	declareText := act(&microflows.CreateVariableAction{VariableName: "Lines", DataType: &microflows.StringType{}, InitialValue: "''"})
	got := lintAggregation(
		&microflows.StartEvent{},
		dbRetrieve("List", "M.E", nil),
		declareText,
		loopOver("List", "I",
			set("Lines", "$Lines + $I/Name + '\t' + $I/Address + '\n'"),
		),
		&microflows.EndEvent{ReturnValue: "$Lines"},
	)
	if len(got) != 0 {
		t.Fatalf("want no violation for a text-building loop, got %+v", got)
	}

	// Control: the same loop also adding up a number is still reported.
	got = lintAggregation(
		&microflows.StartEvent{},
		dbRetrieve("List", "M.E", nil),
		declareText,
		declare("Total", "0"),
		loopOver("List", "I",
			set("Lines", "$Lines + $I/Name"),
			set("Total", "$Total + $I/Amount"),
		),
		&microflows.EndEvent{ReturnValue: "$Lines"},
	)
	if len(got) != 1 {
		t.Fatalf("want 1 violation for a loop that also sums, got %d: %+v", len(got), got)
	}
}
