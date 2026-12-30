# Built-in Rules

mxcli ships with built-in rules implemented in Go. These rules are fast and always available.

The **lint rules** below run with `mxcli lint`. There is also a separate group of **check-time rules** that run with `mxcli check` — see [Check-time Rules](#check-time-rules-mxcli-check) at the bottom of this page.

## MDL Rules

| Rule | Description |
|------|-------------|
| **MDL001** | Naming conventions -- Checks entity, attribute, and microflow naming patterns |
| **MDL002** | Empty microflows -- Detects microflows with no activities |
| **MDL003** | Domain model size -- Warns when a module has too many entities |
| **MDL004** | Validation feedback -- Checks for proper validation feedback usage |
| **MDL005** | Image source -- Validates image widget source configuration |
| **MDL006** | Empty containers -- Detects container widgets with no children |
| **MDL007** | Page navigation security -- Checks that pages called from microflows have appropriate access rules |

## Quality Rules

| Rule | Description |
|------|-------------|
| **QUAL006** | Required caption without the default language -- A tab page caption (page, snippet or layout) with no text in the project's `DefaultLanguageCode`. MxBuild refuses it with CE4899 "Empty caption. [German, Germany]". Typically left behind by changing the default language after the pages were written. Error. Measured on Mendix 11.14: of the caption kinds tried (page title, group box, buttons, column header, label, dynamic text, title, enumeration value, menu item, message) only the tab page caption is required; page templates and building blocks are not checked |
| **QUAL007** | Unused variable (**off by default**) -- A variable or parameter of a microflow, nanoflow or rule that no expression, XPath constraint or object reference of its flow reads: Studio Pro's CW0094 "Variable '…' is never used". Warning ([details](#qual007-details)) |

## Architecture Rules

| Rule | Description |
|------|-------------|
| **ARCH004** | Multi-context module -- A module with at least a fifth of its clustered documents in each of two or more clusters of the reference graph, so it may hold more than one bounded context: the same list as `mxcli report architecture`'s "Modules that may hold more than one context", from the same code ([details](#arch004-details)) |
| **ARCH005** | Marketplace internal use -- An app document uses a Marketplace module's internals: a document in its Private or Internal folder, or one outside the public folder (USE_ME, Public, API, Examples) of a module that has one ([details](#arch005-details)) |

### ARCH004 details {#arch004-details}

The rule clusters the reference graph the way `refresh catalog communities`
does (lint builds that catalog when this rule is on) and reports a module whose
documents fall into several clusters of at least three documents, each holding
a fifth or more of them. Only the app's own modules count: Marketplace,
`System` and `MxTest` are left out, as in the architecture report, and so are
modules lint is told to skip. There is no size or document-count threshold: one
module is right for an app that is one context. ARCH001–ARCH003 are Starlark
rules; ARCH004 is built in because it shares its decision with the report
(ako/mxcli#2953).

A check that cannot decide says so instead of passing: with no cluster data in
the catalog, or when every cluster has fewer than three documents (a small or
early app), the rule reports, as info, that it did not run. Split modules by
business area while planning (the `bootstrap-app` skill) rather than waiting
for the clusters to show it. To act on a finding, read the report's Bounded
contexts section for which documents form each cluster.

### ARCH005 details {#arch005-details}

What counts as a Marketplace module's public API is not stored in the model
for a module shipped as source. Every document has an export level, but it
stays at its default (`Hidden`) whatever the author meant; in a protected
add-on or solution module the export level is real, and Studio Pro already
refuses a call into a `Hidden` document. So the rule reads the folder
convention module authors follow, and judges each reference from an app module,
navigation or project settings to a document in a Marketplace module:

| Where the document is | Verdict |
|---|---|
| Under a folder named `USE_ME`, `_USE_ME`, `UseMe`, `Public`, `API` or `Examples` | public, not reported |
| Under a folder named `Private` or `Internal` | internal, reported |
| Anywhere else, in a module that has a public folder | internal, reported: the author marked what is public and this is not it |
| Anywhere else, in a module with no public folder | no verdict, not reported |

Case and separators (`_`, space, `-`) in folder names are ignored, and the
outermost folder with one of these names decides. A module with neither kind
of folder (NanoflowCommons, Atlas_Core) is never reported. Entities and
associations are not judged: they live in the domain model, not in a folder.
Marketplace modules using each other are left alone. The convention is the
author's intent, not something Mendix enforces, so the rule is info
(ako/mxcli#2954).

## Performance Rules

| Rule | Description |
|------|-------------|
| **PERF002** | Query per iteration -- A database retrieve, a delete, or a REST, web service, OData or database connector call inside a loop: one round trip per item, the N+1 shape ([details](#perf002-details)) |
| **PERF003** | In-memory aggregation -- An aggregation the microflow does instead of the database: inside a loop, a database retrieve whose list an Aggregate list activity reads (one query per item), or a loop over a database-retrieved list whose body only updates variables declared before it from their own value (every row loaded to compute one number) ([details](#perf003-details)) |
| **PERF004** | Nested loop join -- Two lists matched with nested loops: a loop over a list inside a loop over another, with a decision comparing the two items, N×M comparisons where FIND or FILTER does the lookup ([details](#perf004-details)) |

### PERF002 details {#perf002-details}

A loop over a thousand orders with a retrieve inside it runs a thousand
queries; with a REST call inside it, a thousand HTTP requests the user waits
for (ako/mxcli#1263). The rule reports, inside a loop at any depth, each
database retrieve (of a list or of one object), each delete, and each call to
a REST operation or endpoint, a web service, an OData action, an external
object send or delete, or a database connector query.

Retrieve once before the loop, every row the loop needs, and look each one up
with `FIND` or `FILTER` inside it; collect the objects to delete in a list and
delete the list once after the loop; for a service, use a batch operation if
it has one, or move the calls to a task queue.

Not reported: a retrieve whose list an aggregate in the same loop reads, which
PERF003 reports with a grouped-query suggestion; a commit, or a create or
change with commit, which CONV011 reports; an association retrieve, which reads
objects already in memory when they are there; and a microflow call, whose
body is checked on its own.

### PERF003 details {#perf003-details}

The `PERF` series is the performance rules of
[the performance and complexity proposal](https://github.com/ako/mxcli/blob/main/docs/11-proposals/PROPOSAL_performance_complexity_lint.md),
numbered as it numbers them. PERF003 is its "aggregate computed in a
microflow" (ako/mxcli#1263).

It reports two shapes. **An aggregate per loop item**: for each customer,
retrieve their orders and count them, which is one query per customer; a VIEW
ENTITY that groups by customer (OQL `group by` with `count`), retrieved once
before the loop and read with `FIND` inside it, answers all of them in one
query. **A loop that only adds up**: retrieve every order, then
`$Total = $Total + $Order/Amount` in a loop that does nothing else, which loads
every row to compute one number; an Aggregate list activity directly on the
retrieve does the same in the database.

Not reported: a retrieve whose list only an Aggregate list activity reads,
outside a loop, which the runtime runs as one aggregate query; a list the
microflow needs anyway (the loop also changes, commits or passes on the
objects), where a running total costs nothing extra; a retrieve of the first
object or of a fixed number of rows; association retrieves; and aggregates
over a list retrieved once before the loop.

### PERF004 details {#perf004-details}

For every imported row, walk every existing customer to find the one with the
same code: with a thousand of each, a million comparisons, all in the
microflow (ako/mxcli#1263). The rule reports a loop over a list, anywhere
inside a loop over another list, whose body has a decision comparing the inner
loop's item with the outer loop's. Drop the inner loop and look the match up
with one list operation per outer item: `$Match = find $Customers by Code =
$Row/Code;`, or `filter … by` for several.

The inner list must come from outside the outer loop. A list the outer loop
retrieves, builds or changes per item, such as an order's lines retrieved over
the association, is iterating children rather than joining and is not
reported; neither is a nested loop with no decision comparing the two items,
which processes every pair on purpose.

## Security Rules

| Rule | Description |
|------|-------------|
| **SEC001** | Entity access rules -- Ensures persistent entities have access rules defined |
| **SEC002** | Password policy -- Checks for secure password configuration |
| **SEC003** | Demo users -- Warns about demo users in production security level |
| **SEC010** | Unreadable page data -- A data grid, gallery, list view or combo box lists an entity that a user role allowed on the page cannot read (including its generalizations and specializations). At Production security it renders empty for that role and nothing else reports it. Info when the role reads only through an XPath-constrained rule; System entities use access measured from a deployed model, so a combo box over System.User gets its own message (it lists only the current user) |
| **SEC011** | XPath through an unreadable association -- A page data source's XPath crosses an association that a user role allowed on the page may not read on the entity the step starts from (an association is a member of its FROM entity's rules, and of its TO entity's when the owner is Both). At Production security the page fails to open with "No access rights for Module$Entity/Module.Association", while mxbuild reports nothing. Error. Entity access-rule XPaths are not checked: the runtime does not apply member access there (measured, 11.15) |
| **SEC012** | Reachable page not readable -- Predicts mxbuild's CE2729: a page a user role can reach shows an attribute, or lists an entity, the role may not read. Reached means: a menu item (if the role may view the page), the role's home page (its role-based one, else the profile's; checked even when the role may not view it), and from there show-page actions, snippet calls, and microflows or nanoflows the role may execute, with their sub-microflows. Error. Measured against mxbuild 11.13, 11.15 and 11.18; a read in a widget's visibility expression counts, one in a text template parameter's expression does not; association reads, System entities, Marketplace modules and pages reachable only by URL are left out |
| **SEC013** | Security level ignores rules -- At security level Off the runtime applies none of the project's entity access rules, page or microflow grants, and creates no demo user; at Prototype it guards pages and microflows but not entity access, so XPath constraints on access rules have no effect. Warns when the project's own modules define what the level ignores. Only Production applies entity access |
| **SEC014** | Writable without an input -- A user role may write an attribute that no page it can open has an input for and no nanoflow it can run sets, so the grant only serves a crafted request. Warning for the anonymous role when guest access is on, info for other roles ([details](#sec014-details)) |

### SEC014 details {#sec014-details}

Entity access is enforced on the server for whatever the client sends, not
for what the pages show. A write grant with no input behind it is a grant
nobody needs, and a crafted request can use it: in the benchmark behind
ako/mxcli#3369 a guest could send a cart's price, or an order's status and
total, along with a page action. Strict mode does not stop it, because the
change travels with an object the action already sends.

For each user role the rule takes the attributes its module roles may write
and removes those it can legitimately write:

- an input widget bound to the attribute on a page one of its module roles may
  view, or in a snippet such a page places: a text box, text area, date
  picker, check box, drop-down or radio buttons that is not *Never* editable,
  or an attribute property of a pluggable widget (Data grid 2 and its filters,
  galleries and charts aside, which show values rather than edit them);
- a Create or Change object activity setting it in a nanoflow one of its
  module roles may execute: a nanoflow change needs the client write grant.

What remains is reported per user role and entity, numbers and enumerations
first. A microflow does not count as a writer: it needs no grant. A JavaScript
action that sets a value is not seen. Calculated and AutoNumber attributes,
and entities of Marketplace modules, are not reported. Non-persistent entities
are: the client holds those objects too, and a microflow may trust them.

Severity is warning for the anonymous user role when guest access is on, info
for every other role.

Fix: make those members read-only (or no access) in that module role's access
rule, and set them in a microflow.

## Convention Rules

| Rule | Description |
|------|-------------|
| **CONV011** | No commit in loop -- Detects COMMIT statements, and CREATE / CHANGE with a COMMIT clause, inside LOOP blocks (performance anti-pattern) |
| **CONV012** | Exclusive split captions -- Checks that decision branches have meaningful captions |
| **CONV013** | Error handling on external calls -- Ensures external service calls have error handling. Not reported: a call inside a loop, where Mendix allows only Rollback (CE0644), and a call to a Java action that exists to throw (`Throw…`, e.g. `CommunityCommons.ThrowException`), whose Rollback is the point |
| **CONV014** | No continue error handling -- Warns against using CONTINUE error handling without logging |
| **CONV020** | Created object never persisted -- A microflow creates an object of a persistent entity without commit, and never commits, returns or passes it on, so the object is discarded when the microflow ends ([details](#conv020-details)) |
| **CONV021** | Create/change then commit -- A Create or Change object activity without commit, directly followed by a Commit of the same object; one create/change with Commit set does both ([details](#conv021-details)) |
| **CONV022** | Commit skips before-commit -- A commit without events (a Commit activity with events off, or a create/change with Commit *Yes without events*) of an entity that has a before-commit event handler, its own or inherited; the handler does not run ([details](#conv022-details)) |
| **CONV023** | Partial commit on error -- A step that stores data (a commit, a create/change with commit, a delete, a call to a microflow that commits) with error handling that keeps earlier changes (custom without rollback, or continue), placed after a commit on the same path; if it fails the objects are stored partly ([details](#conv023-details)) |
| **CONV024** | Commit before validation -- A call to a validation microflow (`VAL_`) or a Validation feedback activity reached from a commit on the same path: the object is stored before it is validated ([details](#conv024-details)) |
| **CONV025** | Scattered commits (**off by default**) -- An entry point (a microflow run from the UI, a published service or a scheduled event, or named `ACT_`) whose call tree commits the same entity in more than one microflow ([details](#conv025-details)) |
| **CONV026** | Validation stops at first failure -- A decision branch shows validation feedback and ends while the decision's other branch still reaches further checks, so the user learns about one invalid field per submit ([details](#conv026-details)) |
| **CONV027** | Literal endpoint -- A REST call action's location or a consumed REST service's base URL written as a literal instead of read from a constant, so no environment can change it ([details](#conv027-details)) |
| **CONV028** | Duplicate page data source -- Two data widgets on one page or snippet, in the same data context, with the same database source (entity, XPath constraint and sort) or the same data-source microflow called with the same arguments; each is a separate query or call on every page load. Also a nested data view whose microflow only fetches what the enclosing object reaches over an association, or that object itself ([details](#conv028-details)) |
| **CONV029** | Unused Marketplace module -- A Marketplace module nothing in the app uses: no reference to its documents from the app's modules, navigation or settings, none from a Marketplace module the app uses, and none of its CSS classes or of the pluggable widgets it styles on the app's pages ([details](#conv029-details)) |
| **CONV030** | Commit without refresh from a page -- A button or other client action on a page calls a microflow (directly, through sub-microflows, or through a nanoflow) that commits an object of an entity a database data source on that page lists, without Refresh in client, so the list keeps its old rows until the page is reloaded ([details](#conv030-details)) |
| **CONV031** | Unprotected numbering -- A microflow sets a member of a new object of a persistent entity to the last stored number plus a constant (a retrieve whose XPath names no variable, or the Maximum or Count over one), and the attribute has no unique rule, so two requests at once can store the same number ([details](#conv031-details)) |
| **CONV032** | Batch stops on failure -- A loop in a flow a scheduled event runs goes over retrieved records and changes data, with no error handling inside it or in the sub-microflows it calls, so one failing record rolls back the whole run, every run. Info ([details](#conv032-details)) |
| **CONV033** | Enabled during save -- A button or other client action calls a microflow or nanoflow whose call tree commits or deletes, with *Disabled during action* switched off, so a second click runs it again while the first is busy ([details](#conv033-details)) |
| **MDL-FLOW01** | Un-describable branch structure -- Decision branches that re-enter each other's paths, so `DESCRIBE MICROFLOW` cannot render them as nested `IF`s without changing what they mean |
| **MDL-MAP04** | First over an object-rooted import mapping -- An `import from mapping` or `rest call … returns mapping` activity already in the model stores Studio Pro's *First* (`ForceSingleOccurrence` or `Range.SingleObject`) over a mapping that returns one object. `mx check` reports 0 errors; the activity throws `key not found: Path(QName(None,),None,)` when it runs. `mxcli check` refuses the same statement in a script under the same ID; this finds activities written before that check existed, or with `exec --no-check`. A list-rooted mapping's *First* is legitimate and is not reported |

### CONV020 details {#conv020-details}

`$Item = create Shop.Item (...)` without `commit` makes an object in memory only.
If the microflow then neither commits it nor hands it to anything that could,
the object is gone when the microflow ends. Nothing else reports this: `check`,
`mx check` and the build all pass, and the microflow runs without error. In the
report that prompted the rule, an after-startup seed microflow logged
"Seeded 20" and the table stayed empty.

The rule reports a create only when **all** of these hold:

- it is in a **microflow** (not a nanoflow or a rule) and its commit setting is
  **No**;
- the entity is **persistent** (a non-persistent entity is meant to be
  temporary), and is not a System or Marketplace entity;
- nothing in the microflow, on any path, uses the variable except to read one
  of its members (`$Item/Name`) or to change it without commit.

Any other mention counts as passing the object on and keeps the rule quiet:
`commit`, `change … commit`, returning it, an argument to a microflow, Java or
JavaScript action, workflow, mapping or page, adding it to a list, using it as
an association value on another object, `delete`, `rollback`, or the bare
variable anywhere in an expression. The check is flow-insensitive: a commit on
one branch only, or only in an error handler, counts, so that case is not
reported. When the rule cannot tell, it stays quiet.

### CONV021 details {#conv021-details}

```sql
$Order = create Shop.Order (Code = 'A1');
commit $Order;
```

is two activities doing what one does. Studio Pro's Create object and Change
object activities have a **Commit** option (Yes, Yes without events, No), and the
expected way to model "create and save" or "change and save" is that option, not
a separate Commit activity:

```sql
$Order = create Shop.Order (Code = 'A1') commit;
```

The suggestion carries the commit's settings over: a Commit with events becomes
Commit **Yes**, one without events **Yes without events** (`commit without
events`), and **Refresh in client** is kept if either activity had it (`refresh`).

The rule reports a pair only when merging it cannot change what the microflow
does:

- it is in a **microflow**, the create/change has Commit **No**, and the commit
  names the object it creates or changes;
- the commit **directly** follows it on the normal flow (not an error handler
  flow), and no other flow leads into the commit;
- neither activity has **custom error handling**, which merging would move or
  drop.

### CONV022 details {#conv022-details}

A before-commit event handler is where an entity's validation or derived values
often live. A commit **without events** does not run it — measured on Mendix
11.12.6: the handler ran for `commit $Order;` and did not for `commit $Order
without events;` nor for `create … commit without events` — so the object is
stored without that check, and nothing at the commit says so.

The rule follows the generalization: a commit of a specialization skips the
handlers of its generalizations too. It does not report a commit inside one of
the entity's own event handlers, where committing without events is how the
handler avoids running itself again. Microflows only; nanoflows were not
measured.

If skipping the handler is intended — a bulk or migration path — do what the
handler does explicitly before the commit, or exclude the finding with a
documented reason.

### CONV023 details {#conv023-details}

A client-started microflow and the microflows it calls run in one transaction,
and error handling decides what a failure undoes. Measured on Mendix 11.12.6: a
microflow commits an order, then calls a sub-microflow that commits a line and
throws.

| Error handling on the call | The order (committed before) | The line (committed in the call) |
|---|---|---|
| Custom **without rollback** | kept | undone |
| **Continue** | kept | undone |
| Custom with rollback | undone | undone |
| None | undone | undone |

So with *without rollback* or *continue* the order is stored without its line.
The rule reports such a step when a commit — an activity, a loop that commits,
or a call to a microflow that commits — precedes it on a path through the
microflow. It follows called microflows three levels deep.

Not reported: REST, web service and Java action calls, where CONV013 asks for
custom error handling and keeping the earlier commit when an outside system
fails is usually the point; a call that runs in a task queue, which has its own
transaction.

### CONV024 details {#conv024-details}

Validate before you commit: when the validation runs after the commit, the
object is already stored and the validation can no longer keep it out. The rule
reports a validation reached from a commit on a path through the microflow —
a Commit activity, a create/change with commit, a loop that commits, or a call
to a microflow that commits — where a validation is a call to a microflow whose
name starts with `VAL_` or a Validation feedback activity.

It is info: re-checking after a commit is sometimes deliberate, and the rule
does not prove the validation is about the object committed. Other prefixes:

```yaml
rules:
  CONV024:
    options:
      validation_prefixes: [VAL_, Check_]
```

### CONV025 details {#conv025-details}

Commits spread across sub-microflows make it hard to see what a use case stores
together, and easy to change one part without the other. The commit-scope
pattern keeps that decision in one process microflow: the sub-microflows change
objects and return them, and the process microflow commits the set once.

The rule walks each entry point's call tree (ten levels deep) and reports every
entity committed in more than one microflow of it. Logging, staging and bulk
paths legitimately commit as they go, so the rule is **off by default** and
info. Turn it on in `lint-config.yaml`, excluding what should commit as it goes:

```yaml
rules:
  CONV025:
    options:
      exclude_modules: [Logging]
      exclude_entities: [Staging.ImportRow]
```

or for one run, `mxcli lint -p app.mpr --rules CONV025`.

### QUAL007 details {#qual007-details}

The rule reads the catalog's `CATALOG.FLOW_EXPRESSIONS` (full catalog): every
expression, XPath constraint and variable reference of a flow, with the `$`
variables each one reads. A parameter or an activity's output variable that none
of them reads is reported, inside loop bodies too.

Measured against `mx check` (Mendix 11.14) on a test project, it reports exactly
the CW0094 warnings Studio Pro does. As Studio Pro does, it leaves out the
unused result of a web-service call and of a consumed OData (external) action.
It is **off by default** because it needs the full catalog. Turn it on in
`lint-config.yaml`; `exclude_parameters: true` reports variables only:

```yaml
rules:
  QUAL007:
    options:
      exclude_parameters: true
```

or for one run, `mxcli lint -p app.mpr --rules QUAL007`.

### CONV026 details {#conv026-details}

A validation microflow that shows one feedback and returns makes the user fix
one field, submit again, and only then hear about the next. The rule reports a
microflow where a decision branch shows validation feedback and reaches an end
event, while the decision's other branch still reaches another decision followed
by validation feedback. The collect-all form is not reported: set `$IsValid` to
false, continue to the next check, and return `$IsValid` at the end (skill
`validation-microflows`).

A guard the later checks depend on is allowed to stop early. When the failed
check compares an object or association to `empty` and a later decision reads
through it (`$Order/Customer = empty`, then `$Order/Customer/Name`), the decision
is not counted. Comparing an attribute to `empty` is an ordinary check and still
counts. Mutually exclusive cases of one decision (an enumeration) that each end
with their own feedback are not later checks either. The rule covers
microflows; nanoflows are not inspected yet.

### CONV027 details {#conv027-details}

A REST location written into the model is the same in every environment: a
call to `localhost` or a test host that works on a laptop is still made from
production. The rule reports a REST call action whose location is a literal
URL, including a literal passed as the `{1}` parameter, and a consumed REST
service whose base URL is a literal. A location built from a constant
(`'{1}'` with `{1} = @Sales.ApiBaseUrl + '/orders'`) or a variable is not
reported, nor is one whose host is a parameter that is not a literal
(`'https://{1}/orders'` with `{1} = @Sales.PartnerHost`). A consumed REST service
whose base URL is **Dynamic** in Studio Pro's Base URL dialog is not reported
either: each Send REST request activity sets the base URL, usually from a
constant, and the literal is only the design-time value.

The severity follows the host: a localhost, private-address or test host
(`test`, `staging`, `acc`, `example.com` and the like) is a warning, because it
is wrong in production; an external host is info, because it may be the one
production address but still cannot be pointed at a test double.
`mxcli report configuration` lists the same locations, classified by the same
code, as the administrator's checklist.

A consumed REST service's base URL is fixed by making it dynamic —
`BaseUrl: dynamic '<url>'`, Studio Pro's Dynamic option — and setting it in each
call: `send rest request … with (baseUrl = @Module.ApiBaseUrl)` (ako/mxcli#2971). The rule covers
microflows; nanoflows cannot call REST.

### CONV028 details {#conv028-details}

Every data widget with its own source loads its data when the page opens, and
the runtime does not merge two widgets that ask for the same thing: two lists
over `Shop.Order [Status = 'Open']` are two queries, and two data views on
`Shop.DS_Summary($Customer)` run the microflow twice (ako/mxcli#2952). The rule
compares database sources by entity, XPath constraint (whitespace outside
string literals ignored) and sort, and microflow sources by microflow and
arguments. To load it once, put one data view around the widgets with a
microflow source that returns a non-persistent helper object associated with
the data, and bind each widget over that association; where a widget only shows
the selected object, keep one list and have the other listen to its selection.

Only widgets in the same data context are compared: two lists inside the same
data view are, but a list inside one data view and a list inside another are
not, because `[%CurrentObject%]` means each one's own object. Two widgets that
are never visible together still count, since one source can feed both.

The rule also reports a **nested data view that re-fetches** what the enclosing
widget's object already reaches: its data-source microflow receives that object
(by widget, by the page or snippet parameter the enclosing data view shows, or
as `$currentObject`) and does nothing but follow one association from it, by an
association retrieve or a "first" database retrieve whose XPath is only an
association path back to the parameter, and return the result. That is a
microflow call and a query on every page load, per row inside a list, where an
association source on the data view reads the object over the association. A
microflow that returns the object it was given is reported too: the page
already has it. A microflow that does anything else (a decision, a second
retrieve, a log line, a change) is left alone, since an association source
cannot do that work. A data view cannot take a database source, so a microflow
is the only way it re-retrieves; a list inside a data view with
`[Assoc = '[%CurrentObject%]']` is one query either way and is not reported.

A **snippet** placed on the page is read into the data context it is placed
in, so the same source on the page and in the snippet, in two snippets, or in
one snippet placed twice is reported; a widget from a snippet is named
`<Snippet>.<widget>`. A snippet given arguments gets a context of its own per
distinct set of arguments, since its sources can name its parameters. A
duplicate wholly inside one snippet is reported on the snippet, not again on
every page that places it.

Not reported yet: nanoflow sources, which run on the client.

### CONV029 details {#conv029-details}

A Marketplace module that is installed and never used is weight the app
carries through every upgrade, and often a sign that what it does was rebuilt
by hand next to it (ako/mxcli#2954). The rule reports one when the catalog's
references show no use of any of its documents. A module counts as used when a
document outside the Marketplace modules refers to it (a call, a layout, a
snippet, a generalization, a navigation entry, an after-startup setting), when
a Marketplace module the app uses refers to it (NanoflowCommons under
WorkflowCommons), or when a widget in the app's own modules carries a CSS class
the module's `themesource` styles define, which is how Atlas_Web_Content's page
templates are used. It also counts as used when a pluggable widget on a page
of the app's modules, or of a Marketplace module the app uses, is one the
module declares design properties for in its `themesource`
`design-properties.json`: that is how Data Widgets is used, since a Data grid 2
references none of its documents but takes its styling and design properties
from the module (ako/mxcli#3299). A module with no documents is not reported.

Two kinds of use are invisible to it: Java code in `javasource/` calling the
module's Java, and styles applied through a design property of a widget the
module does not declare properties for. Check both before removing a module. To use a module rather than rebuild
it, read its `USE_ME` folder and examples first (the
`download-marketplace-content` skill).

### CONV030 details {#conv030-details}

A list view or data grid with a database source re-retrieves only when a
commit of its entity is sent back to the client with **Refresh in client**.
A microflow behind a button that writes `commit;` or `change … commit;`
without it leaves the list showing the old rows until the page is reloaded.
`mxcli check`, `mx check` and the build are all clean; only someone using the
app sees it (ako/mxcli#2769, the rule proposed in mendixlabs/mxcli#895).

For each page the rule collects the entities its database sources list,
snippets it places included, and the microflow and nanoflow actions on it. It
follows each action into the microflows it calls, at any depth, and reports a
Commit activity, or a Create or Change object activity with Commit Yes or Yes
without events, that has no Refresh in client and whose entity the page lists.

- The entity is the created entity, or the committed variable's type when the
  flow states it (a parameter, a created object, a database retrieve, or a loop
  over one of those). Any other variable is not guessed at.
- A commit of the same entity **with** Refresh in client anywhere in the same
  call tree refreshes the list, so nothing is reported for it.
- A nanoflow's own commits are not reported: they run on the client. Only the
  microflows it calls are followed.
- Sources over an association are not compared, only database sources.

Fix: `commit $Obj refresh;`, or `commit refresh` on the create or change.

### CONV031 details {#conv031-details}

Reading the highest number, adding one and saving the new object is not
atomic: two requests at the same moment both read 41 and both store 42. With no
unique validation rule on the attribute nothing refuses the second one. Only
concurrent use shows it, never a single-user test or a check
(ako/mxcli#3369).

The rule follows variables inside one microflow:

- **The last number** is a database retrieve whose XPath names no variable
  (typically `sort by Number desc first`), or the Maximum or Count aggregate
  over such a list.
- **The sum** is that variable, or one of its attributes, plus a whole-number
  constant, anywhere in an expression (so `if $Last = empty then 1 else
  $Last/Number + 1` counts), directly or through a variable that holds it.
- **The target** is a member of an object created in the same microflow, of a
  persistent entity, set on the create or on a later change of it.

Left alone: a retrieve whose XPath names a variable (`[M.Line_Order = $Order]`,
a number within a parent such as a line number), a counter raised on an
existing object (quantity, attempts), an attribute with a unique rule, an
AutoNumber.

Fix: make the attribute an AutoNumber, or lock the counter (change and commit
a counter object before reading it, in one transaction). Add a unique
validation rule either way, as the safety net.

### CONV032 details {#conv032-details}

A scheduled event runs its microflow in one transaction. When one record in a
loop throws and nothing handles the error, the whole transaction rolls back,
so no record moves; the next run meets the same record first and fails again
(ako/mxcli#3369).

The rule starts at each scheduled event's microflow and follows microflow
calls, and Java actions that take a microflow as a typed parameter, at any
depth. It reports a loop that:

- iterates a database or association retrieve made in the same flow, or a list
  parameter (a sub-microflow handed the scheduled flow's list);
- changes data: a Create, Change, Commit or Delete activity in its body, or a
  call into a microflow whose call tree has one;
- handles no error: no activity in the body, and none in the call tree of a
  microflow the body calls, has custom error handling or Continue.

Inside a loop Mendix accepts only Rollback on most activities (CE0644, which
`mxcli check` reports as MDL006), so per-record handling lives in a
sub-microflow the loop calls. A call that runs in a task queue is not
followed: it has its own transaction. A microflow named in a string (a Java
timer, for example) is not seen; MPR018 reports the name. Only the project's
own modules are reported. CONV023 is the opposite case, where an error handler
keeps a partial commit.

Fix: move the loop body into a sub-microflow whose activities catch the error
(`on error without rollback begin … end error;`) and log the record, or
process the records in a task queue.

### CONV033 details {#conv033-details}

With *Disabled during action* off, a second click while the first call is
still running starts the same call again: two orders, two payments, a delete of
an object the first call is still using. mxcli and Studio Pro both default it
to on, so the rule only finds an action someone switched off, or one imported
that way. It is the static half of a double-click check (ako/mxcli#3369).

The rule reads each microflow and nanoflow action on a page or snippet whose
stored `DisabledDuringExecution` is false, and follows the flow into the
microflows it calls, at any depth. It reports when one of them commits (a
Commit activity, or a Create or Change object with Commit Yes or Yes without
events) or deletes. A button in a snippet is reported once, on the snippet.

Fix: switch the setting back on; in MDL, drop `DisabledDuringExecution: false`
from the action's `with (…)` list.

## Running Built-in Rules

Built-in rules run automatically with `mxcli lint`:

```bash
# Run all rules (built-in + Starlark)
mxcli lint -p app.mpr

# List all rules to see which are built-in
mxcli lint -p app.mpr --list-rules
```

## Excluding Modules

System and marketplace modules often trigger false positives. Exclude them:

```bash
mxcli lint -p app.mpr --exclude System --exclude Administration
```

## Check-time Rules (`mxcli check`)

These rules run with `mxcli check` (and the LSP, for real-time diagnostics) rather than `mxcli lint`. They cover pluggable-widget authoring and typed project-settings values.

| Rule | Where it fires | Description |
|------|----------------|-------------|
| **MDL-WIDGET01** | `mxcli check` + LSP | Unknown property key on a pluggable widget. The property is not in the widget's `.def.json`. Catches typos like `optionsSourcType` (missing `e`) before MxBuild does. Suggests the nearest known key. |
| **MDL-WIDGET02** | `mxcli check --post-migration` | Legacy native widget found on a project that has a pluggable replacement available. Reports each occurrence with the qualified document name, widget instance name, and the recommended pluggable widget. |
| **MDL-SET01** | `mxcli check` + LSP | Non-integer value for an Integer-typed project setting (`HttpPortNumber`, `ServerPortNumber`, `MaxJavaHeapSize`, `BcryptCost`, `DefaultTaskParallelism`, `WorkflowEngineParallelism`). These used to be skipped silently while the statement still reported success. |
| **MDL-I18N01** | `mxcli check -p` | A script that changes `DefaultLanguageCode` leaves a tab page caption — stored in the project, or created by the script before the change — with no text in the new default. MxBuild reports CE4899 "Empty caption". See [Error Messages](../appendixes/error-messages.md#mdl-i18n01-a-tab-page-caption-without-the-default-language-ce4899). |
| **MDL-SET02** | `mxcli check` + LSP | Value other than `true` / `false` for a Boolean-typed project setting (`AllowUserMultipleSessions`). Anything else was silently stored as `false`. |
| **MDL-SET04** | `mxcli check` + LSP | `ALTER SETTINGS` section or key that does not exist (`alter settings nosuchsection (…)`, a misspelled `ExtraJvmParams`), or a verb the section does not define. Reported with the message `exec` refuses it with, and the valid keys; `check` used to pass these and leave `exec` to stop halfway through the script. |

Run `mxcli check --help` for usage. See [Error Messages → MDL-WIDGET01 / MDL-WIDGET02](../appendixes/error-messages.md#mdl-widget01-unknown-pluggable-widget-property) for cause-and-solution detail.
