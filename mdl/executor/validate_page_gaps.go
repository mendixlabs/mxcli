// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// The page batch of the third check-gap parity sweep (mdl-examples/check-gap
// f51 f52 f53 f54 f56 f57): each passed check -p and exec, and MxBuild 11.16.1
// rejected the project. Every rule below is measured there, one project per
// case; a shape not measured is not judged.

const (
	pageURLRule           = "MDL122"
	homePageParameterRule = "MDL123"
)

// ---------------------------------------------------------------------------
// A data source's return shape (f52, f53).
//
//	list view, data grid   a microflow returning an object, a String or nothing:
//	                       CE0551 "Microflow 'X' does not return a list." (an
//	                       object of the right entity adds CE5012)
//	data view              a microflow returning a list, a String or nothing:
//	                       CE0552 "Microflow 'X' does not return an object."
//
// A gallery and the other list widgets are not measured, and not judged.
func (v *attributeScopeValidator) checkDataSourceShape(w *ast.WidgetV3) {
	ds := w.GetDataSource()
	if ds == nil || (ds.Type != "microflow" && ds.Type != "nanoflow") {
		return
	}
	sig := v.sigs[strings.ToLower(ds.Reference)]
	if sig == nil || sig.ReturnShape == "" {
		return
	}
	var want, code, msg string
	switch strings.ToLower(w.Type) {
	case "listview", "datagrid":
		want, code, msg = "list", "CE0551", "does not return a list."
	case "dataview":
		want, code, msg = "object", "CE0552", "does not return an object."
	default:
		return
	}
	if sig.ReturnShape == want {
		return
	}
	got := "nothing"
	switch sig.ReturnShape {
	case "list":
		got = "a list"
	case "object", "value":
		got = sig.ReturnName
	}
	article := map[string]string{"list": "a list", "object": "an object"}[want]
	v.errs = append(v.errs, fmt.Sprintf(
		"%s `%s`: its %s data source %s returns %s, not %s — mxbuild reports %s \"%s '%s' %s\"",
		w.Type, w.Name, ds.Type, ds.Reference, got, article, code, titleCase(ds.Type), shortName(ds.Reference), msg))
}

// ---------------------------------------------------------------------------
// A visibility or editability condition that is not a Boolean (f51).
//
// Measured: `visible: $currentObject/Name` (String), `/C` (an enumeration) and
// `/Qty` (Integer), and `editable: [$currentObject/Qty]`, are each CE0117
// "Error(s) in expression."; `visible: $currentObject/B` (Boolean) and
// `$currentObject/Qty > 1` build. Only a condition that is a single attribute
// is judged.
func (v *attributeScopeValidator) checkBooleanConditions(w *ast.WidgetV3, enclosing dataContext) {
	for _, kv := range widgetExpressionTexts(w) {
		key := kv[0]
		if key != "VisibleIf" && key != "EditableIf" && key != "Editable" {
			continue
		}
		e, ok := visitor.ParseExpressionText(kv[1])
		if !ok {
			continue
		}
		p, ok := unwrapExpr(e).(*ast.AttributePathExpr)
		if !ok {
			continue
		}
		kind := v.pathKind(p, enclosing)
		if kind == "" || kind == "Boolean" {
			continue
		}
		prop := "visible"
		if key != "VisibleIf" {
			prop = "editable"
		}
		v.errs = append(v.errs, fmt.Sprintf(
			"%s `%s`: %s: %s is %s, not a Boolean — a condition must be true or false; mxbuild reports CE0117 "+
				"\"Error(s) in expression.\" Compare it, such as `%s != empty` or `%s = …`",
			w.Type, w.Name, prop, strings.TrimSpace(kv[1]), kind, strings.TrimSpace(kv[1]), strings.TrimSpace(kv[1])))
	}
}

