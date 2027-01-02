# Project Reports

`mxcli report <kind>` produces a report a team asks of any Mendix app. Bare
`mxcli report` is still the scored best-practices report ([mxcli report](mxcli-report.md));
the kinds below answer specific questions instead of scoring.

| Kind | Question it answers |
|---|---|
| `architecture` | How do the app's modules depend on each other; where are the layers, bounded contexts and real cycles; what is unused? |
| `tests` | What do the microflow tests and browser journeys check, did they pass, and which microflows do they reach, per module? |
| `security` | Who can read what, which client-callable flows trust the caller, which defaults are unsafe? |
| `performance` | Where does time go in the main journeys at production volume, and did a fix help? |
| `traceability` | Is each requirement in the specification built, and what proves it? |
| `map` | What does the app contain, and how does it fit together? (an interactive guide) |
| `release` | What does deploying this model do to the data already in production? |
| `dependencies` | What does the app stand on, and is it current and safe? |
| `configuration` | What must each environment supply, and what does the model fix so no environment can change it? |
| `ui` | Is the text in the running app readable, in light and dark mode — which colours do not follow dark mode or the theme palette, what is cut off, covered, overlapping or too small at desktop, tablet and phone width — and how consistent is each page? |
| `translations` | How far is each configured language translated, what is missing, and which translations lose a placeholder? |
| `agents` | What can each AI agent and published MCP server read, change and send out through its tools, and what stands in the way? |
| `readiness` | Taken together, is it ready for production — what blocks, what is a risk, what was not assessed? |

## All reports at once

```bash
mxcli report all -p app.mpr -o docs/reports
mxcli report all -p app.mpr -o docs/reports --against v1.4.0 \
  --journeys journeys.jsonl --spans spans.jsonl --junit results.xml \
  --perf-journeys perf-journeys.jsonl --perf-spans perf-spans.jsonl
```

Each input goes to the reports it is for:

