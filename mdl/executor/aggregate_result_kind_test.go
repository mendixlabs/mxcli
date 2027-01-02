// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3390: a list aggregate's result had no type, so putting a sum into
// an Integer or a count into a String passed check and failed the build. Every
// case below, reported and control, was measured on MxBuild 11.18.0, one
// project per case.

const aggHead = `mdl 1;
create module AGG;
create persistent entity AGG.Ord ( Nr: Integer, Big: Long, Total: Decimal, Note: String(200) );
create microflow AGG.Two ($A: String, $B: Integer) returns Boolean as $R begin return true; end;
`

func aggFlow(params, returns, body string) string {
	r := ""
	if returns != "" {
		r = " returns " + returns + " as $R"
	}
	return aggHead + "create microflow AGG.M (" + params + ")" + r + " begin retrieve $L from AGG.Ord; " + body + " end;\n"
}

func TestAggregateResultKinds(t *testing.T) {
	const o = "$O: AGG.Ord"
	reported := []struct{ name, src, want string }{
		// CE0117 each, but the condition's CE0078.
		{"sum of a Decimal into an Integer", aggFlow(o, "", "$T = sum $L by Total; change $O (Nr = $T);"), "is a Decimal"},
		{"average of an Integer into an Integer", aggFlow(o, "", "$T = average $L by Nr; change $O (Nr = $T);"), "is a Decimal"},
		{"maximum of a Decimal into a String", aggFlow(o, "", "$T = maximum $L by Total; change $O (Note = $T);"), "is a Decimal"},
		{"maximum of an Integer into a String", aggFlow(o, "", "$T = maximum $L by Nr; change $O (Note = $T);"), "is an Integer"},
		{"minimum of a Decimal into an Integer", aggFlow(o, "", "$T = minimum $L by Total; change $O (Nr = $T);"), "is a Decimal"},
		{"sum of a Long into a String", aggFlow(o, "", "$T = sum $L by Big; change $O (Note = $T);"), "is a Long"},
		{"sum of an Integer into a String", aggFlow(o, "", "$T = sum $L by Nr; change $O (Note = $T);"), "is an Integer"},
		{"count into a String", aggFlow(o, "", "$T = count $L; change $O (Note = $T);"), "is an Integer"},
		{"count as a String argument", aggFlow(o, "", "$T = count $L; $B = call microflow AGG.Two(A = $T, B = 1);"), "Parameter $A of AGG.Two is a String"},
		{"count into a String declare", aggFlow(o, "", "$T = count $L; declare $s String = $T;"), "is an Integer"},
		{"sum of a Decimal returned as an Integer", aggFlow(o, "Integer", "$T = sum $L by Total; return $T;"), "is a Decimal"},
		{"count as a decision", aggFlow("", "", "$T = count $L; if $T then log info 'x'; end if;"), "requires Boolean"},
		{"sum in a nanoflow into an Integer", aggHead +
			"create nanoflow AGG.N ($O: AGG.Ord, $L: List of AGG.Ord) begin $T = sum $L by Total; change $O (Nr = $T); end;\n", "is a Decimal"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"the issue's control", aggFlow(o, "", "$S = sum $L by Total; $C = count $L; change $O (Total = $S, Nr = $C, Note = toString($C));")},
		{"sum of an Integer into an Integer", aggFlow(o, "", "$T = sum $L by Nr; change $O (Nr = $T);")},
		{"maximum of an Integer into an Integer", aggFlow(o, "", "$T = maximum $L by Nr; change $O (Nr = $T);")},
		{"minimum of an Integer into an Integer", aggFlow(o, "", "$T = minimum $L by Nr; change $O (Nr = $T);")},
		{"maximum of a Decimal into a Decimal", aggFlow(o, "", "$T = maximum $L by Total; change $O (Total = $T);")},
		{"minimum of a Decimal into a Decimal", aggFlow(o, "", "$T = minimum $L by Total; change $O (Total = $T);")},
		{"sum of a Long into a Long", aggFlow(o, "", "$T = sum $L by Big; change $O (Big = $T);")},
		{"maximum of a Long into a Long", aggFlow(o, "", "$T = maximum $L by Big; change $O (Big = $T);")},
		{"count into a Decimal", aggFlow(o, "", "$T = count $L; change $O (Total = $T);")},
		{"average into a Decimal", aggFlow(o, "", "$T = average $L by Nr; change $O (Total = $T);")},
		{"maximum of an Integer into a Decimal", aggFlow(o, "", "$T = maximum $L by Nr; change $O (Total = $T);")},
		{"count returned as an Integer", aggFlow("", "Integer", "$T = count $L; return $T;")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
