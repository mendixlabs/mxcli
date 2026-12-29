// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// xpathListVariableRule is the rule ID for "a list variable in an XPath constraint".
const xpathListVariableRule = "MDL-XPATH05"

// checkXPathListVariable flags a LIST variable named whole in a retrieve's
// XPath constraint — `[M.Parent_Child = $Items]` with `$Items` a List
// parameter (ako/mxcli#3115, upstream mendixlabs/mxcli#2168). Mendix XPath
// takes a single object or a primitive there, never a list. Measured on mx
// check 11.17.0: a List parameter (either operand order, against an
// association or an attribute, in a microflow and a nanoflow), a `create list`
// and a `filter` result are each CE0161 "Error(s) in XPath constraint.", while
// an object parameter, a String parameter, `head($Items)` and a loop iterator
// over the list in the same position are clean.
//
// The lists judged are the ones the flow states without the project: a `list
// of` parameter or declare, `create list`, and the list operations whose
// result is a list. A database retrieve's list is MDL-RETRIEVE03's (#2794), so
// it is not reported twice; an association retrieve's and an import's are
// judged with the project by the same walk.
//
// The other XPath slots hold no list variable: a page or snippet parameter is
// an object or a primitive, an access rule takes no variable (MDL-XPATH04) and
// a user task's targeting has only its workflow context object.
func (v *microflowValidator) checkXPathListVariable(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	list := statedListParams(params)
	severity := linter.SeverityError
	if v.skipCEGapRules() {
		// mxbuild does not check an @excluded document, so exec must not refuse it.
		severity = linter.SeverityWarning
	}
	walkListObjectUses(body, func(name string) bool { return list[name] },
		func(s ast.MicroflowStatement, name string, use listObjectUse) {
			if use != listUseXPathOperand {
				return
			}
			retrieved := ""
			if r, ok := s.(*ast.RetrieveStmt); ok && r.Variable != "" {
				retrieved = fmt.Sprintf("retrieve '$%s' ", r.Variable)
			}
			v.addViolation(xpathListVariableRule, severity,
				fmt.Sprintf("%sconstraint compares $%s, which is a list — Mendix XPath takes a single object or a "+
					"primitive value there, never a list, and mxbuild rejects the retrieve with CE0161 "+
					"\"Error(s) in XPath constraint.\".", retrieved, name),
				fmt.Sprintf("Retrieve once per item: `loop $Item in $%s begin retrieve … where [… = $Item]; end loop;`. "+
					"Or pass a single object or a primitive instead of the list (`$First = head($%s);`), or invert "+
					"the retrieve: get the related objects over the association from each item of $%s.", name, name, name))
		}, nil, rebindStatedLists(list))
}

// statedListParams are the flow's `list of` parameters.
func statedListParams(params []ast.MicroflowParam) map[string]bool {
	list := map[string]bool{}
	for _, p := range params {
		if p.Type.Kind == ast.TypeListOf {
			list[p.Name] = true
		}
	}
	return list
}

// rebindStatedLists keeps list up to date as a walk passes each statement: a
// name a statement produces stops being a list unless the statement states it
// is one — a `list of` declare, `create list`, or a list operation whose
// result is a list.
func rebindStatedLists(list map[string]bool) func(ast.MicroflowStatement) {
	return func(s ast.MicroflowStatement) {
		for _, p := range statementProducedVars(s) {
			delete(list, p.name)
		}
		switch st := s.(type) {
		case *ast.DeclareStmt:
			if st.Type.Kind == ast.TypeListOf {
				list[st.Variable] = true
			}
		case *ast.CreateListStmt:
			list[st.Variable] = true
		case *ast.ListOperationStmt:
			if listOperationYieldsList(st.Operation) && st.OutputVariable != "" {
				list[st.OutputVariable] = true
			}
		}
	}
}

// checkReturnListAsObject reports `return $L` with $L a stated list in a flow
// that returns one object, and `return $O` with $O an object parameter in a
// flow that returns a list. Measured on MxBuild 11.18.0: a List parameter
// returned from a microflow that returns Sp.Item (check-gap f282) or from a
// nanoflow that does (f297), and a Sp.Item parameter returned from a
// microflow that returns List of Sp.Item (f296), are each CE0117 "Error(s) in
// expression."; a list returned as a list builds in either.
func (v *microflowValidator) checkReturnListAsObject(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	if v.returnType == nil || v.skipCEGapRules() {
		return
	}
	if v.returnType.Type.Kind == ast.TypeListOf {
		v.checkReturnObjectAsList(params, body)
		return
	}
	if v.returnType.Type.Kind != ast.TypeEntity {
		return
	}
	list := statedListParams(params)
	walkListObjectUses(body, func(string) bool { return false },
		func(ast.MicroflowStatement, string, listObjectUse) {},
		func(s ast.MicroflowStatement) {
			r, ok := s.(*ast.ReturnStmt)
			if !ok || r.Value == nil {
				return
			}
			ve, ok := r.Value.(*ast.VariableExpr)
			if !ok || !list[strings.TrimPrefix(ve.Name, "$")] {
				return
			}
			name := strings.TrimPrefix(ve.Name, "$")
			v.addViolation("MDL004", linter.SeverityError,
				fmt.Sprintf("return $%s: $%s is a list, and this %s returns one object (%s) — mxbuild rejects this "+
					"with CE0117 \"Error(s) in expression.\"", name, name, v.docType, returnTypeString(v.returnType)),
				fmt.Sprintf("Return one object (`$First = head $%s; return $First;`), or declare the return type "+
					"`List of %s`.", name, returnTypeString(v.returnType)))
		}, rebindStatedLists(list))
}

// checkReturnObjectAsList is checkReturnListAsObject's other direction
// (check-gap f296): an object parameter returned from a flow that returns a
// list. Only a parameter is judged — a name no statement rebinds.
func (v *microflowValidator) checkReturnObjectAsList(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	objects := map[string]bool{}
	for _, p := range params {
		if p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil {
			objects[p.Name] = true
		}
	}
	if len(objects) == 0 {
		return
	}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		for _, p := range statementProducedVars(s) {
			delete(objects, p.name)
		}
		r, ok := s.(*ast.ReturnStmt)
		if !ok || r.Value == nil {
			return
		}
		ve, ok := r.Value.(*ast.VariableExpr)
		if !ok || !objects[strings.TrimPrefix(ve.Name, "$")] {
			return
		}
		name := strings.TrimPrefix(ve.Name, "$")
		v.addViolation("MDL004", linter.SeverityError,
			fmt.Sprintf("return $%s: $%s is one object, and this %s returns a list (%s) — mxbuild rejects this "+
				"with CE0117 \"Error(s) in expression.\"", name, name, v.docType, returnTypeString(v.returnType)),
			fmt.Sprintf("Return a list (`$L = create list of …; add $%s to $L; return $L;`), or declare the "+
				"return type as the object's entity.", name))
	})
}

// listOperationYieldsList reports whether a list operation's result is a list
// (head and find yield an object, contains and equals a Boolean).
func listOperationYieldsList(op ast.ListOperationType) bool {
	switch op {
	case ast.ListOpTail, ast.ListOpFilter, ast.ListOpSort, ast.ListOpUnion,
		ast.ListOpIntersect, ast.ListOpSubtract, ast.ListOpRange:
		return true
	}
	return false
}
