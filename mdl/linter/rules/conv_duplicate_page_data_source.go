// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
)

// DuplicatePageDataSourceRule flags a page or snippet that loads the same data
// more than once (ako/mxcli#2952): two data widgets with the same database
// source — entity, XPath constraint and sort — or two calling the same
// data-source microflow with the same arguments. Each is a separate query or
// call on every page load, and the runtime does not merge them.
//
// Only widgets in the same data context are compared. A widget inside a data
// view or list item runs in that object's context, so a source that mentions
// `[%CurrentObject%]` or `$currentObject` there means something different from
// the same text at the page's top level; and inside a list the query runs once
// per item anyway, which is a different problem. Two sources are therefore
// duplicates only when their nearest enclosing data widgets are the same.
//
// It also reports the issue's shape 3: a nested data view whose data-source
// microflow only fetches what the enclosing widget's object already reaches
// over an association, or that object itself (conv_nested_data_view_refetch.go).
//
// Snippets are read into the page that places them, so the same source on
// the page and in a snippet it places, or in two snippets, is one group.
//
// Not covered: nanoflow sources, which run on the client and need not touch the
// database. A widget with conditional visibility is still compared: a hidden
// widget does not load, so two widgets that are never visible together are a
// false positive the suggestion still applies to — one source both read from.
type DuplicatePageDataSourceRule struct{}

// NewDuplicatePageDataSourceRule creates the rule.
func NewDuplicatePageDataSourceRule() *DuplicatePageDataSourceRule {
	return &DuplicatePageDataSourceRule{}
}

func (r *DuplicatePageDataSourceRule) ID() string                       { return "CONV028" }
func (r *DuplicatePageDataSourceRule) Name() string                     { return "DuplicatePageDataSource" }
func (r *DuplicatePageDataSourceRule) Category() string                 { return "performance" }
func (r *DuplicatePageDataSourceRule) DefaultSeverity() linter.Severity { return linter.SeverityInfo }
func (r *DuplicatePageDataSourceRule) Description() string {
	return "Two data widgets on one page or snippet with the same database source or the same data-source microflow call, so the same data is loaded twice on every page load; or a nested data view whose microflow only fetches what the enclosing object reaches over an association"
}

// Check walks every non-excluded page and snippet. It needs only the fast
// catalog (the document list) and reads each one's stored widget tree.
func (r *DuplicatePageDataSourceRule) Check(ctx *linter.LintContext) []linter.Violation {
	reader := ctx.Reader()
	if reader == nil {
		return nil
	}
	var violations []linter.Violation
	var mfIDs map[string]string // qualified name -> ID, built on first need
	var snippetIDs map[string]string
	snippet := func(qn string) map[string]any {
		if snippetIDs == nil {
			snippetIDs = map[string]string{}
			for s := range ctx.Snippets() {
				snippetIDs[s.QualifiedName] = s.ID
			}
		}
		id, ok := snippetIDs[qn]
		if !ok {
			return nil
		}
		raw, err := reader.GetRawUnit(model.ID(id))
		if err != nil {
			return nil
		}
		return raw
	}
	check := func(id, qualifiedName, moduleName, docType string) {
		raw, err := reader.GetRawUnit(model.ID(id))
		if err != nil || raw == nil {
			return
		}
		loc := linter.Location{
			Module:       moduleName,
			DocumentType: docType,
			DocumentName: docNameFromQualified(qualifiedName),
			DocumentID:   id,
		}
		for _, n := range nestedMicroflowSources(raw) {
			if mfIDs == nil {
				mfIDs = map[string]string{}
				for mf := range ctx.Microflows() {
					mfIDs[mf.QualifiedName] = mf.ID
				}
			}
			mfID, ok := mfIDs[n.Microflow]
			if !ok {
				continue
			}
			full, err := ctx.FullMicroflow(model.ID(mfID))
			if err != nil {
				continue
			}
			what := microflowRefetch(full, n.Parameter)
			if what == "" {
				continue
			}
			v := linter.Violation{RuleID: r.ID(), Severity: r.DefaultSeverity(), Location: loc}
			if what == "itself" {
				v.Message = fmt.Sprintf("%s %s: data view '%s' calls microflow %s only to get back the object of '%s' it passes in. It is a microflow call on every page load for an object the page already has.",
					strings.ToUpper(docType[:1])+docType[1:], qualifiedName, n.Widget, n.Microflow, n.Enclosing)
				v.Suggestion = fmt.Sprintf("Drop the microflow: put the widgets of '%s' directly in '%s', or give '%s' a context source.", n.Widget, n.Enclosing, n.Widget)
			} else {
				v.Message = fmt.Sprintf("%s %s: data view '%s' calls microflow %s only to retrieve %s from the object of '%s'. It is a microflow call and a query on every page load for an object the page reaches over that association.",
					strings.ToUpper(docType[:1])+docType[1:], qualifiedName, n.Widget, n.Microflow, what, n.Enclosing)
				v.Suggestion = fmt.Sprintf("Give '%s' an association source over %s from '%s' instead of the microflow.", n.Widget, what, n.Enclosing)
			}
			violations = append(violations, v)
		}
		for _, g := range duplicateDataSourcesWith(raw, snippet) {
			violations = append(violations, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("%s %s loads the same data %d times: %s (%s). Each is a separate %s on every page load.",
					strings.ToUpper(docType[:1])+docType[1:], qualifiedName, len(g.Members), quoteWidgetNames(g.Members), g.Describe, g.costNoun()),
				Location:   loc,
				Suggestion: g.suggestion(),
			})
		}
	}
	for p := range ctx.Pages() {
		if ctx.IsExcluded(p.ModuleName) {
			continue
		}
		check(p.ID, p.QualifiedName, p.ModuleName, "page")
	}
	for s := range ctx.Snippets() {
		if ctx.IsExcluded(s.ModuleName) {
			continue
		}
		check(s.ID, s.QualifiedName, s.ModuleName, "snippet")
	}
	return violations
}

