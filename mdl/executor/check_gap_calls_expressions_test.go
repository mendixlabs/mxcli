// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 2, f34 / f37 / f48: each passed check -p and exec, and MxBuild
// 11.16.1 rejected the project. Measured one project per case on 11.16.1.
const callsExprHead = `mdl 1;
create module CE;
create enumeration CE.Color (Red 'Red', Blue 'Blue');
create persistent entity CE.Item (Name: String(100), Qty: Integer, Price: Decimal, D: DateTime, B: Boolean, C: enumeration(CE.Color));
create microflow CE.Two ($A: String, $N: Integer) returns String as $R begin return $A; end;
create nanoflow CE.NTwo ($A: String, $N: Integer) returns String as $R begin return $A; end;
`

func checkGapCase(t *testing.T, src string) string {
	t.Helper()
	exec, _, dir := openPedAppCopy(t)
	return strings.Join(agreeCheck(t, exec, dir, src), "\n")
}

func TestCheckGapCallsExpressions_Reported(t *testing.T) {
	cases := []struct{ name, flow, want string }{
		// f34: a call leaving out a parameter — CE0115 "The arguments that are
		// passed to microflow 'Sp.Two' do not match the expected parameters".
		{"call missing one", `create microflow CE.F () returns String as $R begin $R = call microflow CE.Two(A = 'x'); return $R; end;`,
			`call microflow CE.Two has no argument for parameter 'N'`},
		{"call missing all", `create microflow CE.F () returns String as $R begin $R = call microflow CE.Two(); return $R; end;`,
			`call microflow CE.Two has no argument for parameters 'A', 'N'`},
		{"nanoflow call missing", `create nanoflow CE.NF () returns String as $R begin $R = call nanoflow CE.NTwo(A = 'x'); return $R; end;`,
			`call nanoflow CE.NTwo has no argument for parameter 'N'`},
		// f37: a retrieve constraint comparing an attribute with a literal of
		// another type — CE0161 "Error(s) in XPath constraint."
		{"xpath integer vs string", `create microflow CE.F () begin retrieve $L from CE.Item where [Qty = 'abc']; end;`, "compares Qty (Integer) with 'abc'"},
		{"xpath integer vs quoted number", `create microflow CE.F () begin retrieve $L from CE.Item where [Qty = '5']; end;`, "compares Qty (Integer) with '5'"},
		{"xpath integer greater than string", `create microflow CE.F () begin retrieve $L from CE.Item where [Qty > 'abc']; end;`, "compares Qty (Integer) with 'abc'"},
		{"xpath string vs number", `create microflow CE.F () begin retrieve $L from CE.Item where [Name = 5]; end;`, "compares Name (String) with 5"},
		{"xpath decimal vs string", `create microflow CE.F () begin retrieve $L from CE.Item where [Price = 'abc']; end;`, "compares Price (Decimal) with 'abc'"},
		{"xpath boolean vs number", `create microflow CE.F () begin retrieve $L from CE.Item where [B = 1]; end;`, "compares B (Boolean) with 1"},
		{"xpath enumeration missing value", `create microflow CE.F () begin retrieve $L from CE.Item where [C = 'Green']; end;`, `has no value named "Green"`},
		// f48: an aggregate's expression that is not a number — CE0117.
		{"aggregate bare attribute", `create microflow CE.F () returns Decimal as $R begin retrieve $L from CE.Item; $R = average $L of Qty; return $R; end;`,
			"average $L of Qty: a bare name is not an expression"},
		{"aggregate string attribute", `create microflow CE.F () returns Decimal as $R begin retrieve $L from CE.Item; $R = average $L of $currentObject/Name; return $R; end;`,
			"average $L of $currentObject/Name: CE.Item.Name is String"},
		{"aggregate datetime maximum", `create microflow CE.F () returns DateTime as $R begin retrieve $L from CE.Item; $R = maximum $L of $currentObject/D; return $R; end;`,
			"maximum $L of $currentObject/D: CE.Item.D is DateTime"},
		{"aggregate string literal", `create microflow CE.F () returns Decimal as $R begin retrieve $L from CE.Item; $R = sum $L of 'abc'; return $R; end;`,
			"sum $L of 'abc': the expression is a String"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkGapCase(t, callsExprHead+c.flow+"\n")
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}

func TestCheckGapCallsExpressions_ControlsAccepted(t *testing.T) {
	flows := []string{
		`create microflow CE.F () returns String as $R begin $R = call microflow CE.Two(A = 'x', N = 1); return $R; end;`,
		`create microflow CE.F () begin retrieve $L from CE.Item where [B = 'true']; end;`,
		`create microflow CE.F () begin retrieve $L from CE.Item where [D = '2020-01-01']; end;`,
		`create microflow CE.F () begin retrieve $L from CE.Item where [C = 'Red']; end;`,
		`create microflow CE.F () begin retrieve $L from CE.Item where [Name = 'abc']; end;`,
		`create microflow CE.F () begin retrieve $L from CE.Item where [Qty = 5]; end;`,
		`create microflow CE.F () begin retrieve $L from CE.Item where [Price = 5.5]; end;`,
		`create microflow CE.F () returns Decimal as $R begin retrieve $L from CE.Item; $R = average $L of $currentObject/Qty; return $R; end;`,
		`create microflow CE.F () returns Decimal as $R begin retrieve $L from CE.Item; $R = sum $L of $currentObject/Price * 2; return $R; end;`,
		`create microflow CE.F () returns Integer as $R begin retrieve $L from CE.Item; $R = count $L; return $R; end;`,
	}
	for _, f := range flows {
		t.Run(f, func(t *testing.T) {
			if got := checkGapCase(t, callsExprHead+f+"\n"); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
