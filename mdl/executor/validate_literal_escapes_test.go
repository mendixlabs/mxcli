// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// mendixlabs/mxcli#1691: under mdl 1 `'\n'` is stored as a backslash and an n.
// A plain-text mail showed it, and check, exec and mx check passed it.
func TestLiteralEscapesWarnUnderMdl1(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int
	}{
		{"newline escape under mdl 1", "mdl 1;\ncreate constant M.C type String default 'Line 1\\nLine 2';", 1},
		{"tab escape under mdl 1", "mdl 1;\ncreate constant M.C type String default 'a\\tb';", 1},
		// CONTROLS: a real line break, a backslash before another letter, and
		// mdl 0, where `\n` IS a line break (MDL-V1-ESCAPE covers it).
		{"real line break", "mdl 1;\ncreate constant M.C type String default 'Line 1\nLine 2';", 0},
		{"other backslash", "mdl 1;\ncreate constant M.C type String default 'C:\\Users';", 0},
		{"mdl 0 escape", "create constant M.C type String default 'Line 1\\nLine 2';", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prog, errs := visitor.Build(c.src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs[0])
			}
			got := 0
			for _, v := range ValidateProgram(prog, "") {
				if v.RuleID == literalEscapeRule {
					got++
				}
			}
			if got != c.want {
				t.Errorf("%s reported %d times, want %d", literalEscapeRule, got, c.want)
			}
		})
	}
}
