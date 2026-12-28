// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

const (
	// objectAsListRule is the rule ID for "an object where a list is needed".
	objectAsListRule = "MDL117"
	// primitiveObjectActionRule is the rule ID for "a primitive variable given to
	// delete, commit or rollback".
	primitiveObjectActionRule = "MDL118"
)

// checkObjectUsedAsList reports an object variable given to a statement that needs a
// list. Two gaps the check-gap parity sweep found (f28), measured on MxBuild 11.16.1,
// one flow per case, check and exec accepting every one:
//
//	head / tail / find of an object       CE0097 "The selected 'I' variable must be of type List."
//	count / sum of an object              CE0013 "Input variable 'I' must be of type 'List'."
//	loop over an object                   CE0100 "'I' is of type Sp.Item, but should be of type List."
//
// The objects known here are the flow's entity-typed parameters and the objects it
// creates. A `retrieve … first` object is MDL-RETRIEVE01's, and a name bound again
// by a later statement is forgotten at that statement.
func (v *microflowValidator) checkObjectUsedAsList(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	objects := map[string]bool{}
	for _, p := range params {
		if p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil {
			objects[p.Name] = true
		}
	}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		var name, use, code, message string
		switch st := s.(type) {
		case *ast.ListOperationStmt:
			name, use, code = st.InputVariable, st.Operation.String(), "CE0097"
			message = fmt.Sprintf("\"The selected '%s' variable must be of type List.\"", name)
		case *ast.AggregateListStmt:
			name, use, code = st.InputVariable, st.Operation.String(), "CE0013"
			message = fmt.Sprintf("\"Input variable '%s' must be of type 'List'.\"", name)
		case *ast.LoopStmt:
			name, use, code = st.ListVariable, "a loop", "CE0100"
			message = fmt.Sprintf("\"'%s' is of type …, but should be of type List.\"", name)
		}
		if name != "" && objects[name] {
			v.addViolation(objectAsListRule, linter.SeverityError,
				fmt.Sprintf("$%s is a single object, but %s needs a list — mxbuild rejects this with %s %s",
					name, use, code, message),
				fmt.Sprintf("Pass a list. To work on $%s itself, use it directly; to get a list of its kind, "+
					"retrieve one.", name))
		}
		for _, p := range statementProducedVars(s) {
			delete(objects, p.name)
		}
		if c, ok := s.(*ast.CreateObjectStmt); ok && c.Variable != "" {
			objects[c.Variable] = true
		}
	})
}

