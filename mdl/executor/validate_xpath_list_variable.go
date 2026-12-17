// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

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
	list := map[string]bool{}
	for _, p := range params {
		if p.Type.Kind == ast.TypeListOf {
			list[p.Name] = true
		}
	}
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
		}, nil,
		func(s ast.MicroflowStatement) {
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
