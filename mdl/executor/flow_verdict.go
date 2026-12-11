// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"errors"
	"fmt"
	"strings"

	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
)

// # One verdict for a `create or modify` of a stored flow
//
// exec, diff and check each answer "what happens to this statement?" for a
// `create or modify microflow|nanoflow` of a flow that is stored, and they must
// give the same answer (ako/mxcli#839, ako/mxcli#876). diff once said
// "unchanged" for a statement exec refused; check said nothing at all for
// statements exec refused under mdl 1, so a corpus migrated with
// `fmt --upgrade --header` checked clean and then stopped executing.
//
// decideFlowModify is that answer, computed once; exec acts on it
// (modifyFlowInPlace), diff reports it (spliceVerdict) and check reports it
// (checkFlowModify, cmd_check_flow_verdict.go). The wording of a refusal and
// of the mdl 0 rebuild warning is shared too, so check quotes exec.

// flowVerdict is what exec does with a `create or modify` of a flow.
// Exactly one of the cases holds:
//
//   - plan != nil: the change is spliced into the stored flow (an empty patch
//     writes nothing);
//   - why != nil: the splice cannot make it, and exec refuses the statement
//     under mdl 1 or rebuilds the whole flow under mdl 0 (refused says which)
//     — or under mdl 1 too, when the stored flow is still mxcli's own layout
//     (rebuild);
//   - err != nil: the statement fails on its own account, under every
//     version;
//   - none of them: there is no such flow (or module) yet, so it is a create.
type flowVerdict struct {
	plan *flowPlan
	why  *notSpliceable
	err  error
	// refused is why != nil under a language version that refuses the
	// rebuild (flowRebuildRefused), for a flow a rebuild would lose
	// something of.
	refused bool
	// rebuild is why != nil under that version for a flow the rebuild loses
	// nothing a person drew of (storedLayoutIsMxclis): exec rebuilds it and
	// says so, rather than refusing.
	rebuild bool
}

// decideFlowModify works out the verdict for d in the script's language
// (ctx.LanguageVersion), writing nothing.
func decideFlowModify(ctx *ExecContext, d *flowDecl) flowVerdict {
	p, err := planFlowModify(ctx, d)
	var why *notSpliceable
	switch {
	case errors.As(err, &why):
		v := flowVerdict{why: why, refused: flowRebuildRefused.Applies(ctx.LanguageVersion)}
		if v.refused && !why.scriptFault && rebuildLosesNothingDrawn(ctx, d) {
			v.refused, v.rebuild = false, true
		}
		return v
	case err != nil:
		return flowVerdict{err: err}
	}
	return flowVerdict{plan: p}
}

// flowRefusal is exec's refusal of a change the splice cannot make (mdl 1),
// for a flow a rebuild would lose something of: one not laid out as mxcli
// draws it (rebuildLosesNothingDrawn).
//
// The advice names only routes that make the change without Studio Pro. A
// change inside a loop body has one, `replace body of` the loop; for the rest
// the splice is what `alter` runs too, so `alter` would refuse the same change
// (a restructured return, no free room for a fragment) and is not named
// (RoosterV2 FINDINGS.md S8, S11). Nor is drop + create: within one run it
// keeps the grants and nothing else a rebuild keeps (documentation, the
// unit's ID), and in a later run not even those. What is left is the rebuild
// itself, as a choice the author makes knowing what it resets.
func flowRefusal(d *flowDecl, why error) error {
	var ns *notSpliceable
	if errors.As(why, &ns) && ns.scriptFault {
		return mdlerrors.NewValidation(fmt.Sprintf("%s %s %s: this change cannot be spliced into the stored flow: %v. Nothing was written.", d.verb(), d.kind(), d.name, why))
	}
	route := "`alter` runs the same splice, so it cannot make this change either. " + explicitRebuildAdvice(d)
	if errors.As(why, &ns) && ns.loopHandle != "" {
		// alter splices inside a loop body only what create or modify does,
		// so "change activities with alter" would only lead to alter's own
		// refusal: name the one alter that makes the change, `replace body
		// of` the loop (ako/mxcli#1693).
		route = strings.TrimSuffix(replaceBodyAdvice(d.kind(), d.name.String(), ns.loopHandle), ".") +
			". Or: " + explicitRebuildAdvice(d)
	}
	return mdlerrors.NewValidation(fmt.Sprintf(
		"%s %s %s: this change cannot be spliced into the stored flow: %v. "+
			"Nothing was written: the stored flow is not laid out the way mxcli draws it, so rebuilding it "+
			"would reset what was drawn by hand (positions, curves, merges). %s",
		d.verb(), d.kind(), d.name, why, route))
}

