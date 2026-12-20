---
title: Property Sets That Move With Each Mendix Version
category: bug-pattern
last-synced: 77a70433
covers:
  - modelsdk
  - modelsdk/canon
sources:
  - .claude/skills/fix-issue/findings/mdl-backend/2026-11-26-pages-1117-property-set.json
  - .claude/skills/fix-issue/findings/mdl-backend/2026-12-18-mendix-1118-property-sets-widget-labels.json
  - .claude/skills/fix-issue/findings/modelsdk/2026-11-26-workflow-boundary-event-containers-1117.json
  - .claude/skills/fix-issue/findings/modelsdk/2026-10-10-mxcli-written-documents-unmergeable-missing-property-names.json
  - .claude/skills/fix-issue/findings/modelsdk/2026-10-10-keys-written-to-versions-that-do-not-declare-them.json
  - .claude/skills/fix-issue/findings/modelsdk/2026-10-29-property-floor-was-lowest-measured-version.json
  - .claude/skills/fix-issue/findings/modelsdk/2026-11-14-mx-convert-adds-attribute-offset-memberaccesses.json
  - .claude/skills/fix-issue/findings/modelsdk/2026-10-11-removed-key-closeformaction-numberofpages-unmergeable.json
  - .claude/skills/fix-issue/findings/modelsdk/2026-10-30-mixed-names-writer-branch-vs-older-stored-elements.json
  - modelsdk/canon/propertyset.go
  - internal/propertysets/propertysets.go
  - internal/propertysets/cmd/propdefaults/
  - mdl/backend/modelsdk/widget_label_carry.go
  - .github/workflows/nightly.yml
---

> **Do not duplicate**: the completion mechanism is `modelsdk/canon/propertyset.go`
> and the merge rules for the table are `internal/propertysets/`. CLAUDE.md
> carries the one-line rule (write Studio Pro's exact property set). The
> per-version recipes, commands and measured values are in the findings. The
> carry of stored state on a rebuild is [[rewrite-drops-unauthored-state]], and
> the version coverage gap is [[the-platform-ci-does-not-run]]. This page frames
> why the gap reopens on every release, and how to tell its shapes apart.

## What this is

Mendix's merge engine compares an element's property **names** between two
revisions before it compares any value. It throws when the names differ. So a
document that passes `mx check`, builds and runs can still be unmergeable, or can
churn on every re-run once `mx convert` has added the keys mxcli left out.
mxcli closes the gap at one choke point: a measured table of which keys Studio Pro
writes, with their values, bounded by the versions they were measured on.

The table only covers versions someone has measured. Every new Mendix minor
adds keys, and no writer knows about them until the version is measured. Each
release so far has reopened the same gap: 11.17 added popup-close keys on pages
and `SystemTextOverrides` on widgets, and 11.18 added widget label layout, test
folders and module import state. Each time, `mx check` stayed at 0 errors, and
the symptom was a "Replaced page" on an unchanged re-run.

## How it fits

**It is a release chore, not a bug that gets fixed once.** The fix is always the
same routine, and starting it is the step that gets missed:

1. Add the version to the nightly matrix.
2. Run the doctype gate on it while recording the gaps.
3. Fold the recording into the table.

Running the gate before anything else is cheap, and it has found more than the
report did both times. Keep all the tool output, including the `seen` bumps on
rows that did not otherwise change. The next fold reads `seen` to decide where a
row's `until` bound goes, so a stale `seen` ends a fill too early.

**A default fill is right for a new element and wrong for state a person set.**
The table writes Mendix's default for a key that is absent. For a key MDL can
state, that is harmless, because the statement supplies the value. For a key MDL
*cannot* state, a rebuild would reset whatever the author chose in Studio Pro to
the default. So such a key needs a carry on the update path as well as a row.
The carry's shape follows where the key lives. A page-level key can be carried
page to page (11.17's popup close). A per-widget key has to pair each rebuilt
widget with its stored one, by name and widget type, and skip names stored twice
(11.18's label layout). Prove a carry with a stored non-default value, and with
the carry stubbed out as the control. A default value proves nothing.

**A restructured shape is not a row.** When a version moves a property into a new
container (11.17's boundary events into boundary event containers), filling the
new key next to the old one misdescribes the document. That needs a raise to the
new shape before reconciliation and a lowering for every reader. Record those
rows deliberately *not* at all, and change the writer instead. `mx convert` from
the previous version gives the exact target shape without a Studio Pro example.

**Measure the version's lowest patch, not the one CI runs.** A row's `since` is
read as the version that introduced the key. A floor taken from 10.24.24 left
10.24.0–10.24.23 with none of those keys, and `fix property-sets` was blind to it
because it judges completeness by the same table. The same goes for `until`: a
key gets an upper bound only once a newer measured version shows the type
without it. Removals are measured rows too. The generated metamodel's "deleted
in" versions are wrong for keys Studio Pro still writes.

**Three oracles, each blind to something.**
- *The doctype gate* sees only the shapes the scripts write.
- *`mx convert` between versions* rewrites every unit of a real project. After
  ignoring key order, the keys it adds are exactly the gaps, with Mendix's own
  values and BSON types. It finds shapes no script writes.
- *Strip-and-convert* measures keys today's writers already emit, by deleting
  them from a Studio Pro app and letting `mx convert` write them back.

A completed row also hides a writer bug from every storage-level test at or above
its floor. Only a test on the encoded document, with no storage in between, still
sees the writer.

**Tell a writer gap from stored state before reading code.** Run every write
path on a fresh app, then dry-run the repair. What reproduces is a writer. A
writer that only writes a key behind `if x != ""` is invisible to a gate whose
script always states the clause. What does not reproduce is an element an older
build stored and a later write passed through as stored bytes. Only a table row
reaches that case.

**The detector is upgrade churn.** "Replaced page" with nothing changed right
after an `mx convert` is this class, or a sibling one where `mx convert` corrects a
value mxcli stored in a non-canonical spelling. Either way, convert is the
oracle, and the fix is to write what convert writes.

## See also

- [[rewrite-drops-unauthored-state]] — the carry side: what a rebuild must keep
- [[the-platform-ci-does-not-run]] — versions and patches no automated run covers
- [[duplicate-resolver-drift]] — the table and a writer each answering "what is
  the property set?"
- [[unloadable-model-writes]] — the opposite direction: a key or `$Type` too
  *new* for the project
- `.claude/skills/fix-issue/findings/mdl-backend/2026-12-18-mendix-1118-property-sets-widget-labels.json`
  — the most recent run of the routine, with commands
