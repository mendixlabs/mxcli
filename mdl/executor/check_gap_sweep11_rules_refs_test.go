// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 11, f225 f227 f231 f232 f233: rule calls, unknown constants
// and unknown enumerations. Every case below, reported and control, was
// measured on MxBuild 11.18.0, one project per case.

const r11Head = `mdl 1;
create module R11;
create persistent entity R11.Item ( Name: String(100), Qty: Integer );
create persistent entity R11.Other ( V: Integer );
create persistent entity R11.Base ( V: Integer );
create persistent entity R11.Sub extends R11.Base ( W: Integer );
create enumeration R11.E ( A 'A', B 'B' );
create constant R11.K ( Type: String, DefaultValue: 'a' );
create rule R11.Rl ($X: R11.Item) returns Boolean begin return true; end;
create rule R11.RlBase ($X: R11.Base) returns Boolean begin return true; end;
`

func r11Flow(params, body string) string {
	return r11Head + "create microflow R11.M (" + params + ") returns String as $R begin\n" + body + "\nreturn 'x';\nend;\n"
}

func TestSweep11RuleAndRefGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"unknown constant", r11Flow("$I: R11.Item", "declare $s String = @R11.NoSuchConst;"), "unknown constant @R11.NoSuchConst"},
		{"value of an unknown enumeration", r11Flow("$I: R11.Item", "declare $b Boolean = $I/Name = R11.NoEnum.Z;"), "there is no enumeration R11.NoEnum"},
		{"rule given another entity", r11Flow("$O: R11.Other", "if R11.Rl(X = $O) then return 'a'; end if;"), "passes $O, a R11.Other, to X, which takes a R11.Item"},
		{"rule given a created object of another entity", r11Flow("", "$O = create R11.Other (V = 1);\nif R11.Rl(X = $O) then return 'a'; end if;"), "passes $O, a R11.Other"},
		{"rule call leaving out the parameter", r11Flow("$I: R11.Item", "if R11.Rl() then return 'a'; end if;"), "leaves out its parameter X"},
		{"rule call naming an unknown parameter", r11Flow("$I: R11.Item", "if R11.Rl(X = $I, Q = 1) then return 'a'; end if;"), "rule R11.Rl has no parameter Q"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"a declared constant", r11Flow("$I: R11.Item", "declare $s String = @R11.K;")},
		{"a declared enumeration value", r11Flow("$I: R11.Item", "declare $e Enumeration(R11.E) = R11.E.A;")},
		{"rule given its own entity", r11Flow("$I: R11.Item", "if R11.Rl(X = $I) then return 'a'; end if;")},
		{"rule given a specialization", r11Flow("$S: R11.Sub", "if R11.RlBase(X = $S) then return 'a'; end if;")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, s := range []string{"unknown constant", "there is no enumeration", "MDL141"} {
				if strings.Contains(got, s) {
					t.Errorf("check -p must accept this, reported:\n%s", got)
					break
				}
			}
		})
	}
}
