// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 9, f198 f199 f200 f205: each passed check -p, and MxBuild
// 11.16.1 rejected the project with CE0117 "Error(s) in expression.". Every
// case below, reported and control, was measured there, one project per case.

const x9Head = `mdl 1;
create module X9;
create enumeration X9.E ( A 'A', B 'B' );
create enumeration X9.F ( X 'X' );
create persistent entity X9.Item ( Name: String(100), Qty: Integer, S: Enumeration(X9.E), F: Boolean );
`

func x9Flow(params, ret, body string) string {
	sig := "(" + params + ")"
	if ret != "" {
		sig += " returns " + ret + " as $R"
	}
	return x9Head + "create microflow X9.M " + sig + " begin " + body + " end;\n"
}

func TestSweep9ExpressionGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"String minus Integer literal", x9Flow("", "Integer", "return 'a' - 1;"), "E019"},
		{"String attribute minus Integer attribute", x9Flow("$I: X9.Item", "Integer", "return $I/Name - $I/Qty;"), "E019"},
		{"String attribute minus itself", x9Flow("$I: X9.Item", "String", "return $I/Name - $I/Name;"), "E019"},
		{"String times", x9Flow("", "Integer", "return 'a' * 2;"), "E019"},
		{"String mod", x9Flow("", "Integer", "return 'a' mod 2;"), "E019"},
		{"Boolean minus", x9Flow("", "Integer", "return true - 1;"), "E019"},
		{"DateTime minus DateTime", x9Flow("", "Integer", "return [%CurrentDateTime%] - [%CurrentDateTime%];"), "E019"},
		{"Boolean literals ordered", x9Flow("", "Boolean", "return true < false;"), "E018"},
		{"Boolean attribute ordered", x9Flow("$I: X9.Item", "Boolean", "return $I/F >= false;"), "E018"},
		{"enumeration attribute ordered", x9Flow("$I: X9.Item", "Boolean", "return $I/S < X9.E.B;"), "E018"},
		{"enumeration attribute vs other enumeration", x9Flow("$I: X9.Item", "Boolean", "return $I/S != X9.F.X;"), "X9.F"},
		{"enumeration variable vs other enumeration", x9Flow("$V: Enumeration(X9.E)", "Boolean", "return $V = X9.F.X;"), "X9.F"},
		{"two enumerations' literals", x9Flow("", "Boolean", "return X9.E.A = X9.F.X;"), "X9.F"},
		{"retrieve limit String", x9Flow("$T: String", "", "retrieve $L from X9.Item limit $T;"), "holds an Integer"},
		{"retrieve offset String", x9Flow("", "", "retrieve $L from X9.Item limit 5 offset 'a';"), "holds an Integer"},
		{"retrieve limit Decimal", x9Flow("$N: Decimal", "", "retrieve $L from X9.Item limit $N;"), "holds an Integer"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %s, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"String plus Integer concatenates", x9Flow("", "String", "return 'x' + 1;")},
		{"enumeration attribute vs its own enumeration", x9Flow("$I: X9.Item", "Boolean", "return $I/S = X9.E.B;")},
		{"retrieve limit and offset Integer", x9Flow("$N: Integer", "", "retrieve $L from X9.Item limit $N offset $N;")},
		{"retrieve limit Long", x9Flow("$N: Long", "", "retrieve $L from X9.Item limit $N;")},
		{"retrieve limit arithmetic", x9Flow("$N: Integer", "", "retrieve $L from X9.Item limit $N * 2 offset $N - 1;")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
