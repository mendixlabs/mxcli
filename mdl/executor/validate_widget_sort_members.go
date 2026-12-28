// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
)

// validateWidgetSortMembers reports a database source's `sort by` naming an
// attribute its entity does not have (check-gap sweep 9 f209 f210). Measured on
// MxBuild 11.16.1, each CE1613 "The selected attribute 'Sp.Item.Nope' no
// longer exists.": a data grid and a list view sorted by an unknown attribute,
// written bare or qualified, ascending or descending, with or without a
// constraint; sorting by an attribute the entity has is clean.
//
// Only an attribute of the source entity itself is judged: a sort over an
// association, an implicit member (id, createdDate, changedDate, also when
// written bare under its declared AutoCreatedDate spelling) and anything
// the member resolver cannot establish are left alone.
func validateWidgetSortMembers(ctx *ExecContext, prog *ast.Program) []error {
	if prog == nil || !ctx.Connected() {
		return nil
	}
	sc := newScriptContext()
	sc.collectDefinitions(prog)
	_, resolve := scriptXPathResolver(ctx, sc)
	var errs []error
	for _, stmt := range prog.Statements {
		forEachWidget(stmt, func(w *ast.WidgetV3, where string) {
			ds := w.GetDataSource()
			if ds == nil || len(ds.OrderBy) == 0 || !strings.EqualFold(ds.Type, "database") {
				return
			}
			entityQN := ds.Reference
			if entityQN == "" || !strings.Contains(entityQN, ".") {
				return
			}
			for _, o := range ds.OrderBy {
				if len(o.Associations) > 0 {
					continue
				}
				attr := o.Attribute
				if strings.Contains(attr, ".") {
					// A qualified sort names the source entity's attribute, or
					// something this check does not follow.
					if !strings.HasPrefix(strings.ToLower(attr), strings.ToLower(entityQN)+".") {
						continue
					}
					attr = attr[len(entityQN)+1:]
				}
				if attr == "" || strings.Contains(attr, ".") {
					continue
				}
				// The page writer stores a bare audit-member name under its
				// system spelling (storedSystemMemberName), so `sort by
				// CreatedDate` — the name an AutoCreatedDate member is declared
				// under — is written as `createdDate` (ako/mxcli#3296). Judge the
				// name that will be stored, not the one written.
				if !strings.Contains(o.Attribute, ".") {
					attr = storedSystemMemberName(attr)
				}
				if xpathImplicitMembers[attr] {
					continue
				}
				if resolve(entityQN, attr) != memberMissing {
					continue
				}
				errs = append(errs, mdlerrors.NewValidation(fmt.Sprintf(
					"%s: `sort by %s` names an attribute %s does not have — mxbuild reports CE1613 \"The selected "+
						"attribute '%s.%s' no longer exists.\"", where, o.Attribute, entityQN, entityQN, attr)))
			}
		})
	}
	return errs
}