// ---------------------------------------------------------------------------
// An enumeration compared to a quoted string in a condition (ako/mxcli#2795,
// upstream mendixlabs/mxcli#2044).
//
// Measured on 11.12.6: `visible: $I/C = 'Red'` over an enumeration attribute
// is CE0117 "Error(s) in expression." at 'Condition for visibility';
// `$I/C = PG.Color.Red` and `$I/C != empty` build. A microflow expression of
// the same shape is exprcheck's E001; a page condition never reached that
// checker. Only `=` / `!=` between a single-step attribute path and a string
// literal is judged, at any depth of the condition.
func (v *attributeScopeValidator) checkEnumStringConditions(w *ast.WidgetV3, enclosing dataContext) {
	for _, kv := range widgetExpressionTexts(w) {
		key := kv[0]
		if key != "VisibleIf" && key != "EditableIf" && key != "Editable" && key != "DynamicClasses" {
			continue
		}
		e, ok := visitor.ParseExpressionText(kv[1])
		if !ok {
			continue
		}
		prop := "visible"
		switch key {
		case "DynamicClasses":
			// The same comparison inside a class list's if … then … else is
			// CE0117 too (ako/mxcli#3398, MxBuild 11.18.0).
			prop = "dynamic classes"
		case "VisibleIf":
		default:
			prop = "editable"
		}
		walkEnumStringComparisons(e, func(p *ast.AttributePathExpr, lit string) {
			a, ok := v.pathAttr(p, enclosing)
			if !ok || a.kind != "Enumeration" || a.enum == "" {
				return
			}
			fix := a.enum + ".<Value>"
			if lit != "" {
				fix = a.enum + "." + lit
			}
			v.errs = append(v.errs, fmt.Sprintf(
				"%s `%s`: %s: %s is an enumeration attribute (%s) compared to the quoted string '%s' — mxbuild "+
					"reports CE0117 \"Error(s) in expression.\" Compare it to the enumeration value: `%s`",
				w.Type, w.Name, prop, "$"+strings.TrimPrefix(p.Variable, "$")+"/"+a.name, a.enum, lit, fix))
		})
	}
}

// walkEnumStringComparisons calls hit for each `=` / `!=` in e whose operands
// are an attribute path and a string literal, either way round.
func walkEnumStringComparisons(e ast.Expression, hit func(*ast.AttributePathExpr, string)) {
	switch x := e.(type) {
	case *ast.SourceExpr:
		walkEnumStringComparisons(x.Expression, hit)
	case *ast.ParenExpr:
		walkEnumStringComparisons(x.Inner, hit)
	case *ast.UnaryExpr:
		walkEnumStringComparisons(x.Operand, hit)
	case *ast.FunctionCallExpr:
		for _, a := range x.Arguments {
			walkEnumStringComparisons(a, hit)
		}
	case *ast.IfThenElseExpr:
		walkEnumStringComparisons(x.Condition, hit)
		walkEnumStringComparisons(x.ThenExpr, hit)
		walkEnumStringComparisons(x.ElseExpr, hit)
	case *ast.BinaryExpr:
		if x.Operator == "=" || x.Operator == "!=" {
			l, r := unwrapExpr(x.Left), unwrapExpr(x.Right)
			if p, ok := l.(*ast.AttributePathExpr); ok {
				if s, ok := stringLiteral(r); ok {
					hit(p, s)
					return
				}
			}
			if p, ok := r.(*ast.AttributePathExpr); ok {
				if s, ok := stringLiteral(l); ok {
					hit(p, s)
					return
				}
			}
		}
		walkEnumStringComparisons(x.Left, hit)
		walkEnumStringComparisons(x.Right, hit)
	}
}

func stringLiteral(e ast.Expression) (string, bool) {
	if l, ok := e.(*ast.LiteralExpr); ok && l.Kind == ast.LiteralString {
		s, ok := l.Value.(string)
		return s, ok
	}
	return "", false
}

