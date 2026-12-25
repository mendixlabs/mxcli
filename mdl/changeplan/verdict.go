// SPDX-License-Identifier: Apache-2.0

// Package changeplan holds the pure parts of the plan/apply design
// (docs/11-proposals/PROPOSAL_mdl_change_plans.md): the verdict table and the
// plan file schema. Nothing here touches a project.
package changeplan

// Verdict is the outcome of comparing a reviewed document effect with the
// document as it is now.
type Verdict int

const (
	// OK: the document is still as reviewed (current == before); apply it.
	OK Verdict = iota
	// AlreadyApplied: the document already is the reviewed result
	// (current == after). Wins when before == after.
	AlreadyApplied
	// Stale: the document is neither; applying would overwrite a change nobody reviewed.
	Stale
)

func (v Verdict) String() string {
	switch v {
	case OK:
		return "ok"
	case AlreadyApplied:
		return "already applied"
	case Stale:
		return "stale"
	}
	return "unknown"
}

// Decide compares the reviewed before/after hashes with the current one.
// The hashes are opaque: only equality matters.
func Decide(before, after, current string) Verdict {
	if current == after {
		return AlreadyApplied
	}
	if current == before {
		return OK
	}
	return Stale
}
