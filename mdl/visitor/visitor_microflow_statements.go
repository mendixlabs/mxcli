// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// buildMicroflowBody converts microflow body context to MicroflowStatement slice.
func buildMicroflowBody(ctx parser.IMicroflowBodyContext) []ast.MicroflowStatement {
	if ctx == nil {
		return nil
	}
	bodyCtx := ctx.(*parser.MicroflowBodyContext)
	var stmts []ast.MicroflowStatement

	for _, stmtCtx := range bodyCtx.AllMicroflowStatement() {
		stmt := buildMicroflowStatement(stmtCtx)
		if stmt != nil {
			stmts = append(stmts, stmt)
		}
	}

	return stmts
}

// buildMicroflowStatement converts a microflow statement context to an AST node.
func buildMicroflowStatement(ctx parser.IMicroflowStatementContext) ast.MicroflowStatement {
	if ctx == nil {
		return nil
	}
	mfCtx := ctx.(*parser.MicroflowStatementContext)

	// Extract annotations from the statement context
	ann := extractMicroflowAnnotations(mfCtx.AllAnnotation())

	var stmt ast.MicroflowStatement

	// Check each statement type
	if decl := mfCtx.DeclareStatement(); decl != nil {
		stmt = buildDeclareStatement(decl)
	} else if caseStmt := mfCtx.CaseStatement(); caseStmt != nil {
		stmt = buildCaseStatement(caseStmt)
	} else if split := mfCtx.InheritanceSplitStatement(); split != nil {
		stmt = buildInheritanceSplitStatement(split)
	} else if cast := mfCtx.CastObjectStatement(); cast != nil {
		stmt = buildCastObjectStatement(cast)
	} else if set := mfCtx.SetStatement(); set != nil {
		stmt = buildSetStatement(set)
	} else if createList := mfCtx.CreateListStatement(); createList != nil {
		// Check createListStatement before createObjectStatement to properly match "CREATE LIST OF"
		stmt = buildCreateListStatement(createList)
	} else if create := mfCtx.CreateObjectStatement(); create != nil {
		stmt = buildCreateObjectStatement(create)
	} else if change := mfCtx.ChangeObjectStatement(); change != nil {
		stmt = buildChangeObjectStatement(change)
	} else if commit := mfCtx.CommitStatement(); commit != nil {
		stmt = buildCommitStatement(commit)
	} else if del := mfCtx.DeleteObjectStatement(); del != nil {
		stmt = buildDeleteObjectStatement(del)
	} else if rollback := mfCtx.RollbackStatement(); rollback != nil {
		stmt = buildRollbackStatement(rollback)
	} else if ext := mfCtx.ExternalObjectStatement(); ext != nil {
		stmt = buildExternalObjectStatement(ext)
	} else if retr := mfCtx.RetrieveStatement(); retr != nil {
		stmt = buildRetrieveStatement(retr)
	} else if ifStmt := mfCtx.IfStatement(); ifStmt != nil {
		stmt = buildIfStatement(ifStmt)
	} else if loop := mfCtx.LoopStatement(); loop != nil {
		stmt = buildLoopStatement(loop)
	} else if ws := mfCtx.WhileStatement(); ws != nil {
		stmt = buildWhileStatement(ws)
	} else if ret := mfCtx.ReturnStatement(); ret != nil {
		stmt = buildReturnStatement(ret)
	} else if mfCtx.RaiseErrorStatement() != nil {
		stmt = &ast.RaiseErrorStmt{}
	} else if log := mfCtx.LogStatement(); log != nil {
		stmt = buildLogStatement(log)
	} else if call := mfCtx.CallMicroflowStatement(); call != nil {
		stmt = buildCallMicroflowStatement(call)
	} else if call := mfCtx.CallNanoflowStatement(); call != nil {
		stmt = buildCallNanoflowStatement(call)
	} else if call := mfCtx.CallJavaActionStatement(); call != nil {
		stmt = buildCallJavaActionStatement(call)
	} else if call := mfCtx.CallJavaScriptActionStatement(); call != nil {
		stmt = buildCallJavaScriptActionStatement(call)
	} else if call := mfCtx.CallWebServiceStatement(); call != nil {
		stmt = buildCallWebServiceStatement(call)
	} else if call := mfCtx.ExecuteDatabaseQueryStatement(); call != nil {
		stmt = buildExecuteDatabaseQueryStatement(call)
	} else if call := mfCtx.CallExternalActionStatement(); call != nil {
		stmt = buildCallExternalActionStatement(call)
	} else if call := mfCtx.CallMlModelStatement(); call != nil {
		stmt = buildCallMLModelStatement(call)
	} else if mfCtx.BreakStatement() != nil {
		stmt = &ast.BreakStmt{}
	} else if mfCtx.ContinueStatement() != nil {
		stmt = &ast.ContinueStmt{}
	} else if merge := mfCtx.MergeStatement(); merge != nil {
		stmt = &ast.MergeStmt{Label: mergeJoinLabel(merge.IDENTIFIER(), merge.QUOTED_IDENTIFIER())}
	} else if join := mfCtx.JoinStatement(); join != nil {
		stmt = &ast.JoinStmt{Label: mergeJoinLabel(join.IDENTIFIER(), join.QUOTED_IDENTIFIER())}
	} else if listOp := mfCtx.ListOperationStatement(); listOp != nil {
		lo := buildListOperationStatement(listOp)
		if errClause := listOp.OnErrorClause(); errClause != nil && lo != nil {
			lo.ErrorHandling = buildOnErrorClause(errClause)
		}
		stmt = lo
	} else if aggr := mfCtx.AggregateListStatement(); aggr != nil {
		ag := buildAggregateListStatement(aggr)
		if errClause := aggr.OnErrorClause(); errClause != nil && ag != nil {
			ag.ErrorHandling = buildOnErrorClause(errClause)
		}
		stmt = ag
	} else if addTo := mfCtx.AddToListStatement(); addTo != nil {
		stmt = buildAddToListStatement(addTo)
	} else if removeFrom := mfCtx.RemoveFromListStatement(); removeFrom != nil {
		stmt = buildRemoveFromListStatement(removeFrom)
	} else if clearList := mfCtx.ClearListStatement(); clearList != nil {
		stmt = &ast.ClearListStmt{List: strings.TrimPrefix(clearList.VARIABLE().GetText(), "$")}
	} else if showPage := mfCtx.ShowPageStatement(); showPage != nil {
		stmt = buildShowPageStatement(showPage)
	} else if closePage := mfCtx.ClosePageStatement(); closePage != nil {
		close := &ast.ClosePageStmt{NumberOfPages: 1}
		// `close page n`: a count that is not a positive whole number is
		// refused by ExitClosePageStatement.
		if num := closePage.NUMBER_LITERAL(); num != nil {
			if n, err := strconv.Atoi(num.GetText()); err == nil && n >= 1 {
				close.NumberOfPages = n
			}
		}
		if errClause := closePage.OnErrorClause(); errClause != nil {
			close.ErrorHandling = buildOnErrorClause(errClause)
		}
		stmt = close
	} else if homePage := mfCtx.ShowHomePageStatement(); homePage != nil {
		home := &ast.ShowHomePageStmt{}
		if errClause := homePage.OnErrorClause(); errClause != nil {
			home.ErrorHandling = buildOnErrorClause(errClause)
		}
		stmt = home
	} else if showMsg := mfCtx.ShowMessageStatement(); showMsg != nil {
		stmt = buildShowMessageStatement(showMsg)
	} else if download := mfCtx.DownloadFileStatement(); download != nil {
		stmt = buildDownloadFileStatement(download)
	} else if sync := mfCtx.SynchronizeStatement(); sync != nil {
		stmt = buildSynchronizeStatement(sync)
	} else if valFeedback := mfCtx.ValidationFeedbackStatement(); valFeedback != nil {
		stmt = buildValidationFeedbackStatement(valFeedback)
	} else if restCall := mfCtx.RestCallStatement(); restCall != nil {
		stmt = buildRestCallStatement(restCall)
	} else if sendEmail := mfCtx.SendEmailStatement(); sendEmail != nil {
		stmt = buildSendEmailStatement(sendEmail)
	} else if assertCtx := mfCtx.AssertStatement(); assertCtx != nil {
		stmt = buildAssertStatement(assertCtx)
	} else if incCounter := mfCtx.IncrementCounterStatement(); incCounter != nil {
		stmt = buildIncrementCounterStatement(incCounter)
	} else if setGauge := mfCtx.SetGaugeStatement(); setGauge != nil {
		stmt = buildSetGaugeStatement(setGauge)
	} else if sendRest := mfCtx.SendRestRequestStatement(); sendRest != nil {
		stmt = buildSendRestRequestStatement(sendRest)
	} else if importMapping := mfCtx.ImportFromMappingStatement(); importMapping != nil {
		stmt = buildImportFromMappingStatement(importMapping)
	} else if exportMapping := mfCtx.ExportToMappingStatement(); exportMapping != nil {
		stmt = buildExportToMappingStatement(exportMapping)
	} else if transformJson := mfCtx.TransformJsonStatement(); transformJson != nil {
		stmt = buildTransformJsonStatement(transformJson)
	} else if callWf := mfCtx.CallWorkflowStatement(); callWf != nil {
		stmt = buildCallWorkflowStatement(callWf)
	} else if getWfData := mfCtx.GetWorkflowDataStatement(); getWfData != nil {
		stmt = buildGetWorkflowDataStatement(getWfData)
	} else if getAuth := mfCtx.GetAuthenticationDataStatement(); getAuth != nil {
		stmt = buildGetAuthenticationDataStatement(getAuth)
	} else if getWfs := mfCtx.GetWorkflowsStatement(); getWfs != nil {
		stmt = buildGetWorkflowsStatement(getWfs)
	} else if getWfRecords := mfCtx.GetWorkflowActivityRecordsStatement(); getWfRecords != nil {
		stmt = buildGetWorkflowActivityRecordsStatement(getWfRecords)
	} else if genJump := mfCtx.GenerateJumpToOptionsStatement(); genJump != nil {
		stmt = buildGenerateJumpToOptionsStatement(genJump)
	} else if applyJump := mfCtx.ApplyJumpToOptionStatement(); applyJump != nil {
		stmt = buildApplyJumpToOptionStatement(applyJump)
	} else if wfOp := mfCtx.WorkflowOperationStatement(); wfOp != nil {
		stmt = buildWorkflowOperationStatement(wfOp)
	} else if setOutcome := mfCtx.SetTaskOutcomeStatement(); setOutcome != nil {
		stmt = buildSetTaskOutcomeStatement(setOutcome)
	} else if openTask := mfCtx.OpenUserTaskStatement(); openTask != nil {
		stmt = buildOpenUserTaskStatement(openTask)
	} else if notifyWf := mfCtx.NotifyWorkflowStatement(); notifyWf != nil {
		stmt = buildNotifyWorkflowStatement(notifyWf)
	} else if activate := mfCtx.ActivateAdHocActivityStatement(); activate != nil {
		stmt = buildActivateAdHocActivityStatement(activate)
	} else if openWf := mfCtx.OpenWorkflowStatement(); openWf != nil {
		stmt = buildOpenWorkflowStatement(openWf)
	} else if lockWf := mfCtx.LockWorkflowStatement(); lockWf != nil {
		stmt = buildLockWorkflowStatement(lockWf)
	} else if unlockWf := mfCtx.UnlockWorkflowStatement(); unlockWf != nil {
		stmt = buildUnlockWorkflowStatement(unlockWf)
	}

	// Attach annotations to the statement
	if stmt != nil && ann != nil {
		setStatementAnnotations(stmt, ann)
	}

	return stmt
}

