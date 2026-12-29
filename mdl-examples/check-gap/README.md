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

## Fourth sweep: f75–f98, MxBuild 11.16.1, 2026-12-01

Fixtures for integrations, JavaScript actions, nanoflow restrictions, snippets, data sources and
entity access. Numbers 79 and 95 were drafts dropped before measuring. Rows here passed `check -p`
while `mx check` rejected the written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f75 | an import mapping putting a JSON string (`"three"`) into an Integer attribute | CE6099 the schema type is not compatible with the attribute (CE5015 before ako/mxcli#2714) | — now `check`: MDL127
| f76 | an import mapping naming an attribute the entity does not have | CE1613 | — now `check`: MDL127
| f77 | an export mapping putting an Integer attribute into a JSON string value | CE0227 (CE5015 before ako/mxcli#2714) | — now `check`: MDL127
| f78 | `import from mapping` fed an object instead of a String or file document | CE0239 | — now `check`: MDL128
| f80 | a published REST service path starting with `/` | CE3471 | — now `check`: MDL129
| f81 | a published REST operation path `{id}` with no `$id` microflow parameter | CE1613 | — now `check -p`
| f82 | two published REST operations with the same method and path | CE0358 conflicting path | — now `check`: MDL129
| f83 | `call javascript action` in a microflow | CE0009 not supported in microflows | — now `check`: MDL126
| f84 | a JavaScript action argument of the wrong type | CE0117 | — now `check -p`
| f85 | a JavaScript action call leaving out a parameter | CE0115 | — now `check -p`
| f89 | a snippet call passing an object of another entity | CE0115 | — now `check -p`
| f91 | a data grid with a database source on a non-persistent entity | CE8812 not persistable | — now `check -p`
| f92 | a list view with a database source on a non-persistent entity | CE8812 | — now `check -p`
| f93 | a database `retrieve` of a non-persistent entity | CE0056 | — now `check -p`

f75 and f77 were controlled: the same mappings with matching types (`"age": 3` into an Integer, or
`"three"` into a String) build clean.

Measured with f80–f82: a resource name starting with `/` (CE0357) and a resource declared twice
(CE0331) — now `check`: MDL129. Two operations whose paths differ only by a trailing slash or a path
parameter's name conflict (CE0358); a path parameter must name a microflow parameter exactly, case
included (CE0352). A workflow's outcomes must be exactly the result's values (CE6686): true and false,
or each enumeration value and `''` — now `check -p`.

Check and exec disagreed on f88 (a snippet call leaving out the snippet's parameter): `check -p`
passed it, `exec` refused it when it built the page. `check -p` now refuses it too, in exec's words.

Already refused by `check -p`: f86 (a Java action in a nanoflow), f90 (a data grid column on a missing
attribute), f96 (a duplicate enumeration value), f97 (an attribute named like an association). Build
clean, so no gap: f87 (an XPath function in a nanoflow retrieve), f94 (an entity-access write grant
on an AutoNumber), f98 (`commit` of a non-persistent object in a nanoflow).

## Fifth sweep: f99–f125, MxBuild 11.16.1, 2026-12-02

Fixtures for calculated attributes, validation rules, list operations, file downloads, input
widgets, data grid constraints, menus, user task pages, view entities, indexes and page
parameters. Numbers 103, 106, 107, 109, 118, 121 and 122 were drafts dropped before measuring:
`check` already refused them, or (122, sorting by an association) MDL has no spelling for them.
Rows here passed `check -p` while `mx check` rejected the written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f104 | `add` of an object of another entity to a list | CE0117 | — now `check`: MDL130
| f105 | `union` of lists of two unrelated entities | CE0024 not (a specialization of) the type | — now `check`: MDL130
| f108 | `download file` of an object that is not a System.FileDocument | CE0480 | — now `check`: MDL130
| f110 | a database `retrieve` sorted by an attribute the entity does not have | CE1613 | — now `check -p`
| f114 | a data grid XPath constraint comparing an Integer attribute with a string | CE0161 error in XPath constraint | — now `check -p`
| f117 | a view entity whose OQL selects an attribute the entity does not have | CE0174 error in OQL query | — now `check -p`
| f119 | an index on a calculated attribute | CE0083 | — now `check`: MDL131

Check and exec disagree on four, which `check -p` passes and `exec` refuses:

| fixture | mistake | exec |
|---|---|---|
| f99 | a calculated attribute on a non-persistent entity | calculated attributes need a persistent entity | — now `check`: MDL131
| f100 | a calculated attribute whose microflow takes another entity | the calculation microflow's parameter type | — now `check`: MDL131
| f120 | `change` of a list variable | validation errors | — now `check`: MDL130
| f125 | a calculated attribute naming a microflow the script creates later | microflow not found | — now `check`: MDL131

f125 is the natural order for a calculated attribute, whose microflow takes the entity: the entity
must exist first, so the attribute has to be added afterwards with `alter entity … add attribute`.

Already refused by `check -p`: f111 (a `create` member of the wrong type), f112 (a date picker on an
Integer), f113 (a combo box on a Decimal), f115 (a menu item opening a page that takes a parameter),
f116 (a user task page for another entity), f124 (a Decimal assigned to an Integer attribute).
Build clean, so no gap: f101 (a range rule on a String attribute), f102 (a regex rule on an Integer
attribute), f123 (a page parameter that is a list).

Measured with the fixes: a view entity column declared `String(100)` over a `String(10)` source attribute
is CE6770 "View Entity is out of sync with the OQL Query." — now `check -p`, which types a column over a
script-declared or inherited source attribute and requires an exact match. OQL
member names are case-sensitive (`i.name` for an attribute `Name` is CE0174), which the view entity check
relies on.

## Sixth sweep: f131–f144, MxBuild 11.16.1, 2026-12-02

Fixtures for list `contains` / `equals`, aggregates, flow return types, navigation and menu
microflows, workflow outcomes and due dates, microflow access, widget names, validation feedback,
association values and page arguments. Numbers 126–130 and 145 were drafts dropped before measuring:
`check` already refused them (a template placeholder without a parameter, a zero scheduled-event
interval, `on error continue` / `rollback` in a nanoflow, an enumeration default that is no value).
Rows here passed `check -p` while `mx check` rejected the written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f131 | `contains` of an object of another entity than the list's | CE0024 not (a specialization of) the type | — now `check`: MDL130
| f133 | a microflow returning a list of another entity than it declares | CE0117 | — now `check`: MDL130
| f135 | a navigation home microflow that takes a parameter | CE0528 navigation microflows take no parameters | — now `check`: MDL123
| f137 | a workflow decision with the same outcome twice | CE6686 outcomes do not match | — now `check`: MDL-WF24
| f138 | a workflow due date that is a String | CE0117 | — now `check -p`
| f141 | `equals` of lists of two unrelated entities | CE0024 | — now `check`: MDL130
| f142 | validation feedback on a String variable (`$S/Name`) | the project cannot be loaded: "'Name' is not a valid AttributeIdentifier" | — now `check`: MDL118, and exec refuses it
| f144 | `show page` without the argument the page requires | CE0115 | — now `check -p`

f142 is the worst kind: `exec` writes a validation feedback whose attribute reference MxBuild cannot
even load, so the project no longer opens.

Already refused by `check -p`: f134 (a menu item calling a microflow that takes a parameter), f143 (an
association set to an object of another entity); by `check` and `exec`: f132 (`sum` over an
enumeration attribute), f136 (a user task with the same outcome twice), f139 (`grant execute on
microflow` naming a nanoflow), f140 (two widgets with one name).

Measured with the fixes: a nanoflow set as a Responsive (web) profile's home passes `check -p` and is
refused by `exec` ("a web profile's home is a page or a microflow") — now `check -p`, which asks exec's own
profile-clause check.

## Seventh sweep: f146–f167, MxBuild 11.16.1, 2026-12-19

Fixtures for entity access, user and demo roles, published OData, business events, nanoflow
`synchronize`, snippet cycles, log nodes, Java action arguments and enumeration comparisons. Numbers
154 and 162–164 were drafts dropped before measuring: `check` already refused them, or (163) MDL has no
spelling for them; 155 and 156 (business events) were written without the operation every message
needs, so `exec` refused them for that and measured nothing. Rows here passed `check -p` while
`mx check` rejected the written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f151 | a published OData entity that is non-persistent, read from the database | CE6603 'Read from database' is not supported | — now `check -p`
| f152 | a published OData entity exposing an attribute it does not have | CE1613 | — now `check -p`
| f153 | one entity published twice in one OData service | CE0304 already published; CE7035 / CE7036 same exposed name | — now `check -p`
| f157 | `synchronize` of a String variable in a nanoflow | CE6789 should be an object or a list | — now `check`
| f158 | a snippet that calls itself | CE0534 a cycle was found | — now `check`
| f159 | a `log` whose node is an Integer | CE0117 | — now `check`
| f160 | a Java action object parameter given a list | CE0117 | — now `check`

Already refused by `check -p`: f149 (a user role naming a module role that does not exist), f150 (a demo
user with a user role that does not exist), f161 (a nanoflow retrieve sorted by a missing attribute),
f166 (a comparison with an enumeration value that does not exist), f167 (`create System.User` with a
member it does not have); by `check` and `exec`: f165 (`grant execute` to a module role that does not
exist). Build clean, so no gap: f146 (an access rule granting write without read), f147 (an XPath access
rule on a non-persistent entity), f148 (create and delete rights on a non-persistent entity).

## Eighth sweep: f168–f197, MxBuild 11.16.1, 2026-12-21

Fixtures for workflows, scheduled events, runtime settings, published and consumed REST, JSON
structures, export mappings, page expressions and business events. f191 (a business event subscriber
with the wrong parameter) was dropped: without the Business Events Marketplace module MxBuild reports
only the missing module for the service, which masks it. Rows here passed `check -p` while `mx check`
rejected the written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f168 | a workflow boundary timer whose delay is an Integer | CE0117 | — now `check -p`
| f169 | a user task targeting microflow returning a list of another entity than System.User | CE5012 | — now `check -p`
| f170 | a `call workflow` activity whose sub-workflow has another context entity | CE0117 | — now `check -p`
| f178 | a before-shutdown microflow with a parameter and a return value | CE0143 no parameters; CE0144 return nothing | — now `check -p`
| f181 | a published REST GET whose microflow takes an entity, read as a body | CE0351 GET cannot have a body; CE6541 needs an import mapping | — now `check -p`
| f182 | a consumed REST operation path with `{id}` and no such parameter | CE7056 undefined parameter | — now `check -p`
| f183 | a consumed REST service whose base URL has no `http://` or `https://` | CE7247 URL invalid | — now `check -p`
| f184 | a JSON structure whose sample is not valid JSON | — `check` passes, `exec` refuses it | — now `check`
| f189 | a business event service in a project without the Business Events module | error (no code), module not found — now `check -p` (MDL-BE05) |
| f190 | a business event message attribute the entity does not have | error (no code), attribute not present — now `check -p` |
| f193 | a microflow `call workflow` given an object of another entity than the context | CE1827 | — now `check -p`
| f196 | a user task due date that is a String | CE0117 | — now `check -p`
| f197 | a user task name template parameter that is a DateTime | CE0117 | — now `check -p`

Already refused by `check -p`, and the build rejects them too: f171 (a decision outcome twice, CE6686),
f174 (a scheduled event microflow with a parameter, CE7247), f180 (two resources with one name, CE0331),
f185 (an export mapping to a missing attribute, CE1613), f186 (an editable condition that is a String,
CE0117), f187 (a button's microflow call missing an argument, CE1571), f188 (a data grid column naming
a missing attribute, CE1613). Refused by `check` and `exec` alike: f172 (a workflow call microflow
returning a String with Boolean outcomes), f173 (a display placeholder with no parameter), f175
(`HourOfDay: 25`), f176 and f177 (an after-startup microflow returning a String), f192 (a jump to an
unknown activity), f194 (an on-created microflow with the wrong parameters), f195 (a workflow event
handler with the wrong parameters). Build clean, so no gap: f179 (a regular expression that is not a
valid pattern).

## Ninth sweep: f198–f210, MxBuild 11.16.1, 2026-12-22

Fixtures for expression operator types, loop control, microflow-only actions, retrieve sources,
XPath constraints and page sort orders. 46 candidates were measured; 27 were already refused by
`check -p` (or by `exec`, under rules that cite the MxBuild error), and six were clean in MxBuild
(`'x' + 1`, `log` in a nanoflow, removing from the list a loop iterates, an attribute named like its
entity, a page named like a microflow, a page with a String parameter). Rows here passed `check -p` while `mx check` rejected the
written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f198 | `'a' - 1`: arithmetic on a String | CE0117 | — now `check -p`
| f199 | an enumeration attribute compared with another enumeration's value | CE0117 | — now `check -p`
| f200 | `true < false`: ordering Booleans | CE0117 | — now `check -p`
| f201 | `break` outside a loop | CE0025; CE0709 | — now `check`
| f202 | `continue` outside a loop | CE0048; CE0709 | — now `check`
| f203 | `call nanoflow` in a microflow | CE0009 action not supported in microflows | — now `check`
| f204 | a retrieve over an association that starts from a list | CE0019 start point must be an object; CE0136 | — now `check`
| f205 | a retrieve whose `limit` is a String | CE0117 | — now `check -p`
| f206 | a hashed string attribute in an XPath constraint | CE0161 | — now `check -p`
| f207 | XPath `contains()` on an Integer attribute | CE0161 | — now `check -p`
| f208 | an XPath path whose second step is not reachable from the association | CE0161 | — now `check -p`
| f209 | a data grid sorted by an attribute the entity does not have | CE1613 | — now `check -p`
| f210 | a list view sorted by an attribute the entity does not have | CE1613 | — now `check -p`

## Tenth sweep: f211–f222, MxBuild 11.16.1, 2026-12-22

Fixtures for the domain model (indexes, view entities, defaults) and pages (conditions, page
variables, actions, snippet arguments). 66 candidates were written. 42 were already refused by
`check -p`, and one was dropped because MDL cannot spell it (an enumeration key starting with a digit).
Ten were clean in MxBuild: `String(0)`, a reference set with `on delete cascade`, a non-persistent
entity's association stored as a table, `AutoOwner` on a non-persistent entity, a unique Binary
attribute, a text box on a hashed string, `save changes` outside a data view, a layout grid column
with `DesktopWidth: 13`, an empty page title, and a combo box on an enumeration (the control).
One more, a data view whose source is an Integer page parameter, passes `check -p` but `exec`
refuses it ("parameter not found: $N"). Rows here passed `check -p` while `mx check` rejected the
written project — the new backlog:

| fixture | mistake | mx check |
|---|---|---|
| f211 | an index on a non-persistent entity | CE0071 | — now `check`
| f212 | an index that names the same attribute twice | CE0800 | — now `check`
| f213 | a view entity whose OQL selects from an entity that does not exist | CE0174 | — now `check -p`
| f214 | an AutoNumber attribute whose default is not a whole number | CE7247 | — now `check`
| f215 | a visibility condition that is a String expression (`$currentObject/Name + 'x'`), not a Boolean | CE0117 | — now `check -p`
| f216 | a visibility condition comparing an Integer attribute with a String | CE0117 | — now `check -p`
| f217 | a page variable whose default does not match its type | CE0117 | — now `check -p`
| f218 | an Integer page variable used as a visibility condition | CE0117 | — now `check -p`
| f219 | `open link` reading the address from an Integer attribute | CE7247 | — now `check -p`
| f220 | `create object … then show page` to a page with no parameter for the object | CE7410 | — now `check`
| f221 | a snippet call passing an object of a different entity than the snippet's parameter | CE0115 | — now `check -p`
| f222 | a text box in a gallery bound to an attribute the entity does not have | CE1613 | — now `check -p`

f215 first read `Visible: 'abc'`. A quoted condition is the old spelling that wraps an expression,
so it stored the bare name `abc`, not a String. It was replaced by a real String expression,
measured CE0117 on 11.16.1 and 11.18.0. The fixes for this sweep were measured on MxBuild 11.18.0.

f221's mistake is not the entity. A snippet argument that names a data container (`$dv`) is CE0115
even when the container holds the snippet parameter's entity, because exec stores it as a bare
widget reference. `$currentObject` and the page parameter the container shows are clean. A
gallery's `filter` slot binds to its source as well: an unknown attribute there is CE1613 too.

## Eleventh sweep: f223–f235, MxBuild 11.18.0, 2026-12-23

Fixtures for microflow expressions (if-expressions, constants, enumeration values, `toString`,
arithmetic on `empty` and Booleans), rule calls and testflow asserts. 59 candidates were written.
32 were already refused by `check -p`. 8 more were refused by `check -p` and by `exec` before
MxBuild saw them: an unknown function, an empty enumeration (which MDL cannot spell), a duplicate or
reserved enumeration value, template placeholders without a parameter, `sum … by` a String
attribute, and validation feedback on an unknown attribute. `not 1` does not parse; `not(1)` is
refused by `check -p`. Five were clean in MxBuild: an after-commit handler with `raise error`, a
before-commit handler on a non-persistent entity, an enumeration value with an empty caption, a log
parameter without a placeholder, and a menu item with an empty caption. One, a testflow ending
`return 1;`, is clean in MxBuild but refused by `check` (MDL004): a testflow returns nothing, so the
value has nowhere to go. Each gap below also passes `check --references`. Each has a clean control
measured beside it: an if-expression on a comparison, numeric branches mixed into a Decimal, a known
constant and enumeration value, `toString` of a constant and of an Integer, a comparison with
`empty`, a rule given its own entity, an assert on a comparison, and `1 + 1`.

| fixture | mistake | mx check |
|---|---|---|
| f223 | an if-expression whose condition is an Integer | CE0117 | — now `check -p`
| f224 | an if-expression whose branches are an Integer and a String | CE0117 | — now `check -p`
| f225 | a constant that does not exist | CE1613 | — now `check -p`
| f226 | an Integer constant assigned to a String variable | CE0117 | — now `check -p`
| f227 | an enumeration value of an enumeration that does not exist | CE1613 | — now `check -p`
| f228 | `toString` of an object | CE0117 | — now `check -p`
| f229 | `empty + 1` | CE0117 | — now `check`
| f230 | `true + 1` | CE0117 | — now `check`
| f231 | a rule call passing an object of another entity | CE0117 | — now `check`
| f232 | a rule call leaving out the rule's parameter | CE0115 | — now `check`
| f233 | a rule call naming a parameter the rule does not have | CE1613 | — now `check`
| f234 | a testflow `assert` on a String | CE0117 | — now `check -p`
| f235 | a testflow `assert` on an Integer attribute | CE0117 | — now `check -p`

## Twelfth sweep: f236–f244, MxBuild 11.18.0, 2026-12-23

Fixtures for validation-feedback templates, `$currentObject` outside an expression that has one, and
list-operation arguments. 69 candidates were written. 34 were already refused by `check -p`: attribute
and constant defaults of the wrong type (an unknown enumeration value, `'maybe'` for a Boolean, a
Decimal for an Integer), wrong argument types to built-in functions, `not` / `and` / `mod` / `div` on
the wrong kinds, a show-message parameter that is not a String, an attribute set to a list, a commit
or delete of a String, a loop over an object, widgets on the wrong attribute type (a check box on a
String, a text area on an Integer, radio buttons on a String, a drop-down on an Integer), an Integer
`Editable:`, a caption placeholder with no parameter, a before-commit handler returning a String,
`raise error` outside an error handler, an unknown token, and `maximum` over a Boolean or a String.
5 more were refused by `check -p` and by `exec` before MxBuild saw them: a delete button outside a
data container, a non-persistent entity extending a persistent one, a negative String length, an
enumeration value starting with a digit, and a reference set from a persistent entity to a
non-persistent one. Three were written with the wrong syntax and re-measured in their right spelling
(`cast` outside a type split cannot be spelled, so it was dropped). Four were clean in MxBuild:
`$latestError` outside an error handler, a save button outside a data container, a layout-grid column
of width 13, and a range rule whose minimum exceeds its maximum. One, `return 1;` in a microflow with
no return type, is clean in MxBuild but refused by `check` (MDL004), as the testflow form was in the
eleventh sweep. Each gap below also passes `check --references`. Each has a clean control measured
beside it: a validation-feedback parameter that is a String or `toString(…)` of an Integer, a
`filter` on a comparison, `range` with Integer literals and with an Integer variable, and `maximum`
over an Integer.

| fixture | mistake | mx check |
|---|---|---|
| f236 | a validation-feedback template parameter that is an Integer attribute | CE0117 | — now `check -p`
| f237 | a validation-feedback template parameter that is a Decimal attribute | CE0117 | — now `check -p`
| f238 | `$currentObject` in a microflow | CE0109 | — now `check`
| f239 | `$currentObject` in a nanoflow | CE0109 | — now `check`
| f240 | `$currentObject` in a rule | CE0109 | — now `check`
| f241 | a `filter` predicate that is an Integer attribute | CE0117 | — now `check -p`
| f242 | a `range` offset that is a String | CE0117 | — now `check -p`
| f243 | a `range` amount that is a String | CE0117 | — now `check -p`
| f244 | a `range` offset that is a Decimal | CE0117 | — now `check -p`

## Thirteenth sweep: f245–f255, MxBuild 11.18.0, 2026-12-24

Fixtures for list operations and changes on the wrong shape, aggregate and reduce expressions, message
texts, page URLs and page bindings. 48 candidates were measured; an `equals` validation rule was
dropped because MDL cannot spell one. 22 were already refused by `check -p`: intersect, subtract and
contains across entities, `tail` and `count` of an object, removing an object of another entity, a
`sum` over a String expression, a rollback of a String, assigning a microflow call that returns
nothing, an unknown Java action, a String for a DateTime, String and Long defaults that do not fit, a
default from another enumeration, a date picker on a Boolean, a combo box on a String, a visibility
comparing a String with an Integer, a list view text box on another entity's attribute, a list of an
unknown entity, a loop variable reusing a parameter's name, a loop over a `retrieve … first`, and an
Integer log message. 7 more were refused by `check -p` and by `exec`: `average` over a Boolean, a
rollback of a list, `close page 0`, an unknown microflow, a text box outside a data container, a
`while` on an Integer, and a `change` on a list. Five were clean in MxBuild: `union` of a list with an
object, `clear` and `add` on an object, an after-commit handler on a non-persistent entity, and a
retrieve over an association from its child end. f254 is a different kind of gap: `check -p` passes it
and `exec` refuses it ("parameter not found: $S"), so the script fails only when it is run. Each gap
below also passes `check --references`. Each has a clean control measured beside it: `set` with a
list of the same entity, `all` on a comparison, a `reduce` whose initial value matches, `count`
returned as the Integer, a URL naming a declared parameter and a URL with none, a dynamic-text
parameter that is an attribute, a button passing an object of the page's entity, a String
show-message text and validation-feedback message (and `toString(…)`), an entity page parameter as a
data source, and a range rule on an Integer attribute.

| fixture | mistake | mx check |
|---|---|---|
| f245 | `set` a list to a list of another entity | CE0117 — now `check` |
| f246 | `all` whose predicate is an Integer attribute | CE0117 — now `check -p` |
| f247 | a `reduce` whose initial value is a String and whose type is Integer | CE0117 — now `check -p` |
| f248 | returning a list from a microflow that returns an Integer | CE0117 — now `check` |
| f249 | a page URL naming a parameter the page does not have | CE5603 CE5606 — now `check` |
| f250 | a dynamic-text parameter that is an object | CE1613 — now `check` |
| f251 | a button showing a page with an object of another entity | CE1571 — now `check` |
| f252 | a show-message text that is an Integer | CE0117 — now `check -p` |
| f253 | a validation-feedback message that is an Integer attribute | CE0117 — now `check -p` |
| f254 | a data view whose source is a String page parameter | — (`exec` refuses) — now `check` |
| f255 | a range rule with Integer bounds on a DateTime attribute | CE7247 — now `check` |

## Fourteenth sweep: f256–f263, MxBuild 11.18.0, 2026-12-25

Fixtures for expression functions with the wrong argument types, variables used where they are not in
scope, nanoflow-only restrictions, reserved variable names, invalid attribute names, and wrong-kind
values in lists and changes. 48 candidates were measured. Two more were dropped before measuring,
because MDL cannot write them: a `case` on an Integer, and sorting a list by an association. 30 were
already refused by `check -p`: `addDays`, `formatDateTime`, `length`, `substring`, `round`,
`parseInteger`, `daysBetween`, `contains` and `replaceAll` with the wrong argument types or counts,
a DateTime compared with an Integer, `commit` and `delete` of a String, a loop variable used after
its loop, returning a String from a Boolean flow, a `case` branch from another enumeration,
`raise error` outside an error handler, Boolean and Integer constants with a default that does not
fit, a text box on a Boolean, a check box on a String, radio buttons and a text area on an Integer,
`find` comparing an Integer with a String, a list as a log message, a String concatenated with an
object, `not` on an Integer, `and` with a String, a DateTime minus a String, a Decimal `mod` a
String, and creating an object with an unknown attribute. 5 more were refused by `check -p` and by
`exec`: `weekday` of a String, a generalization cycle, a persistent entity extending a
non-persistent one, two entities whose names differ only in case, and an association named like an
entity. 5 were clean in MxBuild: a log message and `[%BeginOfCurrentDay%]` in a nanoflow, a page
title with a placeholder no parameter fills, an entity named after its module, and two parameters
whose names differ only in case. Each gap below has a clean control measured beside it except f258:
a loop over a list, a variable declared before the `if`, a variable declared and used in each
branch, a parameter named `User`, an attribute named `_abc1`, adding an object of the list's entity,
`isNew` on an object, and an association set to an object. The control tried for f258 used
`$currentSession` in a microflow and failed for another reason (`toString` of an object), so f258 has
none yet.

Measured beside the fixtures, and covered by the same fixes: `$currentUser` in a nanoflow (CE0109),
a parameter named `latestError` and a variable declared as `$currentUser` (CE0110), an attribute named
`"a-b"` (CE7247), and `isNew` on a list (CE0117).

| fixture | mistake | mx check |
|---|---|---|
| f256 | `loop` over an Integer | CE0100 — now `check` |
| f257 | a variable declared in one `if` branch and returned after the `if` | CE0108 — now `check` |
| f258 | `$currentSession` in a nanoflow | CE0109 — now `check` |
| f259 | a parameter named `currentUser` | CE0110 — now `check` |
| f260 | an attribute named `"1abc"` | CE7247 — now `check` |
| f261 | adding an object of another entity to a list from `create list of` | CE0117 — now `check` |
| f262 | `isNew` on a String | CE0117 — now `check` |
| f263 | `change` setting an association to a String | CE0117 — now `check -p` |

## Fifteenth sweep: f264–f271, MxBuild 11.18.0, 2026-12-26

Fixtures for entity access rules, expression functions not yet tried, message templates, `cast` and
`split type`, attribute and constant defaults, inherited attribute names, and buttons outside a data
container. 54 candidates were measured; one more was dropped before measuring, because it held no
mistake. 26 were already refused by `check -p`: Integer, Long, Boolean, DateTime and enumeration
attribute defaults that do not fit, a String default longer than the attribute, a Decimal constant
with a text default, an association from an entity to itself owned by both, a combo box on a Long,
a dynamic text parameter naming an unknown attribute, `formatDecimal`, `toUpperCase`, `parseDecimal`,
`urlEncode`, `abs`, `pow`, `dateTime`, `secondsBetween` and `toLowerCase` with the wrong argument
types or counts, `div` by a String, a DateTime plus a Decimal, retrieve XPath comparing a String with
an Integer and an enumeration with an unknown value, an `if` on a String literal, an inline `if` on an
Integer, and `find` on an object. 8 more were refused by `check -p` and by `exec`: an attribute named
like an inherited one (from `System.User` and from a module entity), granting a microflow and a page
to another module's role, a delete button outside a data view, a log message and a message with a
placeholder no parameter fills, and `set` of a parameter. 8 were clean in both: a String constant
with an Integer default, granting an entity to another module's role, an empty page title, a save
button outside a data view, radio buttons on a Boolean, a call naming an argument twice, a String
plus an Integer, and `length` of a list.

4 were refused by `check -p` and built clean. Three are access-rule XPath (a String compared with an
Integer, an Integer with a string, an unknown function): the project has security off, and with
security set to production MxBuild refuses all three as CE0161, so `check` is right. The fourth,
`return 1` in a microflow without a return type, is MDL004 by design: the value has nowhere to go.

Each gap below has a clean control measured beside it: a button passing `$currentObject/Qty` to the
Integer parameter and `$currentObject` to an object parameter, `trim` of an attribute, a `cast` as
the first statement of a `split type` branch, `split type` on an object, sorting by an attribute and
by an association path, `count` of a list, two distinct module roles, and granting the association
on its FROM entity.

Measured beside the fixtures, and to be covered by the same fixes: the f264 button calling a
microflow (CE0117), `trim` of a list (CE0117), `split type` on an Integer (CE0088) and `count` of an
Integer (CE0013).

| fixture | mistake | mx check |
|---|---|---|
| f264 | a button passing `$currentObject` to a nanoflow's Integer parameter | CE0117 — now `check -p` |
| f265 | `trim` of an object | CE0117 — now `check -p` |
| f266 | `cast` that does not directly follow a `split type` | CE0030 — now `check` |
| f267 | `split type` on a String | CE0088 — now `check` |
| f268 | `retrieve … sort by` an association | CE1613 — now `check -p` |
| f269 | `count` of a String | CE0013 — now `check` |

Check and exec disagree on two, which `check -p` passes and `exec` refuses:

| fixture | mistake | exec |
|---|---|---|
| f270 | two module roles whose names differ only in case | module role already exists — now `check` |
| f271 | a grant naming an association on the entity it points to | the entity has no such member — now `check -p` |

## Sixteenth sweep: f272–f281, MxBuild 11.18.0, 2026-12-27

Fixtures for workflow activities, nanoflow restrictions, `show page` and `call microflow` arguments,
list operations, enumeration and constant defaults, scheduled events, indexes and associations, and
retrieve XPath. 53 candidates were measured; one more was dropped before measuring, because MDL cannot
write it (an enumeration with no values). 18 were already refused by `check -p`: Integer, DateTime and
Boolean constants with a default that does not fit, an attribute default from another enumeration, a
`union` of two entities' lists, `filter` comparing a String with an Integer, an index on an unlimited
String, a view entity selecting from an unknown entity, a nanoflow `show page` with an object of
another entity, `$currentUser` in a nanoflow XPath, a `show page` with a missing, an extra and a
primitive argument, a `call microflow` passing an object to an Integer and missing a required
argument, a scheduled event whose microflow takes a parameter, and retrieve XPath through an
association from the wrong end and comparing a Boolean with a string. 15 more were refused by
`check -p` and by `exec`: sorting a list by an unknown attribute, `contains` and `find` in the
ambiguous call form, `sum` of a String, `average` of a Boolean, associations linking a persistent and
a non-persistent entity, a Java action and a REST call in a nanoflow, minute 60 in a scheduled event,
and a workflow calling a microflow with an unknown parameter, jumping to an unknown activity, calling
a workflow with another context entity, deciding on a String, and a user task page without a task
parameter. 8 were clean in both: an empty enumeration caption, `range` with a negative offset, a log
message, a `commit` of a list and a microflow call in a nanoflow, `count` of a retrieved list in a
nanoflow, using an Integer result as a String operand, and retrieve XPath comparing a DateTime with a
string.

One candidate was refused by `check -p` and built clean: an index on an attribute the entity does not
have. One more is discarded: a workflow whose called microflow was created before its parameter's
entity, which `exec` refused for that reason and not for the mistake under test.

f279 was first measured as `wait for timer T1 'abc'`, the deprecated string form, which
`fmt --upgrade` rewrites to the bare expression `abc`. The fixture is the timer set to a number
instead, measured beside the controls (CE0117). f272 is written in the canonical `sort $A by …` form
and was re-measured that way (CE1613).

Each gap below has a clean control measured beside it: a list sorted by an attribute, `head` of a
list, a call passing an object to an object parameter and a list to a list parameter, a scheduled
event naming a microflow, a workflow call passing `$WorkflowContext/Q` to the Integer and
`$WorkflowContext` to an object parameter, a parallel split with two paths, a timer of
`addHours([%CurrentDateTime%], 1)`, a persistent workflow context, and XPath with a declared variable
and with a parameter.

Measured beside the fixtures, and to be covered by the same fixes: a workflow call passing a String
attribute to an Integer parameter (CE0117).

| fixture | mistake | mx check |
|---|---|---|
| f272 | `sort` of a list by an association | CE1613 — now `check -p` |
| f273 | `head` of a String | CE0097 — now `check` |
| f274 | `call microflow` passing a list to an object parameter | CE0117 — now `check -p` |
| f275 | `call microflow` passing an object to a list parameter | CE0117 — now `check -p` |
| f276 | a scheduled event naming a nanoflow | CE1613 — now `check` |
| f277 | a workflow `call microflow` passing `$WorkflowContext` to an Integer parameter | CE0117 — now `check -p` |
| f278 | a parallel split with one path | CE1845 — now `check` |
| f279 | `wait for timer` set to a number | CE0117 — now `check -p` |
| f280 | a workflow context entity that is non-persistent | CE1860 — now `check -p` |
| f281 | retrieve XPath with an undefined variable | CE0109 — now `check` |

## Seventeenth sweep: f282–f288, MxBuild 11.18.0, 2026-12-28

Fixtures for microflow returns, Java action results, page URLs, navigation pages, `dateTime`
arguments and button microflow arguments. 75 candidates were measured. 55 were already refused by
`check -p`, among them:
- `break` and `continue` outside a loop;
- `while`, `if` and a page visibility on an Integer or a String;
- `change`, `create`, `commit`, `delete` and `rollback` given the wrong kind of value;
- an unknown attribute in `change` or in a widget, and check box, date picker, combo box, radio button
  and text area widgets bound to the wrong type;
- attribute defaults that do not fit, a default enumeration value that does not exist, an enumeration
  compared with another, and an enumeration set from a String;
- a rule returning a String, and calculated attributes and event handlers with the wrong return type
  or entity;
- `subtract` and `intersect` of two entities' lists, and `sum` of a Boolean;
- Java action calls with a String, an object or an unknown parameter;
- two pages with one URL, a snippet call missing its parameter, and a list view whose microflow
  returns one object;
- an association named like an attribute, an access rule on an unknown attribute, and a constant
  in retrieve XPath.

13 were clean in both:
- `add` to a String and `remove` from an object;
- a String constant with a number as its default;
- layout grid columns wider than 12;
- a URL parameter that is a String;
- `close page` in a microflow, and `show page` from a scheduled event's microflow;
- an empty log node and a String of length 0;
- an over-precise Decimal, an Integer literal past 32 bits, and division by a zero literal.

Each gap below has a clean control measured beside it: a microflow returning a list as a list, a
Java action result into a Boolean, URLs `a-b_c.d` and `a/b`, a not-found page and a home page without
parameters, `dateTime(2024, 12, 1)`, and a button passing `$currentObject` to a microflow on its own
entity.

Measured beside the fixtures, and to be covered by the same fixes:
- `dateTime(2024, 1, 32)` (CE0117);
- a button passing a page parameter of another entity to a microflow (CE0115 "The arguments that are
  passed to microflow 'Sp.MO' do not match the expected parameters and need to be refreshed.").

| fixture | mistake | mx check |
|---|---|---|
| f282 | returning a list from a microflow that returns an object | CE0117 — now `check` |
| f283 | a Java action's Boolean result set into a String variable | CE0117 — now `check -p` |
| f284 | a page URL with a space | CE0563 — now `check` |
| f285 | a not-found page with a parameter | CE0529 — now `check` |
| f286 | a home page with a parameter | CE0529 — now `check` |
| f287 | `dateTime` with month 13 | CE0117 — now `check` |
| f288 | a button passing `$currentObject` to a microflow on another entity | CE0117 — now `check -p` |

## Eighteenth sweep: f289–f298, MxBuild 11.18.0, 2026-12-29

Fixtures for expression functions and paths, gallery columns, inheritance, access rules,
microflow and nanoflow returns, and workflow due dates. 69 candidates were measured. 44 were already
refused by `check -p`, among them:
- `substring`, `formatDateTime`, `round`, `addDays`, `daysBetween`, `replaceAll`, `max`, `abs`,
  `pow`, `urlEncode`, `isNew`, `formatDecimal` and `trimToDays` given the wrong type, and `random`
  given an argument;
- function results put where another type goes, `not` and `and` on an Integer, a String compared
  with a number or subtracted, and an `if` whose branches differ;
- a log template with an unused or a zero placeholder, and `commit … on error continue`;
- an unknown data grid column or list view XPath attribute, a String editable condition, and a
  snippet call passing an object of another entity;
- an index on a calculated attribute, a calculated or autonumber attribute on a non-persistent
  entity, and a self association owned by both;
- a reserved constant name, an unknown module role in a user role, and a page shown from a
  nanoflow without its parameter;
- a list returned from a microflow that returns an object, and a String literal as a user task due
  date.

14 were clean in both:
- a dynamic text with an Integer content, an empty page title and an empty button caption;
- `continue` inside an `if` in a loop, and a show message with an unused parameter;
- an enumeration value starting with `_`, an attribute named like its entity, and an invalid regular
  expression;
- a scheduled event with interval 0;
- a nanoflow retrieve with `contains`, `change … refresh`, and `count` of a created list;
- create and delete access on a non-persistent entity, and an empty workflow display.

Each gap below has a clean control measured beside it: gallery columns 12, `toString` of an
Integer, `dateTime(2024, 1, 1, 23)`, `$I/Name` on an object, `getCaption` of an enumeration, an
entity extending another, an access rule on a non-persistent entity without XPath, a microflow and a
nanoflow returning a list as a list, and a due date of `addDays([%CurrentDateTime%], 1)`.

Measured beside the fixtures, and to be covered by the same fixes:
- gallery columns 13 (mxbuild reports "Desktop items must be a number between 1 and 12");
- `dateTime(2024, 1, 1, 1, 60)`, `$N/Name` on an Integer and `getCaption` of an Integer (CE0117).

Left out: `getKey($S)` into a String fails CE0117, but so does `getKey($I)`, so the String
argument is not shown to be the cause.

| fixture | mistake | mx check |
|---|---|---|
| f289 | a gallery with `desktopcolumns: 0` | Error — now `check` |
| f290 | `toString` of a list | CE0117 — now `check -p` |
| f291 | `dateTime` with hour 25 | CE0117 — now `check` |
| f292 | an attribute path on a String variable | CE0117 — now `check` |
| f293 | `getCaption` of a String | CE0117 — now `check` |
| f294 | an entity extending itself | CE0082 — now `check` |
| f295 | an access rule XPath on a non-persistent entity | CE0006 — now `check -p` |
| f296 | returning an object from a microflow that returns a list | CE0117 — now `check` |
| f297 | returning a list from a nanoflow that returns an object | CE0117 — now `check` |
| f298 | a user task due date that is a bare unknown name (`tomorrow`) | CE0117 — now `check -p` |
