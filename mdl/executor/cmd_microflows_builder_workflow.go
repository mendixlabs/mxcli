// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"strings"
)

// wrapAction wraps a MicroflowAction in an ActionActivity with standard positioning.
func (fb *flowBuilder) wrapAction(action microflows.MicroflowAction, errorHandling *ast.ErrorHandlingClause) model.ID {
	activityX := fb.posX
	activity := &microflows.ActionActivity{
		BaseActivity: microflows.BaseActivity{
			BaseMicroflowObject: microflows.BaseMicroflowObject{
				BaseElement: model.BaseElement{ID: model.ID(types.GenerateID())},
				Position:    model.Point{X: fb.posX, Y: fb.posY},
				Size:        model.Size{Width: ActivityWidth, Height: ActivityHeight},
			},
			AutoGenerateCaption: true,
		},
		Action: action,
	}
	fb.objects = append(fb.objects, activity)
	fb.posX += fb.spacing

	fb.finishCustomErrorHandler(activity.ID, activityX, errorHandling, "")
	return activity.ID
}

func (fb *flowBuilder) addCallWorkflowAction(s *ast.CallWorkflowStmt) model.ID {
	wfQN := s.Workflow.Module + "." + s.Workflow.Name
	ctxVar := s.ContextVariable
	if len(s.Arguments) > 0 {
		// TRIM FIRST. A workflow's context is stored as a variable NAME, not as an
		// expression — but the argument arrives as an expression source, and the
		// visitor deliberately preserves an expression's trailing whitespace so a
		// multi-line expression round-trips byte-for-byte
		// (appendExpressionListTrailingWhitespace, and the tests that pin it).
		//
		// So a mapping written across two lines
		//
		//	call workflow M.WF (
		//	  Context = $Request
		//	);
		//
		// produced the name "Request\n  " and the build failed CE0109 "Undefined
		// variable 'Request\n  '". One-line calls were fine, and CALL MICROFLOW was
		// fine at any width — its arguments stay expressions, where the whitespace
		// is harmless. That asymmetry is why the fix belongs here, on the
		// name, rather than in the visitor: trimming there would break the
		// round-trip the whitespace exists for. (ako/mxcli-maintenance-2)
		ctxVar = strings.TrimSpace(fb.exprToString(s.Arguments[0].Value))
		// Strip leading $ if present
		if len(ctxVar) > 0 && ctxVar[0] == '$' {
			ctxVar = ctxVar[1:]
		}
	}

	action := &microflows.WorkflowCallAction{
		BaseElement:             model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:       convertErrorHandlingType(s.ErrorHandling),
		Workflow:                wfQN,
		WorkflowContextVariable: ctxVar,
		OutputVariableName:      s.OutputVariable,
		UseReturnVariable:       s.OutputVariable != "",
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addGetWorkflowDataAction(s *ast.GetWorkflowDataStmt) model.ID {
	action := &microflows.GetWorkflowDataAction{
		BaseElement:        model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:  convertErrorHandlingType(s.ErrorHandling),
		OutputVariableName: s.OutputVariable,
		Workflow:           s.Workflow.Module + "." + s.Workflow.Name,
		WorkflowVariable:   s.WorkflowVariable,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

// addGetAuthenticationDataAction writes `$x = get authentication data M.Doc`
// (Authentication$GetAuthenticationDataAction, Mendix 11.18; ako/mxcli#3230).
func (fb *flowBuilder) addGetAuthenticationDataAction(s *ast.GetAuthenticationDataStmt) model.ID {
	action := &microflows.GetAuthenticationDataAction{
		BaseElement:       model.BaseElement{ID: model.ID(types.GenerateID())},
		Authentication:    s.Authentication.String(),
		OutputVariable:    s.OutputVariable,
		ErrorHandlingType: convertErrorHandlingType(s.ErrorHandling),
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addGetWorkflowsAction(s *ast.GetWorkflowsStmt) model.ID {
	action := &microflows.GetWorkflowsAction{
		BaseElement:                 model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:           convertErrorHandlingType(s.ErrorHandling),
		OutputVariableName:          s.OutputVariable,
		WorkflowContextVariableName: s.WorkflowContextVariableName,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addGetWorkflowActivityRecordsAction(s *ast.GetWorkflowActivityRecordsStmt) model.ID {
	action := &microflows.GetWorkflowActivityRecordsAction{
		BaseElement:        model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:  convertErrorHandlingType(s.ErrorHandling),
		OutputVariableName: s.OutputVariable,
		WorkflowVariable:   s.WorkflowVariable,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

// addGenerateJumpToOptionsAction writes `generate jump to options $Workflow`
// (ako/mxcli#2703): its output is a System.WorkflowJumpToDetails object.
func (fb *flowBuilder) addGenerateJumpToOptionsAction(s *ast.GenerateJumpToOptionsStmt) model.ID {
	action := &microflows.GenerateJumpToOptionsAction{
		BaseElement:        model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:  convertErrorHandlingType(s.ErrorHandling),
		OutputVariableName: s.OutputVariable,
		WorkflowVariable:   s.WorkflowVariable,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

// addApplyJumpToOptionAction writes `apply jump to option $Details`
// (ako/mxcli#2703).
func (fb *flowBuilder) addApplyJumpToOptionAction(s *ast.ApplyJumpToOptionStmt) model.ID {
	action := &microflows.ApplyJumpToOptionAction{
		BaseElement:                   model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:             convertErrorHandlingType(s.ErrorHandling),
		OutputVariableName:            s.OutputVariable,
		WorkflowJumpToDetailsVariable: s.JumpToDetailsVariable,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addWorkflowOperationAction(s *ast.WorkflowOperationStmt) model.ID {
	var op microflows.WorkflowOperation
	switch s.OperationType {
	case "abort":
		// The reason is a Microflows$StringTemplate: LITERAL text with {n}
		// placeholders plus one parameter expression per placeholder — the
		// same rule as a send email subject (emailTemplate). A string literal
		// is the text; any other expression is the whole reason, stored as
		// '{1}' with the expression as its parameter. Storing the expression's
		// source as the text made the workflow abort with the reason
		// "trim($Reason)" while check, exec and mx check all passed
		// (ako/mxcli#3188). An expression that also states parameters is
		// refused (MDL-TEMPLATE01), as are unfilled placeholders (MDL-TEMPLATE02).
		fb.refuseMessageTemplates(s)
		fb.refuseTemplateGrammar(s)
		var tmpl microflows.EmailTemplate
		if s.Reason != nil {
			tmpl = fb.emailTemplate(&ast.EmailTemplateClause{Text: s.Reason, Params: s.ReasonParams})
		}
		op = &microflows.AbortOperation{
			BaseElement:      model.BaseElement{ID: model.ID(types.GenerateID())},
			Reason:           tmpl.Text,
			ReasonParameters: tmpl.Parameters,
			WorkflowVariable: s.WorkflowVariable,
		}
	case "continue":
		op = &microflows.ContinueOperation{
			BaseElement:      model.BaseElement{ID: model.ID(types.GenerateID())},
			WorkflowVariable: s.WorkflowVariable,
		}
	case "pause":
		op = &microflows.PauseOperation{
			BaseElement:      model.BaseElement{ID: model.ID(types.GenerateID())},
			WorkflowVariable: s.WorkflowVariable,
		}
	case "restart":
		op = &microflows.RestartOperation{
			BaseElement:      model.BaseElement{ID: model.ID(types.GenerateID())},
			WorkflowVariable: s.WorkflowVariable,
		}
	case "retry":
		op = &microflows.RetryOperation{
			BaseElement:      model.BaseElement{ID: model.ID(types.GenerateID())},
			WorkflowVariable: s.WorkflowVariable,
		}
	case "unpause":
		op = &microflows.UnpauseOperation{
			BaseElement:      model.BaseElement{ID: model.ID(types.GenerateID())},
			WorkflowVariable: s.WorkflowVariable,
		}
	}

	action := &microflows.WorkflowOperationAction{
		BaseElement:       model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType: convertErrorHandlingType(s.ErrorHandling),
		Operation:         op,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addSetTaskOutcomeAction(s *ast.SetTaskOutcomeStmt) model.ID {
	action := &microflows.SetTaskOutcomeAction{
		BaseElement:          model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:    convertErrorHandlingType(s.ErrorHandling),
		OutcomeValue:         s.OutcomeValue,
		WorkflowTaskVariable: s.WorkflowTaskVariable,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addOpenUserTaskAction(s *ast.OpenUserTaskStmt) model.ID {
	action := &microflows.OpenUserTaskAction{
		BaseElement:       model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType: convertErrorHandlingType(s.ErrorHandling),
		UserTaskVariable:  s.UserTaskVariable,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addNotifyWorkflowAction(s *ast.NotifyWorkflowStmt) model.ID {
	action := &microflows.NotifyWorkflowAction{
		BaseElement:        model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:  convertErrorHandlingType(s.ErrorHandling),
		OutputVariableName: s.OutputVariable,
		WorkflowVariable:   s.WorkflowVariable,
	}
	if s.Target != "" {
		fb.setNotifyTarget(action, s.Target)
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addActivateAdHocActivityAction(s *ast.ActivateAdHocActivityStmt) model.ID {
	action := &microflows.ActivateAdHocSubProcessActivityAction{
		BaseElement:        model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:  convertErrorHandlingType(s.ErrorHandling),
		OutputVariableName: s.OutputVariable,
		WorkflowVariable:   s.WorkflowVariable,
	}
	if s.Target != "" {
		fb.setAdHocActivityTarget(action, s.Target)
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addOpenWorkflowAction(s *ast.OpenWorkflowStmt) model.ID {
	action := &microflows.OpenWorkflowAction{
		BaseElement:       model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType: convertErrorHandlingType(s.ErrorHandling),
		WorkflowVariable:  s.WorkflowVariable,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addLockWorkflowAction(s *ast.LockWorkflowStmt) model.ID {
	action := &microflows.LockWorkflowAction{
		BaseElement:       model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType: convertErrorHandlingType(s.ErrorHandling),
		PauseAllWorkflows: s.PauseAllWorkflows,
		WorkflowVariable:  s.WorkflowVariable,
		Workflow:          s.Workflow,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}

func (fb *flowBuilder) addUnlockWorkflowAction(s *ast.UnlockWorkflowStmt) model.ID {
	action := &microflows.UnlockWorkflowAction{
		BaseElement:              model.BaseElement{ID: model.ID(types.GenerateID())},
		ErrorHandlingType:        convertErrorHandlingType(s.ErrorHandling),
		ResumeAllPausedWorkflows: s.ResumeAllPausedWorkflows,
		WorkflowVariable:         s.WorkflowVariable,
		Workflow:                 s.Workflow,
	}
	return fb.wrapAction(action, s.ErrorHandling)
}
