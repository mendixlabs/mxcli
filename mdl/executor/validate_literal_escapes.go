// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// literalEscapeRule is the warning for a `\n`, `\r` or `\t` in a string literal
// under mdl 1 (mendixlabs/mxcli#1691).
const literalEscapeRule = "MDL147"

// ValidateLiteralEscapes warns on every string literal of an mdl 1 script that
// holds `\n`, `\r` or `\t`. Under mdl 1 a backslash is an ordinary character,
// as in a Mendix expression, so the stored text is a backslash and a letter: a
// plain-text mail built from `'Line 1\nLine 2'` showed `\n`, and check, exec
// and mx check all passed it. A warning, not an error: a backslash and an n
// may be what the author means (a regular expression, a Windows path).
func ValidateLiteralEscapes(prog *ast.Program) []linter.Violation {
	var out []linter.Violation
	for _, e := range prog.LiteralEscapes {
		out = append(out, linter.Violation{
			RuleID:   literalEscapeRule,
			Severity: linter.SeverityWarning,
			Message: fmt.Sprintf("line %d: the string %s holds a backslash and a letter, not a line break or a tab: "+
				"under mdl 1 a backslash is stored as written, as in a Mendix expression", e.Line, e.Literal),
			Suggestion: "For a line break, break the line inside the quotes: a string literal may span lines. " +
				"Keep the backslash only if the text itself should contain it.",
		})
	}
	return out
}
