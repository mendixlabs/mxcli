// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// validateImportListUse is MDL-RETRIEVE03 for `import from mapping`
// (ako/mxcli#3002). An import with no range keyword binds what the mapping's
// root yields — a list for a list-rooted mapping — so a later `$Var/Attr` or
// `change $Var` is CE0117 / CE1613 in mx check while check and exec pass.
// Studio Pro's "bind one object" of such a mapping is `single`.
//
// Only a mapping the project already stores is judged: its root shape needs
// the mapping, and one the script creates is not resolved here.
func validateImportListUse(ctx *ExecContext, prog *ast.Program, sc *scriptContext) []error {
	if prog == nil || !ctx.Connected() {
		return nil
	}
	rootIsList := map[string]bool{}
	listRooted := func(qn ast.QualifiedName) bool {
		key := qn.String()
		if v, ok := rootIsList[key]; ok {
			return v
		}
		im, err := ctx.Backend.GetImportMappingByQualifiedName(qn.Module, qn.Name)
		list := false
		if err == nil && im != nil {
			if l, known := types.JsonMappingRootIsList(ctx.Backend, im); known {
				list = l
			} else if len(im.Elements) > 0 && im.Elements[0] != nil {
				list = im.Elements[0].MaxOccurs == -1 || im.Elements[0].MaxOccurs > 1
			}
		}
		rootIsList[key] = list
		return list
	}

	var errs []error
	for i, stmt := range prog.Statements {
		var body []ast.MicroflowStatement
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			body = s.Body
		case *ast.CreateNanoflowStmt:
			body = s.Body
		default:
			continue
		}
		list := map[string]string{} // variable → mapping
		var msgs []string
		reported := map[string]bool{}
		walkListObjectUses(body, func(name string) bool { return list[name] != "" },
			func(_ ast.MicroflowStatement, name string, use listObjectUse) {
				if reported[name] {
					return
				}
				reported[name] = true
				how := "a member path `$" + name + "/…`"
				if use == listUseChange {
					how = "`change $" + name + "`"
				} else if use == listUseXPathOperand {
					how = "an XPath operand"
				}
				msgs = append(msgs, fmt.Sprintf("$%s = import from mapping %s(…) binds a list (the mapping's root "+
					"yields many), so %s cannot take it — mxbuild rejects that with CE0117. To bind one object, "+
					"end the import with `single` (Studio Pro's Force single occurrence) or `first`.",
					name, list[name], how))
			}, nil,
			func(s ast.MicroflowStatement) {
				for _, p := range statementProducedVars(s) {
					delete(list, p.name)
				}
				im, ok := s.(*ast.ImportFromMappingStmt)
				if !ok || im.OutputVariable == "" || im.All || im.First || im.Single ||
					im.LimitExpr != nil || im.OffsetExpr != nil {
					return
				}
				if listRooted(im.Mapping) {
					list[im.OutputVariable] = im.Mapping.String()
				}
			})
		if len(msgs) == 0 {
			continue
		}
		if kind, name, excluded := excludedFlow(stmt); excluded {
			sc.warnExcluded(kind, name, msgs)
			continue
		}
		errs = append(errs, mdlerrors.NewValidationf("statement %d: an import that binds a list is used as "+
			"one object:\n  - %s", i+1, strings.Join(msgs, "\n  - ")))
	}
	return errs
}
