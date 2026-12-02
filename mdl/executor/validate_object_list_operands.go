// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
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
