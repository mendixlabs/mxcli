// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 12, f238 f239 f240: $currentObject outside the expressions
// Mendix evaluates once per list item. Every case below, reported and control,
// was measured on MxBuild 11.18.0, one project per case: CE0109 "Undefined
// variable" for the reported ones, clean for the controls.

const co12Head = `mdl 1;
create module CO12;
create persistent entity CO12.Item ( Name: String(100), Qty: Integer, Amount: Decimal );
`

func TestSweep12CurrentObjectGaps(t *testing.T) {
	const list = "retrieve $L from CO12.Item;\n"
	reported := []struct{ name, src string }{
		{"in a microflow", co12Head + "create microflow CO12.M () returns String as $R begin return $currentObject/Name; end;"},
		{"in a nanoflow", co12Head + "create nanoflow CO12.N () returns String as $R begin return $currentObject/Name; end;"},
		{"in a rule", co12Head + "create rule CO12.R ($I: CO12.Item) returns Boolean begin return $currentObject/Qty > 1; end;"},
		{"in a loop body", co12Head + "create microflow CO12.M () begin " + list + "loop $it in $L begin log info $currentObject/Name; end loop; end;"},
		{"in a range bound", co12Head + "create microflow CO12.M () begin " + list + "$x = range $L offset $currentObject/Qty limit 2; end;"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, "reads $currentObject") || !strings.Contains(got, "CE0109") {
				t.Errorf("check must report $currentObject with CE0109, reported:\n%s", got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"a filter predicate", co12Head + "create microflow CO12.M () begin " + list + "$x = filter $L where $currentObject/Qty > 1; end;"},
		{"a find predicate", co12Head + "create microflow CO12.M () begin " + list + "$x = find $L where $currentObject/Qty > 1; end;"},
		{"a filter predicate inside a loop", co12Head + "create microflow CO12.M () begin " + list + "loop $it in $L begin $x = filter $L where $currentObject/Qty > $it/Qty; end loop; end;"},
		{"a sum by expression", co12Head + "create microflow CO12.M () returns Decimal as $R begin " + list + "$T = sum($L, $currentObject/Amount * 2); return $T; end;"},
		{"an any-where", co12Head + "create microflow CO12.M () returns Boolean as $R begin " + list + "$B = any $L where $currentObject/Qty > 1; return $B; end;"},
		{"a nanoflow filter", co12Head + "create nanoflow CO12.N ($L: List of CO12.Item) begin $x = filter $L where $currentObject/Qty > 1; end;"},
		{"a filter in a rule", co12Head + "create rule CO12.R ($I: CO12.Item) returns Boolean begin " + list + "$x = filter $L where $currentObject/Qty > $I/Qty; return true; end;"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); strings.Contains(got, "reads $currentObject") {
				t.Errorf("check must accept this, reported:\n%s", got)
			}
		})
	}
}