func buildCaseStatement(ctx parser.ICaseStatementContext) *ast.EnumSplitStmt {
	if ctx == nil {
		return nil
	}
	caseCtx := ctx.(*parser.CaseStatementContext)

	stmt := &ast.EnumSplitStmt{}
	if source := caseCtx.EnumSplitSource(); source != nil {
		sourceCtx := source.(*parser.EnumSplitSourceContext)
		if attr := sourceCtx.AttributePath(); attr != nil {
			// From the structured segments, quotes stripped, as SET does: the
			// raw text kept `$Item/"Color"` verbatim as the split expression,
			// which mxbuild fails CE0117 (ako/mxcli#2605).
			stmt.Variable = strings.TrimPrefix(attributePathTargetText(attr), "$")
		} else if variable := sourceCtx.VARIABLE(); variable != nil {
			stmt.Variable = strings.TrimPrefix(variable.GetText(), "$")
		} else if call := sourceCtx.FunctionCall(); call != nil {
			// `case Mod.Rule(Param = $x)` — the rule call an `if` takes (#1414).
			stmt.Condition = buildFunctionCall(call)
		}
	}

	// Reconstruct per-WHEN groups from the flat child list.
	// Grammar: (WHEN caseValue (, caseValue)* THEN microflowBody)+ — no ELSE (#756).
	// AllEnumSplitCaseValue() is flat across all WHEN clauses, so we walk children
	// and bucket values by their nearest preceding WHEN token.
	type whenGroup struct{ values []string }
	var groups []whenGroup
	var cur *whenGroup
	for _, child := range caseCtx.GetChildren() {
		switch c := child.(type) {
		case antlr.TerminalNode:
			if c.GetSymbol().GetTokenType() == parser.MDLParserWHEN {
				groups = append(groups, whenGroup{})
				cur = &groups[len(groups)-1]
			}
		case parser.IEnumSplitCaseValueContext:
			if cur != nil {
				cur.values = append(cur.values, enumSplitCaseValueText(c))
			}
		}
	}

	bodies := caseCtx.AllMicroflowBody()
	for i, g := range groups {
		if len(g.values) == 0 || i >= len(bodies) {
			continue
		}
		stmt.Cases = append(stmt.Cases, ast.EnumSplitCase{
			Value:  g.values[0],
			Values: g.values,
			Body:   buildMicroflowBody(bodies[i]),
		})
	}

	return stmt
}

func enumSplitCaseValueText(ctx parser.IEnumSplitCaseValueContext) string {
	if ctx == nil {
		return ""
	}
	if strings.EqualFold(ctx.GetText(), "(empty)") {
		return "(empty)"
	}
	return ctx.GetText()
}

// extractMicroflowAnnotations extracts activity annotations from annotation contexts.
// Handles @position(x, y), @caption 'text', @color Green, @annotation 'text'.
func extractMicroflowAnnotations(annotations []parser.IAnnotationContext) *ast.ActivityAnnotations {
	if len(annotations) == 0 {
		return nil
	}

	result := &ast.ActivityAnnotations{}
	hasAny := false

	seenActivityMetadata := false
	for i, annCtx := range annotations {
		ann := annCtx.(*parser.AnnotationContext)
		annName := strings.ToLower(ann.AnnotationName().GetText())

		switch annName {
		case "position":
			// @position(x, y) — uses parenthesized params
			if params := ann.AnnotationParams(); params != nil {
				paramsCtx := params.(*parser.AnnotationParamsContext)
				allParams := paramsCtx.AllAnnotationParam()
				if len(allParams) >= 2 {
					x := parseAnnotationParamInt(allParams[0])
					y := parseAnnotationParamInt(allParams[1])
					result.Position = &ast.Position{X: x, Y: y}
					hasAny = true
				}
			}
			seenActivityMetadata = true

		case "caption":
			// @caption 'text' — bare annotationValue
			// An empty string is kept: `@caption ''` is a cleared caption, which
			// describe prints so a decision does not come back captioned with its
			// condition (#1254).
			if valCtx := ann.AnnotationValue(); valCtx != nil {
				if text, ok := annotationValueString(valCtx); ok {
					result.Caption = text
					result.CaptionSet = true
					hasAny = true
				}
			}
			seenActivityMetadata = true

		case "documentation":
			// @documentation 'text' — the activity's documentation (ako/mxcli#2328).
			if valCtx := ann.AnnotationValue(); valCtx != nil {
				if text, ok := annotationValueString(valCtx); ok {
					result.Documentation = &text
					hasAny = true
				}
			}
			seenActivityMetadata = true

		case "color":
			// @color Green — bare annotationValue (identifier)
			if valCtx := ann.AnnotationValue(); valCtx != nil {
				text := extractAnnotationValueIdentifier(valCtx)
				if text != "" {
					result.Color = text
					hasAny = true
				}
			}
			seenActivityMetadata = true

		case "annotation":
			// Two forms. `@annotation 'text'` is the everyday one and is
			// unchanged. `@annotation(id: n1, text: '…', position: (x, y),
			// size: (w, h))` carries the note's identity and geometry, which the
			// bare form cannot express (#1077).
			//
			// The annotation rule already accepted parenthesised params, so that
			// form PARSED before this and was silently discarded. Two of the
			// four keys still needed a grammar change: `text` and `position` are
			// lexer keywords, and a keyword key does not fail the parse — it
			// falls through to annotationParam's positional alternative — so
			// they were being accepted and quietly ignored.
			note, ok := parseNoteAnnotation(ann, result)
			if ok {
				// Free-floating only when nothing has claimed this statement
				// yet AND an activity annotation follows: the note belongs to
				// the canvas, not to the statement below it. A stored note
				// named by `existing:` is on the canvas already, so the only
				// thing the mention can mean is "attach it to this statement"
				// (ako/mxcli#1695).
				//
				// `free:` states it outright, whatever follows (ako/mxcli#2826).
				//
				// @caption, @color and @excluded make it free only for a note
				// that spells its own position: that is the form describe
				// printed free notes in, and over a derived layout there was
				// no @position after it. A bare `@annotation 'text'` before a
				// decision's @caption is the decision's own note
				// (ako/mxcli#3094).
				before := ""
				if note.Existing == "" && !seenActivityMetadata {
					before = laterLayoutAnnotation(annotations, i+1, note.Position != nil)
				}
				free := before != ""
				if note.Free != nil {
					free = *note.Free
				} else if free {
					note.FreeBefore = before
				}
				if free {
					result.FreeNotes = append(result.FreeNotes, note)
				} else {
					result.Notes = append(result.Notes, note)
				}
				hasAny = true
			} else if len(result.InvalidNotes) > 0 {
				hasAny = true
			}

		case "excluded":
			// @excluded — no value needed
			result.Excluded = true
			hasAny = true
			seenActivityMetadata = true

		case "anchor":
			// @anchor(from: right, to: left) — simple form for the outgoing flow.
			// @anchor(true: (from: right, to: left), false: (from: bottom, to: left))
			//   — split form for IF statements.
			// @anchor(iterator: (from: ..., to: ...), tail: (from: ..., to: ...))
			//   — loop form for LOOP/WHILE body flows.
			if params := ann.AnnotationParams(); params != nil {
				parseAnchorAnnotation(params.(*parser.AnnotationParamsContext), result)
				hasAny = true
			}
			seenActivityMetadata = true

		case "merge":
			// @merge(x, y) — the implicit merge node that closes a split. Same
			// positional shape as @position, which belongs to the split. (#884)
			if params := ann.AnnotationParams(); params != nil {
				allParams := params.(*parser.AnnotationParamsContext).AllAnnotationParam()
				if len(allParams) >= 2 {
					result.Merge = &ast.Position{
						X: parseAnnotationParamInt(allParams[0]),
						Y: parseAnnotationParamInt(allParams[1]),
					}
					// @merge(x, y, w, h): the merge's own box (ako/mxcli#2369).
					if len(allParams) >= 4 {
						result.MergeSize = &ast.BoxSize{
							Width:  parseAnnotationParamInt(allParams[2]),
							Height: parseAnnotationParamInt(allParams[3]),
						}
					}
					hasAny = true
				}
			}
			seenActivityMetadata = true

		case "size":
			// @size(w, h) — a loop's box (ako/mxcli#2369).
			if params := ann.AnnotationParams(); params != nil {
				allParams := params.(*parser.AnnotationParamsContext).AllAnnotationParam()
				if len(allParams) >= 2 {
					result.Size = &ast.BoxSize{
						Width:  parseAnnotationParamInt(allParams[0]),
						Height: parseAnnotationParamInt(allParams[1]),
					}
					hasAny = true
				}
			}
			seenActivityMetadata = true

		case "start":
			// @start(x, y) — the StartEvent, the implicit node the flow begins
			// at. Written on the FIRST statement, the one the start flows into;
			// same positional shape and same reason as @merge, which positions
			// the other node that has no statement of its own. (#951)
			if params := ann.AnnotationParams(); params != nil {
				allParams := params.(*parser.AnnotationParamsContext).AllAnnotationParam()
				if len(allParams) >= 2 {
					result.Start = &ast.Position{
						X: parseAnnotationParamInt(allParams[0]),
						Y: parseAnnotationParamInt(allParams[1]),
					}
					hasAny = true
				}
			}
			seenActivityMetadata = true

		case "curve":
			// @curve(from: (40, -90), to: (-40, 90)) — the bezier control
			// vectors of the flow LEAVING this statement. Needed no grammar
			// change: `name: (x, y)` is already annotationParenValue, the same
			// shape the association anchors use. (#884)
			if params := ann.AnnotationParams(); params != nil {
				parseCurveAnnotation(params.(*parser.AnnotationParamsContext), result)
				hasAny = true
			}
			seenActivityMetadata = true

		default:
			// Record rather than drop. The grammar accepts any @name, so this
			// arm catches both an annotation mxcli does not implement (@size)
			// and — the reason it matters — a typo of one it does. (#884)
			result.UnknownNames = append(result.UnknownNames, ann.AnnotationName().GetText())
			hasAny = true
		}
	}

	if !hasAny {
		return nil
	}
	return result
}

