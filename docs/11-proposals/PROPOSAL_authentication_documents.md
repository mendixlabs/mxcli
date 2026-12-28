---
title: Authentication documents (11.18)
status: implemented
date: 2026-12-23
---

# Proposal: Authentication documents

**Status:** Implemented: the document, the Get Authentication Data activity, and Send Email through a document. Studio Pro 11.18 offers two detail types, Basic and OAuth 2.0 client credentials, and both are written; the authorization-code type is in the metamodel only. Measured from Studio Pro-authored samples in ako/TestApp
(11.18.0): two documents, a Get Authentication Data activity, and Send Email
activities through a document (`AuthDoc.SendMail`).
**Date:** 2026-12-23
**Issue:** ako/mxcli#3230

## Problem Statement

Mendix 11.18 exposes **authentication documents** as a beta feature. An
authentication document holds one set of outbound credentials. It is a Basic
user/password pair or an OAuth 2.0 configuration, and every value comes from a
constant. Microflow activities can then name the document instead of repeating the
credentials.

mxcli does not know the document type:

- `show structure` lists the constants an authentication document uses, but not the
  document itself. `describe module` skips it, and the catalog has no row for it.
- There is no MDL to create, describe or drop one. An agent building an
  integration has to ask the user to make it in Studio Pro.
- **Send Email already depends on it.** `SendEmailAction.EmailAuthenticationConfig`
  can point at an authentication document. mxcli reads such an action as
  unsupported and never rewrites it (`mdl/backend/modelsdk/microflow_send_email.go`),
  because MDL has no way to name the document.

The beta **Get Authentication Data** activity reads a document at runtime.
mxcli describes it as `-- Unsupported action: Authentication$GetAuthenticationDataAction`,
and a microflow containing it cannot be rewritten from MDL. The activity is
not in the vendored metamodel.

## BSON Structure

Measured on ako/TestApp, commits `15f82a6` (documents) and `ba24baf`
(activity), module `AuthDoc`. Both units are
top-level documents (`Authentication$Authentication`). They have an `$ID` and no
`GUID`: the runtime does not key a table on them, so the GUID rules in CLAUDE.md
do not apply.

### The document

