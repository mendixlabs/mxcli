// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 17, f282 f283 f287: a list returned from a microflow that
// returns an object, a Java action's Boolean result set into a String, and
// dateTime with month 13 or day 32. Every case below, reported and control,
// was measured on MxBuild 11.18.0, one project per case.

const x17Head = `mdl 1;
create module X17;
create persistent entity X17.Item ( Name: String(100), Qty: Integer );
create java action X17.JA( N: integer not null ) returns boolean as $$ return true; $$;
`

func TestSweep17MicroflowGaps(t *testing.T) {
	const (
		listRet = "is a list, and this microflow returns one object"
		kind    = "but the expression is a Boolean"
		date    = "is past"
	)
	reported := []struct{ name, src, want string }{
		// f282: CE0117.
		{"return a list from an object microflow", x17Head +
			"create microflow X17.M ($A: List of X17.Item) returns X17.Item as $R begin return $A; end;", listRet},
		// f283: CE0117.
		{"Java action Boolean result into a String", x17Head +
			"create microflow X17.M () begin declare $S String = ''; $B = call java action X17.JA(N = 1); set $S = $B; end;", kind},
		// f287: CE0117, month 13 and day 32.
		{"dateTime month 13", x17Head + "create microflow X17.M () returns DateTime as $R begin return dateTime(2024, 13, 1); end;", date},
		{"dateTime day 32", x17Head + "create microflow X17.M () returns DateTime as $R begin return dateTime(2024, 1, 32); end;", date},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"return a list from a list microflow", x17Head +
			"create microflow X17.M ($A: List of X17.Item) returns List of X17.Item as $R begin return $A; end;"},
		{"Java action Boolean result into a Boolean", x17Head +
			"create microflow X17.M () begin declare $S Boolean = false; $B = call java action X17.JA(N = 1); set $S = $B; end;"},
		{"dateTime with a real date", x17Head + "create microflow X17.M () returns DateTime as $R begin return dateTime(2024, 12, 1); end;"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{listRet, kind, date} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
