// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#2704 (mendixlabs/mxcli#1989): with `preset: true-right-false-down`,
// describe took time that doubled with every nested decision — a chain of 58
// `if … then return …; else if …` never finished. measureIf measured the ELSE
// body twice under IfElseColumn: once as a branch, a result the column
// measurement then replaced, and once as the column. Each nested IF repeated
// both, so a chain of N cost 2^N.
//
// Depth 40 is out of reach for the doubling (2^40) and microseconds for a
// linear measurement, so a deadline tells the two apart without timing noise.
func ifReturnChain(depth int) []ast.MicroflowStatement {
	var body []ast.MicroflowStatement = []ast.MicroflowStatement{&ast.ReturnStmt{}}
	for i := 0; i < depth; i++ {
		body = []ast.MicroflowStatement{&ast.IfStmt{
			Condition: &ast.LiteralExpr{Value: true},
			ThenBody:  []ast.MicroflowStatement{&ast.ReturnStmt{}},
			ElseBody:  body,
			HasElse:   true,
		}}
	}
	return body
}

func TestMeasureColumnElseChainIsLinear_2704(t *testing.T) {
	for _, tc := range []struct {
		name   string
		layout *flowLayout
	}{
		{"column else (the report)", &flowLayout{IfElse: IfElseColumn}},
		{"default (control)", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &layoutMeasurer{varTypes: map[string]string{}, layout: tc.layout}
			done := make(chan Bounds, 1)
			go func() { done <- m.measureStatements(ifReturnChain(40)) }()
			select {
			case b := <-done:
				if b.Width <= 0 || b.Height <= 0 {
					t.Errorf("measured %+v for a 40-decision chain", b)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("measuring a 40-decision chain did not finish in 5s: the cost doubles per nested decision")
			}
		})
	}
}
