// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// assertOutsideTestflowRule refuses the Assert activity anywhere but in a
// testflow. Measured on mxbuild 11.18.0: an AssertAction in a microflow is
// CE0009 "This action is not supported in microflows." — check and exec both
// passed it, and the build was the first to say no.
const assertOutsideTestflowRule = "MDL-ASSERT01"

const assertOutsideTestflowMessage = "assert is a testflow activity: Mendix refuses it in a %s (CE0009 \"This action is not supported in microflows.\"). " +
	"Move the check into a `create testflow`, or use `if … then raise error` in a %s"

func isAssertStmt(st ast.MicroflowStatement) bool {
	_, ok := st.(*ast.AssertStmt)
	return ok
}

// assertOutsideTestflowViolations reports an assert in the body of a document
// that is not a testflow (check's half of MDL-ASSERT01; the flow builder
// refuses the same at exec, see addAssertAction).
func assertOutsideTestflowViolations(stmt ast.Statement) []linter.Violation {
	var docType, name string
	var bodies [][]ast.MicroflowStatement
	switch s := stmt.(type) {
	case *ast.CreateMicroflowStmt:
		docType, name, bodies = "microflow", s.Name.String(), [][]ast.MicroflowStatement{s.Body}
	case *ast.CreateRuleStmt:
		docType, name, bodies = "rule", s.Name.String(), [][]ast.MicroflowStatement{s.Body}
	case *ast.AlterFlowStmt:
		docType, name = "microflow", s.Name.String()
		if s.Nanoflow {
			docType = "nanoflow"
		}
		for _, op := range s.Operations {
			if op != nil {
				bodies = append(bodies, op.Body)
			}
		}
	default:
		return nil
	}
	for _, body := range bodies {
		if bodyContains(body, isAssertStmt) {
			v := &microflowValidator{mfName: name, docType: docType}
			v.addViolation(assertOutsideTestflowRule, linter.SeverityError,
				fmt.Sprintf(assertOutsideTestflowMessage, docType, docType), "")
			return v.violations
		}
	}
	return nil
}
