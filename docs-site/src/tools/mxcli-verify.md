# mxcli verify

`mxcli verify` is the one command that answers "did my change break anything?". It runs the
checks in cost order and reports only the findings that are **new** against a baseline, so on
a mature project the result is about the change just made, not the backlog.

| Stage | What it runs | Against |
|---|---|---|
| `check` | `mxcli check` on the script files you pass | nothing: every finding is the script's |
| `exec` | `mxcli exec` on those scripts; only with `--apply`, and only if `check` passed | nothing: it applies the change |
| `lint` | `mxcli lint` on the project | `verify-baseline/lint.json` |
| `mxcheck` | `mx check` on a copy of the project | `verify-baseline/mxcheck.json` |
| `test` | `mxcli test --local` on `tests/` next to the project (or `--tests`); only when asked for | `verify-baseline/test.json` |
| `report` | `mxcli report`, as one line of scores; only when asked for, and never changes the exit code | nothing: it is a summary, not a gate |

`mx check` is the authority. `mxcli check` cannot yet predict everything it rejects, so a project
that passes `check` and `lint` can still fail `mxcheck`; that is why the stage is part of the gate.

## Usage

```bash
# Record the current state as the baseline (do this once, on a project you accept as it is)
mxcli verify -p app.mpr --update-baseline

# After a change you already applied
mxcli verify -p app.mpr
mxcli verify -p app.mpr --stages lint --format json

# Check, apply and verify a change in one call
mxcli verify -p app.mpr --apply change.mdl
mxcli verify -p app.mpr --apply change.mdl --through exec   # check and exec only

# Also run the microflow tests (boots the app, ~30s cold)
mxcli verify -p app.mpr --stages test --update-baseline     # once: record which tests fail
mxcli verify -p app.mpr --through test
mxcli verify -p app.mpr --apply change.mdl --through test

# Build and boot the app, and load pages in a browser
mxcli verify -p app.mpr --stages smoke --update-baseline    # once: record which pages fail
mxcli verify -p app.mpr --through smoke --smoke-page /p/orders --smoke-role User

# Everything, plus the quality score as one line
mxcli verify -p app.mpr --apply change.mdl --through report
```

## Which gate list a project gets

The generated `CLAUDE.md` lists `verify --apply script.mdl` as a gate (in place of `mxcli check`,
`mxcli exec`, `mxcli lint` and `mxcli docker check`, which it runs in one call) only once the project
has recorded its baselines, that is once `verify-baseline/lint.json` exists. Without baselines `verify`
refuses, so a project keeps the separate gates until it has them.
The list follows the project and not the mxcli version: the session-start sync regenerates it every
session, so recording the baselines moves a project onto `verify` at the next session start
(`mxcli init --sync-skills .` does it at once), and removing them moves it back. Upgrading mxcli alone
changes nothing.

## How far it runs

You say how far. `--through <stage>` runs every stage up to and including that one, in pipeline
order `check`, `exec`, `lint`, `mxcheck`, `test`, `build`, `smoke`, `report`; `--stages` names an explicit set. Without either, `verify`
runs `lint` and `mxcheck` (and `check` when scripts are given), and with `--apply` it runs through
`mxcheck`; `test`, `build`, `smoke` and `report` run only when asked for. Iterate with `--through exec`, finish a change with the default.

Scripts are applied only with `--apply`. Without it they are checked and not applied, so `lint` and
`mxcheck` describe the project **without** them, and the result says so. With `--apply`:

- a failed `check` writes nothing and skips everything after it;
- a script `exec` refuses skips `lint` and `mxcheck`, which would otherwise judge a project without the change;
- several scripts are checked as one ordered set (each sees what the earlier ones create) and applied in
  order. `exec` is not transactional across files, so a failure part-way leaves the earlier ones applied
  and the finding says how far it got.

Commit `verify-baseline/`. It lives next to the `.mpr`, not under `.mxcli/` (which `mxcli init`
git-ignores): a baseline that is not committed is gone with the next fresh clone. Without a
baseline a stage cannot tell what a change added from what the project already had, so `verify`
refuses (exit 2) before any stage runs, names the missing file and the command that records it,
and with `--apply` writes nothing. Record it on the project as it is *before* your change: a
baseline recorded after the change accepts the change's own findings (errors only with
`--accept-errors`).

