// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#2718: a column inserted next to a Data grid 2 column was judged
// as a widget with no parent, so `minWidth` — a key the column schema
// declares, and CREATE PAGE accepts — drew MDL-WIDGET07 "will be silently
// dropped on write". An insert addressed `grid column(…)` places Data grid 2
// columns, and is judged by that column schema.
func TestCheckAlterInsertColumn_UsesTheColumnSchema_2718(t *testing.T) {
	src := `alter page M.P {
  insert after dgSales column(Code) {
    column (Attribute: Quantity, Caption: 'Quantity', ColumnWidth: autoFit, minWidth: minContent, bogusKey: 1)
  };
};`
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	var msgs []string
	for _, v := range validateWidgetPropertiesOf(prog.Statements[0], LoadWidgetRegistry("")) {
		msgs = append(msgs, v.Message)
	}
	all := strings.Join(msgs, "\n")
	if strings.Contains(all, "`minWidth`") {
		t.Errorf("minWidth, a declared column key, was reported:\n%s", all)
	}
	// Control: a key the column schema does not declare is still reported.
	if !strings.Contains(all, "`bogusKey`") {
		t.Errorf("an undeclared column key was not reported:\n%s", all)
	}
}
