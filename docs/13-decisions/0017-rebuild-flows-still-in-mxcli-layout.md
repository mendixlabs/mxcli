# ADR-0017: A flow still in mxcli's own layout is rebuilt where the splice cannot place a change

- **Status**: Proposed
- **Date**: 2026-12-10
- **Supersedes**: [ADR-0012](0012-mdl-first-and-data-first-editing.md), decision 3, in part
- **Related**: ako/mxcli#1399, ako/mxcli#2311; [ADR-0011](0011-mdl-language-versioning.md) (MDL-V1-REBUILD)

## Context

ADR-0012 decision 3 has both modes write through one patch engine, so untouched
elements stay byte-identical, and under `mdl 1` a `create or modify` whose change the
splice cannot place is refused (MDL-V1-REBUILD) rather than rebuilt. The refusal
exists because the whole-document rebuild, on Studio Pro-drawn flows, reset curves,
dropped merges and moved hand placement (#721 class A).

On flows mxcli wrote itself the refusal protects nothing: every position, anchor and
curve is the layout pass's, which the rebuild draws again. In the RoosterV2 project
(its FINDINGS.md, S4, S8, S11 and after the MVP) all five refused flows were
mxcli-authored — a decision added inside a loop body, a branch's return restructured,
no free room for an error handler beside an end event. The advice then given, drop +
create, keeps less than the rebuild: the grants only within one run, the
documentation not at all.

## Decision

Under `mdl 1`, when the splice cannot place a change and the stored flow is exactly
what mxcli's layout pass draws for it (`layout flows --dry-run` would move no object
and re-anchor no flow) and holds no activity MDL cannot express, `create or modify`
runs the rebuild `mdl 0` runs — carrying unit ID, folder, grants, documentation and
the unstated properties — and reports `Replaced … (rebuilt: <reason>)`. Any other
flow is still refused, as is a statement that states `@position`s itself (it places
nodes by hand; the splice pins them), and a reason that is the script's own error (a
variable read where it is not declared) is never rebuilt.

## Consequences

- The common headless case — scripts that own their flows — no longer needs a
  separate drop + create run; `check -p` reports the rebuild as an info note and
  exec's pre-flight does not stop on it.
- Inner element `$ID`s of a rebuilt flow are renumbered (not database identity; see
  CLAUDE.md on `GUID`). Nothing outside the unit points at them.
- The test is as strict as the layout pass, with one allowance: describe prints the end
  of a body that falls through as an explicit `return`, which the builder draws half a
  step further on, so both spellings of that end are tried. A flow an earlier mxcli
  release laid out differently counts as drawn, since nothing distinguishes it from a
  hand edit; the refusal names `mxcli layout flows` for that case. Other places where
  describe re-spells a flow so that it lays out differently (a guard's return followed
  by a final return is described as an `if … else`) also read as drawn.
- A stub-then-real script pair against an mxcli-laid-out flow now rebuilds twice per
  run instead of being refused; check's stub-then-real rule is what reports it.
- A stored shape mxcli itself once wrote broken (an import without its result entity,
  mendixlabs/mxcli#1418; a list-qualified member, #1422) is now healed under `mdl 1`
  as under `mdl 0`, where the flow is still mxcli's layout.
- A dozen-odd tests used mxcli-authored flows as controls for "still refused"; they
  now move the stored nodes first, as ADR-0012 already required of such tests.
- The test costs one or two describes and builds of the stored flow, on the refusal
  path only.

## Alternatives considered

- **Keep refusing, improve the advice.** Leaves the RoosterV2 cost in place for the
  case where the refusal protects nothing.
- **A provenance marker in the flow.** mxcli stopped writing documentation markers
  (ako/mxcli#2635); the layout comparison needs no stored state.
- **Tolerate layout drift between releases.** Indistinguishable from a person moving
  one node; rejected as the unsafe side.
