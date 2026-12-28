// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// exprKind types a workflow expression that is a literal or a single
// $WorkflowContext attribute; ok is false for anything else, which is left
// unjudged rather than guessed at.
func (c *workflowTaskSignatureChecker) exprKind(expr, contextEntity string) (ast.DataTypeKind, bool) {
	if strings.TrimSpace(expr) == "" {
		return ast.TypeUnknown, false
	}
	e, ok := visitor.ParseExpressionText(expr)
	if !ok {
		return ast.TypeUnknown, false
	}
	switch x := unwrapWorkflowExpr(e).(type) {
	case *ast.LiteralExpr:
		switch x.Kind {
		case ast.LiteralString:
			return ast.TypeString, true
		case ast.LiteralInteger:
			return ast.TypeInteger, true
		case ast.LiteralDecimal:
			return ast.TypeDecimal, true
		case ast.LiteralBoolean:
			return ast.TypeBoolean, true
		}
	case *ast.AttributePathExpr:
		if contextEntity == "" || contextEntity == "." || !strings.EqualFold(strings.TrimPrefix(x.Variable, "$"), workflowContextVar) {
			return ast.TypeUnknown, false
		}
		steps := expressionPathSteps(x)
		if len(steps) != 1 || strings.Contains(steps[0], ".") {
			return ast.TypeUnknown, false
		}
		t, ok := retrieveAttributeType(c.ctx, c.sc, contextEntity, steps[0])
		if !ok || t.Kind == ast.TypeUnknown {
			return ast.TypeUnknown, false
		}
		return t.Kind, true
	}
	return ast.TypeUnknown, false
}

// validateWorkflowActivityExprKinds reports activity expressions of the wrong
// type, check-gap sweep 8. Measured on MxBuild 11.16.1, each CE0117 "Error(s)
// in expression.":
//
//	boundary timer delay 5 (an Integer)                     f168
//	user task due date $WorkflowContext/N (a String)        f196
//	user task name template {1} = $WorkflowContext/When     f197 (a DateTime)
//
// and clean: a DateTime attribute or addDays(…) as delay or due date, a String
// attribute or toString(…) as a template parameter.
func validateWorkflowActivityExprKinds(ctx *ExecContext, activities []ast.WorkflowActivityNode, contextEntity string, sc *scriptContext) []string {
	c := newWorkflowTaskSignatureChecker(ctx, sc)
	if c == nil {
		return nil
	}
	var errs []string
	walkWorkflowActivities(activities, func(a ast.WorkflowActivityNode) {
		for _, be := range workflowActivityBoundaryEvents(a) {
			if !strings.Contains(be.EventType, "Timer") {
				continue
			}
			if t, ok := c.exprKind(be.Delay, contextEntity); ok && t != ast.TypeDateTime && t != ast.TypeDate {
				errs = append(errs, fmt.Sprintf("boundary timer: the delay %s is %s, not a DateTime — the build fails CE0117 "+
					"\"Error(s) in expression.\" (give it a DateTime, such as `addDays([%%CurrentDateTime%%], 3)`)",
					strings.TrimSpace(be.Delay), withAn(t.String())))
			}
		}
		if wt, ok := a.(*ast.WorkflowWaitForTimerNode); ok {
			// check-gap f279, measured on MxBuild 11.18.0: `wait for timer
			// T1 5` is CE0117; `addHours([%CurrentDateTime%], 1)` builds.
			if t, ok := c.exprKind(wt.DelayExpression, contextEntity); ok && t != ast.TypeDateTime && t != ast.TypeDate {
				errs = append(errs, fmt.Sprintf("wait for timer %s: the delay %s is %s, not a DateTime — the build fails CE0117 "+
					"\"Error(s) in expression.\" (give it a DateTime, such as `addHours([%%CurrentDateTime%%], 1)`)",
					wt.Name, strings.TrimSpace(wt.DelayExpression), withAn(t.String())))
			}
			return
		}
		n, ok := a.(*ast.WorkflowUserTaskNode)
		if !ok {
			return
		}
		label := "user task " + workflowUserTaskLabel(n)
		if n.IsMultiUser {
			label = "multi " + label
		}
		errs = append(errs, validateWorkflowDueDate(ctx, sc, label, n.DueDate, contextEntity)...)
		for _, tpl := range []struct {
			what   string
			params []ast.WorkflowTemplateParam
		}{{"task name", n.TaskNameParams}, {"description", n.TaskDescriptionParams}} {
			what := tpl.what
			for _, p := range tpl.params {
				if t, ok := c.exprKind(p.Expression, contextEntity); ok && t != ast.TypeString {
					errs = append(errs, fmt.Sprintf("%s: %s parameter {%d} = %s is %s, not a String — the build fails CE0117 "+
						"\"Error(s) in expression.\" (convert it, such as `toString(%s)`)",
						label, what, p.Index, strings.TrimSpace(p.Expression), withAn(t.String()), strings.TrimSpace(p.Expression)))
				}
			}
		}
	})
	return errs
}

// validateWorkflowCallWorkflowContexts reports a `call workflow` activity that
// passes the caller's context to a workflow whose context entity the caller's
// is not (check-gap f170). Measured on MxBuild 11.16.1: a sub-workflow on
// another entity is CE0117 "Error(s) in expression."; the same entity builds.
// Only the implicit pass and `WorkflowContext = $WorkflowContext` are judged.
func validateWorkflowCallWorkflowContexts(ctx *ExecContext, activities []ast.WorkflowActivityNode, contextEntity string, sc *scriptContext) []string {
	c := newWorkflowTaskSignatureChecker(ctx, sc)
	if c == nil || contextEntity == "" || contextEntity == "." {
		return nil
	}
	var errs []string
	walkWorkflowActivities(activities, func(a ast.WorkflowActivityNode) {
		n, ok := a.(*ast.WorkflowCallWorkflowNode)
		if !ok {
			return
		}
		for _, pm := range n.ParameterMappings {
			if !strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(pm.Expression), "$"), workflowContextVar) {
				return
			}
		}
		target := workflowContextEntity(ctx, sc, n.Workflow)
		if target == "" || c.contextAssignableTo(contextEntity, target) != inheritanceNo {
			return
		}
		errs = append(errs, fmt.Sprintf("call workflow %s: it takes %s as its context, and this workflow passes its own %s — "+
			"the build fails CE0117 \"Error(s) in expression.\" (call a workflow on %s or a generalization of it)",
			n.Workflow.String(), target, contextEntity, contextEntity))
	})
	return errs
}

// workflowContextEntity is a workflow's context entity, from the script first,
// then the project; "" when neither knows the workflow.
func workflowContextEntity(ctx *ExecContext, sc *scriptContext, qn ast.QualifiedName) string {
	if sc != nil {
		if e, ok := sc.workflowContexts[strings.ToLower(qn.String())]; ok {
			return e
		}
	}
	if wf := findStoredWorkflow(ctx, qn); wf != nil && wf.Parameter != nil {
		return wf.Parameter.EntityRef
	}
	return ""
}
