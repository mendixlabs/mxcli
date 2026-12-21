// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3219: the catalog tier types a nanoflow's built-ins by the client
// signatures, so `formatDecimal($d)` passes and the pattern form is refused —
// both measured with mx check on 11.18.0. A microflow is the control.
func TestClientFormatDecimalNanoflow_Issue3219(t *testing.T) {
	codes := func(r *Result) []string {
		var out []string
		for _, h := range r.Hints {
			if h.Code == "E005" || h.Code == "E006" {
				out = append(out, h.Code)
			}
		}
		return out
	}
	body := func(expr string) []ast.MicroflowStatement {
		return []ast.MicroflowStatement{&ast.ReturnStmt{Value: src(expr)}}
	}
	ret := &ast.MicroflowReturnType{Type: dt(ast.TypeString)}
	nf := func(expr string) *ast.CreateNanoflowStmt {
		return &ast.CreateNanoflowStmt{Name: ast.QualifiedName{Module: "M", Name: "N"}, ReturnType: ret, Body: body(expr)}
	}
	mf := func(expr string) *ast.CreateMicroflowStmt {
		return &ast.CreateMicroflowStmt{Name: ast.QualifiedName{Module: "M", Name: "F"}, ReturnType: ret, Body: body(expr)}
	}
	a := NewCheckAdapter(nil)
	if got := codes(a.CheckNanoflow(nf("formatDecimal(1.5)"))); len(got) != 0 {
		t.Errorf("nanoflow formatDecimal(value) builds, got %v", got)
	}
	if got := codes(a.CheckNanoflow(nf("formatDecimal(1.5, '#.##')"))); len(got) != 1 {
		t.Errorf("nanoflow formatDecimal(value, format) is CE0117, got %v", got)
	}
	// The flag must not leak into the next microflow the adapter checks.
	if got := codes(a.CheckMicroflow(mf("formatDecimal(1.5, '#.##')"))); len(got) != 0 {
		t.Errorf("microflow formatDecimal(value, format) builds, got %v", got)
	}
	if got := codes(a.CheckMicroflow(mf("formatDecimal(1.5)"))); len(got) != 1 {
		t.Errorf("microflow formatDecimal(value) is CE0117, got %v", got)
	}
}
