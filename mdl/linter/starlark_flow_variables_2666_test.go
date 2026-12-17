// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#2666 and #1432: a Starlark rule could not see a flow's variables —
// no output variable or "use return value" on an activity, no variable a
// change/commit works on, no background colour, no end event's return value,
// no return variable name and no parameter names — so an unused-variable rule
// (Studio Pro's CW0094) could not be written.
func TestStarlarkFlowVariables(t *testing.T) {
	cat := emptyCatalog(t)
	for _, stmt := range []string{
		`INSERT INTO modules_data (Id, Name, QualifiedName, ModuleName, Source) VALUES ('m1', 'Shop', 'Shop', 'Shop', '')`,
		`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, MicroflowType, ParameterCount, ReturnVariableName)
			VALUES ('f1', 'ACT_Total', 'Shop.ACT_Total', 'Shop', 'MICROFLOW', 2, 'Result')`,
		`INSERT INTO microflow_parameters_data (Id, MicroflowId, MicroflowQualifiedName, ModuleName, Name,
			ParameterType, Description, Ordinal) VALUES
			('p2', 'f1', 'Shop.ACT_Total', 'Shop', 'Discount', 'Decimal', '', 1),
			('p1', 'f1', 'Shop.ACT_Total', 'Shop', 'Order', 'Shop.Order', 'The order', 0)`,
		`INSERT INTO activities_data (Id, Name, ActivityType, ActionType, Sequence, MicroflowId,
			MicroflowQualifiedName, ModuleName, OutputVariable, UsesReturnValue, InputVariable,
			BackgroundColor, ReturnValue) VALUES
			('a1', 'MicroflowCallAction', 'ActionActivity', 'MicroflowCallAction', 1, 'f1', 'Shop.ACT_Total', 'Shop',
			 'Total', 1, '', 'Orange', ''),
			('a2', 'ChangeObjectAction', 'ActionActivity', 'ChangeObjectAction', 2, 'f1', 'Shop.ACT_Total', 'Shop',
			 '', 0, 'Order', 'Default', ''),
			('a3', 'EndEvent', 'EndEvent', '', 3, 'f1', 'Shop.ACT_Total', 'Shop', '', 0, '', '', '$Total')`,
	} {
		if _, err := cat.CatalogDB().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	ctx := linter.NewLintContext(cat, nil)

	got := runDump(t, ctx, `    return [violation(message = "%s|%s|%s|%s|%s" % (a.output_variable, a.uses_return_value,
        a.input_variable, a.background_color, a.return_value)) for a in activities_for("Shop.ACT_Total")]`)
	want := "Total|True||Orange|,|False|Order|Default|,|False|||$Total"
	if strings.Join(got, ",") != want {
		t.Errorf("activities_for() = %v, want %s", got, want)
	}

	got = runDump(t, ctx, `    return [violation(message = m.return_variable_name) for m in microflows()]`)
	if strings.Join(got, ",") != "Result" {
		t.Errorf("microflows().return_variable_name = %v, want Result", got)
	}

	got = runDump(t, ctx, `    return [violation(message = "%s|%s|%s|%d|%s" % (p.microflow, p.name, p.type, p.ordinal,
        p.description)) for p in microflow_parameters("Shop.ACT_Total")]`)
	want = "Shop.ACT_Total|Order|Shop.Order|0|The order,Shop.ACT_Total|Discount|Decimal|1|"
	if strings.Join(got, ",") != want {
		t.Errorf("microflow_parameters() = %v, want %s", got, want)
	}
	// Without a name, every user flow's parameters.
	if got = runDump(t, ctx, `    return [violation(message = p.name) for p in microflow_parameters()]`); len(got) != 2 {
		t.Errorf("microflow_parameters() without a name = %v, want both", got)
	}
}
