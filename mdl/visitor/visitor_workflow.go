// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/deprecation"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// ExitCreateWorkflowStatement handles CREATE WORKFLOW statements.
func (b *Builder) ExitCreateWorkflowStatement(ctx *parser.CreateWorkflowStatementContext) {
	name := ctx.QualifiedName()
	if name == nil {
		return
	}

	stmt := &ast.CreateWorkflowStmt{
		Name: buildQualifiedName(name),
	}

	// Header clauses are a SET, not a sequence (ako/mxcli#586): each one is read
	// off its own clause context, so nothing here depends on the order they were
	// written in, and no clause's qualified name or string can be mistaken for
	// another's. The rule this replaces read `names[1]` or `names[2]` for the
	// overview page depending on whether PARAMETER was present — which is the
	// shape of reading that made the order load-bearing in the first place.
	b.checkWorkflowClausesAtMostOnce(ctx)
	for _, clause := range ctx.AllWorkflowHeaderClause() {
		hc, ok := clause.(*parser.WorkflowHeaderClauseContext)
		if !ok {
			continue
		}
		switch {
		case hc.FOLDER() != nil:
			if tok := hc.GetFolder(); tok != nil {
				stmt.Folder = unquoteStringLit(tok)
			}
		case hc.PARAMETER() != nil:
			if v := hc.VARIABLE(); v != nil {
				stmt.ParameterVar = v.GetText()
			}
			if qn := hc.QualifiedName(); qn != nil {
				stmt.ParameterEntity = buildQualifiedName(qn)
			}
		case hc.DISPLAY() != nil:
			if tok := hc.GetDisplay(); tok != nil {
				stmt.DisplayName = unquoteStringLit(tok)
			}
			stmt.DisplayParams = buildWorkflowTemplateParams(hc.TemplateParams())
		case hc.DESCRIPTION() != nil:
			if tok := hc.GetDescription(); tok != nil {
				stmt.Description = unquoteStringLit(tok)
			}
			stmt.DescriptionParams = buildWorkflowTemplateParams(hc.TemplateParams())
		case hc.EXPORT() != nil && hc.LEVEL() != nil:
			// HIDDEN_KW is read alongside IDENTIFIER because `Hidden` was an
			// ordinary identifier here until the microflow header clauses made it
			// a keyword — at which point this read silently produced "" and three
			// tests caught it. Any rule taking a bare IDENTIFIER for a fixed
			// vocabulary has the same fragility.
			switch {
			case hc.IDENTIFIER() != nil:
				stmt.ExportLevel = hc.IDENTIFIER().GetText()
			case hc.HIDDEN_KW() != nil:
				stmt.ExportLevel = hc.HIDDEN_KW().GetText()
			case hc.API() != nil:
				stmt.ExportLevel = "API"
			}
		case hc.OVERVIEW() != nil && hc.PAGE() != nil:
			if qn := hc.QualifiedName(); qn != nil {
				stmt.OverviewPage = buildQualifiedName(qn)
			}
		case hc.DUE() != nil && hc.DATE_TYPE() != nil:
			stmt.DueDate = workflowExpressionText(hc.GetDueDate())
		case hc.ANNOTATION() != nil:
			if tok := hc.GetAnnotationText(); tok != nil {
				stmt.Annotation = unquoteStringLit(tok)
			}
		case hc.WorkflowEventHandlerClause() != nil:
			h, ok := hc.WorkflowEventHandlerClause().(*parser.WorkflowEventHandlerClauseContext)
			if !ok {
				continue
			}
			node := ast.WorkflowEventHandlerNode{AnyEvent: h.ANY() != nil}
			if qn := h.QualifiedName(); qn != nil {
				node.Microflow = buildQualifiedName(qn)
			}
			for _, id := range h.AllIDENTIFIER() {
				node.EventTypes = append(node.EventTypes, id.GetText())
			}
			if str := h.STRING_LITERAL(); str != nil {
				node.Description = unquoteStringLit(str)
			}
			stmt.EventHandlers = append(stmt.EventHandlers, node)
		}
	}

	// Parse CREATE OR MODIFY
	createStmt := findParentCreateStatement(ctx)
	if createStmt != nil {
		if createStmt.OR() != nil && (createStmt.MODIFY() != nil || createStmt.REPLACE() != nil) {
			stmt.CreateOrModify = true
		}
	}
	stmt.Documentation, stmt.DocumentationSet = findDocComment(ctx)

	// Parse body
	if body := ctx.WorkflowMainBody(); body != nil {
		stmt.Activities = buildWorkflowMainBody(body)
	}
	for _, espCtx := range ctx.AllWorkflowEventSubProcess() {
		stmt.EventSubProcesses = append(stmt.EventSubProcesses, buildWorkflowEventSubProcess(espCtx))
	}

	b.statements = append(b.statements, stmt)
}

// exitAlterWorkflowStatement handles ALTER WORKFLOW Module.Name { actions }.
func (b *Builder) exitAlterWorkflowStatement(ctx *parser.AlterStatementContext) {
	qn := ctx.QualifiedName()
	if qn == nil {
		return
	}

	stmt := &ast.AlterWorkflowStmt{
		Name: buildQualifiedName(qn),
	}

	// ALTER's INSERT/REPLACE ACTIVITY take a whole workflow activity, user tasks
	// included, so the at-most-once rule has to be applied here as well.
	b.checkWorkflowClausesAtMostOnce(ctx)

	// The generic block (ako/mxcli#712), or the old per-action form, whose
	// every action is a registered alias of a generic operation.
	for _, opCtx := range ctx.AllAlterWorkflowOperation() {
		stmt.Operations = append(stmt.Operations, b.buildAlterWorkflowOperation(opCtx.(*parser.AlterWorkflowOperationContext))...)
	}
	for _, actionCtx := range ctx.AllAlterWorkflowAction() {
		op := buildAlterWorkflowAction(actionCtx.(*parser.AlterWorkflowActionContext))
		if op != nil {
			stmt.Operations = append(stmt.Operations, op)
		}
	}
	b.recordOldAlterWorkflowActions(ctx)

	b.statements = append(b.statements, stmt)
}

