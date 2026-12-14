// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3093 (mendixlabs/mxcli#2155): the Timeout of `call rest service`
// was never type-checked, so a Decimal, a String or millisecondsBetween(...)
// passed check and exec. Measured with mx check on a blank Mendix 11.14.0 app,
// one microflow each: 5 and a Long variable build clean; 1.5 * 2, a Decimal
// variable, 'abc' and millisecondsBetween($D1, $D2) are each CE0233 "The
// expression for 'Timeout (s)' should be an integer.".
func TestRestCallTimeoutKind_Issue3093(t *testing.T) {
	cases := map[string]int{
		"5":                             0, // measured clean (control)
		"$Lg":                           0, // measured clean: a Long is accepted
		"$In":                           0,
		"empty":                         0, // not measured: silence
		"$Unknown":                      0, // not typed here: silence, not a guess
		"1.5 * 2":                       1, // measured CE0233
		"$Dc":                           1, // measured CE0233
		"'abc'":                         1, // measured CE0233
		"millisecondsBetween($D1, $D2)": 1, // measured CE0233
	}
	for timeout, want := range cases {
		stmt := &ast.CreateMicroflowStmt{
			Name: ast.QualifiedName{Module: "M", Name: "F"},
			Parameters: []ast.MicroflowParam{
				{Name: "Lg", Type: dt(ast.TypeLong)},
				{Name: "In", Type: dt(ast.TypeInteger)},
				{Name: "Dc", Type: dt(ast.TypeDecimal)},
				{Name: "D1", Type: dt(ast.TypeDateTime)},
				{Name: "D2", Type: dt(ast.TypeDateTime)},
			},
			Body: []ast.MicroflowStatement{
				&ast.RestCallStmt{Method: ast.HttpMethodGet, URL: src("'https://x'"), Timeout: src(timeout)},
			},
		}
		r := NewCheckAdapter(nil).CheckMicroflow(stmt)
		if got := countE009(r); got != want {
			t.Errorf("Timeout: %s: E009 count = %d, want %d: %+v", timeout, got, want, r.Hints)
			continue
		}
		for _, h := range r.Hints {
			if h.Code == "E009" && (!strings.Contains(h.Problem, "CE0233") || !strings.Contains(h.Where.Context, "timeout")) {
				t.Errorf("Timeout: %s: hint does not name the REST timeout and CE0233: %+v", timeout, h)
			}
		}
	}
}
