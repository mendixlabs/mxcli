// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// MDL-ASSOCDS03 — a single-object slot over an association that yields a list,
// the reverse of MDL-ASSOCDS01 (ako/mxcli#3402).
//
// A data view's `$currentObject/M.A` source and a text template parameter's
// `M.A/M.E/Attr` path need one object. Followed from the end that has many,
// the association yields a list, and mxbuild refuses it. Measured on MxBuild
// 11.18.0, one page per case, with `Line_Ord from Line to Ord` and
// `Ord_Tag from Ord to Tag type ReferenceSet`, both owner Default:
//
//	data view $currentObject/Tx.Line_Ord on an Ord   CE8812 "Following association 'Line_Ord' from entity 'Tx.Ord' does not result in a single object."
//	data view $currentObject/Tx.Ord_Tag on an Ord    CE8812
//	{1} = Tx.Line_Ord/Tx.Line/Txt on an Ord          CE1365 "The association 'Line_Ord' cannot be followed from entity 'Tx.Ord'."
//	the same in a list view row over Tx.Ord          CE1365
//	{1} = Tx.Ord_Tag/Tx.Tag/Lbl on an Ord            CE1365 "Following association 'Ord_Tag' …"
//
// and clean: a Reference followed from its FROM entity in a data view and in a
// parameter, a Reference with owner Both from its TO entity in a data view, and
// the many side in a list view. Only those shapes are judged: a reference set
// from its TO end, another owner, a self-association and a context that is a
// specialization of an end are not.

// assocYieldsList says why following shape from ctxEntity gives a list, for
// the measured shapes only; "" when it does not, or the shape is not measured.
func assocYieldsList(shape assocShape, ctxEntity string) string {
	if shape.owner != "Default" || shape.view || strings.EqualFold(shape.from, shape.to) {
		return ""
	}
	switch {
	case !shape.refSet && strings.EqualFold(ctxEntity, shape.to):
		return fmt.Sprintf("%s goes from %s to %s, so one %s has many %s objects", shape.qn, shape.from, shape.to, shape.to, shape.from)
	case shape.refSet && strings.EqualFold(ctxEntity, shape.from):
		return fmt.Sprintf("%s is a reference set, so one %s has many %s objects", shape.qn, shape.from, shape.to)
	}
	return ""
}

func (v *attributeScopeValidator) qualifyAssoc(assoc, ctxEntity string) string {
	if !strings.Contains(assoc, ".") {
		mod, _, _ := strings.Cut(ctxEntity, ".")
		return mod + "." + assoc
	}
	return assoc
}

// checkAssocObjectSource reports MDL-ASSOCDS03 for a data view's association
// source and for a template parameter's association path.
func (v *attributeScopeValidator) checkAssocObjectSource(w *ast.WidgetV3, enclosing dataContext) {
	if v.assocs == nil || enclosing.unresolved || len(enclosing.entities) == 0 {
		return
	}
	ctxEntity := enclosing.entities[len(enclosing.entities)-1]
	if strings.EqualFold(w.Type, "dataview") {
		if ds := w.GetDataSource(); ds != nil && ds.Type == "association" && ds.Reference != "" &&
			!strings.Contains(ds.Reference, "/") {
			switch strings.ToLower(ds.ContextVariable) {
			case "", "currentobject":
				if shape, ok := v.assocs[strings.ToLower(v.qualifyAssoc(ds.Reference, ctxEntity))]; ok {
					if why := assocYieldsList(shape, ctxEntity); why != "" {
						v.errs = append(v.errs, fmt.Sprintf(
							"%s data source %s: %s — a data view needs one object; mxbuild reports CE8812 \"Following association "+
								"'%s' from entity '%s' does not result in a single object.\" Show them in a list view instead [MDL-ASSOCDS03]",
							widgetLabel(w.Name, w.Type), dataSourceText(ds), why, shortName(shape.qn), ctxEntity))
					}
				}
			}
		}
	}
	for _, set := range []struct {
		key    string
		params []ast.ParamAssignmentV3
	}{{"ContentParams", w.GetContentParams()}, {"CaptionParams", w.GetCaptionParams()}} {
		for _, p := range set.params {
			raw, ok := p.Value.(string)
			if !ok || isTemplateExpression(raw) {
				continue
			}
			path := strings.TrimPrefix(strings.TrimSpace(raw), "$currentObject/")
			segs := strings.Split(path, "/")
			if len(segs) < 3 || strings.HasPrefix(path, "$") {
				continue
			}
			shape, ok := v.assocs[strings.ToLower(v.qualifyAssoc(segs[0], ctxEntity))]
			if !ok {
				continue
			}
			if why := assocYieldsList(shape, ctxEntity); why != "" {
				v.errs = append(v.errs, fmt.Sprintf(
					"widget `%s` (%s) %s {%d} `%s`: %s — a parameter shows one value; mxbuild reports CE1365 \"The association "+
						"'%s' cannot be followed from entity '%s'.\" Show them in a list view inside the data view instead [MDL-ASSOCDS03]",
					w.Name, strings.ToLower(w.Type), set.key, p.Index, raw, why, shortName(shape.qn), ctxEntity))
			}
		}
	}
}
