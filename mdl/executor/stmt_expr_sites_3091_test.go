// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	mdlast "github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#3091 (mendixlabs/mxcli#2153): an undefined variable or an unknown
// function in a call-microflow argument passed check, while the same slip in a
// declare was refused as MDL098 / MDL044 — the call's arguments were not in
// checkStmtExprFunctions' list of expression sites.
func TestCallArgumentNamesAreResolved_Issue3091(t *testing.T) {
	vs := violationsForMicroflowSource(t, `create microflow Ck.T ($Str: String) returns Boolean
begin
  $u = call microflow Ck.Callee (A = $NoSuchVarA, B = noSuchFnB($Str));
  $v = call java action Ck.Action (A = noSuchFnC($Str));
  show page Ck.Page ($P = $NoSuchVarD);
  return true;
end;`)
	all := ruleMessages(vs, "MDL098", "MDL044")
	for _, want := range []string{"$NoSuchVarA", "noSuchFnB", "noSuchFnC", "$NoSuchVarD"} {
		if !strings.Contains(all, want) {
			t.Errorf("no MDL098/MDL044 names %s; got:\n%s", want, all)
		}
	}
}

// CONTROL: defined variables and real functions in the same places pass.
func TestCallArgumentValidNamesPass_Issue3091(t *testing.T) {
	vs := violationsForMicroflowSource(t, `create microflow Ck.T ($Str: String) returns Boolean
begin
  $u = call microflow Ck.Callee (A = $Str, B = length($Str));
  $v = call java action Ck.Action (A = toLowerCase($Str));
  show page Ck.Page ($P = $Str);
  return true;
end;`)
	if all := ruleMessages(vs, "MDL098", "MDL044"); all != "" {
		t.Errorf("unexpected report on valid arguments:\n%s", all)
	}
}

// A send rest request holds its parameter values as expression TEXT, which
// the structural test cannot fill; this is its case.
func TestSendRestRequestParametersAreChecked_Issue3091(t *testing.T) {
	v := &microflowValidator{docType: "microflow", definedVars: map[string]bool{"str": true}, undefinedReported: map[string]bool{}}
	v.checkStmtExprFunctions(&mdlast.SendRestRequestStmt{
		Operation: mdlast.QualifiedName{Module: "Ck", Name: "Svc.Op"},
		Parameters: []mdlast.SendRestParamDef{
			{Name: "a", Expression: "noSuchFnE($Str)"},
			{Name: "b", Expression: "$NoSuchVarF"},
			{Name: "c", Expression: "length($Str)"},
		},
	})
	all := ruleMessages(v.violations, "MDL098", "MDL044")
	for _, want := range []string{"noSuchFnE", "$NoSuchVarF"} {
		if !strings.Contains(all, want) {
			t.Errorf("no MDL098/MDL044 names %s; got:\n%s", want, all)
		}
	}
	if strings.Contains(all, "'$c'") {
		t.Errorf("the valid parameter was reported:\n%s", all)
	}
}

func ruleMessages(vs []linter.Violation, rules ...string) string {
	var msgs []string
	for _, v := range vs {
		for _, r := range rules {
			if v.RuleID == r {
				msgs = append(msgs, v.RuleID+": "+v.Message)
			}
		}
	}
	return strings.Join(msgs, "\n")
}

