// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
)

// CheckExpression type-checks one expression that is not in a flow — a page's
// visibility or editability condition, a page variable's default — against
// target, with the variables in scope given directly: kinds for the primitive
// ones and entities for the objects (`currentObject` for the enclosing data
// container). doc names the document for the hint's location.
//
// The caller decides which hint codes it reports: the checker's rules were
// written for flows, and only the ones measured on a page should reach a user.
func (c *CheckAdapter) CheckExpression(src, slot, doc string, target exprcheck.TypeKind,
	kinds map[string]exprcheck.TypeKind, entities map[string]string) *Result {
	c.entities = entityScope{vars: entities, assoc: c.assoc}
	c.kinds = kindScope(kinds)
	defer func() { c.entities, c.kinds = nil, nil }()
	r := &Result{}
	c.checkSourceAs(src, slot, doc, target, r)
	return r
}