// checkPrimitiveObjectAction reports delete, commit or rollback of a variable of a
// primitive type (f29). Measured on MxBuild 11.16.1, one flow per case:
//
//	delete / commit of a String or Integer   CE0041 "Variable 'S' is of type String, but should be of type Object or List."
//	rollback of a String                     CE0856 "Variable 'S' is of type String, but should be of type Object."
//	the same on an object or a list           clean
//
// Only a parameter or declared variable of a known primitive kind is judged.
func (v *microflowValidator) checkPrimitiveObjectAction(body []ast.MicroflowStatement) {
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		var name, action, code, wants string
		switch st := s.(type) {
		case *ast.DeleteObjectStmt:
			name, action, code, wants = st.Variable, "delete", "CE0041", "Object or List"
		case *ast.MfCommitStmt:
			name, action, code, wants = st.Variable, "commit", "CE0041", "Object or List"
		case *ast.RollbackStmt:
			name, action, code, wants = st.Variable, "rollback", "CE0856", "Object"
		case *ast.SynchronizeStmt:
			// check-gap f157, measured on 11.16.1: `synchronize $X` with $X an
			// Integer is CE6789 "Variable should be an object or a list."; an
			// object or a list builds.
			for _, n := range st.Variables {
				n = strings.TrimPrefix(n, "$")
				if kind, known := v.varKinds[n]; known && isPrimitiveOperandKind(kind) {
					v.addViolation(primitiveObjectActionRule, linter.SeverityError,
						fmt.Sprintf("`synchronize $%s`: $%s is %s, and synchronize takes an object or a list — mxbuild "+
							"rejects this with CE6789 \"Variable should be an object or a list.\"", n, n, withAn(kindName(kind))),
						"Synchronize the object or list the value belongs to.")
				}
			}
			return
		case *ast.LoopStmt:
			// check-gap f256, measured on MxBuild 11.18.0: a loop over an
			// Integer, a Decimal or a String parameter is CE0100 "'N' is of type
			// Integer/Long, but should be of type List."; over a list it builds.
			n := strings.TrimPrefix(st.ListVariable, "$")
			if kind, known := v.varKinds[n]; known && isPrimitiveOperandKind(kind) {
				v.addViolation(primitiveObjectActionRule, linter.SeverityError,
					fmt.Sprintf("`loop $%s in $%s`: $%s is %s, and a loop goes over a list — mxbuild rejects this "+
						"with CE0100 \"'%s' is of type …, but should be of type List.\"",
						st.LoopVariable, n, n, withAn(kindName(kind)), n),
					"Loop over a list; to repeat a number of times, use a `while` with a counter.")
			}
			return
		case *ast.AggregateListStmt:
			// check-gap f269, measured on MxBuild 11.18.0: `count` of a String
			// or an Integer parameter is CE0013 "Input variable 'S' must be of
			// type 'List'."; of a list it builds.
			n := strings.TrimPrefix(st.InputVariable, "$")
			if kind, known := v.varKinds[n]; known && isPrimitiveOperandKind(kind) {
				v.addViolation(primitiveObjectActionRule, linter.SeverityError,
					fmt.Sprintf("`%s $%s`: $%s is %s, and %s takes a list — mxbuild rejects this with CE0013 "+
						"\"Input variable '%s' must be of type 'List'.\"", strings.ToLower(st.Operation.String()), n, n,
						withAn(kindName(kind)), strings.ToLower(st.Operation.String()), n),
					"Aggregate a list; a single value needs no aggregate.")
			}
			return
		case *ast.ListOperationStmt:
			// check-gap f273, measured on MxBuild 11.18.0: `head` of a String
			// parameter is CE0097 "The selected 'S' variable must be of type
			// List."; of a list it builds.
			n := strings.TrimPrefix(st.InputVariable, "$")
			if (st.Operation == ast.ListOpFind || st.Operation == ast.ListOpContains) && v.varKinds[n] == exprcheck.KindString {
				// find / contains of a String is the string function, which the
				// flow builder writes in place of the list operation under mdl 0
				// (ledger #53/#63) — not a list operation given a String.
				return
			}
			if kind, known := v.varKinds[n]; known && isPrimitiveOperandKind(kind) {
				op := strings.ToLower(st.Operation.String())
				v.addViolation(primitiveObjectActionRule, linter.SeverityError,
					fmt.Sprintf("`%s $%s`: $%s is %s, and %s takes a list — mxbuild rejects this with CE0097 "+
						"\"The selected '%s' variable must be of type List.\"", op, n, n, withAn(kindName(kind)), op, n),
					"Give the list operation a list.")
			}
			return
		case *ast.InheritanceSplitStmt:
			// check-gap f267, measured on MxBuild 11.18.0: `split type` on a
			// String or an Integer parameter is CE0088 "'S' must be of type
			// Object."; on an object it builds.
			n := strings.TrimPrefix(st.Variable, "$")
			if kind, known := v.varKinds[n]; known && isPrimitiveOperandKind(kind) {
				v.addViolation(primitiveObjectActionRule, linter.SeverityError,
					fmt.Sprintf("`split type $%s`: $%s is %s, and a split type decides on an object's "+
						"specialization — mxbuild rejects this with CE0088 \"'%s' must be of type Object.\"",
						n, n, withAn(kindName(kind)), n),
					"Split on an object; to branch on a value, use `if` or `case`.")
			}
			return
		case *ast.ValidationFeedbackStmt:
			// No CE number: exec would write the member unqualified and MxBuild
			// cannot load the project (check-gap f142), so it is said in exec's words.
			if st.AttributePath == nil {
				return
			}
			fb := strings.TrimPrefix(st.AttributePath.Variable, "$")
			if kind, known := v.varKinds[fb]; known && isPrimitiveOperandKind(kind) {
				v.addViolation(primitiveObjectActionRule, linter.SeverityError,
					feedbackOnPrimitiveRefusal(fb, kindName(kind)),
					"Give the feedback the object whose member is wrong.")
			}
			return
		default:
			return
		}
		kind, known := v.varKinds[name]
		if name == "" || !known || !isPrimitiveOperandKind(kind) {
			return
		}
		v.addViolation(primitiveObjectActionRule, linter.SeverityError,
			fmt.Sprintf("`%s $%s`: $%s is a %s, and %s takes an object — mxbuild rejects this with %s "+
				"\"Variable '%s' is of type %s, but should be of type %s.\"",
				action, name, name, kindName(kind), action, code, name, kindName(kind), wants),
			fmt.Sprintf("Give %s the object (or list) the value belongs to.", action))
	})
}

// rollbackOfListRule is the rule ID for "a list given to rollback".
const rollbackOfListRule = "MDL132"

// checkRollbackOfList reports `rollback $List` (ako/mxcli#3058). The Rollback
// object activity takes one object, where commit and delete take a list too;
// measured on MxBuild 11.12.8, a retrieved list is CE0856 "Variable 'Notes' is of
// type List of MyFirstModule.Note, but should be of type Object." The flow
// builder refuses it as exec runs; this is the same verdict for check, which
// does not build new flows.
//
// The lists known here are the flow's list parameters, `create list` and a
// database retrieve without `first`. An association retrieve is left out — it
// is a list or one object depending on the association — and a name bound again
// by a later statement is forgotten at that statement.
func (v *microflowValidator) checkRollbackOfList(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	lists := map[string]bool{}
	for _, p := range params {
		if p.Type.Kind == ast.TypeListOf {
			lists[p.Name] = true
		}
	}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		if r, ok := s.(*ast.RollbackStmt); ok {
			name := strings.TrimPrefix(r.Variable, "$")
			if lists[name] {
				v.addViolation(rollbackOfListRule, linter.SeverityError,
					fmt.Sprintf("`rollback $%s`: $%s is a list, and rollback takes one object — mxbuild "+
						"rejects this with CE0856 \"Variable '%s' is of type List of …, but should be of type Object.\"",
						name, name, name),
					fmt.Sprintf("Roll back each object in a loop: loop $Item in $%s begin rollback $Item; end loop;", name))
			}
		}
		for _, p := range statementProducedVars(s) {
			delete(lists, p.name)
		}
		switch st := s.(type) {
		case *ast.CreateListStmt:
			lists[st.Variable] = true
		case *ast.RetrieveStmt:
			if st.StartVariable == "" && !st.First {
				lists[st.Variable] = true
			}
		}
	})
}
