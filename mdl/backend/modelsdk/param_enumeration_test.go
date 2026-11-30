// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/types"
	genDT "github.com/mendixlabs/mxcli/modelsdk/gen/datatypes"
	genPg "github.com/mendixlabs/mxcli/modelsdk/gen/pages"
	"github.com/mendixlabs/mxcli/modelsdk/mprread"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// An enumeration-typed page or snippet parameter is a DataTypes$EnumerationType
// naming its enumeration by qualified name — Studio Pro 11.17's own storage
// (ako/TestApp Snippet.SnippetPrimitiveParameter: par5, Enumeration
// "Rules.RuleResult"). paramTypeToGen had no arm for it, so the type fell
// through to its String default; MDL could not ask for one anyway.
func TestParamTypeToGen_EnumerationNamesItsEnumeration(t *testing.T) {
	for name, el := range map[string]any{
		"page":    pageParameterToGen(&pages.PageParameter{Name: "E", TypeName: "DataTypes$EnumerationType", EnumerationName: "Rules.RuleResult", IsRequired: true}, &types.ProjectVersion{MajorVersion: 11, MinorVersion: 17}).ParameterType(),
		"snippet": snippetParameterToGen(&pages.SnippetParameter{Name: "E", Type: "DataTypes$EnumerationType", EnumerationName: "Rules.RuleResult"}).ParameterType(),
	} {
		et, ok := el.(*genDT.EnumerationType)
		if !ok {
			t.Errorf("%s: ParameterType is %T, want *datatypes.EnumerationType", name, el)
			continue
		}
		if got := et.EnumerationQualifiedName(); got != "Rules.RuleResult" {
			t.Errorf("%s: Enumeration = %q, want Rules.RuleResult", name, got)
		}
	}
	// Control: a String parameter is still a StringType.
	if _, ok := snippetParameterToGen(&pages.SnippetParameter{Name: "S", Type: "DataTypes$StringType"}).ParameterType().(*genDT.StringType); !ok {
		t.Error("a String parameter no longer writes a StringType")
	}
}

// The read side: the enumeration's name is read back with the $Type, for a
// snippet and for a page, or describe has nothing to print but the $Type.
func TestParameterRead_EnumerationName(t *testing.T) {
	et := genDT.NewEnumerationType()
	et.SetEnumerationQualifiedName("Rules.RuleResult")

	sp := genPg.NewSnippetParameter()
	sp.SetName("par5")
	sp.SetParameterType(et)
	snp := genPg.NewSnippet()
	snp.SetName("S")
	snp.AddParameters(sp)
	got := snippetFromGen(mprread.Unit[*genPg.Snippet]{Element: snp})
	if len(got.Parameters) != 1 || got.Parameters[0].Type != "DataTypes$EnumerationType" || got.Parameters[0].EnumerationName != "Rules.RuleResult" {
		t.Errorf("snippet parameter read = %+v, want EnumerationType naming Rules.RuleResult", got.Parameters)
	}

	pp := genPg.NewPageParameter()
	pp.SetName("e")
	pp.SetParameterType(et)
	pg := genPg.NewPage()
	pg.SetName("P")
	pg.AddParameters(pp)
	page := pageFromGen(pg, "")
	if len(page.Parameters) != 1 || page.Parameters[0].TypeName != "DataTypes$EnumerationType" || page.Parameters[0].EnumerationName != "Rules.RuleResult" {
		t.Errorf("page parameter read = %+v, want EnumerationType naming Rules.RuleResult", page.Parameters)
	}
}
