// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// `$Status: Enumeration(M.Status)` used to come out of the visitor with
// EntityType = M.Status as well as the enumeration type, "for backward
// compatibility", so every consumer of EntityType — the page builder, alter,
// the reference check — resolved it as an entity: "entity not found:
// M.Status". An explicit enumeration names no entity. A bare `M.Status`, which
// the parser cannot tell from an entity, is still an entity parameter.
func TestPageParameter_ExplicitEnumerationIsNotAnEntity(t *testing.T) {
	param := func(src string) ast.PageParameter {
		t.Helper()
		prog, errs := Build(src)
		if len(errs) > 0 {
			t.Fatalf("parse: %v", errs[0])
		}
		for _, stmt := range prog.Statements {
			switch s := stmt.(type) {
			case *ast.CreatePageStmtV3:
				return s.Parameters[0]
			case *ast.CreateSnippetStmtV3:
				return s.Parameters[0]
			}
		}
		t.Fatal("no page or snippet built")
		return ast.PageParameter{}
	}
	for _, src := range []string{
		`create page M.P (Title: 'P', Params: ( $S: Enumeration(M.Status) )) { };`,
		`create snippet M.S (Params: ( $S: Enumeration(M.Status) )) { };`,
	} {
		p := param(src)
		if p.EntityType.Name != "" {
			t.Errorf("%s: EntityType = %v, want none", src, p.EntityType)
		}
		if p.Type.Kind != ast.TypeEnumeration || !p.Type.ExplicitEnum || p.Type.EnumRef == nil || p.Type.EnumRef.String() != "M.Status" {
			t.Errorf("%s: Type = %+v, want an explicit Enumeration(M.Status)", src, p.Type)
		}
	}
	// Control: a bare qualified name is an entity parameter, as before.
	if p := param(`create page M.P (Title: 'P', Params: ( $C: M.Customer )) { };`); p.EntityType.String() != "M.Customer" {
		t.Errorf("bare M.Customer: EntityType = %v, want M.Customer", p.EntityType)
	}
}