// exprSiteStatements is every microflow statement type, one zero value each.
// TestEveryStatementExpressionIsChecked fails when the ast package declares a
// statement type missing here, so a new statement is not silently unchecked.
var exprSiteStatements = []mdlast.MicroflowStatement{
	&mdlast.AddToListStmt{}, &mdlast.AggregateListStmt{}, &mdlast.BreakStmt{},
	&mdlast.CallExternalActionStmt{}, &mdlast.CallJavaActionStmt{}, &mdlast.CallJavaScriptActionStmt{},
	&mdlast.CallMLModelStmt{}, &mdlast.CallMicroflowStmt{}, &mdlast.CallNanoflowStmt{},
	&mdlast.CallWebServiceStmt{}, &mdlast.CallWorkflowStmt{}, &mdlast.CastObjectStmt{},
	&mdlast.ChangeObjectStmt{}, &mdlast.ClearListStmt{}, &mdlast.ClosePageStmt{},
	&mdlast.ContinueStmt{}, &mdlast.CreateListStmt{}, &mdlast.CreateObjectStmt{},
	&mdlast.DeclareStmt{}, &mdlast.DeleteObjectStmt{}, &mdlast.DownloadFileStmt{},
	&mdlast.EnumSplitStmt{}, &mdlast.ExecuteDatabaseQueryStmt{}, &mdlast.ExportToMappingStmt{},
	&mdlast.ExternalObjectStmt{}, &mdlast.GetWorkflowActivityRecordsStmt{}, &mdlast.GetWorkflowDataStmt{},
	&mdlast.GetWorkflowsStmt{}, &mdlast.IfStmt{}, &mdlast.ImportFromMappingStmt{},
	&mdlast.IncrementCounterStmt{}, &mdlast.InheritanceSplitStmt{}, &mdlast.JoinStmt{},
	&mdlast.ListOperationStmt{}, &mdlast.LockWorkflowStmt{}, &mdlast.LogStmt{},
	&mdlast.LoopStmt{}, &mdlast.MergeStmt{}, &mdlast.MfCommitStmt{},
	&mdlast.MfSetStmt{}, &mdlast.NotifyWorkflowStmt{}, &mdlast.OpenUserTaskStmt{},
	&mdlast.OpenWorkflowStmt{}, &mdlast.RaiseErrorStmt{}, &mdlast.RemoveFromListStmt{},
	&mdlast.RestCallStmt{}, &mdlast.RetrieveStmt{}, &mdlast.ReturnStmt{},
	&mdlast.RollbackStmt{}, &mdlast.SendEmailStmt{}, &mdlast.SendRestRequestStmt{},
	&mdlast.SetGaugeStmt{}, &mdlast.SetTaskOutcomeStmt{}, &mdlast.ShowHomePageStmt{},
	&mdlast.ShowMessageStmt{}, &mdlast.ShowPageStmt{}, &mdlast.SynchronizeStmt{},
	&mdlast.TransformJsonStmt{}, &mdlast.UnlockWorkflowStmt{}, &mdlast.ValidationFeedbackStmt{},
	&mdlast.WhileStmt{}, &mdlast.WorkflowOperationStmt{},
}

// exprSiteExempt are the Expression-typed fields that are not Mendix
// expressions, so MDL044/MDL098 must not judge them. Every entry says why.
var exprSiteExempt = map[string]string{
	// XPath, with its own function set; the retrieve checks judge it.
	"RetrieveStmt.Where": "XPath constraint, not an expression",
	// What a nested list operation left behind; MDL-LISTOP02 reports it.
	"ListOperationStmt.UnresolvedOperands[].Expr": "MDL-LISTOP02 reports the nested operand",
	"AggregateListStmt.UnresolvedOperands[].Expr": "MDL-LISTOP02 reports the nested operand",
	// ako/mxcli#3080 adds the list operations' own expressions.
	"ListOperationStmt.Condition":    "ako/mxcli#3080",
	"ListOperationStmt.OffsetExpr":   "ako/mxcli#3080",
	"ListOperationStmt.LimitExpr":    "ako/mxcli#3080",
	"AggregateListStmt.Expression":   "ako/mxcli#3080",
	"AggregateListStmt.InitialValue": "ako/mxcli#3080",
}