// ---------------------------------------------------------------------------
// A widget action's argument of the wrong type (f54).
//
// Measured, a button calling a microflow: a Decimal attribute to an Integer
// parameter, an Integer attribute to a String parameter and 'abc' to an Integer
// parameter are each CE0117; an Integer attribute to a Decimal parameter builds.
// That is the call-argument matrix: Integer and Long pass into each other and
// widen into Decimal, every other primitive mismatch is rejected. Only an
// argument that is a literal or a single attribute is judged.
func (v *attributeScopeValidator) checkActionArgTypes(w *ast.WidgetV3, enclosing, row dataContext) {
	for _, na := range widgetActions(w) {
		sig := v.sigs[strings.ToLower(na.Action.Target)]
		if sig == nil {
			continue
		}
		judgedIn := enclosing
		if isRowAction(w, na.Property) {
			judgedIn = row
		}
		for _, a := range na.Action.Args {
			var p *flowParam
			for i := range sig.Params {
				if strings.EqualFold(sig.Params[i].Name, a.Name) {
					p = &sig.Params[i]
				}
			}
			text, ok := a.Value.(string)
			if p == nil || !ok {
				continue
			}
			e, ok := visitor.ParseExpressionText(text)
			if !ok {
				continue
			}
			if p.Object && !p.List && p.Entity != "" {
				// check-gap f288, measured on MxBuild 11.18.0: a button passing
				// $currentObject of Sp.Item to a microflow taking Sp.Other is
				// CE0117; the page parameter $I of Sp.Item there is CE0115; the
				// same entity builds.
				obj := v.argObjectEntity(unwrapExpr(e), judgedIn)
				if obj != "" && v.provablyNotA(obj, p.Entity) {
					code := "CE0117 \"Error(s) in expression.\""
					if !strings.EqualFold(strings.TrimSpace(text), "$currentObject") {
						code = "CE0115 \"The arguments that are passed to microflow '" + na.Action.Target +
							"' do not match the expected parameters and need to be refreshed.\""
					}
					v.errs = append(v.errs, fmt.Sprintf(
						"%s `%s`: %s %s passes %s, a %s object, to $%s, which takes %s — mxbuild reports %s",
						w.Type, w.Name, na.Property, na.Action.Target, text, obj, p.Name, p.Entity, code))
				}
				continue
			}
			if p.Kind == "" {
				continue
			}
			if obj := v.argObjectEntity(unwrapExpr(e), judgedIn); obj != "" {
				// check-gap f264, measured on MxBuild 11.18.0: a button calling a
				// nanoflow or a microflow with `N = $currentObject`, $N an
				// Integer, is CE0117; `N = $currentObject/Qty` builds.
				v.errs = append(v.errs, fmt.Sprintf(
					"%s `%s`: %s %s passes %s, a %s object, to $%s, %s — mxbuild reports CE0117 \"Error(s) in "+
						"expression.\" Pass one of its attributes, e.g. %s/<attribute>",
					w.Type, w.Name, na.Property, na.Action.Target, text, obj, p.Name, withAn(p.Kind), text))
				continue
			}
			got := v.argKind(unwrapExpr(e), judgedIn)
			if got == "" || primitiveArgAccepted(p.Kind, got) {
				continue
			}
			v.errs = append(v.errs, fmt.Sprintf(
				"%s `%s`: %s %s passes %s to $%s, %s — Mendix converts only from Integer or Long to Decimal "+
					"(and between Integer and Long); mxbuild reports CE0117 \"Error(s) in expression.\"",
				w.Type, w.Name, na.Property, na.Action.Target, withAn(got), p.Name, withAn(p.Kind)))
		}
	}
}

// argObjectEntity is the entity of an argument that is a whole object:
// `$currentObject` where the widget's context resolves, or an entity-typed page
// or snippet parameter. "" for anything else.
func (v *attributeScopeValidator) argObjectEntity(e ast.Expression, ctx dataContext) string {
	x, ok := e.(*ast.VariableExpr)
	if !ok {
		return ""
	}
	name := strings.TrimPrefix(x.Name, "$")
	if strings.EqualFold(name, "currentObject") {
		if !ctx.unresolved && len(ctx.entities) > 0 {
			return ctx.entities[len(ctx.entities)-1]
		}
		return ""
	}
	return v.paramEntity(name)
}

