// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#3159 — `declare $Account MyModule.Account = …` in an ALTER
// MICROFLOW fragment passed check and exec, and mx check then failed with
// CE0053. The same line in a CREATE is refused by MDL043.
func TestValidateAlterFlow_ObjectDeclare_3159(t *testing.T) {
	cases := []struct {
		name, src string
		want      bool
	}{
		{"object declare in a replacement", `mdl 1;
alter microflow MyModule.ACT_Pick {
  replace log node 'Orders' 'x' with begin
    declare $Account MyModule.Account = if $UseA then $A else $B;
  end;
};`, true},
		{"nested in an if", `mdl 1;
alter microflow MyModule.ACT_Pick {
  insert after log node 'Orders' 'x' begin
    if $UseA then
      declare $Account MyModule.Account = $A;
    end if;
  end;
};`, true},
		// CONTROL: a primitive declare is fine.
		{"primitive declare", `mdl 1;
alter microflow MyModule.ACT_Pick {
  replace log node 'Orders' 'x' with begin
    declare $N Integer = 1;
  end;
};`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prog, errs := visitor.Build(c.src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs[0])
			}
			s := prog.Statements[0].(*ast.AlterFlowStmt)
			got := false
			for _, v := range ValidateAlterFlow(s) {
				if v.RuleID == "MDL043" {
					got = true
				}
			}
			if got != c.want {
				t.Errorf("MDL043 reported = %v, want %v", got, c.want)
			}
		})
	}
}
