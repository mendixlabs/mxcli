// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ExclusiveSplitCaptionRule flags exclusive splits without meaningful captions.
type ExclusiveSplitCaptionRule struct{}

func NewExclusiveSplitCaptionRule() *ExclusiveSplitCaptionRule {
	return &ExclusiveSplitCaptionRule{}
}

func (r *ExclusiveSplitCaptionRule) ID() string                       { return "CONV012" }
func (r *ExclusiveSplitCaptionRule) Name() string                     { return "ExclusiveSplitCaption" }
func (r *ExclusiveSplitCaptionRule) Category() string                 { return "quality" }
func (r *ExclusiveSplitCaptionRule) DefaultSeverity() linter.Severity { return linter.SeverityInfo }

func (r *ExclusiveSplitCaptionRule) Description() string {
	return "Exclusive splits should have a meaningful caption describing the decision: not empty, and not a compound or long condition repeated as the caption"
}

func (r *ExclusiveSplitCaptionRule) Check(ctx *linter.LintContext) []linter.Violation {
	reader := ctx.Reader()
	if reader == nil {
		return nil
	}

	var violations []linter.Violation

	for mf := range ctx.Microflows() {
		if ctx.IsExcluded(mf.ModuleName) {
			continue
		}

		fullMF, err := ctx.FullMicroflow(model.ID(mf.ID))
		if err != nil || fullMF == nil || fullMF.ObjectCollection == nil {
			continue
		}

		findEmptySplitCaptions(fullMF.ObjectCollection.Objects, mf, r, &violations)
	}

	return violations
}

func findEmptySplitCaptions(objects []microflows.MicroflowObject, mf linter.Microflow, r *ExclusiveSplitCaptionRule, violations *[]linter.Violation) {
	for _, obj := range objects {
		switch act := obj.(type) {
		case *microflows.ExclusiveSplit:
			caption := strings.TrimSpace(act.Caption)
			// A caption that IS a compound or long condition (ako/mxcli#2685):
			// what mxcli writes for an `if` with no @caption, and what Studio
			// Pro then draws, wrapped mid-token, inside the diamond.
			if cond, ok := act.SplitCondition.(*microflows.ExpressionSplitCondition); ok && caption != "" &&
				linter.SameCaptionText(caption, cond.Expression) && linter.ConditionTooVerboseForCaption(cond.Expression) {
				*violations = append(*violations, linter.Violation{
					RuleID:   r.ID(),
					Severity: r.DefaultSeverity(),
					Message: fmt.Sprintf("Exclusive split in '%s.%s' is captioned with its whole condition (%s). "+
						"Studio Pro draws the caption inside the diamond, where a long condition wraps mid-token.",
						mf.ModuleName, mf.Name, caption),
					Location: linter.Location{
						Module:       mf.ModuleName,
						DocumentType: mf.DocumentNoun(),
						DocumentName: mf.Name,
						DocumentID:   mf.ID,
					},
					Suggestion: "Caption the decision with a short phrase, e.g. 'Order valid?' (in MDL: `@caption 'Order valid?'` before the if).",
				})
				continue
			}
			if caption == "" {
				*violations = append(*violations, linter.Violation{
					RuleID:   r.ID(),
					Severity: r.DefaultSeverity(),
					Message: fmt.Sprintf("Exclusive split in '%s.%s' has no caption. "+
						"Add a question or description to clarify the decision.",
						mf.ModuleName, mf.Name),
					Location: linter.Location{
						Module:       mf.ModuleName,
						DocumentType: mf.DocumentNoun(),
						DocumentName: mf.Name,
						DocumentID:   mf.ID,
					},
					Suggestion: "Set a caption that describes the decision, e.g., 'Is the order valid?'",
				})
			}
		case *microflows.LoopedActivity:
			if act.ObjectCollection != nil {
				findEmptySplitCaptions(act.ObjectCollection.Objects, mf, r, violations)
			}
		}
	}
}