// argKind is a primitive argument's type: a literal's, or a single attribute's.
func (v *attributeScopeValidator) argKind(e ast.Expression, ctx dataContext) string {
	switch x := e.(type) {
	case *ast.LiteralExpr:
		switch x.Kind {
		case ast.LiteralString:
			return "String"
		case ast.LiteralInteger:
			return "Integer"
		case ast.LiteralDecimal:
			return "Decimal"
		case ast.LiteralBoolean:
			return "Boolean"
		}
	case *ast.AttributePathExpr:
		return primitiveParamKind(v.pathKind(x, ctx))
	}
	return ""
}

// pathKind is the type of a one-step `$currentObject/Attr` or `$param/Attr`, as
// the member type index spells it, or "" when it cannot be read.
func (v *attributeScopeValidator) pathKind(p *ast.AttributePathExpr, ctx dataContext) string {
	a, _ := v.pathAttr(p, ctx)
	return a.kind
}

// pathAttr is pathKind's lookup, returning the whole indexed attribute.
func (v *attributeScopeValidator) pathAttr(p *ast.AttributePathExpr, ctx dataContext) (indexedAttr, bool) {
	steps := expressionPathSteps(p)
	if len(steps) != 1 || strings.Contains(steps[0], ".") {
		return indexedAttr{}, false
	}
	name := strings.TrimPrefix(p.Variable, "$")
	entity := ""
	if strings.EqualFold(name, "currentObject") {
		if !ctx.unresolved && len(ctx.entities) > 0 {
			entity = ctx.entities[len(ctx.entities)-1]
		}
	} else {
		entity = v.paramEntity(name)
	}
	if entity == "" {
		return indexedAttr{}, false
	}
	_, a, found, known := v.types.lookup(entity, steps[0])
	if !found || !known {
		return indexedAttr{}, false
	}
	return a, true
}

// primitiveArgAccepted is the measured call-argument matrix.
func primitiveArgAccepted(param, arg string) bool {
	if param == arg {
		return true
	}
	whole := func(k string) bool { return k == "Integer" || k == "Long" }
	switch {
	case whole(param) && whole(arg):
		return true
	case param == "Decimal" && whole(arg):
		return true
	}
	return false
}

func unwrapExpr(e ast.Expression) ast.Expression {
	for {
		switch x := e.(type) {
		case *ast.SourceExpr:
			e = x.Expression
		case *ast.ParenExpr:
			e = x.Inner
		default:
			return e
		}
	}
}