// buildAlterWorkflowAction converts a single ALTER WORKFLOW action to an AST operation.
func buildAlterWorkflowAction(ctx *parser.AlterWorkflowActionContext) ast.AlterWorkflowOp {
	// SET workflowSetProperty
	if ctx.SET() != nil && ctx.WorkflowSetProperty() != nil {
		return buildWorkflowSetPropertyOp(ctx.WorkflowSetProperty().(*parser.WorkflowSetPropertyContext))
	}

	// SET ACTIVITY alterActivityRef activitySetProperty
	if ctx.SET() != nil && ctx.ACTIVITY() != nil && ctx.ActivitySetProperty() != nil {
		if ctx.AlterActivityRef() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		return buildActivitySetPropertyOp(ctx.ActivitySetProperty().(*parser.ActivitySetPropertyContext), ref, atPos)
	}

	// INSERT AFTER alterActivityRef workflowActivityStmt
	if ctx.INSERT() != nil && ctx.AFTER() != nil && ctx.WorkflowActivityStmt() != nil {
		if ctx.AlterActivityRef() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		act := buildWorkflowActivityStmt(ctx.WorkflowActivityStmt())
		if act == nil {
			return nil
		}
		return &ast.InsertAfterOp{
			ActivityRef:   ref,
			AtPosition:    atPos,
			NewActivities: []ast.WorkflowActivityNode{act},
		}
	}

	// DROP ACTIVITY alterActivityRef
	if ctx.DROP() != nil && ctx.ACTIVITY() != nil {
		if ctx.AlterActivityRef() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		return &ast.DropActivityOp{
			ActivityRef: ref,
			AtPosition:  atPos,
		}
	}

	// REPLACE ACTIVITY alterActivityRef WITH workflowActivityStmt
	if ctx.REPLACE() != nil && ctx.ACTIVITY() != nil && ctx.WorkflowActivityStmt() != nil {
		if ctx.AlterActivityRef() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		act := buildWorkflowActivityStmt(ctx.WorkflowActivityStmt())
		if act == nil {
			return nil
		}
		return &ast.ReplaceActivityOp{
			ActivityRef:   ref,
			AtPosition:    atPos,
			NewActivities: []ast.WorkflowActivityNode{act},
		}
	}

	// INSERT OUTCOME 'name' ON alterActivityRef { workflowBody }
	if ctx.INSERT() != nil && ctx.OUTCOME() != nil {
		if ctx.AlterActivityRef() == nil || ctx.STRING_LITERAL() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		outcomeName := unquoteStringLit(ctx.STRING_LITERAL())
		var activities []ast.WorkflowActivityNode
		if body := ctx.WorkflowBody(); body != nil {
			activities = buildWorkflowBody(body)
		}
		return &ast.InsertOutcomeOp{
			OutcomeName: outcomeName,
			ActivityRef: ref,
			AtPosition:  atPos,
			Activities:  activities,
		}
	}

	// INSERT PATH ON alterActivityRef { workflowBody }
	if ctx.INSERT() != nil && ctx.PATH() != nil && ctx.BOUNDARY() == nil {
		if ctx.AlterActivityRef() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		var activities []ast.WorkflowActivityNode
		if body := ctx.WorkflowBody(); body != nil {
			activities = buildWorkflowBody(body)
		}
		return &ast.InsertPathOp{
			ActivityRef: ref,
			AtPosition:  atPos,
			Activities:  activities,
		}
	}

	// DROP OUTCOME 'name' ON alterActivityRef
	if ctx.DROP() != nil && ctx.OUTCOME() != nil {
		if ctx.AlterActivityRef() == nil || ctx.STRING_LITERAL() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		outcomeName := unquoteStringLit(ctx.STRING_LITERAL())
		return &ast.DropOutcomeOp{
			OutcomeName: outcomeName,
			ActivityRef: ref,
			AtPosition:  atPos,
		}
	}

	// DROP PATH 'caption' ON alterActivityRef
	if ctx.DROP() != nil && ctx.PATH() != nil && ctx.BOUNDARY() == nil {
		if ctx.AlterActivityRef() == nil || ctx.STRING_LITERAL() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		pathCaption := unquoteStringLit(ctx.STRING_LITERAL())
		return &ast.DropPathOp{
			PathCaption: pathCaption,
			ActivityRef: ref,
			AtPosition:  atPos,
		}
	}

	// INSERT BOUNDARY EVENT workflowBoundaryEventClause ON alterActivityRef
	if ctx.INSERT() != nil && ctx.BOUNDARY() != nil {
		if ctx.AlterActivityRef() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		be := buildBoundaryEventNode(ctx.WorkflowBoundaryEventClause())
		return &ast.InsertBoundaryEventOp{
			ActivityRef: ref,
			AtPosition:  atPos,
			EventType:   be.EventType,
			Delay:       be.Delay,
			Activities:  be.Activities,
		}
	}

	// DROP BOUNDARY EVENT ON alterActivityRef
	if ctx.DROP() != nil && ctx.BOUNDARY() != nil {
		if ctx.AlterActivityRef() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		return &ast.DropBoundaryEventOp{
			ActivityRef: ref,
			AtPosition:  atPos,
		}
	}

	// INSERT CONDITION 'value' ON alterActivityRef { workflowBody }
	if ctx.INSERT() != nil && ctx.CONDITION() != nil {
		if ctx.AlterActivityRef() == nil || ctx.STRING_LITERAL() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		condition := unquoteStringLit(ctx.STRING_LITERAL())
		var activities []ast.WorkflowActivityNode
		if body := ctx.WorkflowBody(); body != nil {
			activities = buildWorkflowBody(body)
		}
		return &ast.InsertBranchOp{
			Condition:   condition,
			ActivityRef: ref,
			AtPosition:  atPos,
			Activities:  activities,
		}
	}

	// DROP CONDITION 'value' ON alterActivityRef
	if ctx.DROP() != nil && ctx.CONDITION() != nil {
		if ctx.AlterActivityRef() == nil || ctx.STRING_LITERAL() == nil {
			return nil
		}
		ref, atPos := parseAlterActivityRef(ctx.AlterActivityRef().(*parser.AlterActivityRefContext))
		branchName := unquoteStringLit(ctx.STRING_LITERAL())
		return &ast.DropBranchOp{
			BranchName:  branchName,
			ActivityRef: ref,
			AtPosition:  atPos,
		}
	}

	return nil
}

