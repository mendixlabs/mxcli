// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// Check-gap sweep 4, batch A (f83 f84 f85 f91 f92 f93): each passed check -p and
// exec, and MxBuild 11.16.1 rejected the project. Every case below was measured
// there, one project per case.
const npjsHead = `mdl 1;
create module NJ;
create persistent entity NJ.Item (Name: String(100), Qty: Integer, Price: Decimal);
create non-persistent entity NJ.NP (L: String(10));
create javascript action NJ.JAdd( A: Integer not null, B: Integer not null ) returns Integer as $$ return Promise.resolve(A + B); $$;
create javascript action NJ.JDec( D: Decimal not null ) returns Integer as $$ return Promise.resolve(1); $$;
create javascript action NJ.JStr( S: String not null ) returns Integer as $$ return Promise.resolve(1); $$;
create javascript action NJ.JOpt( A: Integer not null, B: Integer ) returns Integer as $$ return Promise.resolve(A); $$;
`

// npjsCheck is check -p: ValidateProgram, the reference pass and the
// catalog-backed expression tier.
func npjsCheck(t *testing.T, src string) string {
	t.Helper()
	exec, _, dir := openPedAppCopy(t)
	out := agreeCheck(t, exec, dir, src)
	prog, _ := visitor.Build(src)
	for _, v := range exec.TypeCheckProgram(prog) {
		if v.Severity == linter.SeverityError {
			out = append(out, v.RuleID+": "+v.Message)
		}
	}
	return strings.Join(out, "\n")
}

func npjsNanoflow(body string) string {
	return "create nanoflow NJ.N ($I: NJ.Item) returns Integer as $R begin " + body + " return 1; end;\n"
}

func npjsPage(widget string) string {
	return "create page NJ.P ( title: 'p', layout: Atlas_Core.Atlas_Default ) { " + widget + " };\n"
}

func TestCheckGapNpJs_Reported(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// f83: a JavaScript action in a microflow — CE0009.
		{"javascript action in microflow", "create microflow NJ.F () begin $n = call javascript action NJ.JAdd(A = 1, B = 2); end;\n",
			"not supported in a microflow"},
		// f84: an argument of the wrong type — CE0117.
		{"js string literal to integer", npjsNanoflow("$n = call javascript action NJ.JAdd(A = 'abc', B = 2);"), "Parameter $A of NJ.JAdd is an Integer"},
		{"js decimal to integer", npjsNanoflow("$n = call javascript action NJ.JAdd(A = $I/Price, B = 2);"), "Parameter $A of NJ.JAdd is an Integer"},
		{"js integer to string", npjsNanoflow("$n = call javascript action NJ.JStr(S = $I/Qty);"), "Parameter $S of NJ.JStr is a String"},
		// f85: a required parameter left out — CE0115.
		{"js missing required", npjsNanoflow("$n = call javascript action NJ.JAdd(A = 1);"), "required parameter(s) B"},
		{"js missing required optional given", npjsNanoflow("$n = call javascript action NJ.JOpt(B = 1);"), "required parameter(s) A"},
		// f91 f92: a database source on a non-persistent entity — CE8812.
		{"datagrid database non-persistent", npjsPage("datagrid g (datasource: database NJ.NP) { column (attribute: L) }"), "NJ.NP is non-persistent"},
		{"listview database non-persistent", npjsPage("listview lv (datasource: database NJ.NP) { dynamictext t (content: 'x') }"), "NJ.NP is non-persistent"},
		{"gallery database non-persistent", npjsPage("gallery g (datasource: database NJ.NP) { dynamictext t (content: 'x') }"), "NJ.NP is non-persistent"},
		// f93: a database retrieve of a non-persistent entity — CE0056.
		{"retrieve non-persistent", "create microflow NJ.F () begin retrieve $L from NJ.NP; end;\n", "NJ.NP is non-persistent"},
		{"retrieve first non-persistent", "create microflow NJ.F () begin retrieve $o from NJ.NP first; end;\n", "NJ.NP is non-persistent"},
		{"retrieve non-persistent in nanoflow", npjsNanoflow("retrieve $L from NJ.NP where [L = 'x'];"), "NJ.NP is non-persistent"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := npjsCheck(t, npjsHead+c.src)
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}

func TestCheckGapNpJs_ControlsAccepted(t *testing.T) {
	srcs := []string{
		npjsNanoflow("$n = call javascript action NJ.JAdd(A = $I/Qty, B = 2);"),
		npjsNanoflow("$n = call javascript action NJ.JDec(D = $I/Qty);"),
		npjsNanoflow("$n = call javascript action NJ.JOpt(A = 1);"),
		npjsPage("datagrid g (datasource: database NJ.Item) { column (attribute: Name) }"),
		"create microflow NJ.F () begin retrieve $L from NJ.Item; end;\n",
	}
	for _, s := range srcs {
		t.Run(s, func(t *testing.T) {
			if got := npjsCheck(t, npjsHead+s); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
