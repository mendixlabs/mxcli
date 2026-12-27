// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3291: check passed a building block (and a page template) whose
// widgets read data from outside the document — a data view on a parameter it
// cannot have, an input bound to a data view that does not enclose it — and
// exec then refused the script. Exec's messages, measured on Mendix 11.18.0:
//
//	failed to build datasource: parameter not found: $Account
//	`$name.Attr` reads a parameter of this snippet or an enclosing data view, and `$dataView1` is neither.
func TestCheckRefusesBuildingBlockOutsideBindings3291(t *testing.T) {
	head := "mdl 1;\ncreate module Z3291;\ncreate persistent entity Z3291.Acct ( FullName: String(100) );\n"
	bb := func(body string) string {
		return head + "create building block Z3291.B (DisplayName: 'B', Platform: Web, Category: 'Test') { " + body + " };\n"
	}
	pt := func(body string) string {
		return head + "create page template Z3291.T (Layout: Atlas_Core.Atlas_Default, DisplayName: 'T', Category: 'Test') { " + body + " };\n"
	}
	paramDV := "dataview dataView1 (DataSource: $Account, ReadOnlyStyle: Text) { textbox textBox6 (Label: 'Full name', Attribute: FullName) }"
	outsideDV := "textbox textBox6 (Label: 'Full name', Attribute: $dataView1.FullName)"
	reported := []struct{ name, src, want string }{
		{"building block data view on a parameter", bb(paramDV), "$Account"},
		{"building block input bound to an outside data view", bb(outsideDV), "$dataView1"},
		{"page template data view on a parameter", pt(paramDV), "$Account"},
		{"page template input bound to an outside data view", pt(outsideDV), "$dataView1"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must refuse this naming %q, reported:\n%s", c.want, got)
			}
		})
	}
	// Controls: the same input inside the data view it names, on a source a
	// building block can have, is what exec writes.
	inside := "dataview dataView1 (DataSource: database Z3291.Acct) { textbox textBox6 (Label: 'Full name', Attribute: $dataView1.FullName) }"
	for _, c := range []struct{ name, src string }{
		{"building block input inside its data view", bb(inside)},
		{"page template input inside its data view", pt(inside)},
	} {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
