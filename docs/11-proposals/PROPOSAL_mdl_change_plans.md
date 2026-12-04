---
title: MDL change plans — review agent-proposed scripts, apply them safely
status: accepted
date: 2026-12-03
---

# Proposal: MDL change plans — review agent-proposed scripts, apply them safely

**Status:** Accepted (decisions recorded 2026-12-04)
**Date:** 2026-12-03
**Related:** [PROPOSAL_multi_agent_merge.md](PROPOSAL_multi_agent_merge.md) (Option A / Phase 3, which this designs),
[PROPOSAL_concurrent_access.md](PROPOSAL_concurrent_access.md) (the write lock, shipped as ako/mxcli#2326),
upstream mendixlabs/mxcli#2019 (`mxcli plan`, predictive), #2020 (multi-script `exec`), #2015 / #2035 (optimistic unit writes)

## Problem Statement

Several agents work on one Mendix app at once. Each proposes its change as an
**MDL script**, a person (or a reviewing agent) approves it, and later a
coordinator applies the approved scripts to the project. That is
[PROPOSAL_multi_agent_merge.md](PROPOSAL_multi_agent_merge.md) Option A /
Phase 3, which lists the tooling it needs — "`apply --dry-run`", "`apply
--sequential … with conflict detection`" — without designing it.

What goes wrong today, all measured or read in the code:

1. **What was reviewed is not what lands.** `mxcli diff` shows a script's
   exact effect — but only against the project as it was when `diff` ran. By
   apply time other scripts have landed. `create or modify page P` replaces P
   with the script's version, so a change another agent made to P since review
   is silently overwritten (a lost update), and a script can now touch
   documents the reviewer never saw (`drop module X` after someone added a
   document to X).
2. **Nothing detects two scripts colliding.** Upstream #2019 tries to predict
   collisions by reading statement names from the AST. The review of that PR
   found the predictable result: `update widgets` / `import` treated as
   read-only, module-level changes never matched, attribute changes inside an
   entity not tracked — false "no conflict" for the most common collisions.
   Every new MDL statement widens that gap.
3. **"All or nothing" is not quite all.** `exec`'s journal
   (`modelsdk/mpr/journal.go`) restores the `.mpr` and unit files, but by its
   own comment not the generated `.java` / `.js` of a code action, and it lives
   in a temp folder: a process killed mid-run leaves half a script written and
   nothing recovers it.

### What other tools do

None of the mature tools predicts conflicts by parsing change scripts. They
bind the reviewed change to the state it was computed against and refuse when
that state moved:

| Tool | Reviewed artifact | Stale / conflict rule |
|---|---|---|
| Terraform | `plan -out` file (exact effect) | apply refuses a plan whose state changed ("Saved plan is stale"); state lock during apply |
| Kubernetes | object + `resourceVersion` | update against an old version → 409; server-side apply: per-field ownership conflicts |
| Flyway / Liquibase | ordered scripts | checksum of applied scripts; preconditions checked at apply |
| Django / Atlas | migration graph / hash chain | two leaves on one parent → "conflicting migrations"; parallel migrations become a git conflict |
| OpenRewrite / codemods | recipe + the diff it produced | re-run the recipe on the new base, review the new diff |

This proposal takes the Terraform shape (plan file → review → apply bound to
the plan) with Kubernetes-style conflict detection on what actually changed,
at document granularity.

## The idea in one paragraph

`mxcli plan` runs the script against a scratch copy (as `mxcli diff` does) and
writes a **plan file**: the script itself, and its **effect** — for every
document it adds, changes or removes, a canonical hash of the document before
and after, plus the MDL rendering a reviewer reads. `mxcli apply` runs the
script again, against the project as it is then, and lands it only if the
**effect is the same as the one reviewed**: the same documents, each going from
the same before to the same after. Several plans apply in one all-or-nothing
run; a plan whose effect has changed — because another plan, an agent or Studio
Pro touched one of its documents — is refused and nothing is written. Conflicts
are found from what the scripts really do, so there is no model of MDL
statements to keep in step with the language.

## BSON Structure

No new document type and no new storage. The design reads units through the
existing reader and writes only through `exec`'s write path (canon.Reconcile,
write elision, `$ID` carrying, the storage-GUID guard all unchanged).

What it adds is a **document-level canonical hash**, built on the canonical form
write elision already uses (ADR-0008):

- A unit that is one document (microflow, page, enumeration, …) hashes as a
  whole.
- A domain model unit is split as `mxcli diff`'s renderer already splits it:
  one hash per entity and per association (`mdl/scriptdiff/render.go`
  `members`). Two agents adding different entities to one module write the same
  unit but different documents, and must not conflict.
- `$ID`s and key order do not enter the hash (canonical form); a property value
  does.

Units the renderer does not split (module security, project security,
navigation) are one document each — coarse; see Open Questions.

## Proposed CLI

No MDL syntax. Commands:

```bash
# An agent proposes: run its script on a scratch copy, record the effect.
mxcli plan -p app.mpr changes/orders.mdl -o changes/orders.plan
#   prints the MDL diff (as mxcli diff), writes the plan file

# A reviewer reads it (no project needed).
mxcli plan show changes/orders.plan [--format unified|side|struct|json]

# Before applying: would these land, in this order, on the project as it is now?
mxcli plan check -p app.mpr changes/orders.plan changes/billing.plan
#   per plan: ok | already applied | stale (which documents moved, by which earlier plan)
#   writes nothing

# The coordinator applies: all or nothing, only what was reviewed.
mxcli apply -p app.mpr changes/orders.plan changes/billing.plan

# A stale plan is re-planned; the reviewer reads only what changed since review.
mxcli plan -p app.mpr changes/billing.mdl -o changes/billing.v2.plan
mxcli plan diff changes/billing.plan changes/billing.v2.plan
```

Exit codes: `0` applied (or nothing to do); `1` a script failed — rolled back,
nothing written; `2` usage or a plan file that does not parse; `4` **stale**:
a plan's effect differs from the reviewed one — nothing written, re-plan;
`75` the project's write lock stayed busy (existing, ako/mxcli#2326). `4` is
deliberately not `75`: retrying a stale plan without a new review does not help.

### The plan file

JSON, versioned, self-contained, committed next to the script (and reviewable
in a pull request through `mxcli plan show` as a git `textconv`, per
PROPOSAL_multi_agent_merge Phase 1):

```json
{
  "schema": "mxcli.plan/1",
  "mxcli": "0.36.0",
  "mendixVersion": "11.12.1",
  "language": "1",
  "script": { "path": "changes/orders.mdl", "sha256": "…", "text": "mdl 1;\n…" },
  "inputs": [ { "path": "changes/orders-mapping.json", "sha256": "…" } ],
  "effect": [
    { "document": { "type": "DomainModels$Entity", "name": "Sales.Order" },
      "change": "added",
      "before": null,
      "after":  { "hash": "…", "mdl": "create persistent entity Sales.Order (…)" } },
    { "document": { "type": "Pages$Page", "name": "Sales.Order_Overview" },
      "change": "modified",
      "before": { "hash": "…", "mdl": "…" },
      "after":  { "hash": "…", "mdl": "…" } }
  ],
  "files": [ { "path": "javasource/sales/actions/Export.java", "change": "added", "after": "sha256…" } ]
}
```

- `script.text` is embedded: `apply` runs the reviewed text, never a file that
  was edited after review (Flyway's checksum, made impossible to bypass).
- `inputs` are files the script reads (a JSON structure's sample, a Java action
  body); a changed input makes the plan stale.
- A script whose effect depends on something outside the project is refused at
  plan time, as `mxcli diff` refuses it today (`outsideGuard`: `connect`
  elsewhere, SQL, `import`).

### The apply rule (the heart of the design)

For each plan, in order, `apply` runs the script on the project as left by the
plans before it and computes the **observed** effect. Then, per document:

| Reviewed | Observed | Verdict |
|---|---|---|
| before = B, after = A | before = B, after = A | **ok** |
| before = B, after = A | nothing to change (current = A) | **already applied** — ok, reported |
| before = B, after = A | before = B′ ≠ B | **stale** — the document changed since review; the script would overwrite that change, even if it would produce the same A |
| not in the plan | changed | **stale** — the script now touches a document nobody reviewed |
| before = B, after = A | before = B, after = A′ ≠ A | **stale** — the script now produces something else (another document it reads changed) |
| in the plan | not changed, current ≠ A | **stale** |

Generated files beside the model compare the same way, by content hash.

One stale plan makes the whole `apply` refuse (exit 4), the project untouched.
The report names, per stale plan, the documents that moved and — when an
earlier plan of the same run moved them — which one, so the coordinator knows
the order or the overlap that caused it.

Why "before moved" is stale even when the after is identical: `create or modify`
writes the whole document. If another agent changed P after review and this
script still produces the reviewed A, that agent's change is gone. This is
the lost update the design exists to stop.

### What `apply` does, step by step

1. Take the project's write lock (existing `projectlock`, one lock for the
   whole run).
2. Refuse if Studio Pro has the project open, as `exec` does.
3. Verify the stored unit hashes (`VerifyContentsHashes`); on drift, refuse and
   name `mxcli fix hashes` (a drifted index makes every hash comparison
   unreliable — `contents_hash.go`).
4. Open a **durable journal** (prerequisite P2) covering the model **and**
   generated files (prerequisite P1).
5. For each plan: snapshot, execute the embedded script with `exec`'s own code,
   snapshot, compute the observed effect, compare with the reviewed one. On a
   failure or a stale verdict: roll back everything, release the lock, exit 1
   or 4.
6. Commit the journal, release the lock.

The scripts run against the real project inside the journal rather than on a
scratch copy and copied over: there is one write path, the one every other
write already goes through, and nothing is copied around it.

`plan check` is steps 1–3 and 5 against a scratch copy (`scriptdiff.Scratch`,
already used by `check` for script sets), taken under the lock and then
released, so it never blocks writers for longer than the copy.

## Implementation Plan

### Prerequisites (each its own PR; each also fixes `exec` today)

- **P1 — the journal covers generated files.** Route
  `WriteSourceIfChanged` (`sdk/javaactions/writefile.go`) — the one function
  both the Java and the JavaScript action writers use — through the journal:
  before-image or "absent", like a unit file. Today a rolled-back `exec` leaves
  a `.java` with no model element behind.
- **P2 — a durable journal.** Keep the before-images under
  `.mxcli/journal/<run-id>/` with a manifest written before the first change.
  When the write lock is taken and a journal of a dead run is found, roll it
  back first and say so. A killed `apply` (or `exec`) then never leaves half a
  run.
- **P3 — document-level canonical hashing.** A function from a unit to
  `[(document identity, canonical hash)]`, splitting domain models per entity
  and association, built on canon's canonical form. Shared by `mxcli diff`, so
  its "a unit rewritten, description unchanged" note and the plan agree.

### Phases

1. **Single plan:** `mxcli plan`, the plan file, `plan show`, `apply` of one
   plan with the stale rule.
2. **Several plans:** `apply` and `plan check` with several plans, one journal,
   all or nothing; the stale report names the earlier plan that moved a
   document.
3. **Review loop:** `plan diff` (interdiff of two plans of one script, like
   `git range-diff`); `.gitattributes` textconv for `*.plan`; a coordinator skill
   (`.claude/skills/mendix/apply-change-plans/`) describing plan → review →
   check → apply → re-plan.
4. **Optional, only if wanted:** `--skip-stale` (apply the others, report the
   stale ones; needs journal savepoints — upstream #2020 has a layered journal
   that fits); finer documents for module security; the per-unit
   compare-and-swap of #2015 / #2035 for writers that bypass the lock.

### Files to modify/create

| File | Change |
|------|--------|
| `modelsdk/mpr/journal.go` | P1: journal non-unit files; P2: durable manifest + recovery on lock acquisition |
| `sdk/javaactions/writefile.go` (`WriteSourceIfChanged`, used by `java_write.go` and `javascript_write.go`) | P1: write through the journal |
| `internal/projectlock/lock.go` | P2: recover a dead run's journal when the lock is taken |
| `modelsdk/canon/` (new `doc_hash.go`) | P3: document-level canonical hashes |
| `mdl/scriptdiff/` | reuse `Scratch`, `Snapshot`, the renderer; expose the effect with P3 hashes |
| `mdl/changeplan/` (new) | plan file schema (read, write, version check), effect comparison, the verdict table |
| `cmd/mxcli/cmd_plan.go`, `cmd/mxcli/cmd_apply.go` (new) | the commands; exit codes 0/1/2/4/75 |
| `docs-site/src/` | user manual page; `mxcli help plan` / `apply` |
| `.claude/skills/mendix/apply-change-plans/SKILL.md` | the agent workflow |

### What is reused from the upstream PRs

- #2021's `diff --format json` report shape → the plan's `effect` (fix its two
  review findings first: a refused script must still produce JSON; the `--json`
  message).
- #2020's layered journal with savepoints → Phase 4 `--skip-stale`.
- #2019's planner → not reused; superseded by the observed-effect check. Its
  idea of a cheap pre-check survives as `plan check`, which is exact.
- #2015 / #2035 → complementary (Phase 4), not required: under the write lock
  every apply is serialized and checked against its reviewed effect anyway.

## Version Compatibility

No Mendix version gate: the design writes nothing new. It works for MPR v2 and
MPR v1 (in v1 the journal's before-image is the whole `.mpr`, as today). A plan
records the project's Mendix version; `apply` refuses a plan made for another
version, because the same script can write different documents there.

## Test Plan

Every test states its **control** — the run that must fail without the guard —
per CLAUDE.md. The fixture is generated in the test from MDL against
`testdata/testapp` (or a minimal blank project embedded in the repo); a missing
fixture is a **failure, not a `t.Skip`** (the #808 pattern), and nothing is
opt-in behind an environment variable, so CI always runs it.

### A. The apply rule (Go, `mdl/changeplan` + command level)

| # | Scenario | Expected | Control |
|---|---|---|---|
| A1 | Plan determinism: plan the same script twice on the same project | identical `effect` (hashes and documents) | — |
| A2 | **Lost update.** A sets page `M.P` title 'A', B sets it to 'B'; both planned on base S; apply A, then apply B | B exits 4, report names `M.P` and plan A; the project's units are byte-identical to "S + A" | B planned and applied alone on S → exit 0 |
| A3 | **Same unit, different documents.** A adds entity `M.X`, B adds `M.Y` (one domain model unit); both planned on S; apply A then B | both exit 0; the domain model holds X and Y | the same test with unit-level (not document-level) hashing → B is stale: proves P3 is what makes it pass |
| A4 | **Effect grew.** B = `drop module T` planned on S (T has 2 documents); A adds `T.Z`; apply A then B | B exits 4, names `T.Z` as unreviewed | B applied on S → exit 0, removes 2 documents |
| A5 | **Already applied.** A and B are the same script; apply A, then B | B exits 0 with "already applied", writes nothing (journal untouched) | — |
| A6 | **Tampered script.** Edit `script.text` (or the `.mdl` the plan points at) after planning | exit 2/4: "the script differs from the reviewed one" | unedited → applies |
| A7 | **Changed input.** A plan whose `inputs` file changed after planning | exit 4 naming the input | — |
| A8 | **Indirect change.** B creates a page bound to `M.E/Name`; A renames attribute `Name`; apply A then B | B fails its pre-flight or is stale (its after differs) — never lands a dangling binding | B alone on S → exit 0 |
| A9 | Plan made for another Mendix version | refused | same version → applies |

### B. All or nothing and recovery (command level, subprocess)

| # | Scenario | Expected | Control |
|---|---|---|---|
| B1 | `apply a.plan b.plan c.plan`, c stale; a creates a Java action | exit 4; every unit file, the `.mpr` and `javasource/` byte-identical to before | with the journal stubbed out: a's unit files and `.java` remain (proves the rollback did it) |
| B2 | Same, c fails at write time (a property the version cannot store) | exit 1, project byte-identical | — |
| B3 | **Crash.** Run `apply` in a child process, kill it (`Process.Kill`) at an injected point after plan b is written (test hook, compiled only in tests) | next `apply` / `exec` recovers: project byte-identical to before, message says a run was rolled back | without P2: the killed run's writes remain |
| B4 | **Drift.** `git checkout` one `.mxunit` from an older commit (row hash now stale), then apply | refused, names `mxcli fix hashes`; after fixing, applies | — |
| B5 | MPR v1 project: A2 and B1 | same verdicts | — |

### C. Concurrency (command level, always on)

| # | Scenario | Expected |
|---|---|---|
| C1 | Two `mxcli apply` processes at once, disjoint plans, 20 iterations | both land every time (serialized by the lock); final project has both |
| C2 | Two processes at once, plans that change the same document, both planned on S, 20 iterations | exactly one exits 0, the other exits 4, every time; never both, never a mixed document |
| C3 | `plan check` while an `apply` runs | `plan check` waits only for the copy, then reports against a consistent copy |

### D. Review output

| # | Scenario | Expected |
|---|---|---|
| D1 | `plan show` of a fixture plan, each format | golden files; `json` validates against the schema |
| D2 | Plan file round-trip; a plan with `"schema": "mxcli.plan/2"` | read back identical; unknown major version refused with an upgrade hint |
| D3 | Document hash: same entity with renumbered `$ID`s / reordered keys vs a changed attribute type | equal / different |
| D4 | `plan diff` of a re-plan after A2 | shows only `M.P`'s before moving, not the whole effect again |

### E. Mendix acceptance (`-tags integration`, existing mxbuild CI jobs)

| # | Scenario | Expected |
|---|---|---|
| E1 | After A3 and after B1's successful variant (without c) | `mx check` 0 errors |
| E2 | After a rollback (B1) | `mx check` result identical to the untouched project |

### F. Agentic test

A scripted multi-agent run in `mdl-examples/` (three scripts written against
one base: two that compose, one that collides) driven through plan → show →
check → apply → re-plan, asserting the documented exit codes and that the
final project passes `mx check`.

## Decisions

Recorded 2026-12-04, after review of the draft.

1. **Command names: `mxcli plan` / `mxcli apply`**, in Terraform's meaning:
   `plan` records a script's observed effect, and `apply` lands it only if the
   effect is unchanged. Upstream mendixlabs#2019's predictive `plan` is
   superseded; that PR is told so.
2. **Coarse documents are accepted for phase 1.** Module security, project
   security and navigation stay one document each, so two plans that both
   change one of them are stale against each other and one is re-planned.
   Module security is split per entity in P3 only if real use runs into it.
3. **No plan expiry.** A plan is valid exactly as long as its effect is
   unchanged. A time limit would add a second rule that protects nothing the
   effect check does not.
4. **Plan files are committed next to their scripts** (for example
   `changes/<name>.mdl` and `changes/<name>.plan`), so a pull request shows the
   change as MDL through `mxcli plan show` as a git textconv.
5. **No automatic re-planning.** A stale plan is re-planned by hand
   (`mxcli plan` again) and reviewed through `mxcli plan diff`, which shows only
   what moved since the reviewed plan. Any later `--replan` must stop for a new
   review; it never applies a re-planned effect.
6. **Strict staleness.** A plan is stale when a document it changes has
   moved since review, even if the script would still produce the reviewed
   result: that is the lost update the design exists to stop.
7. **"Already applied" is success**: exit 0, reported, nothing written, so
   re-running an approved batch is harmless.
8. **One stale plan blocks the whole batch.** Applying the others and
   reporting the stale ones (`--skip-stale`) stays in Phase 4.
9. **The prerequisites start now, as separate PRs, beginning with P1** (the
   journal covers generated source files). P1 and P2 fix `exec` as it is today,
   whatever becomes of the rest.
