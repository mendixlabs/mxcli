// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// `$R = call microflow …` onto an existing $R is lowered by the visitor into a
// call into a fresh variable and a Change variable (ako/mxcli#1257). These
// tests build the lowered flow: the primitive and list shapes write a call and
// a Change variable / Change list (mx check 11.17.0: 0 errors), and the shapes
// Mendix cannot re-assign — an object, a different type — are refused in terms
// of the call, never written (they were CE7247 / CE0117).

const reassignCallees = `create microflow M.Sub ($N: integer) returns integer begin return $N; end;
create microflow M.Str () returns string begin return 'a'; end;
create microflow M.Obj () returns M.E begin $E = create M.E; return $E; end;
create microflow M.Items () returns list of M.E begin retrieve $L from M.E; return $L; end;
`

func buildReassignFlow(t *testing.T, body string) (*flowBuilder, *microflows.MicroflowObjectCollection) {
	t.Helper()
	prog := parseMDL(t, reassignCallees+"create microflow M.Main () begin\n"+body+"\nend;")
	flows := map[string]*selfFlow{}
	var main *ast.CreateMicroflowStmt
	for _, st := range prog.Statements {
		if c, ok := st.(*ast.CreateMicroflowStmt); ok {
			declareScriptFlow(flows, false, c.Name, c.ReturnType)
			main = c
		}
	}
	fb := &flowBuilder{
		posX:         100,
		posY:         100,
		spacing:      HorizontalSpacing,
		measurer:     &layoutMeasurer{},
		varTypes:     map[string]string{},
		declaredVars: map[string]string{},
		scriptFlows:  flows,
	}
	return fb, fb.buildFlowGraph(main.Body, main.ReturnType)
}

func reassignActions(oc *microflows.MicroflowObjectCollection) []microflows.MicroflowAction {
	var out []microflows.MicroflowAction
	for _, o := range oc.Objects {
		if a, ok := o.(*microflows.ActionActivity); ok {
			out = append(out, a.Action)
		}
	}
	return out
}

func TestCallReassignmentWritesCallAndChangeVariable_1257(t *testing.T) {
	fb, oc := buildReassignFlow(t, `  $R = call microflow M.Sub(N = 1);
  $R = call microflow M.Sub(N = $R);`)
	if len(fb.errors) > 0 {
		t.Fatalf("unexpected errors: %v", fb.errors)
	}
	acts := reassignActions(oc)
	if len(acts) != 3 {
		t.Fatalf("got %d actions %#v, want call, call, change variable", len(acts), acts)
	}
	if c, ok := acts[1].(*microflows.MicroflowCallAction); !ok || c.ResultVariableName != "R2" {
		t.Errorf("second action = %#v, want a call into R2", acts[1])
	}
	if cv, ok := acts[2].(*microflows.ChangeVariableAction); !ok || cv.VariableName != "R" || cv.Value != "$R2" {
		t.Errorf("third action = %#v, want change $R = $R2", acts[2])
	}
}

func TestCallReassignmentOfListWritesChangeListReplace_1257(t *testing.T) {
	fb, oc := buildReassignFlow(t, `  $L = call microflow M.Items();
  $L = call microflow M.Items();`)
	if len(fb.errors) > 0 {
		t.Fatalf("unexpected errors: %v", fb.errors)
	}
	acts := reassignActions(oc)
	if cl, ok := acts[len(acts)-1].(*microflows.ChangeListAction); !ok || cl.ChangeVariable != "L" || cl.Type != microflows.ChangeListTypeSet {
		t.Errorf("last action = %#v, want a Change list Replace of $L", acts[len(acts)-1])
	}
}

