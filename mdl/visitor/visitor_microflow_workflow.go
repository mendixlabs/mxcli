// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

func buildCallWorkflowStatement(ctx parser.ICallWorkflowStatementContext) *ast.CallWorkflowStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.CallWorkflowStatementContext)
	stmt := &ast.CallWorkflowStmt{}

	// With the positional form there are two VARIABLEs — the output variable
	// before the `=`, and the context object inside the parentheses — so which
	// one is which depends on whether an EQUALS is present.
	vars := c.AllVARIABLE()
	positional := ""
	switch {
	case c.EQUALS() != nil && len(vars) >= 2:
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
		positional = strings.TrimPrefix(vars[1].GetText(), "$")
	case c.EQUALS() != nil && len(vars) == 1:
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
	case len(vars) >= 1:
		positional = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if qn := c.QualifiedName(); qn != nil {
		stmt.Workflow = buildQualifiedName(qn)
	}
	if argList := c.CallArgumentList(); argList != nil {
		stmt.Arguments = buildCallArgumentList(argList)
	} else if positional != "" {
		// Named form omitted: the single argument IS the workflow context. The
		// parameter name is not stored in the model, so the builder keys off the
		// value alone — see addCallWorkflowAction.
		stmt.ContextVariable = positional
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildGetWorkflowDataStatement(ctx parser.IGetWorkflowDataStatementContext) *ast.GetWorkflowDataStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.GetWorkflowDataStatementContext)
	stmt := &ast.GetWorkflowDataStmt{}

	vars := c.AllVARIABLE()
	// First VARIABLE is the output variable (if there's an EQUALS), last is the workflow variable
	if c.EQUALS() != nil && len(vars) >= 2 {
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
		stmt.WorkflowVariable = strings.TrimPrefix(vars[1].GetText(), "$")
	} else if len(vars) >= 1 {
		stmt.WorkflowVariable = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if qn := c.QualifiedName(); qn != nil {
		stmt.Workflow = buildQualifiedName(qn)
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildGetAuthenticationDataStatement(ctx parser.IGetAuthenticationDataStatementContext) *ast.GetAuthenticationDataStmt {
	c, ok := ctx.(*parser.GetAuthenticationDataStatementContext)
	if !ok || c == nil {
		return nil
	}
	stmt := &ast.GetAuthenticationDataStmt{}
	if v := c.VARIABLE(); v != nil {
		stmt.OutputVariable = strings.TrimPrefix(v.GetText(), "$")
	}
	if qn := c.QualifiedName(); qn != nil {
		stmt.Authentication = buildQualifiedName(qn)
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildGetWorkflowsStatement(ctx parser.IGetWorkflowsStatementContext) *ast.GetWorkflowsStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.GetWorkflowsStatementContext)
	stmt := &ast.GetWorkflowsStmt{}

	vars := c.AllVARIABLE()
	if c.EQUALS() != nil && len(vars) >= 2 {
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
		stmt.WorkflowContextVariableName = strings.TrimPrefix(vars[1].GetText(), "$")
	} else if len(vars) >= 1 {
		stmt.WorkflowContextVariableName = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildGetWorkflowActivityRecordsStatement(ctx parser.IGetWorkflowActivityRecordsStatementContext) *ast.GetWorkflowActivityRecordsStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.GetWorkflowActivityRecordsStatementContext)
	stmt := &ast.GetWorkflowActivityRecordsStmt{}

	vars := c.AllVARIABLE()
	if c.EQUALS() != nil && len(vars) >= 2 {
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
		stmt.WorkflowVariable = strings.TrimPrefix(vars[1].GetText(), "$")
	} else if len(vars) >= 1 {
		stmt.WorkflowVariable = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

// outputAndInputVariable splits `[$Out =] … $In`: with an EQUALS the first
// variable is the output and the second the input, else the only one is the
// input.
func outputAndInputVariable(hasEquals bool, vars []antlr.TerminalNode) (out, in string) {
	if hasEquals && len(vars) >= 2 {
		return strings.TrimPrefix(vars[0].GetText(), "$"), strings.TrimPrefix(vars[1].GetText(), "$")
	}
	if len(vars) >= 1 {
		return "", strings.TrimPrefix(vars[0].GetText(), "$")
	}
	return "", ""
}

func buildGenerateJumpToOptionsStatement(ctx parser.IGenerateJumpToOptionsStatementContext) *ast.GenerateJumpToOptionsStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.GenerateJumpToOptionsStatementContext)
	stmt := &ast.GenerateJumpToOptionsStmt{}
	stmt.OutputVariable, stmt.WorkflowVariable = outputAndInputVariable(c.EQUALS() != nil, c.AllVARIABLE())
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildApplyJumpToOptionStatement(ctx parser.IApplyJumpToOptionStatementContext) *ast.ApplyJumpToOptionStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.ApplyJumpToOptionStatementContext)
	stmt := &ast.ApplyJumpToOptionStmt{}
	stmt.OutputVariable, stmt.JumpToDetailsVariable = outputAndInputVariable(c.EQUALS() != nil, c.AllVARIABLE())
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildWorkflowOperationStatement(ctx parser.IWorkflowOperationStatementContext) *ast.WorkflowOperationStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.WorkflowOperationStatementContext)
	stmt := &ast.WorkflowOperationStmt{}

	if opType := c.WorkflowOperationType(); opType != nil {
		ot := opType.(*parser.WorkflowOperationTypeContext)
		v := ot.VARIABLE()
		if v != nil {
			stmt.WorkflowVariable = strings.TrimPrefix(v.GetText(), "$")
		}

		if ot.ABORT() != nil {
			stmt.OperationType = "abort"
			if expr := ot.Expression(); expr != nil {
				stmt.Reason = buildExpression(expr)
			}
			if tp := ot.TemplateParams(); tp != nil {
				stmt.ReasonParams = buildTemplateParams(tp)
			}
		} else if ot.CONTINUE() != nil {
			stmt.OperationType = "continue"
		} else if ot.PAUSE() != nil {
			stmt.OperationType = "pause"
		} else if ot.RESTART() != nil {
			stmt.OperationType = "restart"
		} else if ot.RETRY() != nil {
			stmt.OperationType = "retry"
		} else if ot.UNPAUSE() != nil {
			stmt.OperationType = "unpause"
		}
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildSetTaskOutcomeStatement(ctx parser.ISetTaskOutcomeStatementContext) *ast.SetTaskOutcomeStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.SetTaskOutcomeStatementContext)
	stmt := &ast.SetTaskOutcomeStmt{}

	if v := c.VARIABLE(); v != nil {
		stmt.WorkflowTaskVariable = strings.TrimPrefix(v.GetText(), "$")
	}
	if str := c.STRING_LITERAL(); str != nil {
		stmt.OutcomeValue = unquoteStringLit(str)
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildOpenUserTaskStatement(ctx parser.IOpenUserTaskStatementContext) *ast.OpenUserTaskStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.OpenUserTaskStatementContext)
	stmt := &ast.OpenUserTaskStmt{}

	if v := c.VARIABLE(); v != nil {
		stmt.UserTaskVariable = strings.TrimPrefix(v.GetText(), "$")
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildNotifyWorkflowStatement(ctx parser.INotifyWorkflowStatementContext) *ast.NotifyWorkflowStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.NotifyWorkflowStatementContext)
	stmt := &ast.NotifyWorkflowStmt{}

	vars := c.AllVARIABLE()
	if c.EQUALS() != nil && len(vars) >= 2 {
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
		stmt.WorkflowVariable = strings.TrimPrefix(vars[1].GetText(), "$")
	} else if len(vars) >= 1 {
		stmt.WorkflowVariable = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if qn := c.QualifiedName(); qn != nil {
		stmt.Target = getQualifiedNameText(qn)
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

// buildActivateAdHocActivityStatement builds `[$Activated =] activate adhoc
// activity $Workflow target Module.Workflow.Activity` (ako/mxcli#3229).
func buildActivateAdHocActivityStatement(ctx parser.IActivateAdHocActivityStatementContext) *ast.ActivateAdHocActivityStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.ActivateAdHocActivityStatementContext)
	stmt := &ast.ActivateAdHocActivityStmt{}
	vars := c.AllVARIABLE()
	if c.EQUALS() != nil && len(vars) >= 2 {
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
		stmt.WorkflowVariable = strings.TrimPrefix(vars[1].GetText(), "$")
	} else if len(vars) >= 1 {
		stmt.WorkflowVariable = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if qn := c.QualifiedName(); qn != nil {
		stmt.Target = getQualifiedNameText(qn)
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildOpenWorkflowStatement(ctx parser.IOpenWorkflowStatementContext) *ast.OpenWorkflowStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.OpenWorkflowStatementContext)
	stmt := &ast.OpenWorkflowStmt{}

	if v := c.VARIABLE(); v != nil {
		stmt.WorkflowVariable = strings.TrimPrefix(v.GetText(), "$")
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildLockWorkflowStatement(ctx parser.ILockWorkflowStatementContext) *ast.LockWorkflowStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.LockWorkflowStatementContext)
	stmt := &ast.LockWorkflowStmt{}

	if v := c.VARIABLE(); v != nil {
		stmt.WorkflowVariable = strings.TrimPrefix(v.GetText(), "$")
	} else if qn := c.QualifiedName(); qn != nil {
		stmt.Workflow = getQualifiedNameText(qn)
	}
	// `pause all` after a workflow, or the bare `lock workflow all`.
	if c.PAUSE() != nil || len(c.AllALL()) > 0 {
		stmt.PauseAllWorkflows = true
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

func buildUnlockWorkflowStatement(ctx parser.IUnlockWorkflowStatementContext) *ast.UnlockWorkflowStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.UnlockWorkflowStatementContext)
	stmt := &ast.UnlockWorkflowStmt{}

	if v := c.VARIABLE(); v != nil {
		stmt.WorkflowVariable = strings.TrimPrefix(v.GetText(), "$")
	} else if qn := c.QualifiedName(); qn != nil {
		stmt.Workflow = getQualifiedNameText(qn)
	}
	if c.UNPAUSE() != nil || len(c.AllALL()) > 0 {
		stmt.ResumeAllPausedWorkflows = true
	}
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}
