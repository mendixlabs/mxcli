// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// The workflow batch of the third check-gap parity sweep (mdl-examples/check-gap
// f59 f60): each passed check -p and exec, and MxBuild 11.16.1 rejected the
// project. Measured there, one workflow per case, context entity Sp.Ctx:
//
//	call microflow M, M returns String / Integer / an object
//	    CE6678 "Call microflow expects a microflow returning a boolean value, an
//	    enumeration value, or nothing, but the selected microflow … returns …"
//	call microflow M, M returns Boolean / nothing                     clean
//	call microflow M, M takes ($S: String) or ($O: Sp.Other), unmapped  CE0117
//	call microflow M, M takes ($C: Sp.Ctx), unmapped                    clean
//	decision $WorkflowContext/N (String) or /Qty (Integer)
//	    CE0078 "Condition should be of type boolean or enumeration but is of type …"
//	decision $WorkflowContext/B, or $WorkflowContext/Qty > 1          clean
//
// The outcomes must match the result as well (CE6686): see
// validate_workflow_outcomes.go. Anything this checker cannot establish — a
// microflow neither the script nor the project declares, a parameter entity
// whose inheritance cannot be read, an attribute of unknown type — is silence.

// checkCallMicroflowSignature reports a workflow call-microflow activity whose
// microflow returns something a workflow cannot branch on, or takes a parameter
// nothing passes.
func (c *workflowTaskSignatureChecker) checkCallMicroflowSignature(label string, n *ast.WorkflowCallMicroflowNode, contextEntity string) []string {
	mfQN := n.Microflow.String()
	if mfQN == "" || mfQN == "." {
		return nil
	}
	sig, ok := c.flowSignature(mfQN)
	if !ok || sig == nil {
		return nil
	}
	var errs []string
	switch sig.ReturnKind {
	case ast.TypeVoid, ast.TypeBoolean, ast.TypeEnumeration:
		errs = append(errs, c.checkWorkflowOutcomes(label, sig.ReturnKind, sig.ReturnEnum, n.Outcomes, true)...)
	case ast.TypeUnknown:
	default:
		ret := sig.ReturnKind.String()
		if sig.Returns != "" {
			ret = sig.Returns
			if sig.ReturnKind == ast.TypeListOf {
				ret = "List of " + sig.Returns
			}
		}
		errs = append(errs, fmt.Sprintf(
			"%s: microflow %s returns %s — a workflow's call microflow must return a Boolean, an enumeration or nothing "+
				"(its outcomes branch on the result); the build fails CE6678", label, mfQN, ret))
	}
	mapped := map[string]bool{}
	for _, pm := range n.ParameterMappings {
		mapped[strings.ToLower(strings.TrimPrefix(strings.TrimSpace(pm.Parameter), "$"))] = true
		errs = appendIfSet(errs, c.callMicroflowArgKind(label, mfQN, sig, pm, contextEntity))
	}
	for _, p := range sig.Params {
		if mapped[strings.ToLower(p.Name)] || p.List {
			continue
		}
		if p.Object && p.Entity != "" {
			if contextEntity == "" || contextEntity == "." || c.contextAssignableTo(contextEntity, p.Entity) != inheritanceNo {
				continue
			}
		}
		errs = append(errs, fmt.Sprintf(
			"%s: microflow %s takes $%s, which nothing passes — the workflow passes its context object (%s) by itself, "+
				"any other parameter needs a mapping (`call microflow %s with (%s = …)`); the build fails CE0117",
			label, mfQN, p.Name, contextEntity, mfQN, p.Name))
	}
	return errs
}

// checkDecision reports the decision's condition (CE0078) or, when it is a
// Boolean or enumeration attribute, its outcomes (CE6686).
func (c *workflowTaskSignatureChecker) checkDecision(label string, d *ast.WorkflowDecisionNode, contextEntity string) []string {
	msg, t, ok := c.decisionConditionType(label, d.Expression, contextEntity)
	if msg != "" {
		return []string{msg}
	}
	if !ok {
		return nil
	}
	enumQN := ""
	if t.EnumRef != nil {
		enumQN = t.EnumRef.String()
	}
	return c.checkWorkflowOutcomes(label, t.Kind, enumQN, d.Outcomes, false)
}

// decisionConditionType is the CE0078 report for a decision's condition, or
// the type of the single context attribute it names (ok) when that is a
// Boolean or an enumeration.
func (c *workflowTaskSignatureChecker) decisionConditionType(label, expr, contextEntity string) (string, ast.DataType, bool) {
	if strings.TrimSpace(expr) == "" || contextEntity == "" || contextEntity == "." {
		return "", ast.DataType{}, false
	}
	e, ok := visitor.ParseExpressionText(expr)
	if !ok {
		return "", ast.DataType{}, false
	}
	p, ok := unwrapWorkflowExpr(e).(*ast.AttributePathExpr)
	if !ok || !strings.EqualFold(strings.TrimPrefix(p.Variable, "$"), workflowContextVar) {
		return "", ast.DataType{}, false
	}
	steps := expressionPathSteps(p)
	if len(steps) != 1 || strings.Contains(steps[0], ".") {
		return "", ast.DataType{}, false
	}
	t, ok := retrieveAttributeType(c.ctx, c.sc, contextEntity, steps[0])
	if !ok {
		return "", ast.DataType{}, false
	}
	switch t.Kind {
	case ast.TypeUnknown:
		return "", ast.DataType{}, false
	case ast.TypeBoolean, ast.TypeEnumeration:
		return "", t, true
	}
	return fmt.Sprintf(
		"%s: the condition %s is %s, not a Boolean or an enumeration — a decision branches on true/false or on an "+
			"enumeration's values; the build fails CE0078 (compare it, such as `%s != empty`)",
		label, strings.TrimSpace(expr), t.Kind.String(), strings.TrimSpace(expr)), ast.DataType{}, false
}

