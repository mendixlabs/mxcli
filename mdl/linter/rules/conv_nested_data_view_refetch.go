// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"regexp"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// Shape 3 of ako/mxcli#2952: a nested data view whose data-source microflow
// only fetches what the enclosing widget's object already reaches, one
// association away (or the object itself). The microflow is a server round
// trip, and a retrieve, on every page load — per row when the enclosing widget
// is a list — where the data view's association source reads it from the
// object the client already holds.
//
// A data view cannot take a database (XPath) source, so a microflow is the
// only way a nested data view re-retrieves. A list nested in a data view with
// `[Assoc = '[%CurrentObject%]']` is one query either way and is left alone.
// The microflow has to do nothing else: start, one retrieve, return its
// result — or return the parameter itself. A microflow that also checks,
// creates or changes something is doing more than an association source can.

// nestedMicroflowSource is a data view, nested in another data widget, whose
// data-source microflow receives the enclosing widget's object.
type nestedMicroflowSource struct {
	Widget    string // the nested data view
	Enclosing string // the data widget around it
	Microflow string // qualified name
	Parameter string // the microflow parameter that receives the enclosing object
}

// enclosingContext is the nearest data widget around a widget: its name, and
// the page or snippet parameter its object comes from, when it is one.
type enclosingContext struct {
	name             string
	pageParameter    string
	snippetParameter string
}

// nestedMicroflowSources returns every nested data view in a stored page or
// snippet whose microflow source passes the enclosing widget's object, in the
// order found (keys walked sorted).
func nestedMicroflowSources(raw map[string]any) []nestedMicroflowSource {
	var out []nestedMicroflowSource
	walkNested(raw, nil, &out)
	return out
}

func walkNested(v any, enc *enclosingContext, out *[]nestedMicroflowSource) {
	switch val := v.(type) {
	case map[string]any:
		if isWidgetMap(val) {
			name := extractStr(val["Name"])
			ds, _ := val["DataSource"].(map[string]any)
			if enc != nil && extractStr(val["$Type"]) == "Forms$DataView" && ds != nil {
				if mf, param := microflowSourceOfEnclosing(ds, enc); mf != "" {
					*out = append(*out, nestedMicroflowSource{Widget: name, Enclosing: enc.name, Microflow: mf, Parameter: param})
				}
			}
			if len(ownDataSources(val)) > 0 {
				next := &enclosingContext{name: name}
				if sv, ok := ds["SourceVariable"].(map[string]any); ok {
					next.pageParameter = extractStr(sv["PageParameter"])
					next.snippetParameter = extractStr(sv["SnippetParameter"])
				}
				enc = next
			}
		}
		keys := make([]string, 0, len(val))
		for k := range val {
			if k != "DataSource" {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			walkNested(val[k], enc, out)
		}
	case []any:
		for _, child := range val {
			walkNested(child, enc, out)
		}
	case bson.A:
		for _, child := range val {
			walkNested(child, enc, out)
		}
	}
}

// microflowSourceOfEnclosing returns the microflow of a Forms$MicroflowSource
// and the short name of the parameter it passes the enclosing object to, or
// "" when the source is not a microflow or passes no such object.
func microflowSourceOfEnclosing(ds map[string]any, enc *enclosingContext) (mf, param string) {
	if extractStr(ds["$Type"]) != "Forms$MicroflowSource" {
		return "", ""
	}
	settings, _ := ds["MicroflowSettings"].(map[string]any)
	if settings == nil {
		return "", ""
	}
	mf = extractStr(settings["Microflow"])
	if mf == "" {
		return "", ""
	}
	for _, item := range getBsonArray(settings["ParameterMappings"]) {
		m, ok := item.(map[string]any)
		if !ok || !passesEnclosing(m, enc) {
			continue
		}
		p := extractStr(m["Parameter"])
		if i := strings.LastIndexByte(p, '.'); i >= 0 {
			p = p[i+1:]
		}
		if p != "" {
			return mf, p
		}
	}
	return "", ""
}

// passesEnclosing reports whether a parameter mapping hands over the enclosing
// widget's object: by naming the widget, by the page or snippet parameter the
// widget shows, or as an expression ($currentObject or $<widget>).
func passesEnclosing(m map[string]any, enc *enclosingContext) bool {
	if v, ok := m["Variable"].(map[string]any); ok {
		if w := extractStr(v["Widget"]); w != "" && w == enc.name {
			return true
		}
		if p := extractStr(v["PageParameter"]); p != "" && p == enc.pageParameter {
			return true
		}
		if p := extractStr(v["SnippetParameter"]); p != "" && p == enc.snippetParameter {
			return true
		}
	}
	expr := normalizeExpression(extractStr(m["Expression"]))
	return strings.EqualFold(expr, "$currentObject") || (expr != "" && expr == "$"+enc.name)
}

// refetchPath matches an XPath that only follows associations back to a
// parameter: `[Mod.A = $P]` or `[Mod.A/Mod.E/Mod.B = $P]`.
var refetchPath = regexp.MustCompile(`^\[((?:[A-Za-z_]\w*\.[A-Za-z_]\w*)(?:/[A-Za-z_]\w*\.[A-Za-z_]\w*)*)=\$([A-Za-z_]\w*)\]$`)

// microflowRefetch says what a data-source microflow does with its parameter
// when that is all it does: "" when it does anything more; otherwise the
// association path it follows, or "itself" when it returns the parameter.
func microflowRefetch(mf *microflows.Microflow, param string) string {
	if mf == nil || mf.ObjectCollection == nil || param == "" {
		return ""
	}
	var retrieve *microflows.RetrieveAction
	var returned []string
	for _, obj := range mf.ObjectCollection.Objects {
		switch o := obj.(type) {
		case *microflows.StartEvent, *microflows.Annotation:
		case *microflows.EndEvent:
			returned = append(returned, normalizeExpression(o.ReturnValue))
		case *microflows.ActionActivity:
			r, ok := o.Action.(*microflows.RetrieveAction)
			if !ok || retrieve != nil {
				return ""
			}
			retrieve = r
		default:
			return ""
		}
	}
	if len(returned) != 1 {
		return ""
	}
	if retrieve == nil {
		if returned[0] == "$"+param {
			return "itself"
		}
		return ""
	}
	if returned[0] != "$"+retrieve.OutputVariable {
		return ""
	}
	switch src := retrieve.Source.(type) {
	case *microflows.AssociationRetrieveSource:
		if src.StartVariable == param && src.AssociationQualifiedName != "" {
			return src.AssociationQualifiedName
		}
	case *microflows.DatabaseRetrieveSource:
		if src.Range == nil || src.Range.RangeType != microflows.RangeTypeFirst {
			return ""
		}
		if m := refetchPath.FindStringSubmatch(normalizeExpression(src.XPathConstraint)); m != nil && m[2] == param {
			return m[1]
		}
	}
	return ""
}
