// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#2793 (upstream mendixlabs/mxcli#2042): an association written as a
// condition on its own — `[M.Assoc]`, `not(M.Assoc)`, also inside a nested
// predicate — passed check, and mxbuild rejected it with CE0161 in an access
// rule and in a retrieve alike. The path to the entity it leads to is the
// test. Measured on 11.12.6 (security Production): every hit below is CE0161,
// every miss is 0 errors or a different, already-checked form.
func TestXPathBareAssociationTerms_Issue2793(t *testing.T) {
	cases := []struct {
		xpath string
		want  []string
	}{
		{"[not(M.Doc_Org)]", []string{"M.Doc_Org"}},
		{"[M.Doc_Org]", []string{"M.Doc_Org"}},
		{"[M.Doc_Org/M.Org[IsActive = true() and not(M.Org_Holder)]]", []string{"M.Org_Holder"}},
		{"[M.Doc_Org/M.Org[M.Org_Holder]]", []string{"M.Org_Holder"}},
		{"[M.Doc_Org/M.Org/M.Org_Holder]", []string{"M.Doc_Org/M.Org/M.Org_Holder"}},
		{"[Title = 'x'][not(M.Doc_Org)]", []string{"M.Doc_Org"}},
		{"[Title = 'x' or M.Doc_Org]", []string{"M.Doc_Org"}},
		// the legal forms
		{"[not(M.Doc_Org/M.Org)]", nil},
		{"[M.Doc_Org/M.Org]", nil},
		{"[M.Doc_Org/M.Org[not(M.Org_Holder/M.Holder)]]", nil},
		{"[M.Doc_Org = $Org]", nil},
		{"[M.Doc_Org/M.Org/IsActive]", nil},
		{"[IsActive]", nil},
		{"[Title = 'not(M.Doc_Org)']", nil},
		{"[M.Doc_Org = empty]", nil},              // MDL047's own `empty` form, reported by its own matcher
		{"not(M.Doc_Org)", []string{"M.Doc_Org"}}, // a retrieve's constraint without brackets
	}
	for _, c := range cases {
		got := xpathBareAssociationTerms(c.xpath)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.xpath, got, c.want)
		}
	}
}

// The rule reaches check through a microflow retrieve, a page datasource and an
// access rule — the three places mxbuild was measured to reject it.
func TestBareAssociationReachesEveryCheck_Issue2793(t *testing.T) {
	has := func(vs []linter.Violation) bool {
		for _, v := range vs {
			if v.RuleID == "MDL047" && strings.Contains(v.Message, "as a condition") {
				return true
			}
		}
		return false
	}
	build := func(src string) ast.Statement {
		prog, errs := visitor.Build(src)
		if len(errs) > 0 {
			t.Fatalf("parse %q: %v", src, errs)
		}
		return prog.Statements[0]
	}

	mf := build("mdl 1;\ncreate microflow M.F () returns Integer\nbegin\n  retrieve $L from M.Doc where [not(M.Doc_Org)];\n  $n = count($L);\n  return $n;\nend;")
	if !has(ValidateMicroflow(mf.(*ast.CreateMicroflowStmt))) {
		t.Error("a retrieve testing a bare association is not flagged")
	}
	ok := build("mdl 1;\ncreate microflow M.F () returns Integer\nbegin\n  retrieve $L from M.Doc where [not(M.Doc_Org/M.Org)];\n  $n = count($L);\n  return $n;\nend;")
	if has(ValidateMicroflow(ok.(*ast.CreateMicroflowStmt))) {
		t.Error("control: the path to the entity is flagged")
	}

	grant := build("mdl 1;\ngrant read * on entity M.Doc to M.User where [M.Doc_Org/M.Org[not(M.Org_Holder)]];")
	if !has(accessRuleXPathFormViolations(grant.(*ast.GrantEntityAccessStmt), linter.Location{})) {
		t.Error("an access rule testing a bare association is not flagged")
	}

	page := build("mdl 1;\ncreate page M.P (layout: Atlas_Core.Atlas_Default) {\n  listview lv (datasource: database from M.Doc where [not(M.Doc_Org)]) {\n    dynamictext t (content: 'x')\n  }\n};")
	lv := page.(*ast.CreatePageStmtV3).Widgets[0]
	if !has(validateDatasourceXPathAssociationEmpty(lv, "page M.P")) {
		t.Error("a datasource testing a bare association is not flagged")
	}
}