func unwrapWorkflowExpr(e ast.Expression) ast.Expression {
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

// sdkReturnKind is a stored microflow's return type as the AST spells it, so a
// signature read from the project answers return-type questions as one the
// script declares does. TypeUnknown for a type not mapped here.
func sdkReturnKind(ret microflows.DataType) ast.DataTypeKind {
	if ret == nil {
		return ast.TypeVoid
	}
	switch ret.GetTypeName() {
	case "Void":
		return ast.TypeVoid
	case "Boolean":
		return ast.TypeBoolean
	case "String":
		return ast.TypeString
	case "Integer":
		return ast.TypeInteger
	case "Long":
		return ast.TypeLong
	case "Decimal":
		return ast.TypeDecimal
	case "DateTime":
		return ast.TypeDateTime
	case "Enumeration":
		return ast.TypeEnumeration
	case "Object":
		return ast.TypeEntity
	case "List":
		return ast.TypeListOf
	}
	return ast.TypeUnknown
}

// validateWorkflowDueDate reports a due date that is a single context attribute
// of a type other than DateTime (check-gap f138). Measured on MxBuild 11.16.1:
// `due date $WorkflowContext/N` with N a String, or a Boolean, is CE0117
// "Error(s) in expression."; a DateTime attribute or addDays(…) builds. Only a
// single attribute is judged, as for a decision's condition.
func validateWorkflowDueDate(ctx *ExecContext, sc *scriptContext, label, expr, contextEntity string) []string {
	if bareExpressionName(expr) {
		// check-gap f298, MxBuild 11.18.0: `due date tomorrow` is CE0117 —
		// a Mendix expression has no bare names (variables start with $,
		// enumeration values are qualified), where addDays(…) builds.
		return []string{fmt.Sprintf("%s: the due date %s is a bare name, which a Mendix expression does not have — "+
			"the build fails CE0117 \"Error(s) in expression.\" (a variable starts with $, an enumeration value is "+
			"qualified; compute a DateTime, such as `addDays([%%CurrentDateTime%%], 3)`)", label, strings.TrimSpace(expr))}
	}
	c := newWorkflowTaskSignatureChecker(ctx, sc)
	if c == nil || strings.TrimSpace(expr) == "" || contextEntity == "" || contextEntity == "." {
		return nil
	}
	t, ok := c.exprKind(expr, contextEntity)
	if !ok {
		return nil
	}
	switch t {
	case ast.TypeUnknown, ast.TypeDateTime, ast.TypeDate:
		return nil
	}
	return []string{fmt.Sprintf("%s: the due date %s is %s, not a DateTime — the build fails CE0117 \"Error(s) in expression.\" "+
		"(give it a DateTime attribute, or compute one, such as `addDays([%%CurrentDateTime%%], 3)`)",
		label, strings.TrimSpace(expr), withAn(t.String()))}
}

// callMicroflowArgKind reports a call-microflow mapping whose value cannot be
// the parameter's primitive type. Measured on MxBuild 11.18.0 (check-gap f277),
// each CE0117 "Error(s) in expression.":
//
//	Integer parameter = $WorkflowContext      (the context object)
//	Integer parameter = $WorkflowContext/N    (a String attribute)
//
// and clean: the Integer parameter = an Integer attribute, an object
// parameter = $WorkflowContext. Only those two shapes are judged.
func (c *workflowTaskSignatureChecker) callMicroflowArgKind(label, mfQN string, sig *flowSignature, pm ast.WorkflowParameterMappingNode, contextEntity string) string {
	name := strings.TrimPrefix(strings.TrimSpace(pm.Parameter), "$")
	var p *flowParam
	for i := range sig.Params {
		if strings.EqualFold(sig.Params[i].Name, name) {
			p = &sig.Params[i]
		}
	}
	if p == nil || p.Object || p.Kind == "" {
		return ""
	}
	expr := strings.TrimSpace(pm.Expression)
	got := ""
	if strings.EqualFold(strings.TrimPrefix(expr, "$"), workflowContextVar) && strings.HasPrefix(expr, "$") {
		got = "the context object"
		if contextEntity != "" && contextEntity != "." {
			got += ", a " + contextEntity
		}
	} else if t, ok := c.exprKind(expr, contextEntity); ok && t == ast.TypeString && !strings.EqualFold(p.Kind, "String") {
		got = "a String"
	}
	if got == "" {
		return ""
	}
	return fmt.Sprintf("%s: microflow %s takes $%s as %s, and the mapping passes %s (%s) — the build fails CE0117 "+
		"\"Error(s) in expression.\"", label, mfQN, p.Name, withAn(p.Kind), expr, got)
}

// bareExpressionName reports an expression that is one bare identifier other
// than a literal keyword: `tomorrow`, not `$Var`, `true` or `Mod.Enum.Value`.
func bareExpressionName(expr string) bool {
	e := strings.TrimSpace(expr)
	if e == "" {
		return false
	}
	switch strings.ToLower(e) {
	case "true", "false", "empty":
		return false
	}
	for i, r := range e {
		switch {
		case r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'):
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}
