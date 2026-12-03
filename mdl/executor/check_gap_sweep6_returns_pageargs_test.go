// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 6, f133 f144. Every case was measured on MxBuild 11.16.1,
// one project per case.

// f133: a returned value of another entity than the flow declares — CE0117.
func TestReturnedValueEntity(t *testing.T) {
	ret := func(declared, param string) string {
		return s5Head + "create microflow SA.F ($X: " + param + ") returns " + declared + " as $R begin return $X; end;\n"
	}
	for _, src := range []string{
		ret("List of SA.Item", "List of SA.Base"), ret("List of SA.Item", "List of SA.Other"),
		ret("SA.Item", "SA.Base"), ret("SA.Item", "SA.Other"),
	} {
		t.Run(src[len(s5Head):], func(t *testing.T) {
			got := mbViolations(t, src, "MDL130")
			if len(got) != 1 || !strings.Contains(got[0], "CE0117") {
				t.Errorf("want one MDL130 naming CE0117, got %q", got)
			}
		})
	}
	for _, src := range []string{
		ret("List of SA.Item", "List of SA.Item"), ret("List of SA.Item", "List of SA.Sub"), ret("SA.Item", "SA.Sub"),
	} {
		t.Run(src[len(s5Head):], func(t *testing.T) {
			if got := mbViolations(t, src, "MDL130"); len(got) != 0 {
				t.Errorf("control reported %q", got)
			}
		})
	}
}

// f144: show page leaving out a required page parameter — CE0115, from a
// microflow or a nanoflow; an optional one may be left out.
func TestShowPageRequiredArguments(t *testing.T) {
	page := func(params string) string {
		return s5Head + "create page SA.P ( title: 'p', layout: Atlas_Core.Atlas_Default, params: ( " + params +
			" ) ) { dynamictext t (content: 'x') };\n"
	}
	reported := []struct{ name, src, want string }{
		{"microflow, none passed", page("$I: SA.Item") + "create microflow SA.F () begin show page SA.P (); end;\n", "required parameter $I"},
		{"one of two passed", page("$I: SA.Item, $S: String") + "create microflow SA.F ($A: SA.Item) begin show page SA.P (I = $A); end;\n",
			"required parameter $S"},
		{"nanoflow, none passed", page("$I: SA.Item") + "create nanoflow SA.N () begin show page SA.P (); end;\n", "required parameter $I"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) || !strings.Contains(got, "CE0115") {
				t.Errorf("check -p must report %q (CE0115), reported:\n%s", c.want, got)
			}
		})
	}
	for _, src := range []string{
		page("$I: SA.Item optional") + "create microflow SA.F () begin show page SA.P (); end;\n",
		page("$I: SA.Item") + "create microflow SA.F ($A: SA.Item) begin show page SA.P (I = $A); end;\n",
	} {
		t.Run(src[len(s5Head):], func(t *testing.T) {
			if got := wfgCheck(t, src); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