// parseNoteAnnotation reads one `@annotation` into a MicroflowAnnotation.
//
// Anything it cannot use is recorded on result.InvalidNotes rather than
// dropped, and makes the note itself invalid: a typo'd parameter would
// otherwise cost the reader the whole note, or — worse for `id:` — turn a
// reference to an existing note into a second, textless one. Validation refuses
// them (MDL079); the visitor's job is only to not lose them.
func parseNoteAnnotation(ann *parser.AnnotationContext, result *ast.ActivityAnnotations) (ast.MicroflowAnnotation, bool) {
	var note ast.MicroflowAnnotation

	// @annotation 'text' — the bare form.
	if valCtx := ann.AnnotationValue(); valCtx != nil {
		note.Text = extractAnnotationValueString(valCtx)
		return note, note.Text != ""
	}

	params := ann.AnnotationParams()
	if params == nil {
		return note, false
	}

	for _, p := range params.(*parser.AnnotationParamsContext).AllAnnotationParam() {
		pCtx := p.(*parser.AnnotationParamContext)
		nameCtx := pCtx.AnnotationParamName()
		if nameCtx == nil {
			// Positional. Deliberately unsupported: `@annotation('a', 'b')`
			// has no reading that is obviously right, and guessing one would
			// silently mean something.
			result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
			continue
		}
		switch strings.ToLower(nameCtx.GetText()) {
		case "id":
			if v := pCtx.AnnotationValue(); v != nil {
				note.Label = extractAnnotationValueIdentifier(v)
			}
			if note.Label == "" {
				result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
			}
		case "text":
			if v := pCtx.AnnotationValue(); v != nil {
				note.Text = extractAnnotationValueString(v)
			}
			if note.Text == "" {
				result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
			}
		case "existing":
			// The text of a note already stored in the flow (ako/mxcli#1695).
			// A key of its own, not `text:`, so a note that is attached can
			// never be read as one that is created.
			if v := pCtx.AnnotationValue(); v != nil {
				note.Existing = extractAnnotationValueString(v)
			}
			if note.Existing == "" {
				result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
			}
		case "link":
			// `link: start` or `link: n1` — a line from this note to the start
			// event or to another note (ako/mxcli#2670). Repeatable.
			var target string
			if v := pCtx.AnnotationValue(); v != nil {
				target = extractAnnotationValueIdentifier(v)
			}
			if target == "" {
				result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
				continue
			}
			note.Links = append(note.Links, target)
		case "free":
			// `free: true` — a note on the canvas, attached to nothing;
			// `free: false` — attached to this statement (ako/mxcli#2826).
			var v string
			if val := pCtx.AnnotationValue(); val != nil {
				v = strings.ToLower(extractAnnotationValueIdentifier(val))
			}
			switch v {
			case "true", "false":
				b := v == "true"
				note.Free = &b
			default:
				result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
			}
		case "position":
			pt, ok := annotationPointValue(pCtx)
			if !ok {
				result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
				continue
			}
			note.Position = pt
		case "size":
			pt, ok := annotationPointValue(pCtx)
			if !ok {
				result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
				continue
			}
			note.Size = &ast.BoxSize{Width: pt.X, Height: pt.Y}
		default:
			result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(pCtx.GetText()))
		}
	}

	// A note needs text (a declaration), a label (a reference to one declared
	// in the script) or a stored note's text (a reference to one in the flow).
	if note.Text == "" && note.Label == "" && note.Existing == "" {
		result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(ann.GetText()))
		return note, false
	}
	// A stored note named by `existing:` can only be attached here; it is on
	// the canvas already, so `free: true` beside it means nothing.
	if note.Existing != "" && note.Free != nil && *note.Free {
		result.InvalidNotes = append(result.InvalidNotes, strings.TrimSpace(ann.GetText()))
		return note, false
	}
	return note, true
}

// laterLayoutAnnotation returns the first layout annotation after start that
// makes a note written before it a free one ("@position", …), or "".
// @position and @anchor always do; @caption, @color and @excluded only for a
// note with its own position (positioned), describe's free-note form.
func laterLayoutAnnotation(annotations []parser.IAnnotationContext, start int, positioned bool) string {
	for _, annCtx := range annotations[start:] {
		ann := annCtx.(*parser.AnnotationContext)
		switch name := strings.ToLower(ann.AnnotationName().GetText()); name {
		case "position", "anchor":
			return "@" + name
		case "caption", "color", "excluded":
			if positioned {
				return "@" + name
			}
		}
	}
	return ""
}

// parseAnchorAnnotation populates Anchor / TrueBranchAnchor / FalseBranchAnchor /
// IteratorAnchor / BodyTailAnchor fields on result from the @anchor(...) params.
// A parameter it cannot use is recorded in InvalidAnchors, never skipped: a
// skipped one left the edge on its default sides with nothing said
// (mendixlabs/mxcli#992).
func parseAnchorAnnotation(params *parser.AnnotationParamsContext, result *ast.ActivityAnnotations) {
	flat := &ast.FlowAnchors{From: ast.AnchorSideUnset, To: ast.AnchorSideUnset}
	flatSet := false
	invalid := func(pCtx *parser.AnnotationParamContext) {
		result.InvalidAnchors = append(result.InvalidAnchors, strings.TrimSpace(pCtx.GetText()))
	}

	for _, p := range params.AllAnnotationParam() {
		pCtx := p.(*parser.AnnotationParamContext)
		nameCtx := pCtx.AnnotationParamName()
		if nameCtx == nil {
			invalid(pCtx) // positional form not supported for @anchor
			continue
		}
		key := strings.ToLower(nameCtx.GetText())

		switch key {
		case "from", "to":
			side, ok := parseAnchorSideFromValue(pCtx.AnnotationValue())
			if !ok {
				invalid(pCtx)
				continue
			}
			if key == "from" {
				flat.From = side
			} else {
				flat.To = side
			}
			flatSet = true
		case "true", "false", "iterator", "tail":
			nested := pCtx.AnnotationParenValue()
			if nested == nil {
				invalid(pCtx)
				continue
			}
			// Only a split's branch reaches a closing merge; a loop's
			// iterator and tail do not (ako/mxcli#2851).
			fa, ok := parseNestedFlowAnchors(nested.(*parser.AnnotationParenValueContext), key == "true" || key == "false")
			if !ok {
				invalid(pCtx)
				continue
			}
			switch key {
			case "true":
				result.TrueBranchAnchor = fa
			case "false":
				result.FalseBranchAnchor = fa
			case "iterator":
				result.IteratorAnchor = fa
			case "tail":
				result.BodyTailAnchor = fa
			}
		default:
			// Anything else is a CASE outcome, keyed by its WHEN value, and
			// takes the nested form. Validation refuses a key that is not a
			// WHEN value of the statement it is written on.
			nested := pCtx.AnnotationParenValue()
			if nested == nil {
				invalid(pCtx)
				continue
			}
			fa, ok := parseNestedFlowAnchors(nested.(*parser.AnnotationParenValueContext), true)
			if !ok {
				invalid(pCtx)
				continue
			}
			value := nameCtx.GetText()
			if strings.EqualFold(value, "(empty)") {
				value = "(empty)"
			}
			result.CaseAnchors = append(result.CaseAnchors, ast.CaseAnchor{Value: value, Anchors: fa})
		}
	}

	if flatSet {
		result.Anchor = flat
	}
}

// parseNestedFlowAnchors parses a `(from: X, to: Y)` sub-expression into
// FlowAnchors. Either side may be omitted; ok is false when the pair holds
// anything else, or nothing.
//
// allowMerge admits `merge: X`, the side the branch's last flow enters the
// closing merge by (ako/mxcli#2851); elsewhere it is refused like any other
// unknown key.
func parseNestedFlowAnchors(p *parser.AnnotationParenValueContext, allowMerge bool) (*ast.FlowAnchors, bool) {
	inner := p.AnnotationParams()
	if inner == nil {
		return nil, false
	}
	fa := &ast.FlowAnchors{From: ast.AnchorSideUnset, To: ast.AnchorSideUnset}
	set := false
	for _, pp := range inner.(*parser.AnnotationParamsContext).AllAnnotationParam() {
		ppCtx := pp.(*parser.AnnotationParamContext)
		nameCtx := ppCtx.AnnotationParamName()
		if nameCtx == nil {
			return nil, false
		}
		side, ok := parseAnchorSideFromValue(ppCtx.AnnotationValue())
		if !ok {
			return nil, false
		}
		switch strings.ToLower(nameCtx.GetText()) {
		case "from":
			fa.From = side
		case "to":
			fa.To = side
		case "merge":
			if !allowMerge {
				return nil, false
			}
			m := side
			fa.Merge = &m
		default:
			return nil, false
		}
		set = true
	}
	return fa, set
}

// parseAnchorSideFromValue extracts a side keyword from an annotationValue.
// Accepts top | right | bottom | left.
func parseAnchorSideFromValue(val parser.IAnnotationValueContext) (ast.AnchorSide, bool) {
	if val == nil {
		return ast.AnchorSideUnset, false
	}
	valCtx := val.(*parser.AnnotationValueContext)
	if as := valCtx.AnchorSide(); as != nil {
		switch strings.ToLower(as.GetText()) {
		case "top":
			return ast.AnchorSideTop, true
		case "right":
			return ast.AnchorSideRight, true
		case "bottom":
			return ast.AnchorSideBottom, true
		case "left":
			return ast.AnchorSideLeft, true
		}
	}
	// Fallback — accept plain identifier via qualifiedName for user robustness.
	if qn := valCtx.QualifiedName(); qn != nil {
		switch strings.ToLower(qn.GetText()) {
		case "top":
			return ast.AnchorSideTop, true
		case "right":
			return ast.AnchorSideRight, true
		case "bottom":
			return ast.AnchorSideBottom, true
		case "left":
			return ast.AnchorSideLeft, true
		}
	}
	return ast.AnchorSideUnset, false
}

// extractAnnotationValueString extracts a string value from an annotationValue context.
func extractAnnotationValueString(ctx parser.IAnnotationValueContext) string {
	text, _ := annotationValueString(ctx)
	return text
}

// annotationValueString is extractAnnotationValueString that also reports
// whether the value was a string literal, so an empty string is told apart
// from no string at all.
func annotationValueString(ctx parser.IAnnotationValueContext) (string, bool) {
	valCtx := ctx.(*parser.AnnotationValueContext)
	if lit := valCtx.Literal(); lit != nil {
		litCtx := lit.(*parser.LiteralContext)
		if litCtx.STRING_LITERAL() != nil {
			return unquoteStringLit(litCtx.STRING_LITERAL()), true
		}
	}
	// Also try expression — it might be a string literal parsed as expression
	if expr := valCtx.Expression(); expr != nil {
		text := expr.GetText()
		if len(text) >= 2 && text[0] == '\'' && text[len(text)-1] == '\'' {
			return unquoteStringLit(expr), true
		}
	}
	return "", false
}

