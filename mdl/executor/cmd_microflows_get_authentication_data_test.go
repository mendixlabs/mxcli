// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// Get Authentication Data (ako/mxcli#3230) builds its action, and describe
// gives the statement back: a fixed point, so describe -> exec keeps the
// activity instead of the "-- Unsupported action" it was.
func TestGetAuthenticationData_BuildAndDescribeRoundTrip(t *testing.T) {
	const stmts = `$AuthenticationData = get authentication data AuthDoc.AuthExample2;
$Other = get authentication data AuthDoc.AuthExample1 on error continue;`
	header := "create microflow M.ACT_Auth ()\nbegin\n"
	described, oc := describeFold(t, header+"  "+strings.ReplaceAll(stmts, "\n", "\n  ")+"\nend;")

	var got []*microflows.GetAuthenticationDataAction
	for _, obj := range oc.Objects {
		if aa, ok := obj.(*microflows.ActionActivity); ok {
			if a, ok := aa.Action.(*microflows.GetAuthenticationDataAction); ok {
				got = append(got, a)
			}
		}
	}
	if len(got) != 2 {
		t.Fatalf("got %d Get Authentication Data actions, want 2", len(got))
	}
	if a := got[0]; a.Authentication != "AuthDoc.AuthExample2" || a.OutputVariable != "AuthenticationData" ||
		a.ErrorHandlingType != microflows.ErrorHandlingTypeRollback {
		t.Errorf("first action %+v (Rollback is Studio Pro's stored default)", a)
	}
	if got[1].ErrorHandlingType != microflows.ErrorHandlingTypeContinue {
		t.Errorf("second action error handling %q", got[1].ErrorHandlingType)
	}

	for _, line := range strings.Split(stmts, "\n") {
		if !strings.Contains(described, line) {
			t.Errorf("describe lost %q\n got:\n%s", line, described)
		}
	}
	again, _ := describeFold(t, header+described+"\nend;")
	if again != described {
		t.Errorf("describe is not a fixed point\nfirst:\n%s\n\nsecond:\n%s", described, again)
	}
}

// The output is an object of System.AuthenticationData, so a later statement
// can read its members.
func TestGetAuthenticationData_TypesItsOutput(t *testing.T) {
	prog, errs := visitor.Build(`create microflow M.F () begin
  $AuthenticationData = get authentication data AuthDoc.AuthExample2;
end;`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	fb := &flowBuilder{varTypes: map[string]string{}, declaredVars: map[string]string{}}
	fb.validateStatements(prog.Statements[0].(*ast.CreateMicroflowStmt).Body)
	if got := fb.varTypes["AuthenticationData"]; got != "System.AuthenticationData" {
		t.Errorf("$AuthenticationData typed %q, want System.AuthenticationData", got)
	}
}

func TestGetAuthenticationDataIsGatedOn1118(t *testing.T) {
	prog, errs := visitor.Build(`create microflow M.F () begin
  $AuthenticationData = get authentication data AuthDoc.AuthExample2;
end;`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	var names []string
	for _, g := range statementVersionGates(prog.Statements[0]) {
		names = append(names, g.area+"/"+g.name)
	}
	if !strings.Contains(strings.Join(names, ","), "integration/get_authentication_data") {
		t.Errorf("gates %v", names)
	}
}

// mx check 11.18 (ako/TestApp): `on error continue` on Get Authentication Data
// is CE6035 "Error handling type is not supported". check refuses it first.
func TestGetAuthenticationData_RefusesContinue(t *testing.T) {
	out := checkMicroflowBodyForTest(t, "$D = get authentication data AuthDoc.AuthExample1 on error continue;")
	if !strings.Contains(out, "MDL076") {
		t.Errorf("want MDL076, got:\n%s", out)
	}
	// CONTROL: the default handling.
	if out := checkMicroflowBodyForTest(t, "$D = get authentication data AuthDoc.AuthExample1;"); strings.Contains(out, "MDL076") {
		t.Errorf("default error handling reported:\n%s", out)
	}
}

// mx check 11.18 (ako/TestApp): naming a document that does not exist is
// CE1613 "The selected authentication (Beta) 'AuthDoc.Nope' no longer
// exists." check --references reports it first; one the script creates is
// not missing.
func TestGetAuthenticationData_UnknownDocument(t *testing.T) {
	ctx, _, _, _ := authCtxOut(t, storedBasic())
	errs := func(script string) string {
		prog, perrs := visitor.Build(script)
		if len(perrs) > 0 {
			t.Fatal(perrs)
		}
		sc := newScriptContext()
		sc.collectDefinitions(prog)
		var body []ast.MicroflowStatement
		for _, st := range prog.Statements {
			if mf, ok := st.(*ast.CreateMicroflowStmt); ok {
				body = mf.Body
			}
		}
		return strings.Join(validateFlowBodyReferences(ctx, body, sc), "\n")
	}
	const flow = "create microflow AuthDoc.MF () begin $D = get authentication data AuthDoc.%s; end;"
	if got := errs(strings.Replace(flow, "%s", "Nope", 1)); !strings.Contains(got, "authentication not found: AuthDoc.Nope") ||
		!strings.Contains(got, "CE1613") {
		t.Errorf("unknown document: got %q", got)
	}
	// CONTROLS: a stored document, and one the script creates first.
	if got := errs(strings.Replace(flow, "%s", "AuthExample1", 1)); got != "" {
		t.Errorf("stored document reported: %s", got)
	}
	created := "create authentication AuthDoc.New basic (Username: @AuthDoc.User, Password: @AuthDoc.Pass);\n" +
		strings.Replace(flow, "%s", "New", 1)
	if got := errs(created); got != "" {
		t.Errorf("document the script creates reported: %s", got)
	}
}
