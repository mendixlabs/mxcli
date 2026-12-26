// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// invalidElementNameRule: a model element named with characters Mendix does
// not allow in a name (CE7247).
const invalidElementNameRule = "MDL145"

// validElementName is Mendix's name grammar. Measured on MxBuild 11.18.0
// (check-gap f260), one element per case: a name starting with a digit
// (`1abc`), or holding a dash, a space or a non-ASCII letter (`a-b`, `a b`,
// `café`, `Ünit`), is CE7247 "The name '1abc' is not valid. Names should start
// with a letter or underscore and can only contain letters, digits and
// underscores." — on an attribute (created or added by `alter entity`), an
// entity (created or renamed), an association, an enumeration and its values,
// a constant, a module, a microflow, a nanoflow, a page, a snippet, a workflow
// and a Java action. `_abc1`, `_E`, `_M`, `_a` and `a1b` build. Quoting only
// gets the name past the MDL parser; the platform checks the name itself.
var validElementName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// validateElementNames reports each name a statement gives an element that
// Mendix's name grammar rejects (MDL145).
func validateElementNames(stmt ast.Statement) []linter.Violation {
	var out []linter.Violation
	check := func(kind, name string, loc linter.Location) {
		if name == "" || validElementName.MatchString(name) {
			return
		}
		out = append(out, linter.Violation{
			RuleID:   invalidElementNameRule,
			Severity: linter.SeverityError,
			Message: fmt.Sprintf("%s name '%s' is not a valid Mendix name — mxbuild reports CE7247 \"The name '%s' "+
				"is not valid. Names should start with a letter or underscore and can only contain letters, "+
				"digits and underscores.\", quoted or not", kind, name, name),
			Location:   loc,
			Suggestion: "Start the name with a letter or an underscore, and use only ASCII letters, digits and underscores.",
		})
	}
	doc := func(kind string, qn ast.QualifiedName) {
		check(kind, qn.Name, linter.Location{Module: qn.Module, DocumentType: kind, DocumentName: qn.Name})
	}
	switch s := stmt.(type) {
	case *ast.CreateModuleStmt:
		check("module", s.Name, linter.Location{Module: s.Name})
	case *ast.CreateEntityStmt:
		doc("entity", s.Name)
		for _, a := range s.Attributes {
			check("attribute", a.Name, linter.Location{Module: s.Name.Module, DocumentType: "entity", DocumentName: s.Name.Name})
		}
	case *ast.CreateViewEntityStmt:
		doc("entity", s.Name)
	case *ast.AlterEntityStmt:
		loc := linter.Location{Module: s.Name.Module, DocumentType: "entity", DocumentName: s.Name.Name}
		if s.Attribute != nil {
			check("attribute", s.Attribute.Name, loc)
		}
		check("attribute", s.NewName, loc)
	case *ast.CreateAssociationStmt:
		doc("association", s.Name)
	case *ast.CreateEnumerationStmt:
		doc("enumeration", s.Name)
		for _, v := range s.Values {
			check("enumeration value", v.Name, linter.Location{Module: s.Name.Module, DocumentType: "enumeration", DocumentName: s.Name.Name})
		}
	case *ast.CreateConstantStmt:
		doc("constant", s.Name)
	case *ast.CreateMicroflowStmt:
		doc("microflow", s.Name)
	case *ast.CreateNanoflowStmt:
		doc("nanoflow", s.Name)
	case *ast.CreatePageStmtV3:
		doc("page", s.Name)
	case *ast.CreateSnippetStmtV3:
		doc("snippet", s.Name)
	case *ast.CreateWorkflowStmt:
		doc("workflow", s.Name)
	case *ast.CreateJavaActionStmt:
		doc("java action", s.Name)
	case *ast.RenameStmt:
		// Only the kinds whose names were measured; a mapping or a JSON
		// structure was not.
		kind, measured := renamedNameKinds[s.ObjectType]
		if measured {
			check(kind, s.NewName, linter.Location{Module: s.Name.Module, DocumentType: kind, DocumentName: s.Name.Name})
		}
	}
	return out
}

// renamedNameKinds maps a rename's object type to the element kind whose name
// grammar was measured (see validElementName).
var renamedNameKinds = map[string]string{
	"module": "module", "entity": "entity", "association": "association", "enumeration": "enumeration",
	"constant": "constant", "microflow": "microflow", "nanoflow": "nanoflow", "page": "page",
	"snippet": "snippet", "workflow": "workflow", "javaaction": "java action",
}