// buildWorkflowSetPropertyOp converts a workflowSetProperty context to AST.
func buildWorkflowSetPropertyOp(ctx *parser.WorkflowSetPropertyContext) *ast.SetWorkflowPropertyOp {
	op := &ast.SetWorkflowPropertyOp{}

	if ctx.DISPLAY() != nil {
		op.Property = "display"
		op.Value = unquoteStringLit(ctx.STRING_LITERAL())
	} else if ctx.DESCRIPTION() != nil {
		op.Property = "description"
		op.Value = unquoteStringLit(ctx.STRING_LITERAL())
	} else if ctx.EXPORT() != nil {
		op.Property = "export_level"
		// HIDDEN_KW alongside IDENTIFIER — see the CREATE side above.
		switch {
		case ctx.API() != nil:
			op.Value = "API"
		case ctx.IDENTIFIER() != nil:
			op.Value = ctx.IDENTIFIER().GetText()
		case ctx.HIDDEN_KW() != nil:
			op.Value = ctx.HIDDEN_KW().GetText()
		}
	} else if ctx.DUE() != nil {
		op.Property = "due_date"
		op.Value = workflowExpressionText(ctx.WorkflowExpression())
	} else if ctx.OVERVIEW() != nil {
		op.Property = "overview_page"
		if qn := ctx.QualifiedName(); qn != nil {
			op.Entity = buildQualifiedName(qn)
		}
	} else if ctx.PARAMETER() != nil {
		op.Property = "parameter"
		op.Value = ctx.VARIABLE().GetText()
		if qn := ctx.QualifiedName(); qn != nil {
			op.Entity = buildQualifiedName(qn)
		}
	}

	return op
}

// buildActivitySetPropertyOp converts an activitySetProperty context to AST.
func buildActivitySetPropertyOp(ctx *parser.ActivitySetPropertyContext, ref string, atPos int) *ast.SetActivityPropertyOp {
	op := &ast.SetActivityPropertyOp{
		ActivityRef: ref,
		AtPosition:  atPos,
	}

	if ctx.PAGE() != nil {
		op.Property = "page"
		if qn := ctx.QualifiedName(); qn != nil {
			op.PageName = buildQualifiedName(qn)
		}
	} else if ctx.DESCRIPTION() != nil {
		op.Property = "description"
		op.Value = unquoteStringLit(ctx.STRING_LITERAL())
	} else if ctx.TARGETING() != nil && ctx.MICROFLOW() != nil {
		op.Property = "targeting_microflow"
		if qn := ctx.QualifiedName(); qn != nil {
			op.Microflow = buildQualifiedName(qn)
		}
	} else if ctx.TARGETING() != nil && ctx.XPATH() != nil {
		op.Property = "targeting_xpath"
		if groups := ctx.AllXpathConstraint(); len(groups) > 0 {
			op.Value = bracketedXPathText(groups)
		} else if lit := ctx.STRING_LITERAL(); lit != nil {
			op.Value = stripExpressionIdentifierQuotes(unquoteStringLit(lit)) // MDL-DEPR031, recorded by ExitActivitySetProperty; quoted names as in brackets (mendixlabs/mxcli#1243)
		}
	} else if ctx.DUE() != nil {
		op.Property = "due_date"
		op.Value = workflowExpressionText(ctx.WorkflowExpression())
	}

	return op
}

// parseAlterActivityRef extracts the activity reference name and optional position.
func parseAlterActivityRef(ctx *parser.AlterActivityRefContext) (string, int) {
	if ctx == nil {
		return "", 0
	}
	name := ""
	if iok := ctx.IdentifierOrKeyword(); iok != nil {
		name = identifierOrKeywordText(iok)
	} else if ctx.STRING_LITERAL() != nil {
		name = unquoteStringLit(ctx.STRING_LITERAL())
	}

	atPos := 0
	if ctx.AT() != nil && ctx.NUMBER_LITERAL() != nil {
		atPos = parseInt(ctx.NUMBER_LITERAL().GetText())
	}

	return name, atPos
}

// buildWorkflowBody builds a brace body — an outcome, a decision branch, a
// parallel path, a boundary-event path or an ALTER insert — which may contain
// `end workflow`.
func buildWorkflowBody(ctx parser.IWorkflowBodyContext) []ast.WorkflowActivityNode {
	if ctx == nil {
		return nil
	}
	return buildWorkflowStatements(ctx.GetChildren())
}

// buildWorkflowMainBody builds the top-level body, where `end workflow` is the
// closer rather than a statement.
func buildWorkflowMainBody(ctx parser.IWorkflowMainBodyContext) []ast.WorkflowActivityNode {
	if ctx == nil {
		return nil
	}
	return buildWorkflowStatements(ctx.GetChildren())
}

// buildWorkflowStatements walks a body's children in source order. A body holds
// more than one rule since `end workflow` and `return` are not
// workflowActivityStmt alternatives, and collecting each with its own All…()
// accessor would move every End to the end of its block.
func buildWorkflowStatements(children []antlr.Tree) []ast.WorkflowActivityNode {
	var activities []ast.WorkflowActivityNode
	for _, child := range children {
		var act ast.WorkflowActivityNode
		switch c := child.(type) {
		case *parser.WorkflowActivityStmtContext:
			act = buildWorkflowActivityStmt(c)
		case *parser.WorkflowEndStmtContext:
			act = buildWorkflowEnd(c)
		case *parser.WorkflowReturnStmtContext:
			act = &ast.WorkflowReturnNode{}
		}
		if act != nil {
			activities = append(activities, act)
		}
	}
	return activities
}

// buildWorkflowEnd builds `end workflow [caption '<caption>']`.
func buildWorkflowEnd(ctx *parser.WorkflowEndStmtContext) *ast.WorkflowEndNode {
	node := &ast.WorkflowEndNode{}
	node.Caption = workflowCaptionText(ctx.WorkflowCaption())
	return node
}

