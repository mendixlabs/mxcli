# check-gap: broken-script fixtures for the check-vs-Mendix parity harness

Each `fixtures/fNN_*.mdl` is a small script that `mxcli exec --no-check` writes
happily but a Mendix checker rejects (or, for `f10`, accepts: a neutral control).
`fixtures/00_base.mdl` creates the module the fixtures build on and is prepended
to each. See `docs/11-proposals/PROPOSAL_check_diagnostics_catalog.md`
(harvest-against-the-oracle loop).

`run-parity.sh` writes every fixture into a copy of a clean project and prints
the error codes reported by `mxcli check -p` (pre-write), MxBuild `mx check`,
and optionally Mendix CLI 2 `mendix check` (a proprietary binary that is never
committed; pass its path). Gated: needs mxbuild, so it is not part of `make test`.

    mxcli setup mxbuild --version 11.16.1
    mxcli new Spike --version 11.16.1 --skip-build --skip-init --theme none \
        --layout none --output-dir /tmp/clean
    mdl-examples/check-gap/run-parity.sh --project /tmp/clean/Spike.mpr \
        --mx ~/.mxcli/mxbuild/11.16.1/modeler/mx [--mendix /path/to/mendix]

A fixture that `mxcli check -p` passes while `mx check` reports a code is a
backlog item. Codes can differ between checkers for the same finding (CE1613 in
mx is CE7710 in `mendix check`), so compare messages when a code differs.

`run-parity.sh` compares what each checker reports for one defect at a time. To see what a
checker HIDES when two defects share a document (MxBuild reports in stages; Mendix CLI 2 does
not), use `scripts/maskmatrix`:

    make mask-matrix ARGS="--project /tmp/clean/Spike.mpr \
        --mx ~/.mxcli/mxbuild/11.16.1/modeler/mx [--mendix /path/to/mendix]"

It writes every defect and every ordered pair into a copy of the project, checks once, and
prints who hides whom, the stages that gives, and what an unresolved reference hides.

## Last run: MxBuild 11.16.1, 2026-11-30

`check -p` (and `check -p --references`) passed each of these while `mx check` rejected it —
the current backlog. `f10`, `f15`, `f17`, `f20`, `f21` and `f23` build clean (no gap); `f09`,
`f11`, `f12`, `f13`, `f19`, `f22` and `f27` are refused by `exec` itself.

| fixture | mistake | mx check |
|---|---|---|
| f14 | an integer constant whose default is `'abc'` | CE0047 invalid value | — now `check`: MDL113
| f16 | `show page` passing an object of another entity to the page parameter | CE0117 | — now `check`: MDL119
| f18 | an index on a `String(unlimited)` attribute | CE0085 | — now `check`: MDL114
| f24 | `change` setting an AutoNumber attribute | CE0852 | — now `check`: MDL115
| f25 | `validation feedback` on an attribute the entity does not have | CE1613 | — now `check --references` and `exec`
| f26 | comparing a DateTime attribute with a string literal | CE0117 | — now `check`: E018
| f28 | `head()` of an object, not a list | CE0097 | — now `check`: MDL117
| f29 | `delete` of a String variable | CE0041 | — now `check`: MDL118
| f30 | a microflow named `class` (a reserved word) | CE7247 | — now `check`: MDL116

## Second sweep: f31–f50, MxBuild 11.16.1, 2026-11-30

A second round of fixtures (f47, an enumeration value starting with a digit, was dropped:
the parser refuses it). Rows marked `-p` passed `check -p` while `mx check` rejected the
written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f34 | `call microflow` leaving out a parameter | CE0115 arguments do not match the parameters | — now `check -p`
| f37 | XPath comparing an Integer attribute with a string | CE0161 | — now `check -p`
| f40 | an event handler whose microflow takes a String, not the entity | CE7247 parameter should be of type Sp.Item | — now `check`: MDL120
| f41 | a `raise error` before-commit handler whose microflow returns nothing | CE7247 return type should be Boolean | — now `check`: MDL120
| f46 | a Decimal attribute whose default is `'abc'` | CE7247 value must be empty or a number | — now `check`: MDL121
| f48 | `average` over a String attribute (only a deprecation warning) | CE0117 | — now `check -p`

Already refused by `check -p` (and mx agrees): f31, f32, f33, f35, f36, f38, f43, f44, f50;
by `exec` itself: f42, f49. f45 (commit and an XPath retrieve in a nanoflow) builds clean.

Stricter than MxBuild: f39, an access rule whose XPath names an attribute the entity does not
have, is refused by `check -p`, while `mx check` builds it clean — at security level Off, and
also at Prototype with the module role assigned to a user role. A missing *association* there
is CE1613 (measured at Prototype), which is what the check was measured against.

## Third sweep: f51–f73, MxBuild 11.16.1, 2026-11-30

Fixtures aimed at the areas the first two sweeps barely touched: pages, navigation,
workflows, scheduled events, Java actions and nanoflows. Numbers 70 and 74 were drafts dropped
before measuring (a syntax error; a mistake `check` already refused). Rows here passed
`check -p` while `mx check` rejected the written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f51 | `visible:` with an Integer expression | CE0117 | — now `check -p`
| f52 | a list view whose data-source microflow returns a String | CE0551 does not return a list | — now `check -p`
| f53 | a data view whose data-source microflow returns a list | CE0552 does not return an object, CE5012 | — now `check -p`
| f54 | a button passing `$currentObject/Name` to an Integer parameter | CE0117 | — now `check -p`
| f56 | two pages with the same URL | CE5600 URL is conflicting | — now `check`: MDL122
| f57 | a home page that takes a parameter | CE0529 required parameter, cannot be the home page | — now `check`: MDL123
| f58 | a scheduled event whose microflow takes a parameter | CE7247 should not have parameters | — now `check`: MDL124
| f59 | a workflow `call microflow` on a microflow returning String | CE6678 must return Boolean, enumeration or nothing; CE0117 | — now `check -p`
| f60 | a workflow decision on a String | CE0078 should be boolean or enumeration | — now `check -p`
| f62 | a Java action argument of the wrong type (`'abc'` for an Integer) | CE0117 | — now `check -p`
| f67 | `create` setting an association to an object of the wrong entity | CE0117 | — now `check -p`
| f68 | a retrieve over an association from an entity that is not an end of it | CE0020 not connected, CE0136 | — now `check -p`
| f72 | a constant of type Binary | CE0046 invalid data type | — now `check`: MDL125

Already refused by `check -p`: f55 (a checkbox on a String, CE2421), f61 (a user task with no
page), f66 (a path that returns nothing), f71 (a reserved enumeration value) and f73 (`length()`
of an Integer); by `exec` itself: f65 (a REST call in a nanoflow). Build clean, so no gap: f63 (a
Java action call leaving out an argument — mx accepts it), f64 and f69 (`String(0)`).
