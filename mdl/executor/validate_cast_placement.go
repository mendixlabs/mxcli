// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// castPlacementRule is the rule ID for "a cast that does not directly follow a
// split type".
const castPlacementRule = "MDL146"

// checkCastPlacement reports a `cast` that is not the first statement of a
// `split type` branch. Measured on MxBuild 11.18.0 (check-gap f266), one flow
// per case:
//
//	cast outside any split type                 CE0030 "A cast action must directly follow an object type decision."
//	cast as the second statement of a branch    CE0030
//	cast inside an `if` within a branch         CE0030
//	cast as the first statement of a branch     clean
func (v *microflowValidator) checkCastPlacement(body []ast.MicroflowStatement) {
	allowed := map[*ast.CastObjectStmt]bool{}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		if split, ok := s.(*ast.InheritanceSplitStmt); ok {
			for _, c := range split.Cases {
				if len(c.Body) > 0 {
					if cast, ok := c.Body[0].(*ast.CastObjectStmt); ok {
						allowed[cast] = true
					}
				}
			}
		}
	})
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		cast, ok := s.(*ast.CastObjectStmt)
		if !ok || allowed[cast] {
			return
		}
		v.addViolation(castPlacementRule, linter.SeverityError,
			fmt.Sprintf("`cast $%s` is not the first statement of a `split type` branch — mxbuild rejects this "+
				"with CE0030 \"A cast action must directly follow an object type decision.\"", cast.OutputVariable),
			"Make the cast the first statement of the branch: split type $X when Module.Specialization then "+
				"cast $Y; … end split;")
	})
}