// buildWorkflowActivityStmt dispatches to the appropriate builder.
func buildWorkflowActivityStmt(ctx parser.IWorkflowActivityStmtContext) ast.WorkflowActivityNode {
	if ctx == nil {
		return nil
	}
	actCtx := ctx.(*parser.WorkflowActivityStmtContext)
	act := buildWorkflowActivityCore(actCtx)
	if a, ok := act.(ast.AnnotatedWorkflowActivity); ok {
		a.SetActivityAnnotation(workflowAttachedAnnotation(actCtx.AllAnnotation()))
	}
	return act
}

// workflowAttachedAnnotation is the text of the `@annotation '…'` before a
// workflow activity or event sub-process, "" when there is none. The listener
// ExitWorkflowActivityStmt reports any other annotation.
func workflowAttachedAnnotation(anns []parser.IAnnotationContext) string {
	for _, a := range anns {
		ann, ok := a.(*parser.AnnotationContext)
		if !ok || !strings.EqualFold(ann.AnnotationName().GetText(), "annotation") {
			continue
		}
		if v := ann.AnnotationValue(); v != nil {
			return extractAnnotationValueString(v)
		}
	}
	return ""
}

// checkWorkflowAnnotations reports what a workflow activity cannot carry: an
// annotation other than one `@annotation '…'`. MDL writes no position for a
// workflow activity, and Mendix attaches at most one note to it.
func (b *Builder) checkWorkflowAnnotations(anns []parser.IAnnotationContext) {
	notes := 0
	for _, a := range anns {
		ann, ok := a.(*parser.AnnotationContext)
		if !ok {
			continue
		}
		line := ann.GetStart().GetLine()
		name := ann.AnnotationName().GetText()
		if !strings.EqualFold(name, "annotation") {
			b.addError(fmt.Errorf("line %d: @%s is not a workflow annotation; a workflow activity takes only @annotation '…'", line, name))
			continue
		}
		if ann.AnnotationValue() == nil || extractAnnotationValueString(ann.AnnotationValue()) == "" {
			b.addError(fmt.Errorf("line %d: a workflow activity's note is @annotation '<text>'", line))
			continue
		}
		notes++
		if notes > 1 {
			b.addError(fmt.Errorf("line %d: a workflow activity has at most one @annotation", line))
		}
	}
}

// ExitWorkflowActivityStmt checks the annotations before an activity.
func (b *Builder) ExitWorkflowActivityStmt(ctx *parser.WorkflowActivityStmtContext) {
	b.checkWorkflowAnnotations(ctx.AllAnnotation())
}

// ExitWorkflowEventSubProcess checks the annotations before an event sub-process.
func (b *Builder) ExitWorkflowEventSubProcess(ctx *parser.WorkflowEventSubProcessContext) {
	b.checkWorkflowAnnotations(ctx.AllAnnotation())
}

// buildWorkflowActivityCore builds the activity itself, without its annotation.
func buildWorkflowActivityCore(actCtx *parser.WorkflowActivityStmtContext) ast.WorkflowActivityNode {
	if ut := actCtx.WorkflowUserTaskStmt(); ut != nil {
		return buildWorkflowUserTask(ut)
	}
	if cm := actCtx.WorkflowCallMicroflowStmt(); cm != nil {
		return buildWorkflowCallMicroflow(cm)
	}
	if cw := actCtx.WorkflowCallWorkflowStmt(); cw != nil {
		return buildWorkflowCallWorkflow(cw)
	}
	if d := actCtx.WorkflowDecisionStmt(); d != nil {
		return buildWorkflowDecision(d)
	}
	if ps := actCtx.WorkflowParallelSplitStmt(); ps != nil {
		return buildWorkflowParallelSplit(ps)
	}
	if jt := actCtx.WorkflowJumpToStmt(); jt != nil {
		return buildWorkflowJumpTo(jt)
	}
	if wt := actCtx.WorkflowWaitForTimerStmt(); wt != nil {
		return buildWorkflowWaitForTimer(wt)
	}
	if wn := actCtx.WorkflowWaitForNotificationStmt(); wn != nil {
		return buildWorkflowWaitForNotification(wn)
	}
	if n := actCtx.WorkflowNotificationStmt(); n != nil {
		return buildWorkflowNotification(n)
	}
	if ah := actCtx.WorkflowAdHocSubProcessStmt(); ah != nil {
		return buildWorkflowAdHocSubProcess(ah)
	}
	if ann := actCtx.WorkflowAnnotationStmt(); ann != nil {
		return buildWorkflowAnnotation(ann)
	}
	return nil
}

// buildWorkflowUserTask builds a WorkflowUserTaskNode from the grammar context.
//
// Clauses are a SET (ako/mxcli#586), so each is read off its own clause context
// in source order rather than by counting the statement's qualified names and
// string literals. The counting version is what made the order load-bearing:
// `on created microflow` had to sit between the targeting clauses and `entity`
// or its qualified name landed on a different field.
func buildWorkflowUserTask(ctx parser.IWorkflowUserTaskStmtContext) *ast.WorkflowUserTaskNode {
	utCtx := ctx.(*parser.WorkflowUserTaskStmtContext)

	// The task name may be a bare IDENTIFIER (ut1) or a QUOTED_IDENTIFIER ("ut1")
	// to allow reserved-word names. Always strip surrounding quotes.
	taskName := ""
	if id := utCtx.IDENTIFIER(); id != nil {
		taskName = id.GetText()
	} else if qid := utCtx.QUOTED_IDENTIFIER(); qid != nil {
		taskName = unquoteIdentifier(qid.GetText())
	}

	node := &ast.WorkflowUserTaskNode{
		Name:        taskName,
		IsMultiUser: utCtx.MULTI() != nil,
	}

	// The caption is the statement's own string literal; every other string now
	// belongs to a clause.
	if caption := utCtx.STRING_LITERAL(); caption != nil {
		node.Caption = unquoteStringLit(caption)
	}

	for _, clause := range utCtx.AllWorkflowUserTaskClause() {
		applyWorkflowUserTaskClause(node, clause)
	}
	for _, clause := range utCtx.AllWorkflowMultiUserTaskClause() {
		mc, ok := clause.(*parser.WorkflowMultiUserTaskClauseContext)
		if !ok {
			continue
		}
		switch {
		case mc.WorkflowUserTaskClause() != nil:
			applyWorkflowUserTaskClause(node, mc.WorkflowUserTaskClause())
		case mc.WorkflowParticipantsClause() != nil:
			if pc, ok := mc.WorkflowParticipantsClause().(*parser.WorkflowParticipantsClauseContext); ok {
				node.Participants = buildWorkflowParticipants(pc)
			}
		case mc.WorkflowCompletionClause() != nil:
			if cc, ok := mc.WorkflowCompletionClause().(*parser.WorkflowCompletionClauseContext); ok {
				node.Completion = buildWorkflowCompletionRule(cc)
			}
		case mc.AWAIT() != nil:
			node.AwaitAllUsers = true
		}
	}

	return node
}

