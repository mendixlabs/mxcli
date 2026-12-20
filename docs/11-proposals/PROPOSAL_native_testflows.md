---
title: Native Mendix testflows (11.18)
status: draft
date: 2026-12-18
---

# Proposal: Native Mendix testflows

**Status:** Draft — BSON measured from Studio Pro-authored testflows (ako/TestApp);
Phase A (MDL `create testflow` / `assert`) and Phase B (the runner) implemented
**Date:** 2026-12-18

## Problem Statement

Mendix 11.18 (the 11 LTS) ships integrated testing as a public beta. It adds a new
document type, the **testflow**, and a new microflow activity, **Assert**. The runtime
discovers testflows from the model and runs them through a development-mode endpoint.

Today, `mxcli test` has to bring its own machinery. It:

- injects an `MxTest` module and a `mxtest/` request handler;
- generates `MxTest.Test_*` microflows from annotated `.test.mdl` files;
- authenticates with a per-run `MXCLI_TEST_TOKEN`;
- cleans all of that up again afterwards.

See `cmd/mxcli/testrunner/endpoint.go`, [proposal-mdl-test-framework](proposal-mdl-test-framework.md)
and [PROPOSAL_test_setup_annotation](PROPOSAL_test_setup_annotation.md).

Mendix now stores tests in the model and runs them itself. That leaves mxcli with two gaps:

1. **It cannot author or read the tests Mendix now stores.** A testflow made in Studio Pro
   is an unknown `$Type` to mxcli. The decoder keeps it as raw bytes, so it survives a
   round trip, but `describe`, `show`, the catalog and the linter cannot see it. MDL cannot
   create one either.
2. **It runs tests in a way Mendix no longer needs.** On 11.18, the runtime can run
   model-resident testflows directly. There is no injected module, no build-time code
   generation and no cleanup step.

The users who benefit:

- An agent writing tests that land in the project as first-class Studio Pro artefacts, which
  a developer can open, edit and re-run there.
- CI, which can run a project's own testflows headless through `mxcli test`.

## Evidence Gathered (11.18.0)

### Model, from the Studio Pro registry and DLLs

| Item | Source | Finding |
|------|--------|---------|
| `Microflows$Testflow` | `Mendix.Modeler.Microflows.dll` strings; registry `main.js` | Document type. `Testflow = ServerSideMicroflow.extend({type:"Testflow"})`, with **no properties of its own**. It inherits `MicroflowBase` and `applyEntityAccess` from `ServerSideMicroflow`. |
| `Microflows$AssertAction` | same | `MicroflowAction.extend({ actualExpression: expression.optional(), failureMessageTemplate: StringTemplate })`. The failure message is a template with parameters, like the Log message action. |
| `Projects$ModuleImpl.TestFolderName` | `Mendix.Modeler.Core.dll`; `mx convert` output; ako/TestApp | String; `""` on converted and new modules, and on a module whose testflows sit in a folder named `Tests`. What sets it is still unknown. |
| "Testflow activities" | `Mendix.Modeler.Microflows.dll` | A toolbox category. Assert is probably restricted to testflows, but this is **unverified**. |

### Runtime, from `com.mendix.mxruntime.jar` (verified on a booted 11.18 app)

- `com.mendix.basis.tests.*`: `TestsRegistry`, `TestflowDiscovery` (resolves a case id to a
  `ModelTestflow`, or `NotFound`), `TestRunService`, `TestCaseRun` (collects
  `AssertionResult`s), `SystemTestContextProvider`, and `DevServletTestEndpoint`.
- Endpoint: `POST /dev/tests_run` on the **admin port**, with the `X-M2EE-Authentication`
  header (base64 of the admin password). It exists in development mode only, like
  `/dev/preview_execute_oql`, which `mxcli oql` already uses.
- Request body: `{"caseIds": ["Module.TF_Name", ...]}`.
- Response body: `{"events": [...]}`, each event a flat object with a `type`. Measured on
  ako/TestApp's two testflows:
  - `runStarted` `{runId}`
  - `testStarted` `{caseId}`
  - `assertionResult` `{caseId, activityId, message, passed}`. It is emitted **only for a
    failed assertion**: a passing Assert produces no event, so a client cannot count
    assertions.
  - `testFinished` `{caseId, durationMs, message, status}`, with `status` one of `passed`,
    `failed`, `error` or `notFound`. `message` is the failed Assert's message, or `null`
    on a pass.
  - `runFinished` `{runId}`
  - `runFailed` `{message}`, for a refused run (from the runtime's classes; not
    observed)
