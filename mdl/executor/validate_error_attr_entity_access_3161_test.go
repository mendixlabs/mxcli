// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#3161 — a microflow that applies entity access may not read an
// attribute of System.Error or System.SoapFault (CE0150). Check passed it and
// the build failed.
func TestValidateMicroflow_ErrorAttributeUnderEntityAccess_3161(t *testing.T) {
	body := func(annotation, read string) string {
		return `mdl 1;
` + annotation + `
create microflow MyModule.ACT_Save ($Order: MyModule.Order)
begin
  commit $Order on error without rollback begin
    log error node 'Orders' 'Failed: {1}' with ({1} = ` + read + `);
    return;
  end error;
end;`
	}
	cases := []struct {
		name, src string
		want      bool
	}{
		{"latestError attribute, applying", body("@applyentityaccess", "$latestError/Message"), true},
		{"latestSoapFault attribute, applying", body("@applyentityaccess", "$latestSoapFault/Code"), true},
		// CONTROLS
		{"not applying", body("", "$latestError/Message"), false},
		{"explicitly not applying", body("@applyentityaccess(false)", "$latestError/Message"), false},
		{"in a string literal", body("@applyentityaccess", "'$latestError/Message'"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prog, errs := visitor.Build(c.src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs[0])
			}
			got := false
			for _, v := range ValidateMicroflow(prog.Statements[0].(*ast.CreateMicroflowStmt)) {
				if v.RuleID == errorAttributeEntityAccessRule {
					got = true
				}
			}
			if got != c.want {
				t.Errorf("%s reported = %v, want %v", errorAttributeEntityAccessRule, got, c.want)
			}
		})
	}
}