| Field | Type | Observed |
|---|---|---|
| `$Type` | string | `Authentication$Authentication` |
| `Name` | string | `AuthExample1`, `AuthExample2` |
| `Documentation` | string | `""` |
| `Excluded` | bool | `false` |
| `ExportLevel` | enum | `API` (11.18's default for a new document, as for other documents since #3222) |
| `AuthenticationDetails` | part | one of the detail types below |

### `Authentication$BasicAuthenticationDetails` (AuthExample1)

| Field | Type | Observed |
|---|---|---|
| `Username` | by-name ref → `Constants$Constant` | `AuthDoc.Auth1_User` |
| `Password` | by-name ref → `Constants$Constant` | `AuthDoc.Auth1_Pass` |

### `Authentication$OAuth20ClientCredentialsDetails` (AuthExample2)

| Field | Type | Observed |
|---|---|---|
| `ClientId` | by-name ref → constant | `AuthDoc.Auth2_ClientId` |
| `ClientSecret` | by-name ref → constant | `AuthDoc.Auth2_ClientSecret` |
| `TenantId` | by-name ref → constant | `AuthDoc.Auth2_TenantId` |
| `TokenEndPoint` | by-name ref → constant | `AuthDoc.Auth2_AccessTokenUrl` |
| `Scopes` | **list of strings** | `[1, "scope1", "scope2"]` |
| `GrantType` | enum `Unknown` / `AuthorizationCode` / `ClientCredentials` | `ClientCredentials` |
| `Audience` | string | `""` (property introduced in 11.5.0) |
| `ProviderName` | string | `""` |
| `WellKnownEndPoint` | string | `""` |

These are the property sets Studio Pro wrote. The write path must write exactly
these names (CLAUDE.md, writes rule 4).

### Gotchas

1. **`Scopes` is typed wrong in the generated code.** `modelsdk/gen/authentication`
   declares `scopes` as `property.Primitive[string]`, but Studio Pro stores a list
   of strings. Measured: decoding AuthExample2 with the generated type gives
   `Scopes() == ""` and no error. A codec built on the generated type alone would
   drop the scopes on read and could write a string where Studio Pro expects a
   list. Fix it with a codegen supplement (`internal/codegen`) or read and write
   the property directly, and pin it with a test on the measured unit.
2. **`GrantType` restates the detail type.** On the client-credentials details it
   is `ClientCredentials`. Whether Studio Pro ever stores another value there is not
   known. The proposal treats it as derived (R12: `describe` prints no derived
   names) and writes the value that matches the type.
3. **A third detail type exists in the metamodel only.**
   `Authentication$OAuth20AuthCodeDetails` (authorization-code grant) adds
   `ResponseType`, `ResponseMode`, `AuthorizationEndpoint` and `CallbackUrl`.
   Studio Pro 11.18 does not offer it: a new document is Basic or OAuth 2.0
   client credentials, and ako/TestApp holds one of each (confirmed with the
   user, 2026-12-28). So it stays read-only: `describe` reports a stored one as
   unsupported, and `create` has no spelling for it.
4. **The type is older than 11.18.** The vendored version data puts `Audience` at
   11.5.0, so the document existed behind a beta flag before 11.18 made it visible.
   Only 11.18 is measured.

### The Get Authentication Data activity (`AuthDoc.Microflow`)

| Field | Type | Observed |
|---|---|---|
| `$Type` | string | `Authentication$GetAuthenticationDataAction` |
| `Authentication` | by-name ref → `Authentication$Authentication` | `AuthDoc.AuthExample2` |
| `OutputVariableName` | string | `AuthenticationData` (Studio Pro's default name) |
| `ErrorHandlingType` | enum | `Rollback` |

It sits in an ordinary `Microflows$ActionActivity`. Three things matter:

5. **The storage name is in the Authentication domain**, not `Microflows$`:
   `Authentication$GetAuthenticationDataAction`. A dispatch that only expects
   `Microflows$…` actions will not find it. Add the name to the storage-name
   table in CLAUDE.md when it is implemented.
6. **It is not in the vendored metamodel** (mendixmodelsdk 4.117.0 predates it),
   so there is no generated type, no registered default and no version-floor
   entry. It needs a hand-written codec entry like the testflow's Assert, and
   the `sdk/versions` entry is the only version gate.
7. **The result type is not stored on the action.** `Mendix.Modeler.Core.dll`
   in 11.18 names a System entity `System.AuthenticationData`, with associations
   `System.AuthenticationHeader_AuthenticationData`,
   `System.AuthenticationProperty_AuthenticationData` and
   `AuthenticationQueryParameter_AuthenticationData`. The output variable is
   therefore an object of `System.AuthenticationData`. That is inferred from the
   modeler's strings, not yet measured. `modelsdk/meta/system_module.go` does not
   know these entities, so `mxcli check --references` would reject
   `$AuthenticationData/...` until they are measured from an 11.18 `model.mdp`.

### Who points at a document

| Referrer | Field | Measured? |
|---|---|---|
| `Authentication$GetAuthenticationDataAction` | `Authentication`, by-name | **Yes** (above) |
| `Microflows$AuthenticationDocumentConfig` (Send Email's `EmailAuthenticationConfig`) | `AuthenticationDocument`, by-name | **Yes**: TestApp `AuthDoc.SendMail` (11.18.0), keys `$ID`, `$Type`, `AuthenticationDocument`, `OptForAuthDocument: true` |
| `Microflows$BasicAuthConfig` with `OptForAuthDocument: true` | (unknown) | Not written by Studio Pro: `AuthDoc.SendMail`'s basic activity stores `false`, and a document becomes the config above |

## Proposed MDL Syntax

A document of its own, under Studio Pro's name (R10). The detail type is
written as the **same fragment** that a REST call and Send Email already use for
inline credentials: `basic ( Username: …, Password: … )`. Every value is a
constant, so every value is written `@Module.Const` (R5).

```mdl
/** Basic credentials for the orders API. */
create authentication AuthDoc.AuthExample1 basic (
  Username: @AuthDoc.Auth1_User,
  Password: @AuthDoc.Auth1_Pass,
);

create authentication AuthDoc.AuthExample2 oauth client credentials (
  ClientId: @AuthDoc.Auth2_ClientId,
  ClientSecret: @AuthDoc.Auth2_ClientSecret,
  TenantId: @AuthDoc.Auth2_TenantId,
  TokenEndPoint: @AuthDoc.Auth2_AccessTokenUrl,
  Scopes: ('scope1', 'scope2'),
);

list authentications [in AuthDoc];
describe authentication AuthDoc.AuthExample2;
drop authentication [if exists] AuthDoc.AuthExample1;
```

- **The detail type is a word after the name** (`basic`, `oauth client
  credentials`), not an `Authentication:` property, which would say
  "authentication" twice. Decided in review on 2026-12-23. It keeps the
  `basic ( … )` fragment identical to the inline credentials of a REST call and
  Send Email.
- **Keys are the stored property names.** That includes `TokenEndPoint` with
  Studio Pro's capital P. `Audience`, `ProviderName` and `WellKnownEndPoint` are
  optional, and `describe` omits them when they are empty (R12).
- **`create or modify`** changes only what differs and writes nothing when the
  statement matches the stored document (R1, canon elision). It may change the
  detail type: the new details replace the old part, and the stored `$ID` of the
  document is kept.
- **`alter authentication … set ( Key: value )`** takes the keys of the current
  detail type (R3).
- **Checks.** Every `@Module.Const` must name an existing **String** constant.
  The error code is to be measured with `mx check` on a deliberately broken copy.

**Using a document**, once a referrer is measured. This is a value for the
existing `Authentication:` key, not a new key:

```mdl
send email (
  To: $Customer/Email,
  Subject: 'Your order',
  Authentication: AuthDoc.AuthExample1,
);
```

**Get Authentication Data** is an activity (ADR-0013): the verb, `$x =`, the
document as the operand, and `on error`. It has no dialog settings beyond those,
so it needs no property list:

```mdl
$AuthenticationData = get authentication data AuthDoc.AuthExample2;
$AuthenticationData = get authentication data AuthDoc.AuthExample2 on error continue;
```

`describe` omits `on error rollback`, the stored default. The output variable
is required, as Studio Pro stores one. Measured on 11.18.0 (mx check): `on error
continue` is CE6035 and a custom handler builds; a document that does not exist is
CE1613 "The selected authentication (Beta) '…' no longer exists.", which `check
--references` reports first. The executor checks that the operand
names an existing authentication document, and declares the variable as
`System.AuthenticationData`.

## Implementation Plan

Phase 1 covers what is measured: the document and Get Authentication Data.
Phase 2 waits for a sample.

### Phase 1: the document and the activity

| File | Change |
|---|---|
| `modelsdk/gen/authentication` / `internal/codegen` | `Scopes` read and written as a list of strings (gotcha 1), with a test on the measured unit |
| `mdl/backend/modelsdk/authentication_*.go` | read the document into a semantic type and write it with Studio Pro's property sets; the write goes through `canon.Reconcile` |
| `mdl/backend` interface, mock and MCP backends | list, get, create or modify, drop |
| `mdl/grammar/domains/MDLService.g4` (or a new domain file) | `create [or modify] authentication`, `alter`, `drop`, `list`, `describe`; replace the reserved-name error for `authentication` |
| `mdl/ast`, `mdl/visitor` | AST node; key table with `unknownKeyError`; `basic ( … )` reuses `restCallMapEntry` |
| `mdl/executor` | handlers, `describe` (round-trippable), the String-constant check, version gate 11.18.0 for writes |
| `mdl/catalog` | `catalog.authentications` view, objects-view row, constant references from the document (`show callers of` a constant finds it) |
| `mdl/grammar/domains/MDLMicroflow.g4`, visitor, `mdl/backend/modelsdk` microflow codec | `get authentication data` activity: read and write `Authentication$GetAuthenticationDataAction` (gotchas 5 and 6); `describe` |
| `modelsdk/meta/system_module.go` | `System.AuthenticationData` and its three associated entities, **measured** from an 11.18 `model.mdp` (gotcha 7) |
| `mdl/catalog` | the activity's document reference (`show callers of AuthDoc.AuthExample2` finds the microflow) |
| `sdk/versions/mendix-11.yaml` | `authentication_document` and `get_authentication_data`, both `min_version: "11.18.0"` |
| `cmd/mxcli` syntax topic, `docs-site`, `MDL_QUICK_REFERENCE.md`, CHANGELOG | user docs |

### Phase 2: consumers

1. ~~Send Email with `Authentication: Module.Document`.~~ Done. Studio Pro 11.18
   writes an `AuthenticationDocumentConfig` with `OptForAuthDocument: true`
   (TestApp `AuthDoc.SendMail`). A document that does not exist is CE1613 at the
   Send Email activity, as at Get Authentication Data.
2. ~~The authorization-code detail type.~~ Not offered by Studio Pro 11.18 (gotcha 3),
   so there is nothing to write. Revisit if a later version offers it.

## Version Compatibility

- **Read**: any version. A project that has no authentication documents lists
  none.
- **Write**: refused below 11.18.0, the only measured version, and the one where
  the feature is visible in Studio Pro. The gate is the `sdk/versions` entry. The
  type floors in the write path cannot be the gate: they come from an older
  mendixmodelsdk.
- **Beta**: the feature is beta in 11.18, so the stored shape may change in a
  later release. The nightly 11.18 job and a later TestApp re-measurement are the
  check.

## Test Plan

- **Codec**: decode both TestApp units. `Scopes` reads as `["scope1", "scope2"]`.
  Re-encoding gives the same property set. Control: the same assertion on the
  generated type alone fails, which is gotcha 1.
- **Round trip**: on a copy of TestApp, `describe` each document, run the output
  with `exec`, and check that nothing is written (canon elision), with a control
  statement that does change a value.
- **Create**: create both shapes in a fresh 11.18 project, then `mx check` (0
  errors). Open it in Studio Pro and confirm the document editor shows the values.
- **Check**: a missing constant and a non-String constant are each refused. The
  `mx check` code is recorded.
- **Activity**: `describe microflow AuthDoc.Microflow` prints
  `$AuthenticationData = get authentication data AuthDoc.AuthExample2;`
  instead of the unsupported comment. Running it back on the TestApp copy writes
  nothing. A new microflow with the activity passes `mx check` with 0 errors.
- **Gate**: `create authentication` and the activity on an 11.17 project are
  refused.
- `mdl-examples/doctype-tests/authentication.mdl` for `make check-mdl`.

## Open Questions

1. ~~**Send Email shape.**~~ Settled by TestApp `AuthDoc.SendMail`: an
   `AuthenticationDocumentConfig` naming the document, `OptForAuthDocument: true`.
2. **The result entity.** `System.AuthenticationData` is inferred from the
   modeler's strings. Its attributes and associations have to be measured from
   an 11.18 `model.mdp` before `$AuthenticationData/...` can be checked.
3. ~~**Authorization-code details.**~~ Settled: Studio Pro 11.18 offers only Basic
   and client credentials (gotcha 3).
4. **Unset references.** What does Studio Pro store for an OAuth reference left
   empty? Assumed `""`. Partly settled in Phase 1: `TenantId` is **not** optional.
   An mxcli-written client-credentials document without it fails `mx check` 11.18
   with CE0166 "The 'Tenant Id' property is required.", so `create` requires
   ClientId, ClientSecret, TenantId and TokenEndPoint. Audience, ProviderName and
   WellKnownEndPoint left empty pass `mx check`.
