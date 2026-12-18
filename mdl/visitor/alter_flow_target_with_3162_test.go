// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3162 — describe's handle for an activity with template parameters
// ends in `with ({1} = …)`, and the target grammar stopped at WITH, so the
// handle as printed did not parse.
func TestAlterFlowTarget_WithParameters_3162(t *testing.T) {
	cases := []struct{ src, want string }{
		{`alter microflow MyModule.VAL_Order {
  insert after validation feedback $Order/Email message '{1} is not valid' with ({1} = $Order/Email) begin log info node 'Orders' 'next 1'; end;
};`, `validation feedback $Order/Email message '{1} is not valid' with ({1} = $Order/Email)`},
		{`alter microflow MyModule.VAL_Order {
  replace log node 'Orders' 'Mail {1}' with ({1} = toString($Order/Email)) with begin log info node 'Orders' 'x'; end;
};`, `log node 'Orders' 'Mail {1}' with ({1} = toString($Order/Email))`},
		{`alter microflow MyModule.VAL_Order {
  drop log node 'Orders' 'Mail {1}' with ({1} = $Order/Email);
};`, `log node 'Orders' 'Mail {1}' with ({1} = $Order/Email)`},
		// CONTROL: the plain replace keeps WITH as the keyword.
		{`alter microflow MyModule.VAL_Order {
  replace log node 'Orders' 'x' with begin log info node 'Orders' 'y'; end;
};`, `log node 'Orders' 'x'`},
	}
	for _, c := range cases {
		prog, errs := Build(c.src)
		if len(errs) > 0 {
			t.Errorf("parse %q: %v", c.want, errs[0])
			continue
		}
		s, ok := prog.Statements[0].(*ast.AlterFlowStmt)
		if !ok || len(s.Operations) != 1 {
			t.Errorf("%q: want one alter operation, got %#v", c.want, prog.Statements[0])
			continue
		}
		if got := s.Operations[0].Target; got != c.want {
			t.Errorf("target = %q, want %q", got, c.want)
		}
	}
}
