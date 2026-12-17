// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"
	"testing"
)

// TestExpressionVariables pins the `$Var` scan: names end at a non-identifier
// character, a string literal reads nothing, and ” inside one does not end it.
func TestExpressionVariables(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"$Order/Total + $Discount", "Discount,Order"},
		{"toString($Order/Mappings.Order_Customer/Mappings.Customer/CustomerId)", "Order"},
		{"'$5 off for ' + $Customer/Name", "Customer"},
		{"'it''s $notAVar' + $Real", "Real"},
		{"[Owner = $currentUser and Total > $Min]", "Min,currentUser"},
		{"$Order = $Order", "Order"},
		{"empty", ""},
		{"$1", ""},
	} {
		if got := strings.Join(expressionVariables(tc.in), ","); got != tc.want {
			t.Errorf("expressionVariables(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestTestAppFlowExpressions reads TestApp's Studio Pro-authored
// Services.SaveOrder. The expected rows were read from the stored unit with a
// separate script: two end events returning true and false, a log template
// parameter reading $Order, and $Order named bare by the commit and by the
// retrieve over association. Its retrieve's output, $Customer, is read nowhere
// — Studio Pro's `mx check` reports CW0094 "Variable 'Customer' is never used"
// for it — and so appears in no row.
func TestTestAppFlowExpressions(t *testing.T) {
	cat := testAppActivities(t)

	got := agentQueryRows(t, cat, `
		SELECT Kind, OwnerType, Property, Text, Variables FROM flow_expressions
		WHERE MicroflowQualifiedName = 'Services.SaveOrder'
		ORDER BY Kind, OwnerType, Property, Text`)
	want := []string{
		"expression|Microflows$EndEvent|ReturnValue|false|[]",
		"expression|Microflows$EndEvent|ReturnValue|true|[]",
		`expression|Microflows$TemplateParameter|Expression|toString($Order/Mappings.Order_Customer/Mappings.Customer/CustomerId)|["Order"]`,
		`variable|Microflows$AssociationRetrieveSource|StartVariableName|Order|["Order"]`,
		`variable|Microflows$CommitAction|CommitVariableName|Order|["Order"]`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("SaveOrder expressions:\n got %q\nwant %q", got, want)
	}

	// Every row belongs to an activities row of the same flow.
	got = agentQueryRows(t, cat, `
		SELECT count(*) FROM flow_expressions e
		LEFT JOIN activities a ON a.Id = e.ActivityId AND a.MicroflowQualifiedName = e.MicroflowQualifiedName
		WHERE a.Id IS NULL`)
	if len(got) != 1 || got[0] != "0" {
		t.Errorf("flow_expressions rows with no activity: %q", got)
	}

	// A loop's body is walked: its objects have rows of their own.
	got = agentQueryRows(t, cat, `
		SELECT count(*) FROM flow_expressions e JOIN activities a ON a.Id = e.ActivityId
		WHERE a.ParentLoopId <> ''`)
	if len(got) != 1 || got[0] == "0" {
		t.Errorf("rows inside loops: %q", got)
	}

	// A split's caption reads like an expression ("$Users != empty") and is
	// never evaluated: no row.
	got = agentQueryRows(t, cat, `SELECT count(*) FROM flow_expressions WHERE Property = 'Caption'`)
	if len(got) != 1 || got[0] != "0" {
		t.Errorf("caption rows: %q", got)
	}
}
