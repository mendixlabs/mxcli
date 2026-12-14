// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
)

// enumCatalog knows one enumeration, System.EventStatus.
type enumCatalog struct{ catalogStub }

func (enumCatalog) EnumCases(qn string) ([]string, bool) {
	if qn == "System.EventStatus" {
		return []string{"Running", "Completed"}, true
	}
	return nil, false
}

// ako/mxcli#3092: a DECLARE and a RETURN typed as an enumeration were not
// checked at all — primitiveTarget answered Unknown for every enumeration.
// Measured with mx check on 11.14.0: `declare $E enum System.EventStatus =
// 'Completed'` and `return 'Completed'` from a flow returning that enumeration
// are each CE0117; the qualified value builds clean.
func TestEnumDeclareAndReturnTarget_Issue3092(t *testing.T) {
	enumType := func(explicit bool) ast.DataType {
		return ast.DataType{Kind: ast.TypeEnumeration, EnumRef: &ast.QualifiedName{Module: "System", Name: "EventStatus"}, ExplicitEnum: explicit}
	}
	unknownType := ast.DataType{Kind: ast.TypeEnumeration, EnumRef: &ast.QualifiedName{Module: "M", Name: "Thing"}}
	cases := []struct {
		name string
		rt   ast.DataType
		body []ast.MicroflowStatement
		want int
	}{
		{"declare explicit enum = literal", dt(ast.TypeBoolean), []ast.MicroflowStatement{
			&ast.DeclareStmt{Variable: "E", Type: enumType(true), InitialValue: src("'Completed'")},
		}, 1},
		{"declare enum = qualified value", dt(ast.TypeBoolean), []ast.MicroflowStatement{
			&ast.DeclareStmt{Variable: "E", Type: enumType(true), InitialValue: src("System.EventStatus.Completed")},
		}, 0},
		{"return literal from a flow returning the enum (no ExplicitEnum)", enumType(false), []ast.MicroflowStatement{
			&ast.ReturnStmt{Value: src("'Completed'")},
		}, 1},
		{"return qualified value", enumType(false), []ast.MicroflowStatement{
			&ast.ReturnStmt{Value: src("System.EventStatus.Completed")},
		}, 0},
		// A bare qualified name the catalog does not know may be an entity:
		// nothing is checked against it.
		{"return to an unresolved bare name", unknownType, []ast.MicroflowStatement{
			&ast.ReturnStmt{Value: src("'Completed'")},
		}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stmt := &ast.CreateMicroflowStmt{
				Name:       ast.QualifiedName{Module: "M", Name: "F"},
				ReturnType: &ast.MicroflowReturnType{Type: c.rt},
				Body:       c.body,
			}
			r := NewCheckAdapter(&enumCatalog{}).CheckMicroflow(stmt)
			if got := countE009(r); got != c.want {
				t.Errorf("E009 count = %d, want %d: %+v", got, c.want, r.Hints)
			}
		})
	}
}

var _ exprcheck.CatalogReader = (*enumCatalog)(nil)