// extractAnnotationValueIdentifier extracts an identifier value from an annotationValue context.
func extractAnnotationValueIdentifier(ctx parser.IAnnotationValueContext) string {
	valCtx := ctx.(*parser.AnnotationValueContext)
	// Try qualifiedName first (handles plain identifiers like "Green")
	if qn := valCtx.QualifiedName(); qn != nil {
		return qn.GetText()
	}
	// Try expression (might be a plain identifier)
	if expr := valCtx.Expression(); expr != nil {
		return expr.GetText()
	}
	// Try literal
	if lit := valCtx.Literal(); lit != nil {
		return lit.GetText()
	}
	return ""
}

// setStatementAnnotations sets the Annotations field on a microflow statement.
//
// Reflective (ast.SetStatementAnnotations), not a type switch: the switch this
// replaced had no case for any workflow or mapping statement, so their
// @position was parsed and silently dropped.
func setStatementAnnotations(stmt ast.MicroflowStatement, ann *ast.ActivityAnnotations) {
	ast.SetStatementAnnotations(stmt, ann)
}

// buildOnErrorClause converts an OnErrorClauseContext to an ErrorHandlingClause.
func buildOnErrorClause(ctx parser.IOnErrorClauseContext) *ast.ErrorHandlingClause {
	if ctx == nil {
		return nil
	}
	errCtx := ctx.(*parser.OnErrorClauseContext)

	if errCtx.CONTINUE() != nil {
		return &ast.ErrorHandlingClause{Type: ast.ErrorHandlingContinue}
	}
	custom := errCtx.BEGIN() != nil || errCtx.LBRACE() != nil
	if errCtx.ROLLBACK() != nil && !custom {
		return &ast.ErrorHandlingClause{Type: ast.ErrorHandlingRollback}
	}
	// `begin … end error` and its deprecated brace spelling (MDL-DEPR540,
	// recorded by ExitOnErrorClause) build the same handler.
	if custom {
		body := buildMicroflowBody(errCtx.MicroflowBody())
		if errCtx.WITHOUT() != nil {
			return &ast.ErrorHandlingClause{Type: ast.ErrorHandlingCustomWithoutRollback, Body: body}
		}
		return &ast.ErrorHandlingClause{Type: ast.ErrorHandlingCustom, Body: body}
	}
	return nil
}

// buildDeclareStatement converts DECLARE statement context to DeclareStmt.
func buildDeclareStatement(ctx parser.IDeclareStatementContext) *ast.DeclareStmt {
	if ctx == nil {
		return nil
	}
	declCtx := ctx.(*parser.DeclareStatementContext)

	stmt := &ast.DeclareStmt{}

	// Get variable name
	if v := declCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}

	// Get type
	if dt := declCtx.DataType(); dt != nil {
		stmt.Type = buildDataType(dt)
	}

	// Get optional initial value
	if expr := declCtx.Expression(); expr != nil {
		stmt.InitialValue = buildSourceExpression(expr)
		stmt.InitialValue = appendStatementExpressionTrailingWhitespace(expr, stmt.InitialValue)
	}

	// Check for ON ERROR clause
	if errClause := declCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}

	return stmt
}

func buildInheritanceSplitStatement(ctx parser.IInheritanceSplitStatementContext) *ast.InheritanceSplitStmt {
	if ctx == nil {
		return nil
	}
	splitCtx := ctx.(*parser.InheritanceSplitStatementContext)
	stmt := &ast.InheritanceSplitStmt{}
	if v := splitCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}
	for _, caseCtx := range splitCtx.AllInheritanceSplitCase() {
		c := caseCtx.(*parser.InheritanceSplitCaseContext)
		// `case X <body>` and `when X then <body>` are the same branch; only
		// the spelling differs, and it is recorded for MDL065.
		if c.CASE() != nil {
			stmt.LegacyCaseKeyword = true
		}
		stmt.Cases = append(stmt.Cases, ast.InheritanceSplitCase{
			Entity: buildQualifiedName(c.QualifiedName()),
			Body:   buildMicroflowBody(c.MicroflowBody()),
		})
	}
	if elseCtx := splitCtx.InheritanceSplitElse(); elseCtx != nil {
		e := elseCtx.(*parser.InheritanceSplitElseContext)
		if e.ELSE() != nil {
			stmt.LegacyElseKeyword = true
		}
		stmt.ElseBody = buildMicroflowBody(e.MicroflowBody())
	}
	return stmt
}

func buildCastObjectStatement(ctx parser.ICastObjectStatementContext) *ast.CastObjectStmt {
	if ctx == nil {
		return nil
	}
	castCtx := ctx.(*parser.CastObjectStatementContext)
	stmt := &ast.CastObjectStmt{}
	if errClause := castCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	vars := castCtx.AllVARIABLE()
	if len(vars) == 1 {
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
		return stmt
	}
	if len(vars) > 0 {
		stmt.OutputVariable = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if len(vars) > 1 {
		stmt.ObjectVariable = strings.TrimPrefix(vars[1].GetText(), "$")
	}
	return stmt
}

// buildSetStatement converts SET statement context to MfSetStmt or specialized statement types.
// When the expression is a list operation (HEAD, TAIL, etc.) or aggregate (COUNT, SUM, etc.),
// this returns the specialized statement type instead of MfSetStmt.
//
// The ON ERROR clause is attached here rather than at each of the dozen return
// points below. Every activity this can produce — Change variable, List
// operation, Aggregate list — is a Microflows$MicroflowAction and carries an
// ErrorHandlingType, so each node takes the clause (mendixlabs/mxcli#1252).
func buildSetStatement(ctx parser.ISetStatementContext) ast.MicroflowStatement {
	stmt := buildSetStatementNode(ctx)
	if stmt == nil || ctx == nil {
		return stmt
	}
	errClause := ctx.(*parser.SetStatementContext).OnErrorClause()
	if errClause == nil {
		return stmt
	}
	eh := buildOnErrorClause(errClause)
	switch s := stmt.(type) {
	case *ast.MfSetStmt:
		s.ErrorHandling = eh
	case *ast.ListOperationStmt:
		s.ErrorHandling = eh
	case *ast.AggregateListStmt:
		s.ErrorHandling = eh
	}
	return stmt
}

func buildSetStatementNode(ctx parser.ISetStatementContext) ast.MicroflowStatement {
	if ctx == nil {
		return nil
	}
	setCtx := ctx.(*parser.SetStatementContext)

	// Get target variable name
	var targetVar string
	if v := setCtx.VARIABLE(); v != nil {
		targetVar = strings.TrimPrefix(v.GetText(), "$")
	} else if ap := setCtx.AttributePath(); ap != nil {
		// Rebuild the path from its structured segments (quotes stripped) rather
		// than ap.GetText(): a quoted member/association name would otherwise be
		// carried verbatim (with quotes) into the Change activity's member
		// identifier, corrupting the .mpr. See buildAttributePathFromContext.
		targetVar = attributePathTargetText(ap)
	}

	// Get value expression. Keep the structured expression for list/aggregate
	// detection, then preserve source text for plain SET statements.
	var valueExpr ast.Expression
	var valueExprCtx parser.IExpressionContext
	if expr := setCtx.Expression(); expr != nil {
		valueExprCtx = expr
		valueExpr = buildExpression(expr)
	}

	// Check if the expression is a list operation or aggregate function. Under
	// mdl 1 `set` always assigns an expression: a list-operation call there is
	// refused (ExitSetStatement), and find/contains are the string functions.
	if funcCall, ok := valueExpr.(*ast.FunctionCallExpr); ok && !listCallForm.Applies(scriptLanguageVersion(setCtx)) {
		if stmt := buildListOrAggregateStatement(targetVar, funcCall); stmt != nil {
			return recordUnresolvedOperands(stmt, funcCall.Arguments)
		}
	}

	if valueExprCtx != nil {
		valueExpr = buildSourceExpression(valueExprCtx)
		valueExpr = appendStatementExpressionTrailingWhitespace(valueExprCtx, valueExpr)
	}

	// Default: regular SET statement
	return &ast.MfSetStmt{
		Target: targetVar,
		Value:  valueExpr,
	}
}

// buildListOrAggregateStatement converts a SET whose value is a list-operation
// or aggregate call into the matching activity statement, or returns nil when
// the call is not one of those (or is the string-function reading of an
// overloaded name, which must stay a value expression).
//
// It is a separate function so that every arm funnels through one tail in the
// caller — recordUnresolvedOperands. Doing the same bookkeeping inline in each
// arm is how the list operand went missing in the first place; see the note on
// buildSetAggregate about two conversions for one syntax.
func buildListOrAggregateStatement(targetVar string, funcCall *ast.FunctionCallExpr) ast.MicroflowStatement {
	funcName := strings.ToUpper(funcCall.Name)

	// Check for list operations: HEAD, TAIL, FIND, FILTER, SORT, UNION, INTERSECT, SUBTRACT, CONTAINS, EQUALS
	switch funcName {
	case "HEAD":
		return &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpHead,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
		}
	case "TAIL":
		return &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpTail,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
		}
	case "FIND":
		// `find` is overloaded: the LIST operation find(list, condition) — which
		// filters a list by a boolean condition — and the STRING function
		// find(haystack, needle) → the index of a substring. A STRING-LITERAL
		// second argument is unambiguously the string function (you never filter
		// a list by a bare string literal); it must stay a value expression, not
		// a lossy List operation activity whose output variable collides
		// (CE0111). Ledger #63. When both arguments are plain variables the kind
		// is ambiguous here; the flow builder disambiguates String-typed inputs.
		if !isStringLiteralArg(funcCall.Arguments, 1) {
			cond := ast.MemberEqualityCondition(getArgumentExpression(funcCall.Arguments, 1))
			return &ast.ListOperationStmt{
				OutputVariable: targetVar,
				Operation:      ast.ListOpFind,
				InputVariable:  extractVariableName(funcCall.Arguments, 0),
				Condition:      cond,
				ByExpression:   !ast.IsMemberEquality(cond),
			}
		}
		// Falls through to the default MfSetStmt (string find expression).
	case "FILTER":
		cond := ast.MemberEqualityCondition(getArgumentExpression(funcCall.Arguments, 1))
		return &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpFilter,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
			Condition:      cond,
			ByExpression:   !ast.IsMemberEquality(cond),
		}
	case "SORT":
		stmt := &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpSort,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
		}
		// Parse sort specifications from remaining arguments
		stmt.SortSpecs = extractSortSpecs(funcCall.Arguments[1:])
		return stmt
	case "UNION":
		return &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpUnion,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
			SecondVariable: extractVariableName(funcCall.Arguments, 1),
		}
	case "INTERSECT":
		return &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpIntersect,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
			SecondVariable: extractVariableName(funcCall.Arguments, 1),
		}
	case "SUBTRACT":
		return &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpSubtract,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
			SecondVariable: extractVariableName(funcCall.Arguments, 1),
		}
	case "CONTAINS":
		// `contains` is overloaded: the LIST operation contains(list, object)
		// and the STRING function contains(haystack, needle). A List operation
		// activity requires two plain list/object variables; if either argument
		// is a literal or a computed expression it is unambiguously the string
		// function, which must stay a value expression (a Change Variable
		// action) — serializing it as a List operation fails the build
		// (CE0023/CE0097/CE0111). Ledger finding #53. When both arguments are
		// plain variables the kind is still ambiguous here (no type info); the
		// flow builder disambiguates String-typed inputs downstream.
		if isPlainVariableArg(funcCall.Arguments, 0) && isPlainVariableArg(funcCall.Arguments, 1) {
			return &ast.ListOperationStmt{
				OutputVariable: targetVar,
				Operation:      ast.ListOpContains,
				InputVariable:  extractVariableName(funcCall.Arguments, 0),
				SecondVariable: extractVariableName(funcCall.Arguments, 1),
			}
		}
		// Falls through to the default MfSetStmt (string contains expression).
	case "EQUALS":
		return &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpEquals,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
			SecondVariable: extractVariableName(funcCall.Arguments, 1),
		}
	case "RANGE":
		stmt := &ast.ListOperationStmt{
			OutputVariable: targetVar,
			Operation:      ast.ListOpRange,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
		}
		if len(funcCall.Arguments) > 1 {
			stmt.OffsetExpr = funcCall.Arguments[1]
		}
		if len(funcCall.Arguments) > 2 {
			stmt.LimitExpr = funcCall.Arguments[2]
		}
		return stmt
	// Check for aggregate operations: COUNT, SUM, AVERAGE, MINIMUM, MAXIMUM
	case "COUNT":
		return &ast.AggregateListStmt{
			OutputVariable: targetVar,
			Operation:      ast.AggregateCount,
			InputVariable:  extractVariableName(funcCall.Arguments, 0),
		}
	case "SUM":
		return buildSetAggregate(targetVar, ast.AggregateSum, funcCall.Arguments)
	case "AVERAGE":
		return buildSetAggregate(targetVar, ast.AggregateAverage, funcCall.Arguments)
	case "MINIMUM":
		return buildSetAggregate(targetVar, ast.AggregateMinimum, funcCall.Arguments)
	case "MAXIMUM":
		return buildSetAggregate(targetVar, ast.AggregateMaximum, funcCall.Arguments)
	}
	return nil
}