// applyWorkflowUserTaskClause folds one clause into the task node. Reading
// TARGETING's USERS/GROUPS off the clause that carries it — rather than asking
// whether the whole statement mentions GROUPS anywhere — is what lets the two
// targeting clauses appear in either order without one borrowing the other's
// audience.
func applyWorkflowUserTaskClause(node *ast.WorkflowUserTaskNode, clause parser.IWorkflowUserTaskClauseContext) {
	c, ok := clause.(*parser.WorkflowUserTaskClauseContext)
	if !ok {
		return
	}
	switch {
	case c.PAGE() != nil:
		if qn := c.QualifiedName(); qn != nil {
			node.Page = buildQualifiedName(qn)
		}
	case c.TARGETING() != nil && c.MICROFLOW() != nil:
		if c.GROUPS() != nil {
			node.Targeting.Kind = "group_microflow"
		} else {
			node.Targeting.Kind = "microflow"
		}
		if qn := c.QualifiedName(); qn != nil {
			node.Targeting.Microflow = buildQualifiedName(qn)
		}
	case c.TARGETING() != nil && c.XPATH() != nil:
		if c.GROUPS() != nil {
			node.Targeting.Kind = "group_xpath"
		} else {
			node.Targeting.Kind = "xpath"
		}
		if groups := c.AllXpathConstraint(); len(groups) > 0 {
			node.Targeting.XPath = bracketedXPathText(groups)
		} else if str := c.STRING_LITERAL(); str != nil {
			// MDL-DEPR031, recorded by ExitWorkflowUserTaskClause, which also
			// refuses a quoted value. A quoted name loses its quotes, as in the
			// bracketed form
			// (mendixlabs/mxcli#1243, ako/mxcli#566).
			node.Targeting.XPath = stripExpressionIdentifierQuotes(unquoteStringLit(str))
		}
	case c.ON() != nil && c.CREATED() != nil:
		if qn := c.QualifiedName(); qn != nil {
			node.OnCreated = buildQualifiedName(qn)
		}
	case c.ENTITY() != nil:
		if qn := c.QualifiedName(); qn != nil {
			node.Entity = buildQualifiedName(qn)
		}
	case c.DUE() != nil && c.DATE_TYPE() != nil:
		node.DueDate = workflowExpressionText(c.WorkflowExpression())
	case c.DESCRIPTION() != nil:
		if str := c.STRING_LITERAL(); str != nil {
			node.TaskDescription = unquoteStringLit(str)
		}
		node.TaskDescriptionParams = buildWorkflowTemplateParams(c.TemplateParams())
	case c.TASK() != nil:
		// The word after TASK is checked by ExitWorkflowUserTaskClause.
		if str := c.STRING_LITERAL(); str != nil {
			node.TaskName = unquoteStringLit(str)
		}
		node.TaskNameParams = buildWorkflowTemplateParams(c.TemplateParams())
	case c.OUTCOMES() != nil:
		for _, outcomeCtx := range c.AllWorkflowUserTaskOutcome() {
			node.Outcomes = append(node.Outcomes, buildWorkflowUserTaskOutcome(outcomeCtx))
		}
	case len(c.AllBOUNDARY()) > 0:
		for _, beCtx := range c.AllWorkflowBoundaryEventClause() {
			node.BoundaryEvents = append(node.BoundaryEvents, buildBoundaryEventNode(beCtx))
		}
	case c.AUTO() != nil:
		node.AutoAssign = true
	}
}

// buildWorkflowUserTaskOutcome builds a WorkflowUserTaskOutcomeNode.
func buildWorkflowUserTaskOutcome(ctx parser.IWorkflowUserTaskOutcomeContext) ast.WorkflowUserTaskOutcomeNode {
	outCtx := ctx.(*parser.WorkflowUserTaskOutcomeContext)
	outcome := ast.WorkflowUserTaskOutcomeNode{
		Caption: unquoteStringLit(outCtx.STRING_LITERAL()),
	}
	if body := outCtx.WorkflowBody(); body != nil {
		outcome.Activities = buildWorkflowBody(body)
	}
	return outcome
}

// workflowActivityNameText reads an optional explicit activity name off a
// statement. Mendix resolves `jump to` by activity NAME, so this is the only way
// a described workflow's jump wiring survives a re-execution (ako/mxcli#408).
func workflowActivityNameText(ctx parser.IWorkflowActivityNameContext) string {
	if ctx == nil {
		return ""
	}
	if qid := ctx.QUOTED_IDENTIFIER(); qid != nil {
		return unquoteIdentifier(qid.GetText())
	}
	if id := ctx.IDENTIFIER(); id != nil {
		return id.GetText()
	}
	return ""
}

