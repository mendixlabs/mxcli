// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/exprcheck/adapters"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// Page expressions, typed by the flow expression checker (check-gap sweep 10,
// f215-f218). A page's visibility and editability conditions and its
// variables' defaults never reached that checker, so a condition that is not a
// Boolean, a comparison of mismatched types and a default of the wrong type all
// passed check -p. Measured on MxBuild 11.18.0, one project per case, each
// CE0117 "Error(s) in expression.":
//
//	visible: $currentObject/Qty > 'x'       Integer compared with a String
//	editable: $currentObject/Qty > 'x'      the same, as an editability condition
//	visible: $currentObject/Amount = 'x'    Decimal compared with a String
//	visible: $currentObject/Name + 'x'      a String, not a Boolean
//	visible: $n / $s / $N                   an Integer or String variable or parameter
//	container (visible: $n)                 the same on a container
//	$b: Boolean = 1, $n: Integer = true     a default of another type
//	$s: String = 1, $n: Integer = 1.5       likewise; Decimal into Integer included
//
// and clean: `$currentObject/Qty > 1`, `$n > 0`, `visible: $b` for a Boolean
// variable, `$d: Decimal = 1` (an Integer widens into a Decimal), `$b: Boolean
// = true`. A condition that is a single attribute path is MDL's existing check
// (checkBooleanConditions), and an enumeration compared with a quoted string is
// checkEnumStringConditions; neither is repeated here.

// pageConditionCodes are the checker's findings measured on a page condition:
// the target-kind mismatch (E009) and a comparison or arithmetic over operands
// of the wrong kind (E018, E019).
var pageConditionCodes = map[string]bool{"E009": true, "E018": true, "E019": true}

// pageVariableDefaultCodes are the findings measured on a variable's default.
var pageVariableDefaultCodes = map[string]bool{"E009": true}

// pageVariableKinds maps a page variable's primitive type name to its kind.
var pageVariableKinds = map[string]exprcheck.TypeKind{
	"boolean": exprcheck.KindBoolean, "string": exprcheck.KindString, "integer": exprcheck.KindInteger,
	"long": exprcheck.KindLong, "decimal": exprcheck.KindDecimal, "datetime": exprcheck.KindDateTime,
}

func programCreatesPage(prog *ast.Program) bool {
	for _, stmt := range prog.Statements {
		switch stmt.(type) {
		case *ast.CreatePageStmtV3, *ast.CreateSnippetStmtV3:
			return true
		}
	}
	return false
}

// exprDocument is the part of a page or a snippet the expression walk reads.
type exprDocument struct {
	kind       string
	name       ast.QualifiedName
	params     []ast.PageParameter
	variables  []ast.PageVariable
	widgets    []*ast.WidgetV3
	placeholds []*ast.PagePlaceholderV3
}

func pageExpressionViolations(ctx *ExecContext, adapter *adapters.CheckAdapter, prog *ast.Program) []linter.Violation {
	if !programCreatesPage(prog) {
		return nil
	}
	sc := newScriptContext()
	sc.collectDefinitions(prog)
	sigs := buildFlowSignatures(ctx)
	for name, sig := range sc.flowParams {
		sigs[name] = sig
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		// A snippet's expressions are typed the same way: an Integer as its
		// dynamic classes is CE0117 there too (ako/mxcli#3398, MxBuild 11.18.0).
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3:
			out = append(out, checkPageExpressions(adapter, exprDocument{"page", s.Name, s.Parameters, s.Variables, s.Widgets, s.Placeholders}, sigs)...)
		case *ast.CreateSnippetStmtV3:
			out = append(out, checkPageExpressions(adapter, exprDocument{"snippet", s.Name, s.Parameters, s.Variables, s.Widgets, nil}, sigs)...)
		}
	}
	return out
}