// recordUnresolvedOperands notes every list operand that did not reduce to a
// variable name, so the validator can refuse the statement instead of writing an
// activity with an empty List (mendixlabs/mxcli#1101).
//
// It keys on the RESULT of the conversion rather than on the argument's node
// type, which is what makes it uniform across the arms: buildSetAggregate reads
// an attribute path (`sum($List.Price)`) that extractVariableName cannot, so a
// predicate written over node types would have to differ per arm and would drift
// apart again. An empty InputVariable means the conversion found nothing to
// store, whatever the reason.
func recordUnresolvedOperands(stmt ast.MicroflowStatement, args []ast.Expression) ast.MicroflowStatement {
	operand := func(index int) ast.UnresolvedOperand {
		op := ast.UnresolvedOperand{Index: index}
		if index < len(args) {
			op.Expr = args[index]
		}
		return op
	}
	switch s := stmt.(type) {
	case *ast.ListOperationStmt:
		if s.InputVariable == "" {
			s.UnresolvedOperands = append(s.UnresolvedOperands, operand(0))
		}
		if listOperationTakesSecondList(s.Operation) && s.SecondVariable == "" {
			s.UnresolvedOperands = append(s.UnresolvedOperands, operand(1))
		}
	case *ast.AggregateListStmt:
		if s.InputVariable == "" {
			s.UnresolvedOperands = append(s.UnresolvedOperands, operand(0))
		}
	}
	return stmt
}

// listOperationTakesSecondList reports whether the operation's SECOND argument is
// another list. It is not "has a second argument": SORT's is a sort spec,
// FILTER/FIND's is a predicate and RANGE's is an offset, none of which belong in
// the list-operand check.
func listOperationTakesSecondList(op ast.ListOperationType) bool {
	switch op {
	case ast.ListOpUnion, ast.ListOpIntersect, ast.ListOpSubtract,
		ast.ListOpContains, ast.ListOpEquals:
		return true
	}
	return false
}

// extractVariableName extracts a variable name from an argument at the given index.
func extractVariableName(args []ast.Expression, index int) string {
	if index >= len(args) {
		return ""
	}
	if varExpr, ok := args[index].(*ast.VariableExpr); ok {
		return varExpr.Name
	}
	// If it's an identifier (unquoted), treat it as a variable name
	if identExpr, ok := args[index].(*ast.IdentifierExpr); ok {
		return identExpr.Name
	}
	return ""
}

// isPlainVariableArg reports whether the argument at the given index is a bare
// variable reference (`$x` or an unquoted identifier) rather than a literal or a
// computed expression. Used to distinguish the list-operation form of an
// overloaded function (e.g. contains(list, object)) from its string form.
func isPlainVariableArg(args []ast.Expression, index int) bool {
	if index >= len(args) {
		return false
	}
	switch args[index].(type) {
	case *ast.VariableExpr, *ast.IdentifierExpr:
		return true
	}
	return false
}

// isStringLiteralArg reports whether the argument at the given index is a string
// literal — used to detect the string form of an overloaded function (e.g.
// find(haystack, 'needle')) that must not become a list operation.
func isStringLiteralArg(args []ast.Expression, index int) bool {
	if index >= len(args) {
		return false
	}
	lit, ok := args[index].(*ast.LiteralExpr)
	return ok && lit.Kind == ast.LiteralString
}

// getArgumentExpression returns the expression at the given index, or nil if not present.
func getArgumentExpression(args []ast.Expression, index int) ast.Expression {
	if index >= len(args) {
		return nil
	}
	return args[index]
}

// buildSetAggregate builds an aggregate activity from a SET whose value is a
// SUM/AVERAGE/MINIMUM/MAXIMUM call.
//
// It mirrors buildAggregateListStatement, which handles the same two spellings
// when they arrive through the aggregateListStatement rule: one argument is a
// list plus an attribute (`sum($List.Price)`), two arguments are a list plus an
// expression evaluated per item (`sum($List, $currentObject/Price * 0.21)`).
// Two conversions for one syntax is how the attribute went missing in the first
// place, so the two must agree.
func buildSetAggregate(targetVar string, op ast.AggregateListOperationType, args []ast.Expression) *ast.AggregateListStmt {
	stmt := &ast.AggregateListStmt{OutputVariable: targetVar, Operation: op}
	if len(args) == 0 {
		return stmt
	}

	switch arg := args[0].(type) {
	case *ast.AttributePathExpr:
		stmt.InputVariable = arg.Variable
		if len(arg.Path) > 0 {
			stmt.Attribute = arg.Path[len(arg.Path)-1]
		}
	case *ast.VariableExpr:
		// `sum($List.Price)` reaches the expression parser as one variable whose
		// name carries the dot, not as an attribute path. Left joined, mxbuild
		// reports the whole thing as an undefined variable (CE0109).
		stmt.InputVariable = arg.Name
		if list, attr, ok := strings.Cut(arg.Name, "."); ok {
			stmt.InputVariable, stmt.Attribute = list, attr
		}
	}

	// Any second argument is the per-item expression. Dropping it leaves an
	// aggregate with nothing to aggregate, which mxbuild rejects with CE0015.
	if len(args) > 1 {
		stmt.IsExpression = true
		stmt.Expression = args[1]
		stmt.Attribute = ""
	}
	return stmt
}

// extractSortSpecs extracts sort specifications from function arguments.
// Expected format: Attr ASC, Attr2 DESC or just Attr (defaults to ASC)
func extractSortSpecs(args []ast.Expression) []ast.SortSpec {
	var specs []ast.SortSpec
	for _, arg := range args {
		// Try to parse as "Attr ASC" or "Attr DESC" or just "Attr"
		if identExpr, ok := arg.(*ast.IdentifierExpr); ok {
			// Parse "Name ASC" or "Name DESC" format from expression visitor
			name := identExpr.Name
			ascending := true
			if before, ok0 := strings.CutSuffix(name, " DESC"); ok0 {
				name = before
				ascending = false
			} else if before, ok0 := strings.CutSuffix(name, " ASC"); ok0 {
				name = before
			}
			specs = append(specs, ast.SortSpec{
				Attribute: name,
				Ascending: ascending,
			})
		}
		// For more complex expressions, extract what we can
		if binExpr, ok := arg.(*ast.BinaryExpr); ok {
			// Handle "Attr ASC" parsed as binary expression
			if leftIdent, ok := binExpr.Left.(*ast.IdentifierExpr); ok {
				ascending := true
				if strings.ToUpper(binExpr.Operator) == "DESC" {
					ascending = false
				}
				specs = append(specs, ast.SortSpec{
					Attribute: leftIdent.Name,
					Ascending: ascending,
				})
			}
		}
	}
	return specs
}

// buildCreateObjectStatement converts CREATE OBJECT statement context to CreateObjectStmt.
// Grammar: (VARIABLE EQUALS)? CREATE nonListDataType (LPAREN memberAssignmentList? RPAREN)?
// Example: $NewProduct = CREATE MfTest.Product (Name = $Name, Code = $Code);
func buildCreateObjectStatement(ctx parser.ICreateObjectStatementContext) *ast.CreateObjectStmt {
	if ctx == nil {
		return nil
	}
	createCtx := ctx.(*parser.CreateObjectStatementContext)

	stmt := &ast.CreateObjectStmt{}

	// Get variable name
	if v := createCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}

	// Get entity type from nonListDataType - use microflow builder to get entity reference
	if dt := createCtx.NonListDataType(); dt != nil {
		dataType := buildNonListDataType(dt)
		if dataType.EntityRef != nil {
			stmt.EntityType = *dataType.EntityRef
		}
	}

	// Get SET member assignments
	if memberList := createCtx.MemberAssignmentList(); memberList != nil {
		stmt.Changes = buildMemberAssignmentList(memberList)
	}

	stmt.Commit = buildCommitClause(createCtx.CommitClause())
	stmt.RefreshInClient = createCtx.REFRESH() != nil

	// Check for ON ERROR clause
	if errClause := createCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}

	return stmt
}

// buildCommitClause maps the optional COMMIT modifier on a create/change activity.
// Grammar: COMMIT (WITHOUT EVENTS)?  — absent means Mendix's default, No.
func buildCommitClause(ctx parser.ICommitClauseContext) ast.CommitFlag {
	if ctx == nil {
		return ast.CommitNo
	}
	if cc, ok := ctx.(*parser.CommitClauseContext); ok && cc.EVENTS() != nil {
		return ast.CommitYesWithoutEvents
	}
	return ast.CommitYes
}

