// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// `show page P(Param = $X)` must pass an object of the page parameter's entity or a
// specialization of it. Found by the check-gap parity sweep (f16), measured on MxBuild
// 11.16.1, one flow per case, check and exec accepting every rejected one:
//
//	the parameter's entity, or a specialization of it    clean
//	an unrelated entity                                  CE0117 "Error(s) in expression."
//	a generalization of the parameter's entity           CE0117
//	a list of the right entity                           CE0117
//	a String                                             CE0117
func showPageArgScript(param, value string) string {
	return `mdl 1;
create persistent entity Sp.Item ( Name: String(50) );
create persistent entity Sp.Other ( X: String(5) );
create persistent entity Sp.SubItem extends Sp.Item ( Y: String(5) );
create page Sp.ItemPage ( title: 'i', layout: Atlas_Core.Atlas_Default, params: ( $Item: Sp.Item ) ) { dataview dv (datasource: $Item) { textbox t (attribute: Name) } };
create page Sp.SubPage ( title: 's', layout: Atlas_Core.Atlas_Default, params: ( $Sub: Sp.SubItem ) ) { dataview dv (datasource: $Sub) { textbox t (attribute: Y) } };
create microflow Sp.F (` + param + `) returns Boolean as $R begin show page ` + value + `; return true; end;
`
}

func TestShowPageArgumentTypes(t *testing.T) {
	cases := []struct {
		name, param, call string
		bad               bool
	}{
		{"the parameter's entity (control)", "$I: Sp.Item", "Sp.ItemPage(Item = $I)", false},
		{"a specialization (control)", "$S: Sp.SubItem", "Sp.ItemPage(Item = $S)", false},
		{"an unrelated entity", "$O: Sp.Other", "Sp.ItemPage(Item = $O)", true},
		{"a generalization", "$I: Sp.Item", "Sp.SubPage(Sub = $I)", true},
		{"a list", "$L: list of Sp.Item", "Sp.ItemPage(Item = $L)", true},
		{"a String", "$T: String", "Sp.ItemPage(Item = $T)", true},
		{"a created object of the right entity (control)", "", "Sp.ItemPage(Item = $N)", false},
		{"an unknown variable (control)", "", "Sp.ItemPage(Item = $Nowhere)", false},
	}
	for _, c := range cases {
		src := showPageArgScript(c.param, c.call)
		if c.name == "a created object of the right entity (control)" {
			src = strings.Replace(src, "begin show page", "begin $N = create Sp.Item (Name = 'x'); show page", 1)
		}
		got := ValidateShowPageArgumentTypes(mustBuild(t, src), nil)
		if c.bad != (len(got) == 1) {
			t.Errorf("%s: want bad=%v, got %+v", c.name, c.bad, got)
			continue
		}
		if c.bad && (got[0].RuleID != showPageArgTypeRule || !strings.Contains(got[0].Message, "CE0117")) {
			t.Errorf("%s: %+v", c.name, got[0])
		}
	}
}
