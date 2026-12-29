// SPDX-License-Identifier: Apache-2.0

package ast

// CallWorkflowStmt represents: [$Wf =] CALL WORKFLOW Module.WF_Name ($ContextObj)
type CallWorkflowStmt struct {
	OutputVariable string
	Workflow       QualifiedName
	Arguments      []CallArgument
	// ContextVariable carries the positional form `call workflow X ($Ctx)`. A
	// workflow has exactly one context parameter and the model stores only the
	// variable, so DESCRIBE can only emit that form — see the grammar note.
	ContextVariable string
	ErrorHandling   *ErrorHandlingClause
	Annotations     *ActivityAnnotations
}

func (*CallWorkflowStmt) isMicroflowStatement() {}

// GetWorkflowDataStmt represents: [$Data =] GET WORKFLOW DATA $WorkflowVar AS Module.WorkflowName
type GetWorkflowDataStmt struct {
	OutputVariable   string
	WorkflowVariable string
	Workflow         QualifiedName
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*GetWorkflowDataStmt) isMicroflowStatement() {}

// GetAuthenticationDataStmt represents:
// $Data = GET AUTHENTICATION DATA Module.Document [ON ERROR ...]
// (Authentication$GetAuthenticationDataAction, Mendix 11.18). The output is
// an object of System.AuthenticationData.
type GetAuthenticationDataStmt struct {
	OutputVariable string
	Authentication QualifiedName
	ErrorHandling  *ErrorHandlingClause
	Annotations    *ActivityAnnotations
}

func (*GetAuthenticationDataStmt) isMicroflowStatement() {}

// GetWorkflowsStmt represents: [$Wfs =] GET WORKFLOWS FOR $ContextObj
type GetWorkflowsStmt struct {
	OutputVariable              string
	WorkflowContextVariableName string
	ErrorHandling               *ErrorHandlingClause
	Annotations                 *ActivityAnnotations
}

func (*GetWorkflowsStmt) isMicroflowStatement() {}

// GenerateJumpToOptionsStmt represents: [$Details =] GENERATE JUMP TO OPTIONS $WorkflowVar
// (Microflows$GenerateJumpToOptionsAction, ako/mxcli#2703).
type GenerateJumpToOptionsStmt struct {
	OutputVariable   string
	WorkflowVariable string
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*GenerateJumpToOptionsStmt) isMicroflowStatement() {}

// ApplyJumpToOptionStmt represents: [$Result =] APPLY JUMP TO OPTION $DetailsVar
// (Microflows$ApplyJumpToOptionAction, ako/mxcli#2703).
type ApplyJumpToOptionStmt struct {
	OutputVariable        string
	JumpToDetailsVariable string
	ErrorHandling         *ErrorHandlingClause
	Annotations           *ActivityAnnotations
}

func (*ApplyJumpToOptionStmt) isMicroflowStatement() {}

// GetWorkflowActivityRecordsStmt represents: [$Records =] GET WORKFLOW ACTIVITY RECORDS $WorkflowVar
type GetWorkflowActivityRecordsStmt struct {
	OutputVariable   string
	WorkflowVariable string
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*GetWorkflowActivityRecordsStmt) isMicroflowStatement() {}

// WorkflowOperationStmt represents: WORKFLOW OPERATION <type> $WorkflowVar [REASON '...' [WITH ({1} = ...)]]
type WorkflowOperationStmt struct {
	OperationType    string // ABORT, CONTINUE, PAUSE, RESTART, RETRY, UNPAUSE
	WorkflowVariable string
	Reason           Expression      // Only for ABORT: the text template, or an expression for the whole text
	ReasonParams     []TemplateParam // Only for ABORT: `with ({1} = …)`, filling Reason's {n}
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*WorkflowOperationStmt) isMicroflowStatement() {}

// SetTaskOutcomeStmt represents: SET TASK OUTCOME $UserTask 'OutcomeName'
type SetTaskOutcomeStmt struct {
	WorkflowTaskVariable string
	OutcomeValue         string
	ErrorHandling        *ErrorHandlingClause
	Annotations          *ActivityAnnotations
}

func (*SetTaskOutcomeStmt) isMicroflowStatement() {}

// OpenUserTaskStmt represents: OPEN USER TASK $UserTask
type OpenUserTaskStmt struct {
	UserTaskVariable string
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*OpenUserTaskStmt) isMicroflowStatement() {}

// NotifyWorkflowStmt represents: [$Result =] NOTIFY WORKFLOW $WorkflowVar [TARGET Module.Workflow.Name]
type NotifyWorkflowStmt struct {
	OutputVariable   string
	WorkflowVariable string
	Target           string // Module.Workflow.ElementName; "" when the clause is absent
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*NotifyWorkflowStmt) isMicroflowStatement() {}

// ActivateAdHocActivityStmt represents: [$Result =] ACTIVATE ADHOC ACTIVITY
// $WorkflowVar [TARGET Module.Workflow.Activity] (Mendix 11.18; ako/mxcli#3229).
type ActivateAdHocActivityStmt struct {
	OutputVariable   string
	WorkflowVariable string
	Target           string // Module.Workflow.ActivityName; "" when the clause is absent
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*ActivateAdHocActivityStmt) isMicroflowStatement() {}

// OpenWorkflowStmt represents: OPEN WORKFLOW $WorkflowVar
type OpenWorkflowStmt struct {
	WorkflowVariable string
	ErrorHandling    *ErrorHandlingClause
	Annotations      *ActivityAnnotations
}

func (*OpenWorkflowStmt) isMicroflowStatement() {}

// LockWorkflowStmt represents: LOCK WORKFLOW ($WorkflowVar | ALL)
type LockWorkflowStmt struct {
	WorkflowVariable string
	// Workflow is the qualified name of the workflow definition, the other
	// selection Studio Pro offers ("Input type: workflow document").
	Workflow string
	// PauseAllWorkflows is `pause all`, Studio Pro's "Pause instances". The bare
	// `lock workflow all` also sets it, with no selection — the form check and
	// exec refuse (mendixlabs/mxcli#870).
	PauseAllWorkflows bool
	ErrorHandling     *ErrorHandlingClause
	Annotations       *ActivityAnnotations
}

func (*LockWorkflowStmt) isMicroflowStatement() {}

// UnlockWorkflowStmt represents: UNLOCK WORKFLOW ($WorkflowVar | ALL)
type UnlockWorkflowStmt struct {
	WorkflowVariable string
	Workflow         string // qualified name; see LockWorkflowStmt
	// ResumeAllPausedWorkflows is `unpause all`, "Unpause instances".
	ResumeAllPausedWorkflows bool
	ErrorHandling            *ErrorHandlingClause
	Annotations              *ActivityAnnotations
}

func (*UnlockWorkflowStmt) isMicroflowStatement() {}
