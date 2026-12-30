// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"
	"testing"
)

// A parser error no specific hint explains names the topic of the statement it
// is in, not a generic "<topic>" (ako/mxcli#3367).
func TestParserErrorNamesStatementTopic(t *testing.T) {
	cases := []struct{ src, topic string }{
		{"create persistent entity M.E ( Name: String(200) foo );", "domain-model.entity.create"},
		{"create association M.A_B from M.A to M.B type foo;", "domain-model.association.create"},
		{"create microflow M.F () begin retrieve $x from M.E wher x; end;", "microflow.retrieve"},
		{"create microflow M.F () begin declare $x integer = 1; set $x = ; end;", "microflow.variables"},
		{"create page M.P ( title: 'x' layout: Atlas_Core.Default ) { };", "page.create"},
		{"create page M.P ( title: 'x', layout: Atlas_Core.Default ) { textbox t1 ( attribute: Name, foo ) };", "page.create"},
	}
	for _, c := range cases {
		_, errs := Build(c.src)
		if len(errs) == 0 {
			t.Errorf("%s: parsed", c.src)
			continue
		}
		want := "[see: mxcli syntax " + c.topic + "]"
		if msg := errs[0].Error(); !strings.Contains(msg, want) {
			t.Errorf("%s:\n got %s\nwant %s", c.src, msg, want)
		}
	}
}

// Where the parser is in no statement it can name, the pointer is the cheat
// sheet, which shows them all.
func TestParserErrorOutsideStatementNamesCheatsheet(t *testing.T) {
	_, errs := Build("create foo M.E;")
	if len(errs) == 0 || !strings.Contains(errs[0].Error(), "mxcli syntax cheatsheet") {
		t.Errorf("got %v", errs)
	}
}