// buildWorkflowCallMicroflow builds a WorkflowCallMicroflowNode.
func buildWorkflowCallMicroflow(ctx parser.IWorkflowCallMicroflowStmtContext) *ast.WorkflowCallMicroflowNode {
	cmCtx := ctx.(*parser.WorkflowCallMicroflowStmtContext)
	node := &ast.WorkflowCallMicroflowNode{
		Name:      workflowActivityNameText(cmCtx.WorkflowActivityName()),
		Agent:     cmCtx.AGENT() != nil,
		Microflow: buildQualifiedName(cmCtx.QualifiedName()),
	}

	node.Caption = workflowCaptionText(cmCtx.WorkflowCaption())

	for _, outcomeCtx := range cmCtx.AllWorkflowConditionOutcome() {
		outcome := buildWorkflowConditionOutcome(outcomeCtx)
		node.Outcomes = append(node.Outcomes, outcome)
	}

	// Parameter mappings (Issue #10)
	node.ParameterMappings = buildWorkflowCallArguments(cmCtx.WorkflowCallArguments())
	if len(node.ParameterMappings) == 0 {
		node.ParameterMappings = buildWorkflowParameterMappings(cmCtx.AllWorkflowParameterMapping())
	}

	// BoundaryEvents (Issue #7)
	for _, beCtx := range cmCtx.AllWorkflowBoundaryEventClause() {
		node.BoundaryEvents = append(node.BoundaryEvents, buildBoundaryEventNode(beCtx))
	}

	return node
}

// bareWorkflowParameterName normalizes the name in a workflow `with (Name = ...)`
// mapping to the bare, unquoted last segment. A workflow call-microflow/call-workflow
// maps to the target's parameter by BARE name: a fully-qualified name
// (Mod.Flow.Param) writes a null ParameterId and makes the runtime fail to load the
// model, and a quoted name ("Param") is looked up verbatim → CE1613. Studio Pro uses
// the bare name, and this is the one place MDL's "always quote identifiers" habit is
// actively wrong — so accept all three spellings and normalize (FINDINGS #41).
func bareWorkflowParameterName(raw string) string {
	if i := strings.LastIndex(raw, "."); i >= 0 {
		raw = raw[i+1:]
	}
	return unquoteIdentifier(strings.TrimSpace(raw))
}

// buildWorkflowParameterMappings builds the `with (Name = 'expr')` list shared by
// CALL MICROFLOW and CALL WORKFLOW.
//
// Both children are nil-checked because the AST builder runs over the parse tree
// even when the parse failed — Build() walks first and returns the syntax errors
// alongside the partial program, which is what lets `check` report more than the
// first error. Under ANTLR error recovery a rule can therefore be visited with a
// required child missing, and reading it unguarded takes the process down. The
// grammar requires a STRING_LITERAL value, so an unquoted one (`Ctx = $Var`, the
// spelling used everywhere else in MDL) left STRING_LITERAL() nil and every
// command that parses the script — check, check --references, exec — died on a
// nil dereference with no diagnostic at all (ako/mxcli#1023). Skipping the
// mapping keeps the syntax error the listener already recorded as the thing the
// author is told about.
func buildWorkflowParameterMappings(ctxs []parser.IWorkflowParameterMappingContext) []ast.WorkflowParameterMappingNode {
	var out []ast.WorkflowParameterMappingNode
	for _, pmCtx := range ctxs {
		pmCtx2, ok := pmCtx.(*parser.WorkflowParameterMappingContext)
		if !ok || pmCtx2.QualifiedName() == nil || pmCtx2.STRING_LITERAL() == nil {
			continue
		}
		out = append(out, ast.WorkflowParameterMappingNode{
			Parameter:  bareWorkflowParameterName(pmCtx2.QualifiedName().GetText()),
			Expression: unquoteStringLit(pmCtx2.STRING_LITERAL()),
		})
	}
	return out
}

// buildWorkflowCallWorkflow builds a WorkflowCallWorkflowNode.
func buildWorkflowCallWorkflow(ctx parser.IWorkflowCallWorkflowStmtContext) *ast.WorkflowCallWorkflowNode {
	cwCtx := ctx.(*parser.WorkflowCallWorkflowStmtContext)
	node := &ast.WorkflowCallWorkflowNode{
		Name:     workflowActivityNameText(cwCtx.WorkflowActivityName()),
		Workflow: buildQualifiedName(cwCtx.QualifiedName()),
	}

	node.Caption = workflowCaptionText(cwCtx.WorkflowCaption())

	// Parameter mappings
	node.ParameterMappings = buildWorkflowCallArguments(cwCtx.WorkflowCallArguments())
	if len(node.ParameterMappings) == 0 {
		node.ParameterMappings = buildWorkflowParameterMappings(cwCtx.AllWorkflowParameterMapping())
	}

	// BoundaryEvents (mendixlabs/mxcli#1532)
	for _, beCtx := range cwCtx.AllWorkflowBoundaryEventClause() {
		node.BoundaryEvents = append(node.BoundaryEvents, buildBoundaryEventNode(beCtx))
	}

	return node
}

// buildWorkflowDecision builds a WorkflowDecisionNode.
func buildWorkflowDecision(ctx parser.IWorkflowDecisionStmtContext) *ast.WorkflowDecisionNode {
	dCtx := ctx.(*parser.WorkflowDecisionStmtContext)
	node := &ast.WorkflowDecisionNode{}
	node.Name, node.Expression = activityNameAndExpression(dCtx.WorkflowActivityName(), dCtx.WorkflowExpression())
	node.Caption = workflowCaptionText(dCtx.WorkflowCaption())

	for _, outcomeCtx := range dCtx.AllWorkflowConditionOutcome() {
		outcome := buildWorkflowConditionOutcome(outcomeCtx)
		node.Outcomes = append(node.Outcomes, outcome)
	}

	return node
}

// buildWorkflowConditionOutcome builds a WorkflowConditionOutcomeNode.
func buildWorkflowConditionOutcome(ctx parser.IWorkflowConditionOutcomeContext) ast.WorkflowConditionOutcomeNode {
	coCtx := ctx.(*parser.WorkflowConditionOutcomeContext)
	outcome := ast.WorkflowConditionOutcomeNode{}

	if coCtx.TRUE() != nil {
		outcome.Value = "True"
	} else if coCtx.FALSE() != nil {
		outcome.Value = "False"
	} else if coCtx.DEFAULT() != nil {
		outcome.Value = "Default"
	} else if coCtx.STRING_LITERAL() != nil {
		outcome.Value = unquoteStringLit(coCtx.STRING_LITERAL())
	}

	if body := coCtx.WorkflowBody(); body != nil {
		outcome.Activities = buildWorkflowBody(body)
	}

	return outcome
}

