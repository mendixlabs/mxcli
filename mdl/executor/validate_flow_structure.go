// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// Rules found by check-gap parity sweep 9 (f201 f202 f203 f204). Each passed
// check -p and failed the build. Measured on MxBuild 11.16.1, one flow per case:
//
//	break outside a loop, also inside an if, in a microflow or a nanoflow      CE0025 "Break events can only be used in loops."
//	continue outside a loop, likewise                                          CE0048 "Continue events can only be used in loops."
//	call nanoflow in a microflow, also inside a loop                           CE0009 "This action is not supported in microflows."
//	retrieve over an association starting from a list — a list parameter,
//	a database retrieve or a create list, in a microflow or a nanoflow         CE0019 "Variable used as start point must be of type 'Object'."
//
// The controls are clean: break / continue inside an if inside a loop and
// inside a while, call nanoflow in a nanoflow, and an association retrieve
// from an object parameter or a `retrieve … first`.
const (
	loopEventRule        = "MDL134"
	nanoflowCallRule     = "MDL135"
	retrieveFromListRule = "MDL136"
)

// checkFlowStructure runs the three rules over a flow body. microflow is false
// for a nanoflow, where a nanoflow call is legal.
func (v *microflowValidator) checkFlowStructure(params []ast.MicroflowParam, body []ast.MicroflowStatement, microflow bool) {
	v.checkLoopEventsAndCalls(body, false, microflow)
	v.checkRetrieveFromList(params, body)
}

func (v *microflowValidator) checkLoopEventsAndCalls(body []ast.MicroflowStatement, inLoop, microflow bool) {
	for _, s := range body {
		switch st := s.(type) {
		case *ast.BreakStmt, *ast.ContinueStmt:
			if inLoop {
				continue
			}
			what, code, msg := "break", "CE0025", "Break events can only be used in loops."
			if _, ok := st.(*ast.ContinueStmt); ok {
				what, code, msg = "continue", "CE0048", "Continue events can only be used in loops."
			}
			v.addViolation(loopEventRule, linter.SeverityError,
				fmt.Sprintf("`%s` is outside any loop — mxbuild rejects it with %s \"%s\"", what, code, msg),
				fmt.Sprintf("Put the `%s` inside a loop or while body, or end the flow with `return` instead.", what))
		case *ast.CallNanoflowStmt:
			if microflow {
				v.addViolation(nanoflowCallRule, linter.SeverityError,
					fmt.Sprintf("`call nanoflow %s` is in a microflow, and a nanoflow runs only on the client — mxbuild "+
						"rejects it with CE0009 \"This action is not supported in microflows.\"", st.NanoflowName.String()),
					"Call a microflow instead, or move this logic into a nanoflow; a nanoflow may call a microflow, not the reverse.")
			}
		case *ast.LoopStmt:
			v.checkLoopEventsAndCalls(st.Body, true, microflow)
		case *ast.WhileStmt:
			v.checkLoopEventsAndCalls(st.Body, true, microflow)
		case *ast.IfStmt:
			v.checkLoopEventsAndCalls(st.ThenBody, inLoop, microflow)
			v.checkLoopEventsAndCalls(st.ElseBody, inLoop, microflow)
		case *ast.EnumSplitStmt:
			for _, c := range st.Cases {
				v.checkLoopEventsAndCalls(c.Body, inLoop, microflow)
			}
			v.checkLoopEventsAndCalls(st.ElseBody, inLoop, microflow)
		case *ast.InheritanceSplitStmt:
			for _, c := range st.Cases {
				v.checkLoopEventsAndCalls(c.Body, inLoop, microflow)
			}
			v.checkLoopEventsAndCalls(st.ElseBody, inLoop, microflow)
		}
	}
}

// checkRetrieveFromList reports an association retrieve whose start variable
// holds a list. Only what is certainly a list is tracked: a `List of`
// parameter, a database retrieve without `first`, and a `create list`. A name
// reassigned by anything else stops being tracked.
func (v *microflowValidator) checkRetrieveFromList(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	lists := map[string]bool{}
	for _, p := range params {
		if p.Type.Kind == ast.TypeListOf {
			lists[p.Name] = true
		}
	}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		if r, ok := s.(*ast.RetrieveStmt); ok && r.StartVariable != "" && lists[r.StartVariable] {
			v.addViolation(retrieveFromListRule, linter.SeverityError,
				fmt.Sprintf("`retrieve $%s from $%s/%s` starts from $%s, which is a list — an association retrieve "+
					"starts from one object, and mxbuild rejects this with CE0019 \"Variable used as start point "+
					"must be of type 'Object'.\"", r.Variable, r.StartVariable, r.Source.String(), r.StartVariable),
				fmt.Sprintf("Loop over $%s and retrieve from the iterator, or retrieve from the database with an XPath "+
					"over the association instead.", r.StartVariable))
		}
		for _, p := range statementProducedVars(s) {
			delete(lists, p.name)
		}
		switch st := s.(type) {
		case *ast.RetrieveStmt:
			if st.StartVariable == "" && !st.First {
				lists[st.Variable] = true
			}
		case *ast.CreateListStmt:
			lists[st.Variable] = true
		}
	})
}