| Flags | Feed | What |
|---|---|---|
| `--journeys`, `--spans` | tests, traceability | the functional journeys and the spans they exported |
| `--junit`, `--tests`, `--run` | tests, traceability | microflow test results; `--run` runs the tests once and writes `junit.xml` into the folder (`--local`: on mxcli's own runtime, no Docker) |
| `--perf-journeys`, `--perf-spans` | performance | a measured performance run, one record per step |
| `--against` | release | the deployed revision or `.mpr` |
| `--ui`, `--ui-base-url`, `--ui-role` | ui | measure the running app's pages; start it first (`mxcli run --local --detach`) |

The functional log and a performance run are different files: a functional log has
one record per journey, which performance would read as one step per journey.

Writes every kind into one folder (`agents` only for an app that has one) — `<kind>.html` and `<kind>.json`, the scored report
as `quality.html` — and `index.html`, an overview with a card per report: its verdict
and headline numbers, linked. Every page links the others. A `<kind>-annotations.yaml`
in the folder — or in `--annotations-dir`, for a project that keeps them elsewhere —
is applied to that kind, and the overview names the annotation files it read. Performance runs with `--perf-journeys`/`--perf-spans`,
release with `--against` and ui with `--ui`; a kind that cannot run is listed on the overview with
the reason, and a `<kind>.json` left in the folder by an earlier run is linked instead.
`--offline` asks no online source, `--skip` leaves kinds out. The folder also gets
`readiness.html`, first on the overview: the go/no-go roll-up of all the others
(`--milestone` names the milestone being released).

## Shared shape

Every kind collects data first and renders a page from that data second:

```bash
# measure, keep the data
mxcli report architecture -p app.mpr --format json -o arch.json
# render, with a person's names and verdicts, without measuring again
mxcli report architecture --from arch.json --annotations notes.yaml -o architecture.html
```

| Flag | Meaning |
|---|---|
| `--format html\|markdown\|json` | `json` is the collected data; `html` is one standalone page (no scripts, no external requests). Without `--format`, the `-o` extension decides, else markdown. |
| `-o <file>` | Output file (default stdout). |
| `--annotations <file>` | YAML or JSON with names, statuses and notes, keyed by the keys the page prints (`cluster:…`, `finding:…`, `gap:…`). |
| `--from <report.json>` | Re-render a saved report. |

Every page ends with **How this was measured** and **What this does not cover**,
stored with the data, so a page re-rendered later still says what the measurement
could not see. Preconditions a run did not meet (an unrecorded database state,
leftover test-runner files) are shown at the top. Annotation keys that no longer
match anything are listed at the bottom.

```yaml
title: Architecture — Shop
summary: One paragraph shown first.
items:
  "cluster:Orders.Order": {name: "Order intake", note: "..."}
  "finding:constant-secret:Crypto.Key": {status: fixed, note: "rotated, env only"}
recommendations:
  - Move Sales.SUB_Total into Billing.
```

Marketplace modules, `System` and the test runner's `MxTest` are outside the app
unless `--include-marketplace`; `--modules` and `--exclude` choose by hand.

Every HTML page — the scored `mxcli report` too — shares one look: a line naming the
project, report and date above the title, the verdict as a lede, headline tiles whose
edge shows their status, bars in tables, findings as cards, and numbers in a
fixed-width face. It follows the system's light or dark setting; add
`data-theme="light"` or `"dark"` to the page's `<html>` element to force one.

## architecture

Layered module map (domain dependencies only — menus, layouts and page links are
reported separately, because they put every screen module in one cycle), module
health with the role of low-cohesion modules (shell, admin UI, adapter), the
coupling matrix in layer order, bounded contexts (clusters × modules), god nodes,
bridges, entity hotspots, cycles with the edges that close them, and unused
documents — marked `verify` when the graph cannot see how they might be used (named
in a constant, placed in a layout, named in text) — and duplicated microflows:
families of flows with the same body, or sharing at least 80% of their statements,
compared without layout and variable names (`--no-source` skips the check;
annotate `duplicate:<first flow>`).

```bash
mxcli report architecture -p app.mpr -o architecture.html
# leave generated code, probes and fixtures out of every figure (name globs)
mxcli report architecture -p app.mpr --exclude-docs 'Shop.FaultProbe*,RestClient.*' -o architecture.html
```

## tests

Results from `mxcli test --junit` (or `--run` to run them), static reach of each
test through the call graph, and — with journeys — runtime reach from the spans the
app exported while each journey ran. Coverage per module in five categories: both,
tests only, journeys only, startup or scheduled (not a gap), neither.

```bash
mxcli report tests -p app.mpr --run -o tests.html
mxcli report tests -p app.mpr --junit results.xml --journeys journeys.jsonl --spans spans.jsonl -o tests.html
```

Journeys need the app running with `mxcli run --local --trace-otlp http://127.0.0.1:4318`
and a collector listening: `--journeys-cmd "<command>"` runs the journey script with
one, or run `mxcli report collect-spans -o spans.jsonl` yourself. The journey script
appends one JSON line per journey (or step) to `$MXCLI_JOURNEY_LOG`:

```json
{"journey":"Place an order","start":"2026-11-12T10:00:01Z","end":"2026-11-12T10:00:07Z","status":"passed","checks":["order shows in list"]}
{"meta":true,"database":"fresh seed 2026-11-12"}
```

## security

A model review: findings by severity with fixes and statuses, a user role × entity
read grid with each access rule's XPath classified (own rows, via user, filtered,
all), client-callable flows triaged by whether they check the caller or rely on
access rules, unsafe defaults (secret-looking constant defaults, test switches
defaulting to true, demo users, guest access, strict mode, password policy), and
the lint security rules grouped with a verdict slot. Each finding and lint rule
carries its OWASP Top 10 (2025) category, and a coverage table counts the open ones
per category and says, for the categories a model review cannot see (supply chain,
injection, integrity, logging, error handling), where to look instead. An app with an
AI agent or a published MCP server gets one line under the findings: how many tools
can save or delete data and send data out, pointing to the `agents` report.

```bash
mxcli report security -p app.mpr -o security.html
```

## performance

Per journey step: browser, server and database time and query count (median of warm
runs), a flame chart, the most frequent statements, Postgres `auto_explain` plans
with JIT time, N+1 shapes from the model, and before/after with `--baseline`.

```bash
mxcli report performance -p app.mpr --journeys steps.jsonl --spans spans.jsonl \
  --plans postgresql.log --baseline before.json -o performance.html
```

The command does not change the database. Seeding, instrumenting Postgres and
restoring are a protocol, described in the `report-performance` skill.

`--plans` lists only plans logged while the journeys ran: the seed's and a warm-up's
are counted and left out, so the whole Postgres log can be passed. Log in UTC
(`log_timezone = 'UTC'`, a `log_line_prefix` starting with `%m`); a plan whose time
cannot be read is kept, without a step. A log with no plan in it says so — nothing
reached `auto_explain.log_min_duration`, or auto_explain was not loaded — rather than
reading as no log.

