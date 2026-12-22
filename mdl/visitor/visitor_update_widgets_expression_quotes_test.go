// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#1912 (upstream mendixlabs/mxcli#1717), the variant the widget
// slots' fix (#1584) left: `update widgets set 'DynamicClasses' = '…'` stored
// `$currentObject/"Subject"` with its identifier quotes, which mxbuild rejects
// with CE0117. An expression property's value is stripped as in every other
// expression slot; a plain text property's is kept as written.
func TestUpdateWidgets_ExpressionValueLosesIdentifierQuotes(t *testing.T) {
	prog, errs := Build(`update widgets
		set 'DynamicClasses' = 'if $currentObject/"Subject" = ''a "b"'' then ''k'' else ''''',
		    'Visible' = '$currentObject/"Subject" != empty',
		    'Editable' = '$currentObject/"Subject" != empty',
		    'Caption' = 'Say "hi"'
		where Name = 'tb2' in FeedbackModule;`)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	stmt := prog.Statements[0].(*ast.UpdateWidgetsStmt)
	want := map[string]string{
		"DynamicClasses": `if $currentObject/Subject = 'a "b"' then 'k' else ''`,
		"Visible":        `$currentObject/Subject != empty`,
		"Editable":       `$currentObject/Subject != empty`,
		"Caption":        `Say "hi"`,
	}
	for _, a := range stmt.Assignments {
		if got := a.Value.(string); got != want[a.PropertyPath] {
			t.Errorf("%s = %q, want %q", a.PropertyPath, got, want[a.PropertyPath])
		}
	}
}