// buildWorkflowParallelSplit builds a WorkflowParallelSplitNode.
func buildWorkflowParallelSplit(ctx parser.IWorkflowParallelSplitStmtContext) *ast.WorkflowParallelSplitNode {
	psCtx := ctx.(*parser.WorkflowParallelSplitStmtContext)
	node := &ast.WorkflowParallelSplitNode{
		Name: workflowActivityNameText(psCtx.WorkflowActivityName()),
	}

	node.Caption = workflowCaptionText(psCtx.WorkflowCaption())

	for _, pathCtx := range psCtx.AllWorkflowParallelPath() {
		path := buildWorkflowParallelPath(pathCtx)
		node.Paths = append(node.Paths, path)
	}

	return node
}

// buildWorkflowAdHocSubProcess builds a WorkflowAdHocSubProcessNode
// (ako/mxcli#3229). Its flows reuse the parallel split's `path n { … }`.
func buildWorkflowAdHocSubProcess(ctx parser.IWorkflowAdHocSubProcessStmtContext) *ast.WorkflowAdHocSubProcessNode {
	c := ctx.(*parser.WorkflowAdHocSubProcessStmtContext)
	node := &ast.WorkflowAdHocSubProcessNode{
		Name:    workflowActivityNameText(c.WorkflowActivityName()),
		Caption: workflowCaptionText(c.WorkflowCaption()),
	}
	if c.COMPLETES() != nil {
		node.CompletionCondition = workflowExpressionText(c.WorkflowExpression())
	}
	for _, pathCtx := range c.AllWorkflowParallelPath() {
		node.Paths = append(node.Paths, buildWorkflowParallelPath(pathCtx))
	}
	return node
}

// buildWorkflowParallelPath builds a WorkflowParallelPathNode.
func buildWorkflowParallelPath(ctx parser.IWorkflowParallelPathContext) ast.WorkflowParallelPathNode {
	ppCtx := ctx.(*parser.WorkflowParallelPathContext)
	path := ast.WorkflowParallelPathNode{}

	if ppCtx.NUMBER_LITERAL() != nil {
		path.PathNumber = parseInt(ppCtx.NUMBER_LITERAL().GetText())
	}

	if body := ppCtx.WorkflowBody(); body != nil {
		path.Activities = buildWorkflowBody(body)
	}

	return path
}

// buildWorkflowJumpTo builds a WorkflowJumpToNode.
func buildWorkflowJumpTo(ctx parser.IWorkflowJumpToStmtContext) *ast.WorkflowJumpToNode {
	jtCtx := ctx.(*parser.WorkflowJumpToStmtContext)

	target := ""
	if id := jtCtx.IDENTIFIER(); id != nil {
		target = id.GetText()
	} else if qid := jtCtx.QUOTED_IDENTIFIER(); qid != nil {
		target = unquoteIdentifier(qid.GetText())
	}

	node := &ast.WorkflowJumpToNode{
		Target: target,
	}

	node.Caption = workflowCaptionText(jtCtx.WorkflowCaption())

	return node
}

// buildWorkflowWaitForTimer builds a WorkflowWaitForTimerNode.
func buildWorkflowWaitForTimer(ctx parser.IWorkflowWaitForTimerStmtContext) *ast.WorkflowWaitForTimerNode {
	wtCtx := ctx.(*parser.WorkflowWaitForTimerStmtContext)
	node := &ast.WorkflowWaitForTimerNode{}
	node.Name, node.DelayExpression = activityNameAndExpression(wtCtx.WorkflowActivityName(), wtCtx.WorkflowExpression())
	node.Caption = workflowCaptionText(wtCtx.WorkflowCaption())

	return node
}

// buildWorkflowWaitForNotification builds a WorkflowWaitForNotificationNode.
func buildWorkflowWaitForNotification(ctx parser.IWorkflowWaitForNotificationStmtContext) *ast.WorkflowWaitForNotificationNode {
	wnCtx := ctx.(*parser.WorkflowWaitForNotificationStmtContext)
	node := &ast.WorkflowWaitForNotificationNode{
		Name: workflowActivityNameText(wnCtx.WorkflowActivityName()),
	}

	node.Caption = workflowCaptionText(wnCtx.WorkflowCaption())

	// BoundaryEvents (Issue #7)
	for _, beCtx := range wnCtx.AllWorkflowBoundaryEventClause() {
		node.BoundaryEvents = append(node.BoundaryEvents, buildBoundaryEventNode(beCtx))
	}

	return node
}

// buildBoundaryEventNode builds a WorkflowBoundaryEventNode from a grammar context.
func buildBoundaryEventNode(beCtx parser.IWorkflowBoundaryEventClauseContext) ast.WorkflowBoundaryEventNode {
	beCtx2 := beCtx.(*parser.WorkflowBoundaryEventClauseContext)
	be := ast.WorkflowBoundaryEventNode{}
	notification := beCtx2.NOTIFICATION() != nil
	switch {
	case notification && beCtx2.NON() != nil:
		be.EventType = "NonInterruptingNotification"
	case notification:
		be.EventType = "InterruptingNotification"
	case beCtx2.NON() != nil:
		be.EventType = "NonInterruptingTimer"
	case beCtx2.INTERRUPTING() != nil:
		be.EventType = "InterruptingTimer"
	default:
		be.EventType = "Timer"
	}
	// A timer's expression is its delay; a notification event's string is its
	// caption.
	if s := beCtx2.STRING_LITERAL(); s != nil && notification {
		be.Caption = unquoteStringLit(s)
	}
	if !notification {
		if d := beCtx2.WorkflowTimerDelay(); d != nil {
			be.Delay = workflowExpressionText(d.WorkflowExpression())
		}
		// A timer's caption is the clause every activity takes (ako/mxcli#1715).
		be.Caption = workflowCaptionText(beCtx2.WorkflowCaption())
		be.Recurrence = buildWorkflowRecurrence(beCtx2.WorkflowRecurrence())
	}
	if notification {
		be.Name = workflowActivityNameText(beCtx2.WorkflowActivityName())
	}
	if body := beCtx2.WorkflowBody(); body != nil {
		be.Activities = buildWorkflowBody(body)
	}
	return be
}