// buildChangeObjectStatement converts CHANGE statement context to ChangeObjectStmt.
// Grammar: CHANGE VARIABLE (LPAREN changeMemberAssignmentList? RPAREN)?
// Example: CHANGE $Product (Name = $NewName, ModifiedDate = [%CurrentDateTime%]);
// Example: CHANGE $Order (Module.Order_Line += $Line, Module.Order_Line -= $Old);
func buildChangeObjectStatement(ctx parser.IChangeObjectStatementContext) *ast.ChangeObjectStmt {
	if ctx == nil {
		return nil
	}
	changeCtx := ctx.(*parser.ChangeObjectStatementContext)

	stmt := &ast.ChangeObjectStmt{}

	// Get variable name
	if v := changeCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}

	// Get SET member assignments
	if memberList := changeCtx.ChangeMemberAssignmentList(); memberList != nil {
		stmt.Changes = buildChangeMemberAssignmentList(memberList)
	}
	stmt.Commit = buildCommitClause(changeCtx.CommitClause())
	stmt.RefreshInClient = changeCtx.REFRESH() != nil

	// Check for ON ERROR clause
	if errClause := changeCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}

	return stmt
}

// buildCommitStatement converts COMMIT statement context to MfCommitStmt.
// Grammar: COMMIT VARIABLE ((WITH | WITHOUT) EVENTS)? REFRESH?
func buildCommitStatement(ctx parser.ICommitStatementContext) *ast.MfCommitStmt {
	if ctx == nil {
		return nil
	}
	commitCtx := ctx.(*parser.CommitStatementContext)

	stmt := &ast.MfCommitStmt{}

	// Get variable name
	if v := commitCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}

	// Check for WITHOUT EVENTS.
	//
	// Absent means events ON — Mendix's default for the Commit activity (#895).
	// A bare WITH EVENTS also leaves the flag clear: it says the same thing as
	// writing nothing, and every script written before the default was corrected
	// spells it out that way.
	if commitCtx.WITHOUT() != nil {
		stmt.WithoutEvents = true
	}
	stmt.ExplicitWithEvents = commitCtx.WITH() != nil

	// Check for REFRESH
	if commitCtx.REFRESH() != nil {
		stmt.RefreshInClient = true
	}

	// Check for ON ERROR clause
	if errClause := commitCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}

	return stmt
}

// buildDeleteObjectStatement converts DELETE statement context to DeleteObjectStmt.
// Grammar: DELETE VARIABLE REFRESH?
func buildDeleteObjectStatement(ctx parser.IDeleteObjectStatementContext) *ast.DeleteObjectStmt {
	if ctx == nil {
		return nil
	}
	delCtx := ctx.(*parser.DeleteObjectStatementContext)

	stmt := &ast.DeleteObjectStmt{}

	// Get variable name
	if v := delCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}

	stmt.RefreshInClient = delCtx.REFRESH() != nil

	// Check for ON ERROR clause
	if errClause := delCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}

	return stmt
}

// buildExternalObjectStatement converts SEND/DELETE EXTERNAL OBJECT to an
// ExternalObjectStmt.
func buildExternalObjectStatement(ctx parser.IExternalObjectStatementContext) *ast.ExternalObjectStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.ExternalObjectStatementContext)
	stmt := &ast.ExternalObjectStmt{Delete: c.DELETE() != nil}
	if v := c.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}
	stmt.RefreshInClient = c.REFRESH() != nil
	if errClause := c.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}
	return stmt
}

// buildRollbackStatement converts ROLLBACK statement context to RollbackStmt.
func buildRollbackStatement(ctx parser.IRollbackStatementContext) *ast.RollbackStmt {
	if ctx == nil {
		return nil
	}
	rollCtx := ctx.(*parser.RollbackStatementContext)

	stmt := &ast.RollbackStmt{}

	// Get variable name
	if v := rollCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}

	// Check for REFRESH keyword
	stmt.RefreshInClient = rollCtx.REFRESH() != nil

	if errClause := rollCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}

	return stmt
}

// buildRetrieveStatement converts RETRIEVE statement context to RetrieveStmt.
// Grammar: RETRIEVE VARIABLE FROM retrieveSource (WHERE expression)? (SORT_BY sortColumn+)? (OFFSET NUMBER_LITERAL)? (LIMIT NUMBER_LITERAL)?
func buildRetrieveStatement(ctx parser.IRetrieveStatementContext) *ast.RetrieveStmt {
	if ctx == nil {
		return nil
	}
	retrCtx := ctx.(*parser.RetrieveStatementContext)

	stmt := &ast.RetrieveStmt{}

	// Get variable name
	if v := retrCtx.VARIABLE(); v != nil {
		stmt.Variable = strings.TrimPrefix(v.GetText(), "$")
	}

	// Get source (database entity or association path)
	if src := retrCtx.RetrieveSource(); src != nil {
		srcCtx := src.(*parser.RetrieveSourceContext)
		if v := srcCtx.VARIABLE(); v != nil {
			// Association retrieve: $Parent/Module.AssociationName
			stmt.StartVariable = strings.TrimPrefix(v.GetText(), "$")
			if qn := srcCtx.QualifiedName(); qn != nil {
				stmt.Source = buildQualifiedName(qn)
			}
		} else if qn := srcCtx.QualifiedName(); qn != nil {
			// Database retrieve: Module.Entity
			stmt.Source = buildQualifiedName(qn)
		}
	}

	// Get WHERE condition (now at RETRIEVE level)
	// Supports both bare expression: WHERE expr
	// and bracket notation: WHERE [expr]
	if retrCtx.WHERE() != nil {
		xpathConstraints := retrCtx.AllXpathConstraint()
		if len(xpathConstraints) == 1 {
			xcCtx := xpathConstraints[0].(*parser.XpathConstraintContext)
			if xpathExpr := xcCtx.XpathExpr(); xpathExpr != nil {
				stmt.Where = buildXPathSourceExpression(xpathExpr)
			}
		} else if len(xpathConstraints) > 1 {
			// Multiple predicates [cond1][cond2] are semantically ANDed by
			// XPath, but their predicate boundaries matter when one predicate
			// contains OR. Preserve the bracketed source so the builder can
			// write the same XPathConstraint shape back to the MPR.
			var andExprs []ast.Expression
			var predicateSources []string
			for _, xc := range xpathConstraints {
				xcCtx := xc.(*parser.XpathConstraintContext)
				if xpathExpr := xcCtx.XpathExpr(); xpathExpr != nil {
					andExprs = append(andExprs, buildXPathSourceExpression(xpathExpr))
					if prc, ok := xpathExpr.(antlr.ParserRuleContext); ok {
						if source := strings.TrimSpace(extractExpressionText(prc)); source != "" {
							source = storedExpressionSource(source, lexedWithStrictEscapes(prc))
							// Strip quoted names as the single-predicate path does: kept,
							// "A" is a string literal to Mendix (mendixlabs/mxcli#1243).
							predicateSources = append(predicateSources, stripExpressionIdentifierQuotes(normalizeXPathTokens("["+source+"]")))
						}
					}
				}
			}
			if len(andExprs) == 1 {
				stmt.Where = andExprs[0]
			} else if len(andExprs) > 1 {
				// Build a chain of AND expressions
				result := andExprs[0]
				for _, expr := range andExprs[1:] {
					result = &ast.BinaryExpr{Left: result, Operator: "and", Right: expr}
				}
				if len(predicateSources) == len(andExprs) {
					result = &ast.SourceExpr{
						Expression: result,
						Source:     strings.Join(predicateSources, ""),
					}
				}
				stmt.Where = result
			}
		} else if expr := retrCtx.Expression(0); expr != nil {
			stmt.Where = buildRetrieveWhereExpression(expr)
		}
	}

	// Get SORT BY clause with multiple columns
	if retrCtx.SORT_BY() != nil {
		for _, sortColCtx := range retrCtx.AllSortColumn() {
			col := buildSortColumnMicroflow(sortColCtx)
			if col != nil {
				stmt.SortColumns = append(stmt.SortColumns, *col)
			}
		}
	}

	// The range. `first` is the object range in every version; a bare
	// `limit 1` is too in an mdl 0 script, and a list of one under mdl 1
	// (limitOneIsAList). Resolved here so nothing downstream reads limit text.
	if retrCtx.FIRST() != nil || retrieveLimitOneIsObject(retrCtx) {
		stmt.First = true
	} else if limitExpr := retrCtx.GetLimitExpr(); limitExpr != nil {
		stmt.Limit = retrieveRangeExpressionSource(limitExpr) + retrieveLimitTrailingWhitespace(retrCtx, limitExpr)
	}
	if offsetExpr := retrCtx.GetOffsetExpr(); offsetExpr != nil {
		stmt.Offset = retrieveRangeExpressionSource(offsetExpr) + retrieveRangeExpressionTrailingWhitespace(offsetExpr)
	}

	// Check for ON ERROR clause
	if errClause := retrCtx.OnErrorClause(); errClause != nil {
		stmt.ErrorHandling = buildOnErrorClause(errClause)
	}

	return stmt
}

func retrieveRangeExpressionSource(exprCtx parser.IExpressionContext) string {
	if exprCtx == nil {
		return ""
	}
	if prc, ok := exprCtx.(antlr.ParserRuleContext); ok {
		if source := strings.TrimSpace(extractExpressionText(prc)); source != "" {
			// Stored as written: a string in it stores its value, as in any
			// other expression (storedExpressionSource, #825).
			return storedExpressionSource(source, lexedWithStrictEscapes(prc))
		}
	}
	return exprCtx.GetText()
}

func retrieveLimitTrailingWhitespace(retrCtx *parser.RetrieveStatementContext, limitExpr parser.IExpressionContext) string {
	if retrCtx == nil || limitExpr == nil {
		return ""
	}
	exprRule, ok := limitExpr.(antlr.ParserRuleContext)
	if !ok || exprRule.GetStop() == nil {
		return ""
	}
	input := exprRule.GetStop().GetInputStream()
	if input == nil {
		return ""
	}

	start := exprRule.GetStop().GetStop() + 1
	if offset := retrCtx.OFFSET(); offset != nil && offset.GetSymbol() != nil {
		gap := whitespaceBetween(input, start, offset.GetSymbol().GetStart()-1)
		return retrieveInterClauseWhitespaceSuffix(gap)
	}
	return whitespaceUntilDelimiter(input, start, ";")
}

func retrieveRangeExpressionTrailingWhitespace(exprCtx parser.IExpressionContext) string {
	exprRule, ok := exprCtx.(antlr.ParserRuleContext)
	if !ok || exprRule.GetStop() == nil {
		return ""
	}
	input := exprRule.GetStop().GetInputStream()
	if input == nil {
		return ""
	}
	return whitespaceUntilDelimiter(input, exprRule.GetStop().GetStop()+1, ";")
}

func whitespaceBetween(input antlr.CharStream, start, end int) string {
	if start < 0 || end < start || start >= input.Size() {
		return ""
	}
	gap := input.GetText(start, end)
	if strings.TrimSpace(gap) != "" {
		return ""
	}
	return gap
}