// explicitRebuildAdvice names the whole-flow rebuild as the author's own
// choice, with what it resets and what it keeps, and the case where nothing
// was drawn by hand at all.
func explicitRebuildAdvice(d *flowDecl) string {
	return fmt.Sprintf("If nobody arranged this %[1]s by hand (it was drawn by an earlier mxcli release), "+
		"`mxcli layout flows %[2]s` first lays it out as mxcli draws it now, and this statement then rebuilds it. "+
		"Otherwise, to rebuild it anyway, run this statement from a script without the `mdl 1;` header (mdl 0): "+
		"the whole %[1]s is rebuilt from the statement — positions, curves and merges are reset to mxcli's layout and "+
		"its activities get new element IDs; its ID, folder, module-role grants and documentation are kept",
		d.kind(), d.name)
}

// rebuildLosesNothingDrawn reports whether rebuilding the stored flow d
// names, from the statement, loses nothing a person drew: the flow is
// exactly what mxcli's layout pass draws for it — laying it out (dry run)
// moves no object and re-anchors or re-curves no flow — and it holds no
// activity MDL cannot express, which a rebuild would drop.
//
// The rebuild is refused under mdl 1 (ADR-0012, #721 class A) because on a
// flow Studio Pro drew it reset curves, dropped merges and moved hand
// placement. A flow still in mxcli's own layout has none of those: every
// position, anchor and curve in it is the layout's, which the rebuild draws
// again, and the rest of what it carries (unit ID, folder, grants,
// documentation, unstated properties through canon's CarryUnexpressed) it
// carries for any flow. Refusing it only sent the author to drop + create,
// which keeps less (RoosterV2 FINDINGS.md: all five refused flows were
// mxcli's own).
//
// The test is the layout pass's own pairing, so it is as strict as `mxcli
// layout flows --dry-run`, with the one spelling difference of the end
// allowed for: a flow an earlier release laid out differently counts as
// drawn, the safe side, since nothing tells the two apart.
func rebuildLosesNothingDrawn(ctx *ExecContext, d *flowDecl) bool {
	// A statement that places nodes itself is drawing by hand: the splice
	// pins what it states (mendixlabs/mxcli#1598), and a rebuild would draw
	// the new nodes by the layout pass among them, over a stated one.
	if len(statedPoints(d)) > 0 {
		return false
	}
	if types := storedFlowUnsupportedActions(ctx, d.kind(), d.name.String()); len(types) > 0 {
		return false
	}
	// Either spelling of the end mxcli writes: describe prints the end of a
	// body that falls through as an explicit return, which the builder draws
	// elsewhere, so a flow written without one reads as moved otherwise.
	for _, implicitEnd := range []bool{false, true} {
		res, err := layoutFlowSpelled(ctx, d.kind(), d.name, true, implicitEnd)
		if err == nil && res.Refused == "" && res.Moved == 0 && res.Flows == 0 {
			return true
		}
	}
	return false
}

// replaceBodyAdvice is what `create or modify` and `alter` both say about a
// change inside a loop body the splice cannot make (ako/mxcli#1693): the
// splice inserts, drops and replaces plain activities in a body, and anything
// else there — a decision, a nested loop, a return — changes the body's shape.
// What makes such a change is `replace body of` the loop: the loop itself
// keeps its element ID, position, iterator and list, and the rest of the flow
// is untouched; only what is inside the loop is rebuilt, which the statement
// states. Each mode used to send the reader to the other, and then to
// `replace loop`, which rebuilt the loop as well (option (b) of the issue,
// rejected: it drops the loop's identity and layout).
// loopHandle is the stored loop's handle as `describe … with handles` prints
// it (`loop $It in $Items`, `while $N < 10`).
func replaceBodyAdvice(kind, name, loopHandle string) string {
	return fmt.Sprintf("Replace the loop's body instead, stating it as it should be "+
		"(the loop keeps its element ID, position, iterator and list, and the rest of the flow is untouched; "+
		"only what is inside the loop is rebuilt): "+
		"`alter %s %s { replace body of %s with begin … end; };`",
		kind, name, loopHandle)
}

// flowRebuiltNote is what exec reports for a rebuild under mdl 1 of a flow
// that loses nothing drawn (rebuildLosesNothingDrawn), after "Replaced
// microflow: M.N".
func flowRebuiltNote(why error) string {
	return fmt.Sprintf("rebuilt: %v", why)
}

// flowRebuildWarning is exec's MDL-V1-REBUILD warning for the whole-flow
// rebuild it runs instead under mdl 0, without the "Warning [code]: " prefix.
func flowRebuildWarning(ctx *ExecContext, d *flowDecl, why error) string {
	return fmt.Sprintf("%s %s is rebuilt as a whole: %v. %s",
		d.kind(), d.name, why, flowRebuildRefused.Warning(ctx.LanguageVersion))
}
