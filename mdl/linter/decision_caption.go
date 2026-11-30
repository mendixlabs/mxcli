// SPDX-License-Identifier: Apache-2.0

package linter

import (
	"regexp"
	"strings"
)

// A decision's caption is the text Studio Pro draws inside the diamond. With no
// `@caption`, mxcli captions an `if` with its whole condition, and a compound or
// long condition then wraps mid-token in a box sized for a few words
// (ako/mxcli#2685) — while repeating what the decision's Expression field
// already shows. MaxConditionCaptionLength is the longest condition still read
// as a caption: `$Order/Status = Shop.Status.Open` (34) fits; a `length(…)` test
// with a null guard does not.
const MaxConditionCaptionLength = 40

var (
	captionStringLiteral = regexp.MustCompile(`'(?:[^']|'')*'`)
	captionConnective    = regexp.MustCompile(`(?i)\b(and|or)\b`)
	captionSpace         = regexp.MustCompile(`\s+`)
)

// ConditionTooVerboseForCaption reports whether a decision whose caption is its
// condition expression should be given a short phrase instead: the condition
// joins tests with `and` / `or` (outside string literals), or is longer than
// MaxConditionCaptionLength once its whitespace is collapsed. Shared by `check`
// (MDL-CAPTION01) and the CONV012 lint rule so the two judge alike.
func ConditionTooVerboseForCaption(expr string) bool {
	e := strings.TrimSpace(captionSpace.ReplaceAllString(expr, " "))
	if e == "" {
		return false
	}
	if captionConnective.MatchString(captionStringLiteral.ReplaceAllString(e, "''")) {
		return true
	}
	return len(e) > MaxConditionCaptionLength
}

// SameCaptionText reports whether a caption is the expression itself, ignoring
// differences in whitespace — how a decision captioned with its condition is
// recognised in a stored model.
func SameCaptionText(caption, expr string) bool {
	norm := func(s string) string { return strings.TrimSpace(captionSpace.ReplaceAllString(s, " ")) }
	return norm(caption) == norm(expr)
}