// retrieveInterClauseWhitespaceSuffix returns the whitespace gap between a
// retrieve expression and the next clause keyword (LIMIT/OFFSET), with the
// trailing newline + indent that the formatter will re-emit stripped off.
//
// The formatter writes each subsequent clause on its own line indented by
// `formatRetrieveContinuationIndent` spaces, so the original source's trailing
// "\n<indent>" is structural and would duplicate after a roundtrip if kept.
// Anything before that final newline (blank lines, comments, additional
// indentation) is preserved as authored. When the gap does not end in a
// recognisable line-break-then-indent sequence we return "" — the formatter
// will lay out the clause normally.
func retrieveInterClauseWhitespaceSuffix(gap string) string {
	if gap == "" {
		return ""
	}
	// Trim the trailing newline + structural indentation the formatter will
	// re-emit. We strip whatever indent (spaces or tabs) follows the final
	// newline so this stays robust if the formatter changes its indent width.
	for i := len(gap) - 1; i >= 0; i-- {
		c := gap[i]
		if c == ' ' || c == '\t' {
			continue
		}
		if c == '\n' {
			// Include a preceding \r in the strip so CRLF line endings work.
			cut := i
			if cut > 0 && gap[cut-1] == '\r' {
				cut--
			}
			return gap[:cut]
		}
		break
	}
	return ""
}

// buildSortColumnMicroflow builds a sort column definition from a SortColumnContext.
// This is a duplicate of buildSortColumn in visitor_page_widgets.go but in a different file.
func buildSortColumnMicroflow(ctx parser.ISortColumnContext) *ast.SortColumnDef {
	if ctx == nil {
		return nil
	}
	colCtx := ctx.(*parser.SortColumnContext)

	col := &ast.SortColumnDef{
		Order: "ASC", // Default to ASC
	}

	// Get attribute name from QualifiedName or IDENTIFIER. Strip quotes from each
	// segment: `sort by "Mod"."Entity"."Code"` must store the bare dotted form —
	// keeping the quotes produced a nonsense reference that only failed on write
	// ("attribute does not belong to entity"), unlike everywhere else where quoting
	// is safe (FINDINGS #13).
	//
	// Several qualifiedNames mean an association path: every segment but the last
	// is a hop, the last is the attribute (mendixlabs/mxcli#1152).
	if qns := colCtx.AllQualifiedName(); len(qns) > 0 {
		col.Associations = sortColumnHops(qns)
		col.Attribute = unquoteQualifiedName(qns[len(qns)-1].GetText())
	} else if id := colCtx.IDENTIFIER(); id != nil {
		col.Attribute = unquoteIdentifier(id.GetText())
	}

	// Get sort order
	if colCtx.DESC() != nil {
		col.Order = "DESC"
	}

	return col
}

// sortColumnHops returns every segment of a sort column's association path but
// the last — the last is the attribute. Shared by the microflow and page sort
// column builders so the two cannot disagree about where the attribute is.
func sortColumnHops(qns []parser.IQualifiedNameContext) []string {
	if len(qns) < 2 {
		return nil
	}
	hops := make([]string, 0, len(qns)-1)
	for _, qn := range qns[:len(qns)-1] {
		hops = append(hops, getQualifiedNameText(qn))
	}
	return hops
}

// buildIfStatement converts IF statement context to IfStmt.
func buildIfStatement(ctx parser.IIfStatementContext) *ast.IfStmt {
	if ctx == nil {
		return nil
	}
	ifCtx := ctx.(*parser.IfStatementContext)

	// Grammar: IF expression THEN microflowBody
	//          (ELSIF expression THEN microflowBody)*
	//          (ELSE microflowBody)? END IF
	// exprs[i] pairs with bodies[i]; one trailing extra body is the ELSE branch.
	exprs := ifCtx.AllExpression()
	bodies := ifCtx.AllMicroflowBody()

	if len(exprs) == 0 {
		// Defensive only — the grammar guarantees at least one condition.
		stmt := &ast.IfStmt{}
		if len(bodies) > 0 {
			stmt.ThenBody = buildMicroflowBody(bodies[0])
		}
		return stmt
	}

	hasElse := len(bodies) > len(exprs) || ifCtx.ELSE() != nil
	var elseBody []ast.MicroflowStatement
	if len(bodies) > len(exprs) {
		elseBody = buildMicroflowBody(bodies[len(bodies)-1])
	}

	// Mendix has no native elsif construct, so lower each ELSIF arm into a
	// nested IfStmt in the ELSE branch of the arm before it (built innermost
	// first). Previously only exprs[0]/bodies[0] and the trailing ELSE were
	// read, silently dropping every ELSIF arm from the written model.
	armAnnotations := elsifArmAnnotations(ifCtx)
	var stmt *ast.IfStmt
	for i := len(exprs) - 1; i >= 0; i-- {
		s := &ast.IfStmt{}
		if i > 0 && i-1 < len(armAnnotations) && armAnnotations[i-1] != nil {
			s.Annotations = armAnnotations[i-1]
		}
		s.Condition = buildSourceExpression(exprs[i])
		if i < len(bodies) {
			s.ThenBody = buildMicroflowBody(bodies[i])
		}
		if stmt != nil {
			s.HasElse = true
			s.ElseBody = []ast.MicroflowStatement{stmt}
		} else {
			s.HasElse = hasElse
			s.ElseBody = elseBody
		}
		stmt = s
	}

	return stmt
}

// elsifArmAnnotations returns, per ELSIF arm in source order, the annotations
// written directly before its keyword (nil when there are none). They are
// direct children of the ifStatement, so each run is closed by the ELSIF token
// that follows it.
func elsifArmAnnotations(ifCtx *parser.IfStatementContext) []*ast.ActivityAnnotations {
	var out []*ast.ActivityAnnotations
	var pending []parser.IAnnotationContext
	for _, child := range ifCtx.GetChildren() {
		switch c := child.(type) {
		case parser.IAnnotationContext:
			pending = append(pending, c)
		case antlr.TerminalNode:
			if c.GetSymbol().GetTokenType() == parser.MDLParserELSIF {
				out = append(out, extractMicroflowAnnotations(pending))
				pending = nil
			}
		}
	}
	return out
}

// buildLoopStatement converts LOOP statement context to LoopStmt.
func buildLoopStatement(ctx parser.ILoopStatementContext) *ast.LoopStmt {
	if ctx == nil {
		return nil
	}
	loopCtx := ctx.(*parser.LoopStatementContext)

	stmt := &ast.LoopStmt{}

	// Get variables (first is loop variable, second is list)
	vars := loopCtx.AllVARIABLE()
	if len(vars) >= 1 {
		stmt.LoopVariable = strings.TrimPrefix(vars[0].GetText(), "$")
	}
	if len(vars) >= 2 {
		stmt.ListVariable = strings.TrimPrefix(vars[1].GetText(), "$")
	}
	// `loop $c in $Parent/Mod.Assoc` — the grammar takes a path here, and
	// dropping it wrote a loop with no list (CE0099). Kept for the validator.
	if ap := loopCtx.AttributePath(); ap != nil {
		stmt.ListPath = strings.TrimSpace(extractExpressionText(ap.(antlr.ParserRuleContext)))
	}

	// Get body
	if body := loopCtx.MicroflowBody(); body != nil {
		stmt.Body = buildMicroflowBody(body)
	}

	return stmt
}

// buildWhileStatement converts WHILE statement context to WhileStmt.
func buildWhileStatement(ctx parser.IWhileStatementContext) *ast.WhileStmt {
	if ctx == nil {
		return nil
	}
	wsCtx := ctx.(*parser.WhileStatementContext)

	stmt := &ast.WhileStmt{}

	// Get condition expression
	if expr := wsCtx.Expression(); expr != nil {
		stmt.Condition = buildSourceExpression(expr)
	}

	// Get body
	if body := wsCtx.MicroflowBody(); body != nil {
		stmt.Body = buildMicroflowBody(body)
	}

	return stmt
}

func buildSourceExpression(ctx parser.IExpressionContext) ast.Expression {
	if ctx == nil {
		return nil
	}
	expr := buildExpression(ctx)
	if prc, ok := ctx.(antlr.ParserRuleContext); ok {
		if source := strings.TrimSpace(extractExpressionText(prc)); source != "" {
			strict := lexedWithStrictEscapes(prc)
			if shouldPreserveExpressionSource(source, strict) {
				return &ast.SourceExpr{Expression: expr, Source: stripExpressionIdentifierQuotes(storedExpressionSource(source, strict))}
			}
		}
	}
	return expr
}

func buildXPathSourceExpression(ctx parser.IXpathExprContext) ast.Expression {
	if ctx == nil {
		return nil
	}
	expr := buildXPathExpr(ctx)
	if prc, ok := ctx.(antlr.ParserRuleContext); ok {
		if source := strings.TrimSpace(extractExpressionText(prc)); source != "" {
			// Requote any bare [%token%] so the stored constraint passes mx check
			// (CE0161) — the original source preserves the unquoted form (#641).
			// A string in it stores its value, as in an expression: Mendix XPath
			// has no backslash escape either (storedExpressionSource).
			source = storedExpressionSource(source, lexedWithStrictEscapes(prc))
			return &ast.SourceExpr{Expression: expr, Source: stripExpressionIdentifierQuotes(normalizeXPathTokens(source))}
		}
	}
	return expr
}

func buildRetrieveWhereExpression(ctx parser.IExpressionContext) ast.Expression {
	if ctx == nil {
		return nil
	}
	expr := buildExpression(ctx)
	// `where '<xpath>'` — the whole clause is a single quoted string carrying the
	// XPath constraint as a literal. Use the UNQUOTED value as the source, not the
	// raw token: preserving the raw text keeps the outer quotes and the doubled
	// '' escapes, which get bracket-wrapped into `['[Title=''abc'']']` and fail
	// CE0161. The inline `where [...]` form is unaffected (it takes the
	// xpathConstraint path, not this one). Issue #642.
	if lit, ok := expr.(*ast.LiteralExpr); ok && lit.Kind == ast.LiteralString {
		if s, ok := lit.Value.(string); ok {
			return &ast.SourceExpr{Expression: expr, Source: stripExpressionIdentifierQuotes(s)}
		}
	}
	if prc, ok := ctx.(antlr.ParserRuleContext); ok {
		if source := strings.TrimSpace(extractExpressionText(prc)); source != "" {
			strict := lexedWithStrictEscapes(prc)
			if shouldPreserveExpressionSource(source, strict) || strings.Contains(source, "/") {
				// Stored as written, each string spelled as its value — the
				// rendered constraint stores the value through QuoteLiteral, and
				// describe cannot tell the two apart.
				return &ast.SourceExpr{Expression: expr, Source: stripExpressionIdentifierQuotes(storedExpressionSource(source, strict))}
			}
		}
	}
	return expr
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }

func isIdentByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || isDigitByte(c)
}

// dotIsQualifiedNameSeparator reports whether the `.` at index i separates
// segments of a qualified name (`Module.Entity`, `L48.Transaction`) rather than
// being a decimal point. The token immediately before the `.` is a name segment
// (not a number) when it contains a letter or underscore — so a module/entity
// name that merely ends in a digit (`L48`, `Account2`) is not mistaken for a
// decimal. Symmetrically, a `.` that directly follows an identifier char and is
// followed by a name segment (a letter/underscore start) is a separator too.
func dotIsQualifiedNameSeparator(source string, i int) bool {
	// Walk back over the run of identifier chars ending at i-1; if any is a
	// letter or underscore, the preceding token is a name, not a number.
	s := i
	for s > 0 && isIdentByte(source[s-1]) {
		s--
		if source[s] == '_' || (source[s] >= 'a' && source[s] <= 'z') || (source[s] >= 'A' && source[s] <= 'Z') {
			return true
		}
	}
	return false
}