func withAn(kind string) string {
	if kind != "" && strings.ContainsAny(kind[:1], "AEIOU") {
		return "an " + kind
	}
	return "a " + kind
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---------------------------------------------------------------------------
// MDL122 — a page URL the build rejects (f56).
//
//	two pages with the URL 'same'   CE5600 "The URL 'same' of page 'A' is
//	                                conflicting with the URL 'same' of page 'B'."
//	a URL starting with '/'         CE0899 "The URL not must start with a slash."
//	                                (Mendix 10 and later)
//	a URL not starting with '/'     clean: below Mendix 10 the writer adds the
//	                                slash CE0560 requires (canon.slashPageURL,
//	                                ako/mxcli#2932, #1163)
//	'same' and 'Same'               clean: the comparison is case-sensitive
//
// The slash rule flips at 10.0, which reworked page URLs: measured on MxBuild
// 9.24.46 (slash required) and 11.x (slash refused). Without a project the
// version is unknown and the 10+ rule stands. The script's pages are compared
// with each other and with the project's.
func ValidatePageURLs(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	type scripted struct {
		name ast.QualifiedName
		url  string
	}
	// A page the script defines twice (create, then create or modify) is one
	// page: its last definition's URL is the one that stands.
	var pages []scripted
	scriptNames := map[string]bool{}
	index := map[string]int{}
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreatePageStmtV3)
		if !ok {
			continue
		}
		key := strings.ToLower(s.Name.String())
		scriptNames[key] = true
		if i, seen := index[key]; seen {
			pages[i].url = s.URL
			continue
		}
		index[key] = len(pages)
		pages = append(pages, scripted{s.Name, s.URL})
	}
	kept := pages[:0]
	for _, p := range pages {
		if strings.TrimSpace(p.url) != "" {
			kept = append(kept, p)
		}
	}
	pages = kept
	if len(pages) == 0 {
		return nil
	}
	var out []linter.Violation
	report := func(p scripted, msg, fix string) {
		out = append(out, linter.Violation{
			RuleID: pageURLRule, Severity: linter.SeverityError,
			Location:   linter.Location{Module: p.name.Module, DocumentType: "page", DocumentName: p.name.Name},
			Message:    fmt.Sprintf("page %s: %s", p.name, msg),
			Suggestion: fix,
		})
	}
	var b backend.FullBackend
	if open != nil {
		b = open()
	}
	slashed := false // below 10.0 every URL is stored with a leading slash
	if b != nil && b.IsConnected() {
		if pv := b.ProjectVersion(); pv != nil && pv.MajorVersion != 0 && !pv.IsAtLeast(10, 0) {
			slashed = true
		}
	}
	stored := func(url string) string {
		if slashed && url != "" && !strings.HasPrefix(url, "/") {
			return "/" + url
		}
		return url
	}
	owner := map[string]string{} // stored URL -> the page that has it
	for _, p := range pages {
		if !slashed && strings.HasPrefix(p.url, "/") {
			report(p, fmt.Sprintf("the URL '%s' starts with a slash — mxbuild reports CE0899 \"The URL not must start with a slash.\"", p.url),
				fmt.Sprintf("Write `url: '%s'`: Mendix adds the /p/ prefix itself.", strings.TrimLeft(p.url, "/")))
		}
		if bad := pageURLInvalidChars(p.url); bad != "" {
			report(p, fmt.Sprintf("the URL '%s' contains %s — mxbuild reports CE0563 \"The URL contains invalid characters. "+
				"Only alpha-numeric characters, underscore, dash, and dot are allowed.\"", p.url, bad),
				"Use letters, digits, _, - and . in each part, / between parts, and {Parameter} for a page parameter.")
		}
		if other, dup := owner[stored(p.url)]; dup {
			report(p, fmt.Sprintf("the URL '%s' is also %s's — mxbuild reports CE5600 \"The URL '%s' … is conflicting with the URL '%s' of page …\"",
				p.url, other, p.url, p.url), "Give each page its own URL.")
			continue
		}
		owner[stored(p.url)] = p.name.String()
	}
	if b == nil {
		return out
	}
	h, err := NewContainerHierarchyFromBackend(b)
	if err != nil || h == nil {
		return out
	}
	projectPages, err := b.ListPages()
	if err != nil {
		return out
	}
	for _, sp := range projectPages {
		if sp == nil || sp.URL == "" {
			continue
		}
		qn := h.GetQualifiedName(sp.ContainerID, sp.Name)
		if qn == "" || scriptNames[strings.ToLower(qn)] {
			continue // the script rewrites it
		}
		for _, p := range pages {
			if stored(p.url) == stored(sp.URL) {
				report(p, fmt.Sprintf("the URL '%s' is also %s's, in the project — mxbuild reports CE5600 \"The URL '%s' … is conflicting …\"",
					p.url, qn, p.url), "Give each page its own URL.")
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// MDL123 — a home page that takes a parameter (f57).
//
//	home page P (P has a parameter)              CE0529 "The selected page 'P'
//	home page P for Administrator (the same)     contains a required parameter
//	                                             and can not be used as home page."
//	login page P (the same page)                 clean
//	not found page P (the same page)             CE0529 (check-gap f285, 11.18.0)
//	home page P (P's only parameter is optional) clean (ako/mxcli#3194)
//
// Only a required parameter counts: an `optional` one (#1640, IsRequired
// false) is one the page can be opened without. A page's parameters come from
// the script, then the project.
func ValidateHomePageParameters(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	var homes, flowHomes []ast.NavHomePageDef
	notFound := map[int]bool{} // indexes into homes that are a not-found page
	for _, stmt := range prog.Statements {
		if v := menuAlterView(stmt); v != nil {
			// `alter navigation … { set home page P; }` (check-gap f286) is
			// judged as the create it states.
			stmt = v
		}
		if s, ok := stmt.(*ast.CreateNavigationStmt); ok {
			if s.NotFoundPage != nil && s.NotFoundPage.Name != "" {
				// check-gap f285, measured on MxBuild 11.18.0: a not-found page
				// with a parameter is the same CE0529; without one it builds.
				notFound[len(homes)] = true
				homes = append(homes, ast.NavHomePageDef{IsPage: true, Target: *s.NotFoundPage})
			}
			for _, h := range s.HomePages {
				switch {
				case h.Target.Name == "":
				case h.IsPage:
					homes = append(homes, h)
				case !h.IsNanoflow:
					flowHomes = append(flowHomes, h)
				}
			}
		}
	}
	if len(homes) == 0 && len(flowHomes) == 0 {
		return nil
	}
	out := homeMicroflowParameters(prog, open, flowHomes)
	if len(homes) == 0 {
		return out
	}
	params := map[string]map[string]string{}
	for _, stmt := range prog.Statements {
		if s, ok := stmt.(*ast.CreatePageStmtV3); ok {
			ps := map[string]string{}
			for _, p := range s.Parameters {
				if !p.Optional {
					ps[p.Name] = p.EntityType.String()
				}
			}
			params[strings.ToLower(s.Name.String())] = ps
		}
	}
	loaded := false
	for i, h := range homes {
		key := strings.ToLower(h.Target.String())
		ps, ok := params[key]
		if !ok && !loaded && open != nil {
			loaded = true
			loadProjectPageParamsWhere(open(), params, func(p *pages.PageParameter) bool { return p.IsRequired })
			ps, ok = params[key]
		}
		if !ok || len(ps) == 0 {
			continue
		}
		who, opened := "the home page", "a home page"
		if h.ForRole != nil {
			who = "the home page for " + h.ForRole.String()
		}
		if notFound[i] {
			who, opened = "the not found page", "a not found page"
		}
		names := make([]string, 0, len(ps))
		for n := range ps {
			names = append(names, "$"+n)
		}
		sort.Strings(names)
		out = append(out, linter.Violation{
			RuleID: homePageParameterRule, Severity: linter.SeverityError,
			Location: linter.Location{Module: h.Target.Module, DocumentType: "page", DocumentName: h.Target.Name},
			Message: fmt.Sprintf("%s is %s, which takes %s — %s is opened with nothing to pass it; mxbuild reports "+
				"CE0529 \"The selected page '%s' contains a required parameter and can not be used as home page.\"",
				who, h.Target, strings.Join(names, ", "), opened, h.Target.Name),
			Suggestion: "Point the home page at a page without parameters, or at a microflow that opens this one with its object.",
		})
	}
	return out
}

// homeMicroflowParameters is MDL123's flow arm (check-gap f135). Measured on
// MxBuild 11.16.1: `home microflow M` with M taking a parameter is CE0528
// "Microflows used in navigation should have no parameters."; a parameterless
// one builds. A microflow's parameters come from the script, then the project.
func homeMicroflowParameters(prog *ast.Program, open func() backend.FullBackend, homes []ast.NavHomePageDef) []linter.Violation {
	if len(homes) == 0 {
		return nil
	}
	params := map[string][]string{}
	for _, stmt := range prog.Statements {
		if s, ok := stmt.(*ast.CreateMicroflowStmt); ok {
			names := []string{}
			for _, p := range s.Parameters {
				names = append(names, "$"+p.Name)
			}
			params[strings.ToLower(s.Name.String())] = names
		}
	}
	var project map[string]*flowSignature
	var out []linter.Violation
	for _, h := range homes {
		key := strings.ToLower(h.Target.String())
		names, ok := params[key]
		if !ok && open != nil {
			if project == nil {
				project = projectFlowSignaturesFrom(open())
			}
			if sig := project[key]; sig != nil {
				ok = true
				for _, n := range sig.paramNames() {
					names = append(names, "$"+n)
				}
			}
		}
		if !ok || len(names) == 0 {
			continue
		}
		who := "the home microflow"
		if h.ForRole != nil {
			who = "the home microflow for " + h.ForRole.String()
		}
		out = append(out, linter.Violation{
			RuleID: homePageParameterRule, Severity: linter.SeverityError,
			Location: linter.Location{Module: h.Target.Module, DocumentType: "microflow", DocumentName: h.Target.Name},
			Message: fmt.Sprintf("%s is %s, which takes %s — navigation calls it with nothing to pass; mxbuild reports "+
				"CE0528 \"Microflows used in navigation should have no parameters.\"", who, h.Target, strings.Join(names, ", ")),
			Suggestion: "Point the home at a microflow without parameters, which can call this one with what it needs.",
		})
	}
	return out
}

// provablyNotA reports whether an object of entity is known not to be param:
// every entity on entity's generalization chain resolves, from the script or
// the loaded domain models, and none of them is param. A specialization is a
// param; a generalization is not, but it is left unjudged here (a chain that
// stops at an unknown entity is never reported).
func (v *attributeScopeValidator) provablyNotA(entity, param string) bool {
	seen := map[string]bool{}
	for e := entity; e != ""; {
		key := strings.ToLower(e)
		if seen[key] || strings.EqualFold(e, param) {
			return false
		}
		seen[key] = true
		if gen, ok := v.generalizations[key]; ok {
			e = gen
			continue
		}
		if v.pb == nil {
			return false
		}
		gen, known := v.pb.entityGeneralization(e)
		if !known {
			return false
		}
		e = gen
	}
	// param could still be a specialization of entity (a generalization
	// passed to a specialization parameter): unmeasured, so not judged.
	seen = map[string]bool{}
	for e := param; e != ""; {
		key := strings.ToLower(e)
		if seen[key] {
			return false
		}
		seen[key] = true
		if strings.EqualFold(e, entity) {
			return false
		}
		if gen, ok := v.generalizations[key]; ok {
			e = gen
			continue
		}
		if v.pb == nil {
			return false
		}
		gen, known := v.pb.entityGeneralization(e)
		if !known {
			return false
		}
		e = gen
	}
	return true
}

// pageURLInvalidChars describes the characters of a page URL that CE0563
// refuses, "" when there are none. Measured on MxBuild 11.18.0 (check-gap
// f284): 'a b' is CE0563; 'a-b_c.d', 'a/b' and 'p/{N}' build. mxbuild's
// message names alphanumerics, underscore, dash and dot; the slash between
// parts and a {Parameter} placeholder are the measured additions.
func pageURLInvalidChars(url string) string {
	var bad []string
	seen := map[rune]bool{}
	for _, r := range url {
		ok := r == '_' || r == '-' || r == '.' || r == '/' || r == '{' || r == '}' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if ok || seen[r] {
			continue
		}
		seen[r] = true
		if r == ' ' {
			bad = append(bad, "a space")
		} else {
			bad = append(bad, fmt.Sprintf("%q", r))
		}
	}
	return strings.Join(bad, ", ")
}