The pre-existing count says what the already-known findings are, worst first (`8 pre-existing
(2 errors, 1 warning, 5 info)`), so a baseline that accepted errors shows them on every run; `--format json`
has the same in `preExistingBySeverity`.

Every selected stage runs, so one result carries every stage's findings. `--fail-fast` stops at
the first stage that fails. `--fail-on warning` makes a new warning fail a stage (the default is
errors). `--format json` prints one document with each stage's status, duration and every new finding.

The text output lists only the new findings that would fail the gate at `--fail-on`, and counts the
rest by severity. A baseline taken on a blank app leaves most of a built app's lint findings "new"
(documentation, access-rule notes); listing them would bury the one that matters. When there are
any, the output ends with the command that accepts them, scoped to the stages that have them
(`--stages lint --update-baseline`), because `--update-baseline` records every selected stage.
Review them first: re-recording is how a finding becomes accepted.

## The quick check

With a `run --local --watch` app running, `verify --quick` runs `check`, `exec` (with `--apply`) and
`build`: the app applies the change through the `mxbuild --serve` it keeps warm. On a 749-unit app that
is about 4 seconds against 20 for the default stages, most of which is `mx check` starting up (7.6 s on
an empty project). It needs no baselines.

It is the check after each change, not the last one. A build reports no warnings, where `mx check` lists
them, and it misses some errors `mx check` finds: over 89 broken projects they disagreed once, a
workflow passing an object of the wrong entity to a microflow (CE0117 in `mx check`, a clean build). So
run the default stages before calling a change done.

```bash
mxcli verify -p app.mpr --quick --apply change.mdl   # after each change (seconds)
mxcli verify -p app.mpr --apply change.mdl           # before calling it done
```

Without a watched app `--quick` says so and runs the default stages: booting one for the run takes
longer than what it replaces. The default stages, run while one is up, print a note naming `--quick`.
`--quick` cannot be combined with `--stages`, `--through` or `--base`.

## The test stage

`test` runs the microflow tests on mxcli's own runtime (`mxcli test --local`), the `tests/` folder
next to the project unless `--tests` names files or folders. It boots the app, about 30 seconds
cold, so it is never a default: `--through test` or `--stages test` asks for it. Without `--apply`,
`--through test` runs `check`, `lint`, `mxcheck` and `test`, leaving out `exec`.

On Mendix 11.18 and later it also runs the project's native testflows (`mxcli test --testflows`), unless
`--tests` names an explicit set. Their failures go in the same `test.json`, keyed by the testflow's
qualified name (`Sales.TF_OrderTotal`), and fail the gate with the same exit bit. A project whose tests
are all testflows needs no `tests/` folder: the stage runs them instead of being skipped. An excluded
testflow is not run. Each kind boots its own runtime, so a project with both pays for two boots.

