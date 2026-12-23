// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// An `open link $currentObject/Attr` action reads the address from a String
// attribute. Found by check-gap sweep 10 (f219), measured on MxBuild 11.18.0,
// one project per case:
//
//	String attribute         clean
//	Integer attribute        CE7247 "Only attributes of type String are allowed here."
//	Decimal attribute        CE7247
//	Boolean attribute        CE7247
//	Enumeration attribute    CE7247
//
// check -p and exec accepted every rejected case. Only the measured kinds are
// reported; an attribute this index cannot resolve, or an object it cannot
// place, is left unjudged.
var openLinkRejectedKinds = map[string]bool{"Integer": true, "Decimal": true, "Boolean": true, "Enumeration": true}

func (v *attributeScopeValidator) checkOpenLinkAttribute(w *ast.WidgetV3, enclosing, row dataContext) {
	for _, na := range widgetAllActions(w) {
		a := na.Action
		if a == nil || !strings.EqualFold(a.Type, "openLink") || a.LinkAttribute == "" {
			continue
		}
		entity := ""
		if a.LinkVariable == "" || isContextArgument(a.LinkVariable) {
			ctx := enclosing
			if isRowAction(w, na.Property) {
				ctx = row
			}
			if ctx.unresolved || len(ctx.entities) == 0 {
				continue
			}
			entity = ctx.entities[len(ctx.entities)-1]
		} else {
			entity = v.paramEntity(strings.TrimPrefix(a.LinkVariable, "$"))
		}
		if entity == "" || strings.ContainsAny(a.LinkAttribute, "/.") {
			continue
		}
		_, attr, found, known := v.types.lookup(entity, a.LinkAttribute)
		if !known || !found || !openLinkRejectedKinds[attr.kind] {
			continue
		}
		v.errs = append(v.errs, fmt.Sprintf("%s `%s`: open link reads the address from %s.%s, %s attribute — the address "+
			"must be a String attribute; mxbuild reports CE7247 \"Only attributes of type String are allowed here.\"",
			w.Type, w.Name, entity, attr.name, withIndefiniteArticle(attr.kind)))
	}
}

// widgetAllActions is every action slot on w, in property order, each chained
// `then` action included — widgetActions keeps only the flow calls.
func widgetAllActions(w *ast.WidgetV3) []namedAction {
	if w == nil || len(w.Properties) == 0 {
		return nil
	}
	keys := make([]string, 0, len(w.Properties))
	for k := range w.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []namedAction
	for _, k := range keys {
		a, _ := w.Properties[k].(*ast.ActionV3)
		for ; a != nil; a = a.ThenAction {
			out = append(out, namedAction{Property: k, Action: a})
		}
	}
	return out
}
