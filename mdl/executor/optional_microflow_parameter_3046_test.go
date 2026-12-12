// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3046 (mendixlabs/mxcli#2119): a microflow parameter can be optional
// (IsRequired = false, with a DefaultValue), and callers may leave its argument
// out. describe printed it as a plain `$name: Type` and MDL could not declare
// one, so every rebuild from describe made it required and broke the callers
// (CE0127). `$p: Type optional default <expression>` declares it, describe
// prints it, and a call may leave it out.
package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

const flow3046 = `mdl 1;
create microflow MyFirstModule.ACT_Check3046 ($script: String, $syntaxOnly: Boolean optional default false) returns Boolean
begin
  return $syntaxOnly;
end;
create microflow MyFirstModule.ACT_Caller3046 () returns Boolean
begin
  $R = call microflow MyFirstModule.ACT_Check3046(script = 'x');
  return $R;
end;`

// storedParameter returns IsRequired and DefaultValue of the named parameter.
func storedParameter(t *testing.T, exec *Executor, flow, param string) (bool, string) {
	t.Helper()
	_, raw := mfUnitByName(t, exec, "MyFirstModule", flow)
	var d bson.D
	if err := bson.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	var required, found bool
	var def string
	walkStoredDocs(d, func(x bson.D) {
		if afGet(x, "$Type") == "Microflows$MicroflowParameter" && afGet(x, "Name") == param {
			required, _ = afGet(x, "IsRequired").(bool)
			def, _ = afGet(x, "DefaultValue").(string)
			found = true
		}
	})
	if !found {
		t.Fatalf("parameter %s not stored", param)
	}
	return required, def
}

func TestOptionalMicroflowParameter(t *testing.T) {
	exec, out := openPedAppFixture(t)
	if err := agreeExec(t, exec, flow3046); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if req, def := storedParameter(t, exec, "ACT_Check3046", "syntaxOnly"); req || def != "false" {
		t.Fatalf("stored IsRequired = %v, DefaultValue = %q; want false, \"false\"", req, def)
	}
	if req, _ := storedParameter(t, exec, "ACT_Check3046", "script"); !req {
		t.Errorf("the plain parameter is stored optional")
	}

	d := describeOut(t, exec, "describe microflow MyFirstModule.ACT_Check3046;")
	if !strings.Contains(d, "$syntaxOnly: Boolean optional default false") {
		t.Fatalf("describe does not print the optional parameter:\n%s", d)
	}

	// The rebuild MDL-V1-REBUILD asks for: drop + create from describe.
	out.Reset()
	rebuilt := "mdl 1;\ndrop microflow MyFirstModule.ACT_Check3046;\n" +
		strings.Replace(strings.TrimPrefix(d, "mdl 1;\n"), "create or modify microflow", "create microflow", 1)
	if err := agreeExec(t, exec, rebuilt); err != nil {
		t.Fatalf("rebuild: %v\n%s", err, out.String())
	}
	if req, def := storedParameter(t, exec, "ACT_Check3046", "syntaxOnly"); req || def != "false" {
		t.Errorf("after the rebuild IsRequired = %v, DefaultValue = %q; want false, \"false\"", req, def)
	}
}

func TestParameterDefaultReadsBack(t *testing.T) {
	for expr, want := range map[string]bool{"false": true, "0": true, "'text'": true, "empty": true, "": false} {
		if got := visitor.ParameterDefaultReadsBack(expr); got != want {
			t.Errorf("ParameterDefaultReadsBack(%q) = %v, want %v", expr, got, want)
		}
	}
}