- An unknown id returns `notFound`. This was verified live.
- The runtime can refuse a run with "Another test run is still running." or "The app is
  still starting up…".
- Runtime setting `Testing.SkipLifecycleMicroflows`: probably skips after-startup and
  before-shutdown for test boots, but this is **unverified**.
- `mx` (11.18) has no test command, so running tests needs a booted runtime.

## BSON Structure

Measured from Studio Pro 11.18-authored testflows in
[ako/TestApp](https://github.com/ako/TestApp) at f98da30: module `TestExample`,
folder `Tests`, documents `Testflow` and `Testflow_2`. Both were dumped from their
`.mxunit` files.

### `Microflows$Testflow`

A testflow is a microflow document **minus** nine properties. It has none of its
own. Full stored key set (alphabetical, as stored):

| Field | Observed | Note |
|-------|----------|------|
| `$Type` | `Microflows$Testflow` | |
| `ApplyEntityAccess` | `false` | |
| `Documentation` | `""` | |
| `Excluded` | `false` | |
| `ExportLevel` | `"API"` | the 11.18 app-module default |
| `Flows` | `[3, …SequenceFlow]` | as a microflow |
| `MarkAsUsed` | `false` | |
| `MicroflowReturnType` | `DataTypes$VoidType` | |
| `Name` | `"Testflow"` | |
| `ObjectCollection` | `Microflows$MicroflowObjectCollection` | start event, actions, end event; no parameters were observed |
| `ReturnVariableName` | `"WorksAsExpected"` | on both testflows, with a Void return type. A microflow created in the same commit (`INeedToBeTested`, also Void) stores `""`, so this value is specific to testflows. Write it on create and carry it on update |

This matches Studio Pro's testflow properties dialog. It offers only Return type
(default *Nothing*), Name, Documentation, Mark as used and Apply entity access, with no
security roles, URL or concurrency settings. So MDL needs `returns` but none of a
microflow's security or URL clauses.

A `Microflows$Microflow` in the same project stores nine keys the testflow does not:
`AllowConcurrentExecution`, `AllowedModuleRoles`, `ConcurrencyErrorMicroflow`,
`ConcurrenyErrorMessage`, `MicroflowActionInfo`, `StableId`, `Url`,
`UrlSearchParameters` and `WorkflowActionInfo`. So a testflow has **no security
(`AllowedModuleRoles`) and no URL**, and the writer must not emit those keys. The
writer can share the microflow converter, but it must emit exactly this set, and
the set becomes the `canon.CompletePropertySets` rows with `since 11.18.0`.

### `Microflows$AssertAction`

It sits in a normal `Microflows$ActionActivity` (`AutoGenerateCaption: true`,
`Caption: "Activity"`, `BackgroundColor: "Default"`, `Size: "120;60"`).

| Field | Observed |
|-------|----------|
| `$Type` | `Microflows$AssertAction` |
| `ActualExpression` | `"false"` / `"true"`: a boolean expression string |
| `ErrorHandlingType` | `"Rollback"` |
| `FailureMessageTemplate` | `Microflows$StringTemplate { Parameters: [2], Text: "doesnt work as expected" }` |

`FailureMessageTemplate` is the same `StringTemplate` shape as a log message.
`Testflow_2` has a parameter, which confirms the `with ({1} = …)` form:

```json
"FailureMessageTemplate": {
  "$Type": "Microflows$StringTemplate",
  "Parameters": [2, { "$Type": "Microflows$TemplateParameter",
                      "Expression": "'this ' + $currentUser/Name" }],
  "Text": "doesnt work {1}"
}
```

The expression uses `$currentUser`, so a testflow runs with a user in context.
The type checker must allow `$currentUser` in a testflow, as it does in a
microflow.

### Calling the code under test

`Testflow` calls `TestExample.INeedToBeTested` (a Void microflow) through an ordinary
`Microflows$MicroflowCallAction`:

- `MicroflowCall.Microflow` holds the qualified name;
- `ParameterMappings` is `[2]` (empty);
- `QueueSettings` is `null`;
- `ResultVariableName` is `""`, with `UseReturnVariable: true`;
- `ErrorHandlingType` is `"Rollback"`.

This is the shape the existing microflow-call writer already produces, so a testflow
body needs no new activity apart from Assert.

### Placement and `TestFolderName`

The testflows sit in an ordinary `Projects$Folder` named `Tests`, as `Documents` of
that folder. `TestExample`'s `Projects$ModuleImpl.TestFolderName` is still `""`,
as it is on every module in the project. So a folder named `Tests` does not set
the property, and testflows need no special container. Studio Pro shows no setting
for it, so it is treated as internal (Open question 1).

## Proposed MDL Syntax

The proposed syntax follows `.claude/skills/design-mdl-syntax.md` and ADR-0013. A
testflow is a microflow-shaped document, so its body is ordinary microflow MDL. Only the
document keyword and one activity are new.

```sql
create testflow Sales.TF_OrderTotal
begin
  $Order = create Sales.Order (Number: 'T-1');
  $Line  = create Sales.OrderLine (Sales.OrderLine_Order: $Order, Amount: 10.5);
  $Total = call microflow Sales.CalculateTotal (Order: $Order);

  assert $Total = 10.5
    (FailureMessage: 'Expected 10.5, got {1}' with ({1} = toString($Total)));
end;
```

- The verb is the Studio Pro activity name, `assert`. The operand is the boolean
  `ActualExpression`. Settings go in one `( Key: value )` list, keyed after the document
  property: `FailureMessage` maps to `FailureMessageTemplate`. The `with (...)` template
  parameters reuse the existing `log` message-template form.
- `create or modify testflow`, `drop testflow`, `describe testflow`, `show testflows [in Module]`
  mirror microflows. `describe` round-trips the form above.
- Outside a testflow, `assert` is a check-time error (MDL-ASSERT01): mxbuild 11.18.0
  reports CE0009 for an assert in a microflow (Open question 3, answered).
- `mdl` version gating: refuse `create testflow` on a project older than 11.18 with a clear
  message, rather than writing a type older Studio Pro cannot load.

### CLI: a native `mxcli test` path

```bash
mxcli test -p app.mpr                       # runs all testflows the model contains (11.18+)
mxcli test -p app.mpr Sales.TF_OrderTotal   # selected testflows
mxcli test -p app.mpr tests/                # existing .test.mdl path, unchanged
```

On an 11.18+ project with testflows and no `.test.mdl` input, `mxcli test`:

1. boots the app as it does today (`run --local` or docker);
2. enumerates `Microflows$Testflow` from the model;
3. sends one `POST /dev/tests_run`;
4. maps the events onto the existing results and JUnit reporter (`results.go`, `junit.go`);
5. exits non-zero on `failed` or `error`.

There is no injection, generation or cleanup. The existing `.test.mdl` path stays for older
projects and for annotation-style tests. A later step could have `.test.mdl` files compile to
testflows instead of `MxTest.Test_*` microflows. That reconciliation is a separate proposal.

## Implementation Plan

### Phase A — model (read, then write) (implemented)

Implemented as planned, with these differences:

- `Testflow` and `AssertAction` are hand-written supplements in
  `modelsdk/gen/microflows/supplement_testflows.go`: the bundled reflection data predates
  11.18. Their property sets are checked against the two Studio Pro testflows from
  ako/TestApp (`mdl/backend/modelsdk/testdata/`).
- The catalog does not index testflows yet; `list testflows` reads the model.
- `create or modify testflow` rebuilds the body as `create or modify rule` does: the first
  run over a Studio Pro testflow reports it replaced (object order, captions, NoCase case
  values), and re-runs report it unchanged.
- The `assert` settings list after a name (`assert $O/Flag (FailureMessage: …)`) used to
  parse as a function call and lose the list. The same defect hit `increment counter … by
  $O/Count (Tags: …)`; the grammar now treats `name (Word:` as a settings list.
- Measured on 11.18.0: the MDL doctype script `46-testflow-examples.mdl` gives 0 errors in
  mx check, and both its testflows pass through `mxcli test --testflows`.


| File | Change |
|------|--------|
| `modelsdk/gen/microflows/` | Confirm `Testflow` / `AssertAction` from 11.18 reflection data (regenerate if absent) |
| `modelsdk/codec/` | Decode and encode `Microflows$Testflow` and `Microflows$AssertAction` |
| `modelsdk/canon/studiopro_property_defaults.json` | Record the measured property sets (`MXCLI_PROPERTY_SETS_RECORD`) |
| `mdl/grammar/MDLParser.g4`, `MDLLexer.g4` | `testflow` document keyword; `assert` activity |
| `mdl/ast/`, `mdl/visitor/` | `CreateTestflowStmt` (reusing the microflow body), `AssertStmt` |
| `mdl/executor/` | create/modify/drop/describe/show, sharing the microflow handlers |
| `mdl/backend/` + `mdl/backend/modelsdk/` | testflow read/write behind the backend interface, wired to `canon.Reconcile` |
| `mdl/catalog/` | testflows in the catalog (`show testflows`, `select … from testflows`) |
| `mdl/linter/` | MDL-ASSERT01; version gate |

### Phase B — runner (implemented)

`mxcli test --testflows [Module[.Testflow]...] -p app.mpr`. An explicit flag, not an
inference from the absence of `.test.mdl` arguments, so a typo in a test path can never
silently switch to running testflows. It is verified live against ako/TestApp on 11.18.0:
the failing testflow exits 1 with its Assert message, the passing one alone exits 0, and
an unknown name is refused before the build.

| File | Change |
|------|--------|
| `cmd/mxcli/docker/devtests.go` | `devTestsRunPath`, `RunDevTests` (direct HTTP on the admin port) |
| `cmd/mxcli/testrunner/testflows.go` | discovery from unit headers (folder chain → module), selection, event parsing, the run |
| `cmd/mxcli/testrunner/results.go`, `junit.go` | `AssertionsUncounted`: no count shown or exported, and never "vacuous" |
| `cmd/mxcli/cmd_test_run.go`, `main.go` | `--testflows`; names as arguments; `--list` without a boot |

Not yet: `--attach` (run against an app already up) and `--watch`. Both are refused with
a message.

## Version Compatibility

- Testflow, AssertAction and TestFolderName are introduced in 11.18.0. Gate creation on the
  project version, and record property-set rows with `since 11.18.0`.
- The feature is a public beta in 11.18, so the event schema may change. The parser should
  ignore unknown event types and fields, and report an unknown `status` as `error` with the
  raw value.
- A pre-11.18 project behaves as today.

## Test Plan

- **Codec:** a round trip of the Studio Pro-authored testflow is byte-identical. Encoding an
  MDL-created testflow yields exactly the measured property set (#1373 gate).
- **Doctype script:** `mdl-examples/doctype-tests/testflow.mdl`: create, describe, modify and
  drop, plus `mx check` with 0 errors on 11.18.
- **Studio Pro control:** open the MDL-created testflow in Studio Pro 11.18 and run it from the
  Test Explorer. This is the only proof the stored form is accepted.
- **Runner:** unit tests over recorded `/dev/tests_run` event streams covering passed, failed,
  error, notFound and "still starting up". Add an integration test (`-tags integration`,
  11.18 matrix entry) that boots the app and gets one pass and one fail.
- **Control:** the failing-assert testflow must make `mxcli test` exit non-zero. A suite with
  only passing tests proves nothing about failure reporting.

## Open Questions

1. **`TestFolderName`.** It stays `""` next to a folder named `Tests`, and Studio Pro
   11.18 offers no visible setting for it: neither the testflow dialog nor the module shows
   one. The Test Explorer groups testflows by module and folder without it. So it is treated
   as internal: write `""` and carry a stored value. MDL needs no syntax for it. All other
   cases this question listed (a template parameter, a microflow call, the testflow
   default `ReturnVariableName`) are now measured; see BSON Structure.
2. **Data isolation.** Does a test run roll back its changes? `TestCaseRun` and
   `SystemTestContextProvider` suggest a per-case context, but no rollback was observed.
   Measure it: count rows before and after a testflow that creates an object.
3. **Assert outside testflows.** *Answered:* no. mxbuild 11.18.0 reports CE0009 "This
   action is not supported in microflows." for an Assert in a microflow, so it is
   MDL-ASSERT01 at check time.
4. **Which user a testflow runs as.** It stores no `AllowedModuleRoles` (measured), so it
   has no security of its own. Which user and roles the runtime gives it is not yet known.
5. **Reconciling `.test.mdl`.** Should annotation tests compile to native testflows on 11.18+,
   and retire the injected `MxTest` module? This is a follow-up proposal.
