// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 18, f290 f291 f292 f293 f296 f297: toString of a list, a
// dateTime hour or minute past the clock, an attribute path on a primitive
// parameter, getCaption of a primitive, and a flow returning an object where
// it returns a list or the reverse. Every case below, reported and control,
// was measured on MxBuild 11.18.0, one project per case.

const x18mHead = `mdl 1;
create module X18M;
create persistent entity X18M.Item ( Name: String(100), Qty: Integer );
create enumeration X18M.Color ( Red 'Red' );
create persistent entity X18M.Ce ( C: Enum X18M.Color );
`

func x18mFlow(params, returns, value string) string {
	return x18mHead + "create microflow X18M.M (" + params + ") returns " + returns + " as $R begin return " + value + "; end;\n"
}

func TestSweep18MicroflowGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		// f290: CE0117.
		{"toString of a list", x18mFlow("$L: List of X18M.Item", "String", "toString($L)"), "toString() converts a value, not a list"},
		// f291: CE0117 each.
		{"dateTime hour 25", x18mFlow("", "DateTime", "dateTime(2024, 1, 1, 25)"), "25 is past 23"},
		{"dateTime hour 24", x18mFlow("", "DateTime", "dateTime(2024, 1, 1, 24)"), "24 is past 23"},
		{"dateTime minute 60", x18mFlow("", "DateTime", "dateTime(2024, 1, 1, 1, 60)"), "60 is past 59"},
		// f292: CE0117 each.
		{"path on a String", x18mFlow("$S: String", "String", "$S/Name"), "$S is a String, not an object"},
		{"path on an Integer", x18mFlow("$N: Integer", "String", "$N/Name"), "$N is an Integer, not an object"},
		{"path on a Boolean", x18mFlow("$B: Boolean", "String", "$B/Name"), "$B is a Boolean, not an object"},
		// f293: CE0117 each.
		{"getCaption of a String", x18mFlow("$S: String", "String", "getCaption($S)"), "getCaption() argument 1 must be an enumeration value"},
		{"getCaption of an Integer", x18mFlow("$N: Integer", "String", "getCaption($N)"), "getCaption() argument 1 must be an enumeration value"},
		// f296, f297: CE0117.
		{"object returned from a list microflow", x18mFlow("$I: X18M.Item", "List of X18M.Item", "$I"), "$I is one object, and this microflow returns a list"},
		{"list returned from an object nanoflow", x18mHead +
			"create nanoflow X18M.N ($A: List of X18M.Item) returns X18M.Item as $R begin return $A; end;\n",
			"$A is a list, and this nanoflow returns one object"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"toString of an Integer", x18mFlow("$N: Integer", "String", "toString($N)")},
		{"toString of an enumeration", x18mFlow("$C: Enum X18M.Color", "String", "toString($C)")},
		{"dateTime 23:59", x18mFlow("", "DateTime", "dateTime(2024, 1, 1, 23, 59)")},
		{"path on an object", x18mFlow("$I: X18M.Item", "String", "$I/Name")},
		{"getCaption of an enumeration", x18mFlow("$C: Enum X18M.Color", "String", "getCaption($C)")},
		{"getCaption of an enumeration attribute", x18mFlow("$E: X18M.Ce", "String", "getCaption($E/C)")},
		{"list returned from a list microflow", x18mFlow("$A: List of X18M.Item", "List of X18M.Item", "$A")},
		{"list returned from a list nanoflow", x18mHead +
			"create nanoflow X18M.N ($A: List of X18M.Item) returns List of X18M.Item as $R begin return $A; end;\n"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