// dataSourceGroup is a set of widgets in one data context sharing a source.
type dataSourceGroup struct {
	Kind     string   // "database" or "microflow"
	Describe string   // the source, for the message
	Members  []string // widget names, in the order found
}

func (g dataSourceGroup) costNoun() string {
	if g.Kind == "microflow" {
		return "microflow call"
	}
	return "database query"
}

func (g dataSourceGroup) suggestion() string {
	load := "Retrieve once"
	if g.Kind == "microflow" {
		load = "Call the microflow once"
	}
	return load + ": put one data view around the widgets with a microflow source that returns a non-persistent helper object associated with the data, and bind each widget over that association; or, where a widget only shows the selected object, keep one list and have the other listen to its selection."
}

func quoteWidgetNames(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = "'" + n + "'"
	}
	return strings.Join(q, ", ")
}

// duplicateDataSources returns, for one stored page or snippet, every group of
// two or more widgets in the same data context with the same database or
// microflow source, in a stable order: by where the group's first widget was
// found, walking each element's keys in sorted order.
func duplicateDataSources(raw map[string]any) []dataSourceGroup {
	return duplicateDataSourcesWith(raw, nil)
}

// duplicateDataSourcesWith is duplicateDataSources with the snippets the page
// places read in, through snippet (qualified name -> stored snippet; nil reads
// none). A snippet's widgets join the data context the snippet is placed in,
// so the same source on the page and in a snippet, or in two snippets, is one
// group. A snippet given arguments gets a context of its own per distinct set
// of arguments: its sources can name its parameters, and the same snippet
// placed twice with different objects loads different data. A group whose
// widgets all come from one placement is the snippet's own duplicate, which
// the snippet's own check reports, and is not repeated on the page.
func duplicateDataSourcesWith(raw map[string]any, snippet func(qualifiedName string) map[string]any) []dataSourceGroup {
	type entry struct {
		group   *dataSourceGroup
		order   int
		origins map[string]bool
	}
	groups := map[string]*entry{}
	order := 0
	visit := func(ctxKey, origin, widget string, ds map[string]any) {
		kind, key, describe := dataSourceFingerprint(ds)
		if key == "" {
			return
		}
		full := ctxKey + "\x00" + kind + "\x00" + key
		e, ok := groups[full]
		if !ok {
			e = &entry{group: &dataSourceGroup{Kind: kind, Describe: describe}, order: order, origins: map[string]bool{}}
			order++
			groups[full] = e
		}
		e.origins[origin] = true
		e.group.Members = append(e.group.Members, widget)
	}

	// Pages keep their widgets under FormCall.Arguments[].Widgets, snippets
	// directly under Widgets; the walker finds both by walking every value.
	w := &dataContextWalker{visit: visit, snippet: snippet, open: map[string]bool{}}
	w.walk(raw, "", "", "")

	var entries []*entry
	for _, e := range groups {
		if len(e.group.Members) > 1 && !onlyOnePlacement(e.origins) {
			entries = append(entries, e)
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
	out := make([]dataSourceGroup, len(entries))
	for i, e := range entries {
		out[i] = *e.group
	}
	return out
}

// onlyOnePlacement reports whether every widget of a group came from the same
// snippet placement (origin "" is the document itself).
func onlyOnePlacement(origins map[string]bool) bool {
	if len(origins) != 1 {
		return false
	}
	return !origins[""]
}

// dataContextWalker walks any BSON value. At each widget it reports the
// widget's own data sources under the current context, and when the widget has
// a data source of any kind its descendants are walked under a new context:
// they run against the object or list that widget holds, not the page's. A
// snippet call is walked into, when snippet can read it, in the context it is
// placed in.
type dataContextWalker struct {
	visit   func(ctxKey, origin, widget string, ds map[string]any)
	snippet func(qualifiedName string) map[string]any
	open    map[string]bool // snippets being walked, so a cycle ends
}

// walk visits v. origin names the snippet placement v came from ("" for the
// document itself), and prefix is prepended to widget names found there.
func (w *dataContextWalker) walk(v any, ctxKey, origin, prefix string) {
	switch val := v.(type) {
	case map[string]any:
		if isWidgetMap(val) {
			name := extractStr(val["Name"])
			sources := ownDataSources(val)
			for _, ds := range sources {
				w.visit(ctxKey, origin, prefix+name, ds)
			}
			if len(sources) > 0 {
				ctxKey = ctxKey + "/" + prefix + name
			}
			if extractStr(val["$Type"]) == "Forms$SnippetCallWidget" {
				w.walkSnippet(val, ctxKey, origin, prefix+name)
				return
			}
		}
		// Keys in sorted order, so the result does not depend on map iteration.
		keys := make([]string, 0, len(val))
		for k := range val {
			if k != "DataSource" { // its EntityRef and settings hold no widgets
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			w.walk(val[k], ctxKey, origin, prefix)
		}
	case []any:
		for _, child := range val {
			w.walk(child, ctxKey, origin, prefix)
		}
	case bson.A:
		for _, child := range val {
			w.walk(child, ctxKey, origin, prefix)
		}
	}
}

func (w *dataContextWalker) walkSnippet(call map[string]any, ctxKey, origin, callName string) {
	if w.snippet == nil {
		return
	}
	fc, _ := call["FormCall"].(map[string]any)
	qn := extractStr(fc["Form"])
	if qn == "" || w.open[qn] {
		return
	}
	raw := w.snippet(qn)
	if raw == nil {
		return
	}
	var args []any
	for _, m := range getBsonArray(fc["ParameterMappings"]) {
		if _, ok := m.(map[string]any); ok {
			args = append(args, m)
		}
	}
	if len(args) > 0 {
		ctxKey += "|" + qn + canonicalBSON(args)
	}
	placement := callName
	if origin != "" {
		placement = origin + "/" + callName
	}
	short := qn
	if i := strings.LastIndexByte(qn, '.'); i >= 0 {
		short = qn[i+1:]
	}
	w.open[qn] = true
	w.walk(raw["Widgets"], ctxKey, placement, short+".")
	delete(w.open, qn)
}

// isWidgetMap reports whether m is a stored widget: a named element in the
// Forms, Pages or CustomWidgets namespace.
func isWidgetMap(m map[string]any) bool {
	if extractStr(m["Name"]) == "" {
		return false
	}
	t := extractStr(m["$Type"])
	return strings.HasPrefix(t, "Forms$") || strings.HasPrefix(t, "Pages$") || t == "CustomWidgets$CustomWidget"
}

// ownDataSources returns the data sources a widget itself declares: a classic
// widget's DataSource, or a pluggable widget's property values' DataSource
// (one per property, and one per object of an object list such as a chart's
// series). Sources of nested widgets are not included.
func ownDataSources(w map[string]any) []map[string]any {
	var out []map[string]any
	if ds, ok := w["DataSource"].(map[string]any); ok && extractStr(ds["$Type"]) != "" {
		out = append(out, ds)
	}
	if obj, ok := w["Object"].(map[string]any); ok {
		out = append(out, objectDataSources(obj)...)
	}
	return out
}

func objectDataSources(obj map[string]any) []map[string]any {
	var out []map[string]any
	for _, prop := range getBsonArray(obj["Properties"]) {
		pm, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		value, ok := pm["Value"].(map[string]any)
		if !ok {
			continue
		}
		if ds, ok := value["DataSource"].(map[string]any); ok && extractStr(ds["$Type"]) != "" {
			out = append(out, ds)
		}
		for _, o := range getBsonArray(value["Objects"]) {
			if om, ok := o.(map[string]any); ok {
				out = append(out, objectDataSources(om)...)
			}
		}
	}
	return out
}

// Datasource storage names that retrieve from the database by entity, XPath
// and sort. The same set the describe reader treats as entity-backed, minus
// the reference-set and image-viewer sources, which are not a widget's list.
var databaseSourceTypes = map[string]bool{
	"Forms$DatabaseSource":                     true,
	"CustomWidgets$CustomWidgetXPathSource":    true,
	"Forms$ListViewXPathSource":                true,
	"Forms$GridXPathSource":                    true,
	"CustomWidgets$CustomWidgetDatabaseSource": true,
}

// dataSourceFingerprint returns a key two identical retrieves share, or "" for
// a source this rule does not compare (association, selection, context,
// nanoflow). Element IDs are left out, and the XPath and argument expressions
// are compared with whitespace outside string literals removed.
func dataSourceFingerprint(ds map[string]any) (kind, key, describe string) {
	t := extractStr(ds["$Type"])
	switch {
	case databaseSourceTypes[t]:
		entityRef, ok := ds["EntityRef"].(map[string]any)
		if !ok {
			return "", "", ""
		}
		entity := extractStr(entityRef["Entity"])
		if entity == "" {
			return "", "", ""
		}
		xpath := normalizeExpression(extractStr(ds["XPathConstraint"]))
		var b strings.Builder
		b.WriteString(canonicalBSON(entityRef))
		b.WriteString("|xpath=" + xpath)
		b.WriteString("|sortbar=" + canonicalBSON(ds["SortBar"]))
		b.WriteString("|sort=" + canonicalBSON(ds["Sort"]))
		b.WriteString("|constraints=" + canonicalBSON(ds["Constraints"]))
		describe = "database " + entity
		if xpath != "" {
			describe += " " + strings.TrimSpace(extractStr(ds["XPathConstraint"]))
		}
		return "database", b.String(), describe
	case t == "Forms$MicroflowSource":
		settings, _ := ds["MicroflowSettings"].(map[string]any)
		if settings == nil {
			settings = ds
		}
		mf := extractStr(settings["Microflow"])
		if mf == "" {
			mf = extractStr(ds["Microflow"])
		}
		if mf == "" {
			return "", "", ""
		}
		var args []string
		for _, item := range getBsonArray(settings["ParameterMappings"]) {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			args = append(args, extractStr(m["Parameter"])+"="+
				normalizeExpression(extractStr(m["Expression"]))+"|"+canonicalBSON(m["Variable"]))
		}
		sort.Strings(args)
		return "microflow", mf + "(" + strings.Join(args, ",") + ")", "microflow " + mf
	}
	return "", "", ""
}

// normalizeExpression drops whitespace outside single-quoted string literals,
// so `[Status = 'Open']` and `[Status='Open']` compare equal while
// `'Open '` and `'Open'` do not.
func normalizeExpression(s string) string {
	var b strings.Builder
	inString := false
	for _, r := range s {
		if r == '\'' {
			inString = !inString
		}
		if !inString && (r == ' ' || r == '\t' || r == '\n' || r == '\r') {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// canonicalBSON renders a stored value with element IDs and binary values left
// out and map keys sorted, so two copies of one setting compare equal although
// each has its own $ID.
func canonicalBSON(v any) string {
	var b strings.Builder
	writeCanonical(&b, v)
	return b.String()
}

func writeCanonical(b *strings.Builder, v any) {
	switch val := v.(type) {
	case nil:
		b.WriteString("null")
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			if k == "$ID" {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for _, k := range keys {
			b.WriteString(k)
			b.WriteByte(':')
			writeCanonical(b, val[k])
			b.WriteByte(';')
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for _, e := range val {
			writeCanonical(b, e)
			b.WriteByte(',')
		}
		b.WriteByte(']')
	case bson.A:
		writeCanonical(b, []any(val))
	case []byte, bson.Binary:
		// An ID or pointer by another name; not part of what is retrieved.
	default:
		fmt.Fprintf(b, "%v", val)
	}
}
