// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ruleCallRule is the rule ID for "a decision calls a rule with arguments that
// do not match its parameters".
const ruleCallRule = "MDL141"

// A decision `if Mod.Rule(P = $x)` or `case Mod.Rule(P = $x)` passes its
// arguments to the rule's parameters by name. Found by check-gap sweep 11
// (f231 f232 f233), measured on MxBuild 11.18.0, one project per case:
//
//	the rule's own entity                     clean
//	an object of another entity               CE0117 "Error(s) in expression."
//	the rule's parameter left out             CE0115 "The arguments that are passed to rule … do not match the expected parameters …"
//	an argument naming no parameter           CE1613 "The selected parameter 'Mod.Rule.Q' no longer exists."
//
// check -p and exec accepted every rejected case. An entity argument is judged
// only when it is a bare variable whose entity the flow states (a parameter or
// a created object) and the generalization chain can be read completely.
func ValidateRuleCalls(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil || !programCallsQualifiedInDecision(prog) {
		return nil
	}
	type ruleParam struct{ name, entity string } // entity "" = not an object
	rules := map[string][]ruleParam{}            // lower-cased rule QN -> parameters
	scriptGen := map[string]string{}
	scriptEntities := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateRuleStmt:
			var ps []ruleParam
			for _, p := range s.Parameters {
				entity := ""
				if p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil {
					entity = qualifyIn(s.Name.Module, p.Type.EntityRef.String())
				}
				ps = append(ps, ruleParam{p.Name, entity})
			}
			rules[strings.ToLower(s.Name.String())] = ps
		case *ast.CreateEntityStmt:
			key := strings.ToLower(s.Name.String())
			scriptEntities[key] = true
			if s.Generalization != nil {
				scriptGen[key] = qualifyIn(s.Name.Module, s.Generalization.String())
			}
		}
	}
	var lookup backend.FullBackend
	opened := false
	project := func() backend.FullBackend {
		if !opened {
			opened = true
			if open != nil {
				lookup = open()
			}
		}
		return lookup
	}
	projectLoaded := false
	ruleParams := func(qn string) ([]ruleParam, bool) {
		if ps, ok := rules[strings.ToLower(qn)]; ok {
			return ps, true
		}
		if !projectLoaded {
			projectLoaded = true
			if b := project(); b != nil {
				if h, err := NewContainerHierarchyFromBackend(b); err == nil && h != nil {
					if rs, err := b.ListRules(); err == nil {
						for _, r := range rs {
							if r == nil {
								continue
							}
							key := strings.ToLower(h.GetModuleName(h.FindModuleID(r.ContainerID)) + "." + r.Name)
							if _, scripted := rules[key]; scripted {
								continue
							}
							var ps []ruleParam
							for _, p := range r.Parameters {
								if p == nil {
									continue
								}
								entity := ""
								if ot, ok := p.Type.(*microflows.ObjectType); ok {
									entity = ot.EntityQualifiedName
								}
								ps = append(ps, ruleParam{p.Name, entity})
							}
							rules[key] = ps
						}
					}
				}
			}
		}
		ps, ok := rules[strings.ToLower(qn)]
		return ps, ok
	}
	specializes := func(entity, target string) (bool, bool) {
		seen := map[string]bool{}
		for cur := entity; cur != ""; {
			key := strings.ToLower(cur)
			if strings.EqualFold(cur, target) {
				return true, true
			}
			if seen[key] {
				return false, false
			}
			seen[key] = true
			if scriptEntities[key] {
				cur = scriptGen[key]
				continue
			}
			lb, ok := project().(entityLookupBackend)
			if !ok || lb == nil {
				return false, false
			}
			ent, found := findEntityByQN(lb, cur)
			if !found {
				return false, false
			}
			cur = ent.GeneralizationRef
		}
		return false, true
	}

	var out []linter.Violation
	judge := func(kind string, flow ast.QualifiedName, params []ast.MicroflowParam, body []ast.MicroflowStatement) {
		vars := map[string]string{} // variable -> entity
		for _, p := range params {
			if p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil {
				vars[p.Name] = qualifyIn(flow.Module, p.Type.EntityRef.String())
			}
		}
		report := func(msg, code, fix string) {
			out = append(out, linter.Violation{
				RuleID:     ruleCallRule,
				Severity:   linter.SeverityError,
				Message:    fmt.Sprintf("%s %s: %s; mxbuild reports %s", kind, flow, msg, code),
				Location:   linter.Location{Module: flow.Module, DocumentType: kind, DocumentName: flow.Name},
				Suggestion: fix,
			})
		}
		forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
			var cond ast.Expression
			switch st := s.(type) {
			case *ast.CreateObjectStmt:
				if st.Variable != "" && st.EntityType.Name != "" {
					vars[st.Variable] = qualifyIn(flow.Module, st.EntityType.String())
				}
				return
			case *ast.IfStmt:
				cond = st.Condition
			case *ast.EnumSplitStmt:
				cond = st.Condition
			}
			call := unwrapParenCall(cond)
			if call == nil || !strings.Contains(call.Name, ".") {
				return
			}
			ps, ok := ruleParams(call.Name)
			if !ok {
				return
			}
			given := map[string]ast.Expression{}
			for _, a := range call.Arguments {
				name, value := extractNamedArg(a)
				if name == "" {
					return // a positional argument: not modelled here
				}
				given[strings.ToLower(strings.TrimPrefix(name, "$"))] = value
			}
			declared := map[string]ruleParam{}
			for _, p := range ps {
				declared[strings.ToLower(p.name)] = p
			}
			for _, a := range call.Arguments {
				name, _ := extractNamedArg(a)
				name = strings.TrimPrefix(name, "$")
				if _, ok := declared[strings.ToLower(name)]; !ok {
					report(fmt.Sprintf("rule %s has no parameter %s", call.Name, name), "CE1613 \"The selected parameter … no longer exists.\"",
						fmt.Sprintf("Pass only the parameters %s declares.", call.Name))
				}
			}
			for _, p := range ps {
				value, ok := given[strings.ToLower(p.name)]
				if !ok {
					report(fmt.Sprintf("the call to rule %s leaves out its parameter %s", call.Name, p.name),
						"CE0115 \"The arguments that are passed to rule … do not match the expected parameters\"",
						fmt.Sprintf("Pass every parameter: %s(%s = …).", call.Name, p.name))
					continue
				}
				if p.entity == "" {
					continue
				}
				v, isVar := value.(*ast.VariableExpr)
				if !isVar {
					continue
				}
				got, known := vars[v.Name]
				if !known {
					continue
				}
				if yes, sure := specializes(got, p.entity); yes || !sure {
					continue
				}
				report(fmt.Sprintf("the call to rule %s passes $%s, a %s, to %s, which takes a %s", call.Name, v.Name, got, p.name, p.entity),
					"CE0117 \"Error(s) in expression.\"",
					fmt.Sprintf("Pass an object of %s (or of an entity that extends it).", p.entity))
			}
		})
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			judge("microflow", s.Name, s.Parameters, s.Body)
		case *ast.CreateNanoflowStmt:
			judge("nanoflow", s.Name, s.Parameters, s.Body)
		case *ast.CreateRuleStmt:
			judge("rule", s.Name, s.Parameters, s.Body)
		}
	}
	return out
}

// programCallsQualifiedInDecision reports whether any flow decides on a
// qualified call, the only shape a rule call has.
func programCallsQualifiedInDecision(prog *ast.Program) bool {
	found := false
	check := func(body []ast.MicroflowStatement) {
		forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
			var cond ast.Expression
			switch st := s.(type) {
			case *ast.IfStmt:
				cond = st.Condition
			case *ast.EnumSplitStmt:
				cond = st.Condition
			}
			if c := unwrapParenCall(cond); c != nil && strings.Contains(c.Name, ".") {
				found = true
			}
		})
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			check(s.Body)
		case *ast.CreateNanoflowStmt:
			check(s.Body)
		case *ast.CreateRuleStmt:
			check(s.Body)
		}
	}
	return found
}