## traceability

Every requirement in the [project brain](project-brain.md), per milestone, with a
derived status (built, partial, changed, not built, not traceable), the microflows
that implement it, the tests and journeys that reach them, and the decisions and
open questions that bear on it — plus three gap lists.

```bash
mxcli report traceability -p app.mpr --junit results.xml --journeys journeys.jsonl --spans spans.jsonl -o traceability.html
```

`partial` and `changed` come from a decision or open question whose body says
``Partly meets requirement `<id>`: …`` or ``Changes requirement `<id>`: …``
(`brain capture --partly-meets <id>:<reason>` / `--changes` write it). The status
is brain's: `brain plan --json` reports the same `status` per requirement, and
`brain check` fails on a verdict naming an unknown id, one on a requirement, and a
requirement that is both changed and partly met.
Milestones are part of the plan: `mxcli brain milestone "M1" --slice 01-accounts`
writes `milestone: "M1"` in the slice's frontmatter, and `--requirement <id>`
places one requirement apart from its slice. The older
`docs/brain/plan/traceability.json` is still read, with a warning, until
`mxcli brain milestone --import` moves it into the plan. `brain plan --json` lists
each requirement with each anchor's resolution, and each slice's milestone.

## map

One interactive page for someone who did not build the app: user roles and where
each starts, the systems around the app and what runs without a user; the module
map (domain use apart from screen links, the hub and weak links behind toggles);
inside each module its data model with other modules' entities as ghosts and the
flows that write each entity, entry points grouped by what starts them, and the call
closure of one entry point; page flows per role, with the pages a role may open but
no click path reaches; associations crossing module boundaries; naming prefixes,
shared flows and an entry-point × module matrix; commit scopes (per entry point, each
entity its call tree commits, where, how — without events, error handling that keeps
earlier commits, through another entity's event handler — and the validation the use
case calls); published operations with their
call closure, consumed services, HTTP calls, queues, schedules, Java actions and
constants; and a searchable index of every document with "uses" and "used by".

```bash
mxcli report map -p app.mpr -o map.html
mxcli report map -p app.mpr --format json -o map.json   # the same data for another viewer
```

With a project brain that has a plan, the map adds a **Features** tab: one feature
per slice, with its requirements, milestone and status, and what its anchors reach
— flows (the anchored ones, their footprints and call closure), the pages and
entities those lead to, entry points started from outside the feature, and the
roles that may open its pages. **Reached by no feature** lists the pages, entry
points and persistent entities no requirement leads to. Features are derived from
the plan, so there is no feature map to maintain alongside it.

The page is self-contained and draws one diagram at a time. Module purposes come
from domain-model documentation, or from `module:<Name>` notes in `--annotations`.

Entry points include two kinds of reference the catalog records for this: `by_name`
from a constant (a constant whose value is a flow's qualified name) and `queue` (a
task queue runs the flow a call placed in it). Both also keep such flows off the
architecture report's unused list. A `by_name` edge from a flow, whose expression
names another flow in a string literal, keeps the named flow off that list too, but
is a call rather than an entry point.

## release

Compares the model with the one that is deployed and lists, for every persistent
entity, attribute and association, what the deploy does to stored data: **destroys**
(a table or column dropped), **verify** (handled in a way that has not been measured),
**migrates** (renamed under the same GUID, rows kept) and **adds**.

```bash
mxcli report release -p app.mpr --against v1.4.0 -o release.html
mxcli report release -p app.mpr --against /backups/deployed/App.mpr --format json -o release.json
```

The runtime keys the database on each element's `GUID`, not its name, so the models
are paired by GUID. A model can be valid, pass `mx check` and build, and still drop a
table on the next deploy: an entity removed, made non-persistent, or given a new GUID
under its old name; an attribute removed, made calculated, or given a new GUID (its
column is recreated and every row gets the model default). A rename under the same
GUID keeps the data. Type changes, shorter strings, changed association types or
ends and changed generalizations are listed as **verify**: what the runtime does
with them has not been measured.

`--against` is a git revision of the project (a tag, a branch, a commit; the project
may sit in a subdirectory of the repository) or the path of a `.mpr`. A drop that is
intended is annotated `release:<kind>:<name>` with status `accepted`, and the
verdict then counts it apart.

## dependencies

What the app stands on, and whether it is current and safe: the Mendix version and
its release line (LTS, MTS or a monthly release); the Marketplace modules with their
newest compatible and newest published versions; the pluggable widgets in `widgets/`;
and the jars in `userlib/` and `vendorlib/` with the known vulnerabilities of that
version, worst first, and the version to upgrade to.