A test that newly fails or throws fails the gate; a test the baseline already records as failing does
not, and one that passes again is resolved. A test is identified by its file (relative to the project)
and its `@test` name, never by its message, so renaming a failing test reads as one new failure and
one resolved. Recording a baseline that holds a failing test it did not hold before needs
`--accept-errors`, as for the other stages. A run of only some test files (`--tests`) says nothing
about the others: their baseline failures are reported as not checked, never resolved, and
re-recording keeps them. A project with no `tests/` folder skips the stage and
needs no `test.json`. A suite that cannot run at all (a build failure outside the tests, no JDK for
the project's Java version) is an error (exit 2), not a pass.

## The build and smoke stages

`build` makes sure a local app serves the model as it is now. When an app is already running for the
project with `--watch` (`mxcli run --local --watch --detach`), it waits for that app to apply the
current model (`mxcli run wait`) and leaves it running: it is yours. When none is running, it boots one
on the runtime's built-in database (`--db-type hsqldb`, so no PostgreSQL is needed) and stops it when the
run ends; that takes about 40 seconds. An app running without `--watch` serves the model it booted with,
so `build` refuses it (exit 2) rather than restart it. There is no build baseline: an app that does not
build or boot, a Java action that does not compile included, fails the gate. This is what `mxcheck`
cannot see: mx check does not compile Java or start the app. Each model error the build reports is its own finding, with
its code, document and element written the way `mxcheck` writes them
(`CE0117 MyFirstModule.Microflow 'MF_Qty' / End event: Error(s) in expression.`); a failure with no coded
error, such as Java that does not compile, is one `BUILD` finding with the reason and the end of the log.

`smoke` loads pages of that app in a headless browser, as `mxcli playwright check` does: the app's root
unless `--smoke-page` names pages, signed in as a demo user (`--smoke-role` picks the user role). A page
fails as it does for `playwright check`: an error banner or dialog, a console error, a failed request,
the sign-in form instead of the page, still loading, or a `/p/` URL that ends on another page. Failing
pages are compared with `smoke.json`, keyed by path and role, so a page that already failed does not fail
the gate again. `smoke` is skipped when `build` did not pass; selected alone (`--stages smoke`), it checks
the app that is already running. `--base` cannot record a smoke baseline, since that would boot a second
app from the ref.

## The journeys stage

`journeys` runs the project's own end-to-end command — browser journeys, typically — against the same
app, after `smoke`. You give the command once, when recording:

```bash
mxcli verify -p app.mpr --stages build,journeys --journeys-cmd "npx playwright test --reporter=junit" --update-baseline
mxcli verify -p app.mpr --through journeys      # later runs: the recorded command
```

The command runs with `sh -c` in the project's directory. It gets the app's URL in `MXCLI_APP_URL` and a
path for a JUnit report in `MXCLI_JUNIT`, also set as `PLAYWRIGHT_JUNIT_OUTPUT_NAME` so Playwright's
`junit` reporter writes there with no configuration. With a report, each failing journey is a finding,
keyed by its file (or classname, where Playwright puts the spec file) and its name, and compared with
`journeys.json`: a journey that already failed does not fail the gate again. Without a report, the exit
code is the verdict, as one finding for the whole command. A command that cannot be started (exit 126 or
127) is an error, not a failure.

`journeys.json` keeps the command, its constants and the database with the failures, so a later run needs no flags and
a baseline is never compared with another command's results: a `--journeys-cmd` that differs from the
recorded one is refused unless you record again. Without a recorded command the stage is skipped, so a
project with no journeys pays nothing.

`--journeys-constant Module.Name=value` (repeatable) is passed to the boot as `run --constant`, for a
journey that needs, say, a fast simulated clock. A value is recorded as given, so give a secret one as
`Module.Name=@env:VAR`. An app already running for the project is used only when it was started with
the same constants; otherwise the stage refuses (exit 2) and names the difference. The run state stores a
literal constant value redacted, so for those only the name can be compared, and the result says so; a
value given as `@env:VAR` on both sides is compared exactly.

The app verify boots runs on the built-in database unless you say otherwise, with the options
`run --local` has: `--db-type postgresql`, `--db-host`, `--db-name`, `--db-user`, `--db-password`. They are
recorded in `journeys.json` with the command, so later runs boot on the same database, and they apply to
every stage that uses the booted app. The password is recorded only as a reference (`@env:VAR`,
`@file:path`); a literal one is used for the run and never written to the file. A running app is used only
when its database type is the recorded one. When journeys fail on the built-in database, the result says
the database may be the cause: some journeys that pass on PostgreSQL fail there (a `SELECT ... FOR UPDATE`
row lock, SQL dialect), so boot on PostgreSQL to rule it out.

```bash
mxcli verify -p app.mpr --stages build,journeys --journeys-cmd "npx playwright test --reporter=junit" \
  --db-type postgresql --db-name app_e2e --db-password @env:PGPASS --journeys-constant Sim.Speed=10 --update-baseline
```

The unlicensed runtime allows six concurrent sessions, and every sign-in holds one. On an app verify
booted, the journeys start on a fresh runtime; on your running app, the stage clears its sessions first
(`mxcli run clear-sessions`), so a journey's sign-in is not the seventh. A failing journey shares exit bit
64 with `smoke` — every bit is in use — and the output names which stage failed. Like `smoke`, it is
skipped when `build` did not pass, and `--base` cannot record it.

## The report line

`report` prints the overall quality score and each category's on one line
(`score 82.5/100 (Security 71, Quality 66, ...); 22 accepted`). It is a summary, not a gate: it never
changes the exit code, not even when the report cannot be produced (the stage then says why). It runs
`mxcli report` without its own mx check, since the `mxcheck` stage is the gate's.

With a score baseline (`verify-baseline/report.json`, recorded by `--stages report --update-baseline`)
the line says how the score moved and, for each category that moved, what it was:
`score 83/100, down 2.2 from 85.2 (Security 68, was 71; Quality 64, was 65; ...)`, or "unchanged since the
baseline". A change in the number of accepted findings is named too (`30 accepted, was 22`), because
accepting a finding raises the score without changing the app. A score that fell still does not change
the exit code: the lint stage already fails on the new findings behind it at `--fail-on`, and every exit
bit is taken. Without a score baseline the line says so and the stage runs as before; it is never
required. `--base` records the ref's scores with its other baselines, so the line then compares with the
ref. Run `mxcli report` for the findings behind a score that fell.

## Comparing with a git ref

`--base <ref>` compares with the project as it is at a branch, tag or commit instead of with
`verify-baseline/`: `mxcli verify -p app.mpr --base main` reports what the working copy made worse
than `main`, and needs no committed baseline. It checks the commit out into a temporary git worktree,
records the selected stages' baselines there (the base's own errors included: they are what "before"
means) and removes the worktree. The recordings are cached per commit in the user cache directory, so
only the first run against a commit pays for it. A base without `tests/` has no failing tests, so
every failing test in the working copy is new. Findings below `--fail-on` are not offered for
recording: against a ref they become part of the base when the change is merged into it. `--base`
cannot be combined with `--update-baseline` or `--baseline-dir`.