// buildWorkflowNotification builds `notification [<name>] [caption '<caption>']`.
func buildWorkflowNotification(ctx parser.IWorkflowNotificationStmtContext) *ast.WorkflowNotificationNode {
	c := ctx.(*parser.WorkflowNotificationStmtContext)
	node := &ast.WorkflowNotificationNode{Name: workflowActivityNameText(c.WorkflowActivityName())}
	node.Caption = workflowCaptionText(c.WorkflowCaption())
	return node
}

// buildWorkflowEventSubProcess builds `event subprocess <name> ['<caption>'] on
// [non] interrupting notification [<start>] ['<caption>'] { … }` and its timer
// form, `… timer '<first execution time>' [as <start>] [caption '<caption>']`.
func buildWorkflowEventSubProcess(ctx parser.IWorkflowEventSubProcessContext) ast.WorkflowEventSubProcessNode {
	c := ctx.(*parser.WorkflowEventSubProcessContext)
	node := ast.WorkflowEventSubProcessNode{
		Name:         workflowActivityNameText(c.WorkflowActivityName()),
		Interrupting: c.NON() == nil,
	}
	if s := c.STRING_LITERAL(); s != nil {
		node.Caption = unquoteStringLit(s)
	}
	node.Annotation = workflowAttachedAnnotation(c.AllAnnotation())
	if t, ok := c.WorkflowEventSubProcessTrigger().(*parser.WorkflowEventSubProcessTriggerContext); ok && t != nil {
		node.Timer = t.TIMER() != nil
		node.StartName = workflowActivityNameText(t.WorkflowActivityName())
		// A timer's first execution time is an expression and its caption is its
		// `caption '…'` clause; a notification's caption is its own string.
		if node.Timer {
			node.FirstExecutionTime = workflowExpressionText(t.WorkflowExpression())
			node.StartCaption = workflowCaptionText(t.WorkflowCaption())
			node.Recurrence = buildWorkflowRecurrence(t.WorkflowRecurrence())
		} else if s := t.STRING_LITERAL(); s != nil {
			node.StartCaption = unquoteStringLit(s)
		}
	}
	if body := c.WorkflowBody(); body != nil {
		node.Activities = buildWorkflowBody(body)
	}
	return node
}

// buildWorkflowAnnotation builds a WorkflowAnnotationActivityNode from the grammar context.
func buildWorkflowAnnotation(ctx parser.IWorkflowAnnotationStmtContext) *ast.WorkflowAnnotationActivityNode {
	annCtx := ctx.(*parser.WorkflowAnnotationStmtContext)
	node := &ast.WorkflowAnnotationActivityNode{}
	if annCtx.STRING_LITERAL() != nil {
		node.Text = unquoteStringLit(annCtx.STRING_LITERAL())
	}
	return node
}

// parseInt parses a string as an integer, returning 0 on failure.
func parseInt(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}

// buildWorkflowParticipants reads `participants all | N | N percent`.
func buildWorkflowParticipants(ctx *parser.WorkflowParticipantsClauseContext) *ast.WorkflowParticipantsNode {
	if ctx.ALL() != nil {
		return &ast.WorkflowParticipantsNode{Kind: "all"}
	}
	n := &ast.WorkflowParticipantsNode{Kind: "number"}
	if ctx.PERCENT_KW() != nil {
		n.Kind = "percent"
	}
	if num := ctx.NUMBER_LITERAL(); num != nil {
		n.Value, _ = strconv.Atoi(num.GetText())
	}
	return n
}

// buildWorkflowCompletionRule reads `decide by …`.
func buildWorkflowCompletionRule(ctx *parser.WorkflowCompletionClauseContext) *ast.WorkflowCompletionRuleNode {
	r := &ast.WorkflowCompletionRuleNode{}
	switch {
	case ctx.CONSENSUS() != nil:
		r.Rule = "consensus"
	case ctx.MAJORITY() != nil:
		r.Rule = "majority"
		r.Majority = "most chosen"
		if ctx.MORE_KW() != nil {
			r.Majority = "more than half"
		}
	case ctx.THRESHOLD() != nil:
		r.Rule = "threshold"
		r.ThresholdUnit = "votes"
		if ctx.PERCENT_KW() != nil {
			r.ThresholdUnit = "percent"
		}
		if num := ctx.NUMBER_LITERAL(); num != nil {
			r.Threshold, _ = strconv.Atoi(num.GetText())
		}
	case ctx.VETO() != nil:
		r.Rule = "veto"
		if s := ctx.STRING_LITERAL(); s != nil {
			r.Veto = unquoteStringLit(s)
		}
	case ctx.MICROFLOW() != nil:
		r.Rule = "microflow"
		if qn := ctx.QualifiedName(); qn != nil {
			r.Microflow = buildQualifiedName(qn)
		}
	}
	if fb, ok := ctx.WorkflowFallbackClause().(*parser.WorkflowFallbackClauseContext); ok && fb != nil && fb.STRING_LITERAL() != nil {
		r.Fallback = unquoteStringLit(fb.STRING_LITERAL())
		r.HasFallback = true
	}
	return r
}

// workflowCaptionText is the caption a `caption '…'` clause (or its alias
// `comment '…'`) sets, or "" when there is none.
func workflowCaptionText(ctx parser.IWorkflowCaptionContext) string {
	c, ok := ctx.(*parser.WorkflowCaptionContext)
	if !ok || c == nil || c.STRING_LITERAL() == nil {
		return ""
	}
	return unquoteStringLit(c.STRING_LITERAL())
}

// ExitWorkflowCaption records `comment '…'`, the alias of an activity's
// `caption '…'` (R9, ako/mxcli#755).
func (b *Builder) ExitWorkflowCaption(ctx *parser.WorkflowCaptionContext) {
	if c := ctx.COMMENT(); c != nil {
		b.recordDeprecation(deprecation.WorkflowCommentCaption, c.GetSymbol(), "")
	}
}