func checkPageExpressions(adapter *adapters.CheckAdapter, s exprDocument, sigs map[string]*flowSignature) []linter.Violation {
	page := s.name.String()
	kinds := map[string]exprcheck.TypeKind{}
	entities := map[string]string{}
	pageParams := map[string]string{}
	for _, p := range s.params {
		if qn := p.EntityType.String(); qn != "" && qn != "." {
			entities[p.Name] = qn
			pageParams[strings.ToLower(p.Name)] = qn
			continue
		}
		if k, ok := adapters.DataTypeKind(p.Type.Kind); ok {
			kinds[p.Name] = k
		}
	}
	for _, v := range s.variables {
		if k, ok := pageVariableKinds[strings.ToLower(strings.TrimSpace(v.DataType))]; ok {
			kinds[v.Name] = k
		}
	}
	loc := linter.Location{Module: s.name.Module, DocumentType: s.kind, DocumentName: s.name.Name}
	var out []linter.Violation
	// report turns the checker's hints into page findings. A target mismatch
	// (E009) is reworded for the page — the checker's text speaks of a
	// variable or a return — and every finding names the build error once.
	report := func(codes map[string]bool, what, mismatch string, r *adapters.Result) {
		for _, h := range r.Hints {
			if !codes[h.Code] {
				continue
			}
			msg := strings.TrimSpace(h.Problem)
			if h.Code == "E009" {
				got := strings.Trim(h.YouWrote, "<>")
				msg = fmt.Sprintf(mismatch, withIndefiniteArticle(got))
			}
			if !strings.Contains(msg, "CE0117") {
				msg += " — mxbuild reports CE0117 \"Error(s) in expression.\""
			}
			out = append(out, linter.Violation{
				RuleID:     h.Code,
				Severity:   linter.SeverityError,
				Message:    fmt.Sprintf("%s %s: %s: %s", s.kind, page, what, msg),
				Suggestion: h.Fix,
				Location:   loc,
			})
		}
	}
	for _, v := range s.variables {
		target, ok := kinds[v.Name]
		if !ok || strings.TrimSpace(v.DefaultValue) == "" {
			continue
		}
		report(pageVariableDefaultCodes, fmt.Sprintf("the default of $%s", v.Name),
			"the default is %s, but $"+v.Name+" is "+withIndefiniteArticle(v.DataType)+
				" (only an Integer or Long widens into a Decimal)",
			adapter.CheckExpression(v.DefaultValue, "Page.VariableDefault", page, target, kinds, entities))
	}
	var walk func(w *ast.WidgetV3, enclosing dataContext)
	walk = func(w *ast.WidgetV3, enclosing dataContext) {
		if w == nil {
			return
		}
		for _, kv := range widgetExpressionTexts(w) {
			key := kv[0]
			if key != "VisibleIf" && key != "EditableIf" && key != "Editable" && key != "DynamicClasses" {
				continue
			}
			src := strings.TrimSpace(kv[1])
			if e, ok := visitor.ParseExpressionText(src); ok && key != "DynamicClasses" {
				if _, single := unwrapExpr(e).(*ast.AttributePathExpr); single {
					continue // checkBooleanConditions' case
				}
			}
			scope := entities
			if !enclosing.unresolved && len(enclosing.entities) > 0 {
				scope = make(map[string]string, len(entities)+1)
				for k, v := range entities {
					scope[k] = v
				}
				scope["currentObject"] = enclosing.entities[len(enclosing.entities)-1]
			}
			if key == "DynamicClasses" {
				// The class list is text: an Integer or a Boolean there, and an
				// enumeration compared with a quoted string inside it, are
				// CE0117 (ako/mxcli#3398, measured on MxBuild 11.18.0); a String
				// attribute and a comparison with the enumeration's value build.
				report(pageConditionCodes, fmt.Sprintf("%s `%s`: dynamic classes: %s", w.Type, w.Name, src),
					"the class list is %s, not a String — convert it with toString(...) or build the text with if … then … else",
					adapter.CheckExpression(src, "Page.DynamicClasses", page, exprcheck.KindString, kinds, scope))
				continue
			}
			prop := "visible"
			if key != "VisibleIf" {
				prop = "editable"
			}
			report(pageConditionCodes, fmt.Sprintf("%s `%s`: %s: %s", w.Type, w.Name, prop, src),
				"the condition is %s, not a Boolean — a condition must be true or false",
				adapter.CheckExpression(src, "Page.Condition", page, exprcheck.KindBoolean, kinds, scope))
		}
		inner := childContext(enclosing, w.GetDataSource(), sigs, pageParams)
		if w.Specialization != "" && !enclosing.unresolved {
			inner = inner.with(unquoteQualifiedName(w.Specialization))
		}
		if w.Type == "pluggablewidget" || w.Type == "customwidget" {
			inner = enclosing.withUnresolved()
		}
		for _, c := range w.Children {
			walk(c, inner)
		}
	}
	for _, w := range s.widgets {
		walk(w, dataContext{})
	}
	for _, ph := range s.placeholds {
		if ph == nil {
			continue
		}
		for _, w := range ph.Widgets {
			walk(w, dataContext{})
		}
	}
	return out
}

// withIndefiniteArticle is "a String", "an Integer".
func withIndefiniteArticle(word string) string {
	if word == "" {
		return "a value of another type"
	}
	if strings.ContainsRune("AEIOUaeiou", rune(word[0])) {
		return "an " + word
	}
	return "a " + word
}