```bash
mxcli report dependencies -p app.mpr -o dependencies.html
mxcli report dependencies -p app.mpr --offline        # no online source asked
```

A Marketplace module is identified by the version UUID it records (`AppStoreGuid`),
not by its name or version number, which collide across content; a version the
Marketplace no longer publishes is said as such. Comparing with published versions
needs a Marketplace token (`mxcli auth login`). A jar's Maven coordinates come from its
own `pom.properties`; vulnerabilities come from [OSV](https://osv.dev). Whatever could
not be checked — no token, `--offline`, a jar without coordinates — is said per item,
never shown as up to date or clean. Annotate `vuln:<id>` with status `accepted`, and
why, for an advisory that does not apply.

Each jar's licence is read from the jar itself — its `pom.xml`, else its OSGi
`Bundle-License`, else the licence text it bundles — and classed permissive, weak
copyleft (LGPL, MPL, EPL, CDDL), strong copyleft (GPL, AGPL) or unknown. Strong
copyleft and unknown licences are listed to review; they never block, because whether
one is acceptable depends on how the app is distributed and hosted. Record the review
with `licence:<group>:<artifact>`.

## configuration

What each environment must supply, read from the model, as a checklist an
administrator signs off: constants with no default or a placeholder, constants whose
default points at localhost, a private address or a test host, scheduled events to
switch on or off, and published services whose callers need accounts. Below it, what
the model fixes so that no environment can change it — a REST client or REST call
location written as a literal localhost, private or test-host URL, a credential
written as a literal — and what runs by itself: scheduled events and the lifecycle
microflows with what they write and call.

```bash
mxcli report configuration -p app.mpr -o configuration.html
```

The actual production values live in the deployment portal or the pipeline; the
report does not read them. Sign items off with `constant:<Name>`,
`scheduled:<Name>` or `published:<Name>`, status `done`, and a note naming the
environment.

## ui

The text contrast of every page in the **running** app, against WCAG AA (4.5:1, or
3:1 for large text). Each page that can be opened by URL — the home page, then each
page with a URL and no parameter — is loaded in one signed-in browser session, left
to settle as in `mxcli playwright check`, and every visible text run is measured
with its colours as the browser paints them: partly transparent backgrounds,
`opacity` and gradients included, over the whole page rather than the first screen.
An icon-font glyph is held to the non-text minimum (3:1, WCAG 1.4.11) and shown as an
icon. The figures match axe-core's colour-contrast rule
to two decimals; unlike axe, text over a gradient is decided rather than left
"incomplete".

```bash
mxcli run --local --detach -p app.mpr
mxcli report ui -p app.mpr -o ui.html
mxcli report ui -p app.mpr --role User --pages /,/p/menu -o ui.md
```

Each page is then switched to dark mode where it stands (`prefers-color-scheme:
dark` and `theme-dark` on `<html>`) and measured again, so both modes see the same
data. A text run whose background changes while its text colour stays put, or the
other way round, is listed as **not following dark mode** — a literal colour where a
theme token belongs — even where its contrast still passes. A theme with no dark mode
is reported as having none, never as passing; `--mode light` measures light only.

Every colour a page paints — text, backgrounds, drawn borders — is also compared with
the theme's **palette**: the colour-valued custom properties the stylesheets declare,
as `:root` computes them in each mode (Atlas 3 declares 376). A token at another
opacity counts as the token. A colour that is no token is listed once, with the pages
and uses, the nearest token, and the declaration the browser applied — read from its
developer tools, so the cascade, `!important` and inheritance are the browser's
verdict, not a guess. The fix follows from where it is set: an inline style (lint rule
DESIGN002), a pluggable widget's own CSS or a Marketplace module's SCSS (override it
in `theme/web/main.scss`, since the module's files are replaced on update), or the
project's own SCSS (use the token there). A theme that declares no colour tokens has
no palette to check, and is reported so.

Each page is then resized in place to each **width** (`--widths`, default 1280, 768
and 390 CSS px) and its element boxes read:

| Check | Is | Means |
|---|---|---|
| horizontal scroll | a problem | the page is wider than the window; the element reaching furthest is named |
| cut off | a problem | text partly outside a box that clips (`overflow: hidden`) with no ellipsis |
| painted over | a problem | another element is on top of the text — at points along each line, the browser is asked what is painted there |
| controls overlap | a problem | two controls on top of each other; a fixed bar only if no scrolling frees the control |
| small target | a problem | under 24×24 px with another target within reach (WCAG 2.5.8) |
| spills out of its box | a warning | text running past the box it sits in, still readable |
| buttons touch | a warning | two buttons less than 4 px apart, outside a button group, pager or toolbar |
| mismatched control group | a warning | the parts of one input group, joined edge to edge with a text field among them (a filter's operator button and its field, a date picker's calendar button), differ in height or top or bottom edge by more than 1 px |
| unequal siblings | information | repeated siblings of one kind in one row (KPI tiles, cards, buttons), at least one drawing a box, whose heights differ by more than 2 px — or widths, for tiles and cards, by a tenth of the widest or more; the advice is about the dimension that differs |

A box that scrolls hides nothing, so text below its fold or past its edge is not
cut off; an ellipsis is a choice, not a defect; text clipped away entirely is hidden
on purpose; an icon-font glyph is a picture, not text. A layout-grid column holding
one card stands for the card, so cards in their own columns are siblings; a button,
chip or cell is as wide as its text, so only tiles and cards are compared by width.
A control group's part is the outermost box it draws (a borderless input in a framed
wrapper is the frame), and a field a gap away from a button is a toolbar, not a
group. Text is sampled for what is
painted over it a window at a time, with the page scrolled to it. A finding is one
check on one widget, with the widths it appears at and how often at worst (a list
repeats its widgets). `--layout=false` skips the step.

**Column balance.** At each width every table and data grid is read column
by column. A column whose values are cut with an ellipsis in most rows, or wrap
to three lines or more and so set the row height, next to columns that use
under half their width, is listed with what rebalancing buys: the idle columns
cut to their widest value or header, the width that frees given to the needy
column, and the rows still cut or the lines it would then take. Nothing
overflows in such a table, so no other check sees it. It is information, keyed
`columns:<page>:<widget>:<column>`; `--columns=false` skips it. On a Data Grid 2
with long task titles beside short codes, cities and statuses, at 1280 px the
title was cut in 4 of 5 rows while the other three columns used under a
quarter of their 263 px: giving it their 628 px left no row cut.

**Longer text.** Test data is short and English captions are shorter than their
German or Dutch translations. `--stretch-text` makes every text on the page 40%
longer in the browser, word by word, each word repeating its own letters so it
gains no place to break (as a German compound has none), and reruns the checks
at each width. What breaks only then is listed under *would break with longer
text*, apart from what is broken now and as warnings, with the text as it is;
icon-font glyphs and input values are left alone, and the text is put back
before anything else is measured. Accept one with
`stretch:<page>:<check>:<widget>`. On an 8-page app with no layout finding it
found 32, among them a banner cut by 186 px at 768 px, for about 3 seconds.

Each page also gets a **visual consistency** score, 0–100, in light mode at the
window's width: the mean of eight parts, each shown with what it measured, its
target and what pulls it down.

| Part | Full marks when |
|---|---|
| Palette | the painted area (on an 8 px grid, what is on top) is all in theme colour tokens |
| Type scale | all text is on the theme's `--font-size-*` scale; without one, 6 sizes or fewer |
| Typefaces | 2 families or fewer, 3 weights or fewer |
| Spacing | every margin, padding and gap is on the `--spacing-*` scale (centring margins aside) |
| Alignment | each container's content starts (or centres, or ends) on one line per column; a line 1–3 px off another counts twice |
| Line length | paragraphs (text that wraps, 90 characters or more) hold 45–75 characters a line |
| Line height | paragraphs are set at 1.4 × their size or more |
| Density | text, images, controls and boxes that draw cover 30–60% of the first screen |

The parts weigh the same. `--score-weights palette=2,density=0` weights them
otherwise: a part not named weighs 1, and 0 turns it off (it is still shown,
marked *off*, and not listed to change). The page states the weights, the JSON
records them, and they apply to `--from` too, so a saved run can be re-scored
without measuring again; a baseline is scored with this run's weights on both
sides. The default weights and bands come from typography practice and
published studies, not from designers' ratings of Mendix apps.

Beside the score, and not part of it, are the **advisory measures** of each
page's first screen (1280×720, light mode): colourfulness (Hasler & Süsstrunk's
M, with their word for it: *not*, *slightly*, *moderately*… *extremely
colourful*), visual complexity (the blocks of a quadtree split while a block's
brightness varies, down to 8 px), balance (Ngo, Teo & Byrne's measure, 0–1, of
the content's weight either side of the centre lines) and symmetry (the share of
content mirrored across the vertical centre line). They are values with no
score and no verdict. Colourfulness and complexity predict a first impression
of appeal (Reinecke et al., CHI 2013), but through a model fit to people's
ratings that varies between groups. Compare them between pages of one app.