// TestEveryStatementExpressionIsChecked is the structural guard behind
// #1033, #2199, #2408 and #3091 — each the same omission from
// checkStmtExprFunctions. Every Expression slot of every statement type gets a
// call to a distinct unknown function, and MDL044 must name each one.
func TestEveryStatementExpressionIsChecked(t *testing.T) {
	// 1. The list above is every statement type the ast package declares.
	declared := declaredMicroflowStatementTypes(t)
	listed := map[string]bool{}
	for _, s := range exprSiteStatements {
		listed[reflect.TypeOf(s).Elem().Name()] = true
	}
	for _, name := range declared {
		if !listed[name] {
			t.Errorf("ast.%s is a microflow statement missing from exprSiteStatements — add it here and, "+
				"if it holds expressions, to checkStmtExprFunctions", name)
		}
	}

	// 2. Every expression slot is walked.
	for _, proto := range exprSiteStatements {
		typeName := reflect.TypeOf(proto).Elem().Name()
		stmt := reflect.New(reflect.TypeOf(proto).Elem())
		var sites []string
		fillExpressionSlots(stmt.Elem(), typeName, &sites)
		if len(sites) == 0 {
			continue
		}
		v := &microflowValidator{docType: "microflow"}
		v.checkStmtExprFunctions(stmt.Interface().(mdlast.MicroflowStatement))
		got := ruleMessages(v.violations, "MDL044")
		for i, site := range sites {
			fn := fmt.Sprintf("zzNoSuchFn%d", i)
			_, exempt := exprSiteExempt[site]
			named := strings.Contains(got, fn+"()")
			switch {
			case exempt && named:
				t.Errorf("%s is exempt (%s) but was judged", site, exprSiteExempt[site])
			case !exempt && !named:
				t.Errorf("%s is an expression checkStmtExprFunctions does not walk — add it there", site)
			}
		}
	}
}

var (
	exprIface = reflect.TypeOf((*mdlast.Expression)(nil)).Elem()
	stmtIface = reflect.TypeOf((*mdlast.MicroflowStatement)(nil)).Elem()
)

// fillExpressionSlots puts `zzNoSuchFn<i>()` in every Expression slot reachable
// from rv (allocating pointers and one element of each slice), recording each
// slot's path. Nested bodies and error handlers are other statements.
func fillExpressionSlots(rv reflect.Value, path string, sites *[]string) {
	t := rv.Type()
	switch {
	case t == exprIface:
		rv.Set(reflect.ValueOf(mdlast.Expression(&mdlast.FunctionCallExpr{Name: fmt.Sprintf("zzNoSuchFn%d", len(*sites))})))
		*sites = append(*sites, path)
		return
	case t == reflect.TypeOf((*mdlast.ErrorHandlingClause)(nil)):
		return
	}
	switch t.Kind() {
	case reflect.Pointer:
		if t.Elem().Kind() != reflect.Struct || !hasExpressionSlot(t.Elem(), map[reflect.Type]bool{}) {
			return
		}
		rv.Set(reflect.New(t.Elem()))
		fillExpressionSlots(rv.Elem(), path, sites)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if t.Field(i).IsExported() {
				fillExpressionSlots(rv.Field(i), path+"."+t.Field(i).Name, sites)
			}
		}
	case reflect.Slice:
		if t.Elem() == stmtIface || !hasExpressionSlot(t.Elem(), map[reflect.Type]bool{}) {
			return
		}
		rv.Set(reflect.MakeSlice(t, 1, 1))
		fillExpressionSlots(rv.Index(0), path+"[]", sites)
	}
}

func hasExpressionSlot(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t == exprIface {
		return true
	}
	if seen[t] || t == stmtIface || t == reflect.TypeOf(mdlast.ErrorHandlingClause{}) {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice:
		return hasExpressionSlot(t.Elem(), seen)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if t.Field(i).IsExported() && hasExpressionSlot(t.Field(i).Type, seen) {
				return true
			}
		}
	}
	return false
}

// declaredMicroflowStatementTypes reads the ast package's source for every type
// with an isMicroflowStatement method.
func declaredMicroflowStatementTypes(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../ast/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot list ../ast: %v", err)
	}
	var names []string
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "isMicroflowStatement" || fn.Recv == nil || len(fn.Recv.List) != 1 {
				continue
			}
			if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
				if id, ok := star.X.(*ast.Ident); ok {
					names = append(names, id.Name)
				}
			}
		}
	}
	sort.Strings(names)
	if len(names) < 40 {
		t.Fatalf("found only %d statement types in ../ast — the scan is broken", len(names))
	}
	return names
}
