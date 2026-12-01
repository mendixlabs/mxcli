// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// #2713: the executor keeps the stored delete behaviour when the statement does
// not state one, so the visitor must say whether it did — DeleteKeepReferences
// is the zero value and cannot tell "unstated" from "on delete set null".
func TestCreateAssociation_DeleteBehaviourStated(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"unstated", `create or modify association M.A_B from M.A to M.B;`, false},
		{"on delete", `create or modify association M.A_B from M.A to M.B on delete set null;`, true},
		{"on delete restrict + message", `create or modify association M.A_B from M.A to M.B on delete restrict error_message 'no';`, true},
		{"delete_behavior", `create or modify association M.A_B from M.A to M.B delete_behavior cascade;`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, errs := Build(tc.src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs)
			}
			stmt := prog.Statements[0].(*ast.CreateAssociationStmt)
			if stmt.DeleteBehaviorSet != tc.want {
				t.Errorf("DeleteBehaviorSet = %v, want %v", stmt.DeleteBehaviorSet, tc.want)
			}
		})
	}
}
