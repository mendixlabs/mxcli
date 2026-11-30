// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// decisionCaptionRule (info): an `if` with no `@caption` is captioned with its
// whole condition, which Studio Pro draws inside the decision's diamond. A
// compound or long condition wraps there mid-token and repeats the decision's
// Expression field (ako/mxcli#2685); a short phrase — `@caption 'Has stints?'`
// — is what a Mendix developer writes. Info, not a warning: the model is valid
// and builds, it only reads badly. `@caption ”` is a deliberate choice and is
// not reported. The CONV012 lint rule reports the same in a stored model.
const decisionCaptionRule = "MDL-CAPTION01"

func (v *microflowValidator) checkDecisionCaption(s ast.MicroflowStatement) {
	ifs, ok := s.(*ast.IfStmt)
	if !ok || ifs.Condition == nil {
		return
	}
	if ifs.Annotations != nil && ifs.Annotations.CaptionSet {
		return
	}
	cond := expressionToString(ifs.Condition)
	if !linter.ConditionTooVerboseForCaption(cond) {
		return
	}
	v.addViolation(decisionCaptionRule, linter.SeverityInfo,
		fmt.Sprintf("decision `if %s` has no @caption, so Studio Pro shows the whole condition inside the diamond", cond),
		"Put a short phrase before the if, e.g. `@caption 'Order valid?'` — a question or condition in plain words, "+
			"not the expression, which the decision already shows in its Expression field.")
}