## When lint cannot vouch for its result

The lint baseline records which rules ran and a fingerprint of the lint configuration. If a later run
did not run a rule the baseline holds findings for (a CI checkout without `.claude/lint-rules/`, a
disabled rule, a rule that failed with "could not run"), or the configuration differs, `lint` reports
those findings as **not checked**, never as fixed, and `verify` stops with an error (exit 2) naming
the rules instead of passing. A finding about a rule that could not run is not a finding about the
project and is not counted as new. Run `lint` where the project's rules and config are installed, or
re-record with `--update-baseline` if the change is intended. A baseline recorded before this was added
still works: the rules it holds findings for must have run.

The advice follows the cause. A rule that did not run needs the project's rules and config where `lint`
runs. A rule that ran into an error (a built-in rule can) usually runs on a second attempt, and the
stage shows the rule's own message. `--update-baseline` refuses (exit 2) while a rule cannot run, because
the baseline would hold none of that rule's findings and a re-record is what the failing run suggests:
run it again first.

## Recording a baseline does not accept errors silently

A re-record is the one command that turns a failing gate into a passing one without fixing anything.
`--update-baseline` therefore refuses (exit 2) when the run has errors the baseline does not already
hold, and names them; the baseline file is left untouched. A first record on a project that already
has errors is the same: it needs `--accept-errors`, which says so in the output and in the stage note.
Warnings and notes are recorded as before, and so is a re-record that adds no error, because the
errors it holds were already accepted. Fix the errors, or record them on purpose:

```bash
mxcli verify -p app.mpr --update-baseline --accept-errors
```

## Exit codes

| Code | Meaning |
|---|---|
| 0 | nothing new |
| 1 | usage error |
| 2 | a stage could not run (no `mx`, ...) and nothing failed |
| 16 + bits | a stage failed: 1 `check`, 2 `lint`, 4 `mxcheck`, 8 `exec`, 32 `test`, 64 `smoke` or `journeys`, 128 `build` (18 = lint, 22 = lint and mxcheck, 24 = exec refused, 48 = a test newly fails, 80 = a page or journey newly fails, 144 = the app does not build or boot) |

A stage that could not run is never reported as passed.

## Why mx check needs special handling

`mx check` reports errors in stages: an earlier-stage error hides the later ones. A plain diff
would blame a change for an error it only uncovered, or call an error resolved because a new
earlier one hides it. So `mxcheck` sorts findings into:

- **new** — not in the baseline. This includes a later error uncovered in a microflow whose
  earlier baseline error is gone, because the change edited that flow and must leave it clean.
- **unmasked** — not in the baseline, but a baseline unresolved-reference error was hiding the
  whole project. Reported, and does not fail the gate unless `--strict`.
- **resolved** — in the baseline, gone, and nothing hides it.
- **hidden** — in the baseline, gone only because a new earlier-stage error hides it. Not resolved.

See the [proposal](https://github.com/mendixlabs/mxcli/blob/main/docs/11-proposals/PROPOSAL_verify_gate.md)
for the measurements behind this.