// shouldPreserveExpressionSource reports whether an expression is stored as
// written rather than rendered from its tree. strict is the string rule the
// source was lexed with (lexedWithStrictEscapes): a string literal is skipped
// whole, so an operator or a `.` inside one never counts — and under mdl 0 a
// `\'` inside one does not end it. Reading `'it\'s'+$x` as the string `'it\'`
// and a second string opening at `s'` made the decision on the wrong
// characters (ako/mxcli#820).
func shouldPreserveExpressionSource(source string, strict bool) bool {
	if strings.ContainsAny(source, "\r\n") {
		return true
	}
	for i := 0; i < len(source); i++ {
		if source[i] == '\'' {
			i = stringLiteralEnd(source, i, strict) - 1
			continue
		}
		// A `/` used as division with a variable right operand (`$a / $b`) parses
		// as a member-access path (the `$` on the RHS is stripped), so the AST
		// re-serializes to a bogus `$a/b`. Preserve the raw source ONLY for this
		// unambiguous misuse — a `/` immediately followed (ignoring spaces) by `$`.
		// A real association path never has `$` after `/`, so legitimate navigation
		// (`$Order/Assoc/Name`) is NOT source-frozen. MDL045 then rejects it at
		// check time using the preserved source. (#17, verification round)
		if source[i] == '/' {
			j := i + 1
			for j < len(source) && (source[j] == ' ' || source[j] == '\t') {
				j++
			}
			if j < len(source) && source[j] == '$' {
				return true
			}
		}
		// Otherwise `/` is the member-access separator (`$Order/Assoc/Name`), not
		// division (which is `div`), so it is NOT a preservation trigger — that
		// would wrongly source-freeze every association-navigation path.
		//
		// Decimal literal: the re-serializer truncates a zero fraction (`2.0` → `2`,
		// which breaks Mendix's Decimal typing) and emits small values in scientific
		// notation (`0.000001` → `1e-06`, which Mendix rejects). A `.` adjacent to a
		// digit marks a numeric literal; preserving the source keeps the exact form.
		// (#18, #19)
		//
		// BUT a `.` inside a QUALIFIED NAME (`L48.Transaction`, `Account2.Name`)
		// must NOT be mistaken for a decimal point just because a name segment ends
		// in a digit — modules/entities ending in a digit are common. Freezing such
		// an expression bypasses association-target-entity resolution
		// (`resolveAssociationPaths`), producing `$T/L48.Assoc/Attr` without the
		// required entity step, which Mendix rejects with CE0117 (ledger #48 root
		// cause). A decimal point's digit run is a standalone number — not preceded
		// by an identifier char; a name separator's `.` follows a token that
		// contains a letter or underscore.
		if source[i] == '.' {
			prevDigit := i > 0 && isDigitByte(source[i-1])
			nextDigit := i+1 < len(source) && isDigitByte(source[i+1])
			if (prevDigit || nextDigit) && !dotIsQualifiedNameSeparator(source, i) {
				return true
			}
		}
		switch source[i] {
		case '=', '!', '<', '>', '+', '-', '*', ':', ',':
			if i > 0 && source[i-1] != ' ' && source[i-1] != '\t' {
				return true
			}
			if i+1 < len(source) && source[i+1] != ' ' && source[i+1] != '\t' && source[i+1] != '=' {
				return true
			}
		}
	}
	// Mendix's `not(<expr>)` function call has no surrounding spaces in
	// idiomatic source, but the parser would re-emit it as `not (<expr>)`
	// (function-call AST node loses the no-space affordance). Preserving the
	// original source keeps the compact form across describe → exec →
	// describe. The substring check is intentionally loose; false positives
	// (e.g. an attribute name containing "not(") only over-preserve and have
	// no semantic effect since the parsed expression is what runs.
	if strings.Contains(strings.ToLower(source), "not(") {
		return true
	}
	return false
}

// buildReturnStatement converts RETURN statement context to ReturnStmt.
func buildReturnStatement(ctx parser.IReturnStatementContext) *ast.ReturnStmt {
	if ctx == nil {
		return nil
	}
	retCtx := ctx.(*parser.ReturnStatementContext)

	stmt := &ast.ReturnStmt{}

	// Get optional return value
	if expr := retCtx.Expression(); expr != nil {
		stmt.Value = buildSourceExpression(expr)
	}

	return stmt
}

// parseCurveAnnotation populates result.Curve from @curve(from: (x, y), to: (x, y)),
// or an IF's per-outcome curves from @curve(true: (from: …, to: …), false: (…))
// (ako/mxcli#2592). Either end may be omitted, which leaves that end straight.
//
// @curve(orthogonal) is a line drawn with right angles instead, and
// @curve(orthogonal: (525, 281)) one with its stored segment offsets
// (ako/mxcli#3310); an outcome takes the same, `true: (orthogonal)`.
func parseCurveAnnotation(params *parser.AnnotationParamsContext, result *ast.ActivityAnnotations) {
	curve := &ast.FlowCurve{}
	for _, p := range params.AllAnnotationParam() {
		pCtx := p.(*parser.AnnotationParamContext)
		if nameCtx := pCtx.AnnotationParamName(); nameCtx != nil {
			if name := strings.ToLower(nameCtx.GetText()); name == "true" || name == "false" {
				branch, ok := nestedCurve(pCtx)
				if !ok {
					result.InvalidCurves = append(result.InvalidCurves, strings.TrimSpace(pCtx.GetText()))
					continue
				}
				if name == "true" {
					result.TrueCurve = branch
				} else {
					result.FalseCurve = branch
				}
				continue
			}
		}
		if !curveParam(pCtx, curve) {
			result.InvalidCurves = append(result.InvalidCurves, strings.TrimSpace(pCtx.GetText()))
		}
	}
	if curve.Orthogonal && (curve.From != nil || curve.To != nil) {
		// A line is orthogonal or a bezier curve, never both.
		result.InvalidCurves = append(result.InvalidCurves, strings.TrimSpace(params.GetText()))
		return
	}
	if curve.From != nil || curve.To != nil || curve.Orthogonal {
		result.Curve = curve
	}
}

// curveParam applies one @curve parameter — `from: (x, y)`, `to: (x, y)`,
// `orthogonal` or `orthogonal: (n, …)` — to c. ok is false for any other shape.
func curveParam(pCtx *parser.AnnotationParamContext, c *ast.FlowCurve) bool {
	nameCtx := pCtx.AnnotationParamName()
	if nameCtx == nil {
		if strings.EqualFold(strings.TrimSpace(pCtx.GetText()), "orthogonal") {
			c.Orthogonal = true
			return true
		}
		return false
	}
	switch strings.ToLower(nameCtx.GetText()) {
	case "from", "to":
		pt, ok := annotationPointValue(pCtx)
		if !ok {
			return false
		}
		if strings.EqualFold(nameCtx.GetText(), "from") {
			c.From = pt
		} else {
			c.To = pt
		}
		return true
	case "orthogonal":
		segments, ok := annotationIntList(pCtx)
		if !ok {
			return false
		}
		c.Orthogonal, c.Segments = true, segments
		return true
	}
	return false
}

// nestedCurve reads an outcome's `(from: (x, y), to: (x, y))` or
// `(orthogonal…)`. ok is false for any other shape, for one that names
// nothing, or for one that is both orthogonal and curved.
func nestedCurve(pCtx *parser.AnnotationParamContext) (*ast.FlowCurve, bool) {
	paren := pCtx.AnnotationParenValue()
	if paren == nil {
		return nil, false
	}
	inner := paren.(*parser.AnnotationParenValueContext).AnnotationParams()
	if inner == nil {
		return nil, false
	}
	c := &ast.FlowCurve{}
	for _, p := range inner.(*parser.AnnotationParamsContext).AllAnnotationParam() {
		if !curveParam(p.(*parser.AnnotationParamContext), c) {
			return nil, false
		}
	}
	if c.Orthogonal && (c.From != nil || c.To != nil) {
		return nil, false
	}
	if c.From == nil && c.To == nil && !c.Orthogonal {
		return nil, false
	}
	return c, true
}

// annotationIntList reads a `(n, …)` parenthesised list of whole numbers.
// Reports false for any other shape.
func annotationIntList(paramCtx *parser.AnnotationParamContext) ([]int, bool) {
	paren := paramCtx.AnnotationParenValue()
	if paren == nil {
		return nil, false
	}
	inner := paren.(*parser.AnnotationParenValueContext).AnnotationParams()
	if inner == nil {
		return nil, false
	}
	var vals []int
	for _, c := range inner.(*parser.AnnotationParamsContext).AllAnnotationParam() {
		cCtx := c.(*parser.AnnotationParamContext)
		if cCtx.AnnotationParamName() != nil {
			return nil, false
		}
		v, err := strconv.Atoi(strings.TrimSpace(cCtx.GetText()))
		if err != nil {
			return nil, false
		}
		vals = append(vals, v)
	}
	return vals, true
}

// annotationPointValue reads a `(x, y)` parenthesised annotation value into a
// Position. Reports false for any other shape — including a non-integer
// coordinate, which the caller records so validation can refuse it.
//
// A free function rather than the Builder method the association anchors use
// (annotationParenPoint), because extractMicroflowAnnotations has no Builder to
// report through; the caller records the raw text on the AST instead.
func annotationPointValue(paramCtx *parser.AnnotationParamContext) (*ast.Position, bool) {
	paren := paramCtx.AnnotationParenValue()
	if paren == nil {
		return nil, false
	}
	inner := paren.(*parser.AnnotationParenValueContext).AnnotationParams()
	if inner == nil {
		return nil, false
	}
	coords := inner.(*parser.AnnotationParamsContext).AllAnnotationParam()
	if len(coords) != 2 {
		return nil, false
	}
	vals := make([]int, 0, 2)
	for _, c := range coords {
		cCtx := c.(*parser.AnnotationParamContext)
		if cCtx.AnnotationParamName() != nil {
			return nil, false // named, not a coordinate pair
		}
		v, err := strconv.Atoi(strings.TrimSpace(cCtx.GetText()))
		if err != nil {
			return nil, false
		}
		vals = append(vals, v)
	}
	return &ast.Position{X: vals[0], Y: vals[1]}, true
}

// mergeJoinLabel reads the label off a `merge`/`join` statement. Quoting is
// what lets a label collide with a keyword, so it is stripped here rather than
// carried into the AST — the label is matched by string when the merge is
// resolved, and `join "end"` must find `merge "end"`.
func mergeJoinLabel(plain, quoted antlr.TerminalNode) string {
	if quoted != nil {
		return unquoteIdentifier(quoted.GetText())
	}
	if plain != nil {
		return plain.GetText()
	}
	return ""
}