func TestCallReassignmentRefusesObjectAndTypeMismatch_1257(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"object": {`  $O = call microflow M.Obj();
  $O = call microflow M.Obj();`, "'$O = call microflow M.Obj' cannot re-assign '$O' (M.E)"},
		"integer from string": {`  declare $R integer = 0;
  $R = call microflow M.Str();`, "the variable is Integer and the call returns String"},
		"list from integer": {`  $L = call microflow M.Items();
  $L = call microflow M.Sub(N = 1);`, "the variable is List of M.E and the call returns Integer"},
	} {
		t.Run(name, func(t *testing.T) {
			fb, _ := buildReassignFlow(t, tc.body)
			if got := strings.Join(fb.errors, "\n"); !strings.Contains(got, tc.want) {
				t.Fatalf("errors = %q, want %q", got, tc.want)
			}
		})
	}
}

// Integer into a Decimal is a widening Mendix applies itself (measured clean).
func TestCallReassignmentAcceptsWidening_1257(t *testing.T) {
	fb, _ := buildReassignFlow(t, `  declare $D decimal = 0;
  $D = call microflow M.Sub(N = 1);`)
	if len(fb.errors) > 0 {
		t.Fatalf("unexpected errors: %v", fb.errors)
	}
}

// The script that was refused as MDL063/CE0111 now passes the check-time
// validator, while a duplicate the lowering does not cover still fails.
func TestCallReassignmentPassesMDL063_1257(t *testing.T) {
	prog := parseMDL(t, `create microflow M.Main () returns integer begin
  $R = call microflow M.Sub(N = 1);
  $R = call microflow M.Sub(N = $R);
  return $R;
end;`)
	if got := mdl063(ValidateMicroflow(prog.Statements[0].(*ast.CreateMicroflowStmt))); len(got) != 0 {
		t.Fatalf("MDL063 = %v, want none for a re-assignment", got)
	}
	control := parseMDL(t, `create microflow M.Main ($c: boolean) begin
  if $c then
    $R = call microflow M.Sub(N = 1);
  end if;
  $R = call microflow M.Sub(N = 2);
end;`)
	if got := mdl063(ValidateMicroflow(control.Statements[0].(*ast.CreateMicroflowStmt))); len(got) != 1 {
		t.Fatalf("MDL063 = %v, want the out-of-scope duplicate still reported", got)
	}
}

// A void microflow or nanoflow call declares nothing (#953): two `$N = call …`
// to void flows are two inert names, measured clean, and must not become a
// Change variable reading the second (CE0109). The visitor cannot tell; the
// builder and the validators, which know the callee, undo the lowering.
const voidReassign = `create nanoflow P.Refresh ($Message: String) begin log info node 'P' $Message; end;
create nanoflow P.Twice () begin
  $N = call nanoflow P.Refresh(Message = 'a');
  $N = call nanoflow P.Refresh(Message = 'b');
end;`

func TestVoidCallReassignmentIsNotAChangeVariable_1257(t *testing.T) {
	prog := parseMDL(t, voidReassign)
	twice := prog.Statements[1].(*ast.CreateNanoflowStmt)
	if _, lowered := twice.Body[2].(*ast.MfSetStmt); !lowered {
		t.Fatalf("precondition: the visitor lowers syntactically, body = %#v", twice.Body)
	}

	// Validators: no MDL093 for the inert $N2 the lowering would read.
	if v, ok := violationsByRule(validateNanoflowWith(twice, newVoidCodeActions(prog, nil)))["MDL093"]; ok {
		t.Errorf("MDL093 reported for two void calls: %v", v)
	}

	// Builder: two calls, no Change variable.
	flows := map[string]*selfFlow{}
	for _, st := range prog.Statements {
		if c, ok := st.(*ast.CreateNanoflowStmt); ok {
			declareScriptFlow(flows, true, c.Name, c.ReturnType)
		}
	}
	fb := &flowBuilder{posX: 100, posY: 100, spacing: HorizontalSpacing, measurer: &layoutMeasurer{},
		varTypes: map[string]string{}, declaredVars: map[string]string{}, scriptFlows: flows}
	for _, a := range reassignActions(fb.buildFlowGraph(twice.Body, nil)) {
		if _, ok := a.(*microflows.ChangeVariableAction); ok {
			t.Fatalf("a Change variable was written for a void call: %#v", a)
		}
	}
	if len(fb.errors) > 0 {
		t.Fatalf("unexpected errors: %v", fb.errors)
	}
}
