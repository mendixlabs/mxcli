// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// An enumeration-typed page or snippet parameter — `$Status: Enumeration(M.E)`,
// Studio Pro's "Enumeration" parameter type — could not be written: the name
// was resolved as an entity ("entity not found: Rules.RuleResult"), and
// describe printed the stored one as the raw `DataTypes$EnumerationType`, which
// does not re-parse (ako/TestApp Snippet.SnippetPrimitiveParameter par5).
//
// Measured with the bytes this writes: an enumeration PAGE parameter, bound to
// a radio button group, checks at 0 errors on mx 11.16.0 and 11.17.0; an
// enumeration SNIPPET parameter is CE0046 "Invalid data type 'Enumeration
// Snippet.Color'." on 11.16.0 and 0 errors on 11.17.0 — so it falls under the
// pages/snippet_parameter_primitive gate with the other primitives.

func TestBuildSnippetV3_EnumerationParameter(t *testing.T) {
	src := `CREATE SNIPPET Test.S (Params: ( $C: Enumeration(Test.Color) )) {
  RADIOBUTTONS rb (Label: 'C', Attribute: $C)
}`
	_, err := buildSnippetFromMDL(t, src, "11.16.0")
	if err == nil || !strings.Contains(err.Error(), "Invalid data type 'Enumeration Test.Color'") {
		t.Errorf("11.16: err = %v, want the CE0046 refusal quoting mxbuild's caption", err)
	}
	snp, err := buildSnippetFromMDL(t, src, "11.17.0")
	if err != nil {
		t.Fatalf("11.17: %v", err)
	}
	p := snp.Parameters[0]
	if p.Type != "DataTypes$EnumerationType" || p.EnumerationName != "Test.Color" || p.EntityName != "" {
		t.Errorf("11.17: $C = (Type %q, Enumeration %q, Entity %q), want (DataTypes$EnumerationType, Test.Color, \"\")",
			p.Type, p.EnumerationName, p.EntityName)
	}
	rb, ok := snp.Widgets[0].(*pages.RadioButtons)
	if !ok {
		t.Fatalf("widget = %T", snp.Widgets[0])
	}
	if sv := rb.SourceVariable; sv == nil || sv.Variable != "C" || sv.Kind != "snippet" {
		t.Errorf("radio buttons bound %+v, want the snippet parameter $C", sv)
	}

	// A name the project has no enumeration of is refused, not written as a
	// dangling by-name reference.
	_, err = buildSnippetFromMDL(t, strings.Replace(src, "Test.Color", "Test.NoSuchEnum", 1), "11.17.0")
	if err == nil || !strings.Contains(err.Error(), "enumeration Test.NoSuchEnum not found") {
		t.Errorf("unknown enumeration: err = %v, want it refused", err)
	}
}

// A page parameter: typed and named on every version (no gate of its own, as
// for the other primitive page parameters).
func TestBuildPageV3_EnumerationParameter(t *testing.T) {
	prog, errs := visitor.Build(`CREATE PAGE Test.P (Title: 'P', Params: ( $C: Enumeration(Test.Color), $D: Test.Customer )) { }`)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	stmt := prog.Statements[0].(*ast.CreatePageStmtV3)
	pb := newPageBuilder(&mock.MockBackend{IsConnectedFunc: func() bool { return true }}, mkHierarchy(mkModule("Test")), "Test")
	// Only the enumeration parameter: the entity one would need the entity.
	stmt.Parameters = stmt.Parameters[:1]
	page, err := pb.buildPageV3(stmt)
	if err != nil {
		t.Fatalf("buildPageV3: %v", err)
	}
	if p := page.Parameters[0]; p.TypeName != "DataTypes$EnumerationType" || p.EnumerationName != "Test.Color" || p.EntityName != "" {
		t.Errorf("$C = (Type %q, Enumeration %q, Entity %q), want (DataTypes$EnumerationType, Test.Color, \"\")",
			p.TypeName, p.EnumerationName, p.EntityName)
	}
}

// describe prints the type back as `Enumeration(Module.Name)`, for a page
// parameter read from storage and for a snippet parameter's raw BSON. It used
// to print `DataTypes$EnumerationType`.
func TestDescribe_EnumerationParameterType(t *testing.T) {
	if got := pageParamTypeMDL(&pages.PageParameter{TypeName: "DataTypes$EnumerationType", EnumerationName: "Rules.RuleResult"}); got != "Enumeration(Rules.RuleResult)" {
		t.Errorf("page: %q", got)
	}
	got := snippetParamTypeMDL(map[string]any{"$Type": "DataTypes$EnumerationType", "Enumeration": "Rules.RuleResult"})
	if got != "Enumeration(Rules.RuleResult)" {
		t.Errorf("snippet: %q", got)
	}
	// Control: the other primitives and an entity are unchanged.
	if got := snippetParamTypeMDL(map[string]any{"$Type": "DataTypes$StringType"}); got != "String" {
		t.Errorf("String: %q", got)
	}
	if got := pageParamTypeMDL(&pages.PageParameter{EntityName: "M.Order"}); got != "M.Order" {
		t.Errorf("entity: %q", got)
	}
}