A banded part falls linearly to 0 at twice its upper bound, or at zero; a part with
nothing to measure (no scale declared, no paragraph) is left out rather than given
full marks. The score is for comparing the pages of one app and following a page
between releases — not for comparing apps, and never for readiness. The page keeps
the measures, so `--from` re-scores an older run. `--score=false` skips it.

Each page is also read for the **WCAG** criteria a tool can decide, in light mode:
as loaded, narrowed to 320 px, with wider text spacing, then tabbed through from
the top. Each finding names its criterion:

| Check | Criterion | Finding |
|---|---|---|
| no accessible name | 1.1.1, 4.1.2, 3.3.2 | a button, link, form control or image with an empty name (from `aria-labelledby`, `aria-label`, a label, `alt`, its text or `title`). The Image widget renders an empty alternative text as `alt="" role="img"`, which is unnamed, not decorative |
| no page language | 3.1.1 | `<html lang>` missing or empty |
| link by colour only | 1.4.1 | a link in running text with no underline or border, the weight of the text around it, and under 3:1 against that text |
| level-1 heading, heading level skipped | 1.3.1 | no `h1`, more than one, or a level skipped on the way down — warnings, since WCAG does not require headings |
| field boundary faint | 1.4.11 | a text field, select or text area whose border and fill both stay under 3:1 against what is behind it, so nothing shows where to type — a warning. A bare field inside a box that draws the boundary is measured by the box; disabled and read-only fields are exempt. Colours are read as Chromium computes them, `color-mix()` results (`color(srgb …)`) included; a field over an image, or in a colour space it does not convert (`oklch()`, `lab()`), is not decided and not counted. Atlas's default input border is about 1.4:1 on white |
| no reflow at 320 px | 1.4.10 | the page scrolls sideways in a 320 CSS px window; the element reaching furthest is named. A table that scrolls in its own box is allowed |
| lost at wider text spacing | 1.4.12 | with WCAG's text-spacing overrides set (line height 1.5, letter spacing 0.12 em, word spacing 0.16 em, 2 em after a paragraph), text is cut off or painted over that was not at the default spacing — at each of `--widths` |
| focus not visible | 2.4.7 | a control that takes focus and nothing on screen changes, over its box and 16 px around it (a wrapper's `:focus-within` ring counts) |
| focus faint | 1.4.11 | its focus indicator reaches 3:1 against what was there before on fewer pixels than half a 1 px line around it — a warning |
| focus hidden | 2.4.11 | covered entirely, by a sticky bar or another layer that paints, while it has focus; a transparent layer (a widget's own click-catcher) hides nothing. The element painting over it is named |

A coverage table lists which pages fail each criterion. A clean page is "no
automatic WCAG failure found", never "accessible": whether a name is meaningful,
the focus order, keyboard operation beyond Tab, the boundary of a control other
than a text field, text resized to 200 % and anything in a flow rather than on a page are for a person. The model side of
the same checks is lint rules A11Y001, A11Y002 and A11Y005. `--focus=false` skips
the tabbing, `--wcag=false` all of it.

**Screenshots.** In the HTML report each finding is shown as well as listed: its
widget, found by name, boxed in magenta and cropped with 24 px around it, in the
mode and at the width the finding was made in, under the section of its finding
and captioned with its annotation key. `--evidence` caps them per page (default
8, failures before warnings; `0` for none) and the Pages section counts what was
left out. A screenshot is evidence for its finding and decides nothing: a
finding whose widget cannot be found keeps its row and has no picture. On an
8-page app they cost no measurable time and about 4 KB each.

**Changes since a baseline.** `--snapshot <dir>` saves the run: its JSON and a
screenshot of each page (light mode, 1280 px wide, as tall as its content).
A later run with `--baseline <dir>` compares each page, matched by URL, pixel by
pixel as pixelmatch does, and shows each changed area before and after, with
the page's score part by part. It also lists pages that are new, gone or could
not be compared, and why. A change is a prompt to look, never a failure: it is
often the fix you made. `--mask <selector>` paints over what changes every run
(a date, a live counter, a generated id); give both runs the same mask. On an
8-page app with its live counters masked, an unchanged app compared clean on 7
pages, and the eighth showed the error reference it generates each time.

**Pop-ups.** A page with a pop-up layout usually has no URL, but a measured page
often has a button or link that opens it without running logic: its action only
shows the page, or creates an object and shows it. `report ui` finds those in the
pages' MDL (the page, its snippets and its layout's snippets), clicks the button,
and measures the dialog alone — everything behind it is hidden — in both modes, then
closes it with Escape; an object the button created is never saved. The Pages table
says "reached by `btnNew` on `Obs.Overview`". A create runs the entity's event
handlers, as the journeys of `report tests` and `report performance` write data:
point it at a dev or test app. `--dialogs=false` skips this.

A button that calls a microflow or nanoflow is clicked only with `--dialog-flows`,
and only when that flow itself shows exactly one page, a pop-up. The flow runs —
whatever it changes or calls — so this is for a dev or test app. The dialog does not
name its page in the DOM, so its header must match the page's title in the model; a
flow that opens no dialog, or another one (a message, another branch), leaves the
page **not checked** with what it opened. The Pages table says "reached by `pInfo`
on `Shop.Menu`, calling `Shop.ACT_Product_Info`".

A pop-up that buttons open, but none that can be clicked, is **not checked** with
which buttons and what is missing, so the reader knows what to do first: the page
the button is on is not measured (with that page's own reason), is a pop-up itself
(a pop-up is opened only from a page loaded by its URL), or failed; or the button
calls a flow and `--dialog-flows` is off. Those `--dialog-flows` would click come
first; the first opener is named, and one on another page, the rest counted. A button in a snippet is named on the page
that uses it. A pop-up nothing opens keeps "needs a page parameter".

```bash
mxcli report ui -p app.mpr --dialog-flows -o ui.html
```

A page that needs a parameter, or has no URL, is listed as **not checked**, with
why — unless a pop-up button or a journey opens it. `--journeys-cmd "<command>"` runs the same journey
script `report tests` and `report performance` run, with `$MXCLI_UI_PROBE` set to a
module mxcli writes; the step logger hands it the Playwright page after logging the
step:

```js
if (process.env.MXCLI_UI_PROBE)
  await require(process.env.MXCLI_UI_PROBE).probe(page, pages, { journey, step });
```

The last name in `pages` is the page on screen. Once it has settled, it is measured
where it stands, once per run, by the same walks — except the focus walk (a control
that loses focus can run an on-leave microflow), `--stretch-text` and the baseline
screenshot — and the window size, colour scheme, `theme-dark` and scroll position are
put back before the journey goes on. The Pages table says which journey and step
reached it; a page the probe also opened by URL keeps that result. A pop-up a journey
reached is measured with the page behind it. Without `$MXCLI_UI_PROBE` the line does nothing,
so the journey keeps it for the other reports.

```bash
mxcli report ui -p app.mpr --journeys-cmd "npx playwright test journeys/" -o ui.html
```

**Page load.** Before any walk touches a page, the browser's own timing is read:
time to first byte, first and largest contentful paint (and the widget that painted
it), when the page was ready, layout shift (CLS) with the widgets that moved most,
requests and runtime calls (`/xas/`), bytes transferred and the page's weight — in
the *Page load* section, banded as Core Web Vitals (LCP 2.5 s / 4 s, CLS 0.1 / 0.25,
TTFB 0.8 s / 1.8 s). The app runs on your machine, so the timings rank pages rather
than predict production; layout shift and weight carry over. The first page loads
the client into an empty cache (on GitPizza 7.3 MB; every later page transfers a few
hundred KB of its 6 MB weight). A page a journey reached counts the step that opened
it, without paint timings. `--load=false` skips it.

SVG text (a chart's labels) is measured as it is painted: by its `fill`, or its
`stroke` when it has none, over the shapes drawn before it in its `svg` (a chart's
white plot area) as well as the boxes it sits in, not by the CSS `color` it
inherits. Text over an image, a filter or a blend mode, or SVG text with a gradient
or pattern fill, is **not decided** — neither is ever counted as passed. Hidden text, text clipped away by an ancestor's overflow
and inactive controls are skipped (WCAG exempts the last). Sign-in is as `mxcli
playwright check`: `--role`, `--user`/`--password`, or a demo user. The design and
its measurements are in the
[proposal](https://github.com/ako/mxcli/blob/main/docs/11-proposals/PROPOSAL_report_ui.md).
Accept a finding, status `accepted` and why, with `contrast:<page>:<widget>`
(light), `contrast-dark:<page>:<widget>` (dark), `darkmode:<page>:<widget>` (does
not follow dark mode), `palette:<#rrggbb>` (off the palette) or
`layout:<page>:<check>:<widget>` (`hscroll`, `cut`, `covered`, `overlap`, `small`,
`spill`, `touching`, `mismatched`, `unequal`; a pair is `a + b`), `wcag:<page>:<check>:<widget>` (`name`,
`lang`, `link`, `h1`, `heading-skip`, `boundary`, `reflow`, `spacing`, `focus`, `focus-faint`, `focus-hidden`), or take a score part out of a page's score
with `score:<part>:<page>` (`palette`, `type`, `typefaces`, `spacing`, `alignment`,
`line-length`, `line-height`, `density`).

## translations

Per language the project settings configure, how many of the app's translatable texts
have a translation — the app's modules and the project's own documents (navigation,
system texts) in the headline, Marketplace and excluded modules counted apart — with a
module × language table, the app's documents with untranslated texts per language
(most first, with examples), translations whose `{n}` placeholders differ from the
default text's, and languages with texts in the model that the settings do not
configure. Page templates and building blocks are not counted.

```bash
mxcli report translations -p app.mpr -o translations.html
```

`mx check` reports no error for a missing translation, completeness checking on or
off (measured on 11.16.1), so this is the check that finds them. To fill a language,
`describe translations without marketplace for nl_NL` writes every text with an empty
target where it is missing; see [Translations](../language/translations.md). Accept
a language that ships incomplete with `language:<code>` (status `accepted`), and
placeholder mismatches with `placeholders:<code>`. In readiness both are risks, never
blocking.

## agents

For every AI agent document, every microflow that registers functions with GenAI
Commons, and every published MCP server: its tools, and what each can reach through
the whole call chain — what it reads, saves, deletes and sends out, which workflows it
starts, and which Java or JavaScript it runs. A tool that runs another agent is followed
into that agent's tools. Each effect comes with the path that leads to it:

```text
AskB deletes Lab.Note: Lab.Tool_AskB → Lab.AgentB → Lab.Tool_Purge → Lab.Note
  (on this path Lab.AgentB is set to ask the user before Purge)
```

```bash
mxcli report agents -p app.mpr -o agents.html
```

Beside each tool are the facts that bear on protection: whether it asks the user
first, whether its microflow applies entity access, whether a flow on the way
mentions the current user, and where access rules limit an entity's rows per user but
are not applied. The page states facts only: no score and no verdict. An annotations
file can set its title and summary; it has no item keys.

**What it cannot see.** Agent Commons can also keep an agent and its tools in the
database. The model does not hold those, so the page names the microflows that run one
instead of listing its tools; an app with no agents on the page may still have them.
What a remote MCP server's tools do is not in the model either. Nothing is run against
the app or a model. `report all` writes this kind only when the app has an agent, a published MCP server or
a flow that runs a stored agent; readiness does not read it.

## readiness

One go/no-go page rolled up from the other reports, with its verdict rule stated:
**blocking** (consistency errors, a release that destroys data, a high or critical
vulnerability, a location fixed to localhost or a test host, a literal credential, an
open high security finding, a failing test or journey, an unbuilt requirement of the
milestone being released), **risks** (among them, per page, text below WCAG AA in
each mode, layout defects that hide or block content, Java libraries whose licence is
strong copyleft or not recognised, WCAG failures beyond contrast, a language with
untranslated texts or placeholder mismatches,
and a page the UI report could not measure — never the palette, the visual
consistency score or the WCAG warnings), **accepted** (with what accepts each), the
administrator's checklist, which reports were assessed, and what no model report
covers. A report that was not given, or could not check, is "not assessed", and keeps
the verdict at "not assessed in full" — never "ready".

```bash
mxcli report readiness --dir docs/reports --milestone M2 -o docs/reports/readiness.html
```

Sign a blocking item off with `readiness:<key>`, status `signed off`, and a note.

## Skills

Each kind has a skill with the judgement the command cannot make and the traps found
building the reports by hand: `report-architecture`, `report-tests`,
`report-security`, `report-performance`, `report-traceability`, `report-map`,
`report-release`, `report-dependencies`, `report-configuration`, `report-ui`, `report-translations`,
`report-agents`, `report-readiness`.
The scored report has `report-quality`, and `assess-quality` combines all of them
with the manual review no rule can do.
