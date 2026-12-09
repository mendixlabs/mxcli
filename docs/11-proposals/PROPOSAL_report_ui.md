---
title: report ui — a deterministic UI quality report (contrast, palette, dark mode, layout)
status: draft
date: 2026-12-04
related:
  - PROPOSAL_default_styling.md
  - PROPOSAL_atlas_design_system.md
  - proposal-playwright-testing.md
  - .claude/skills/mendix/theme-styling/SKILL.md
  - .claude/skills/verify-in-runtime.md
---

# Proposal: `report ui` — a deterministic UI quality report

**Tracking:** ako/mxcli#2894

## Problem Statement

The reports answer what a model holds and how it behaves (architecture, security,
tests, performance, readiness). None of them answers **"can people read and use
what this app shows?"** Today that is a person looking at screenshots, which is:

- **Not repeatable.** Two reviewers, or one agent run twice, judge contrast and
  alignment differently. A screenshot read by a model is an opinion.
- **Blind to dark mode.** An mxcli theme can switch to dark, but nothing checks the
  dark variant. The theme skill names the failure: *"A hardcoded
  `--font-color-default` is invisible on a dark ground"*. A literal colour outside
  the palette is wrong under every theme but one, and the build stays green.
- **Late.** Styling that is off-palette or unreadable is found after release, by
  users, if at all.

A UI quality report gives a team, or an agent iterating on a theme, a verdict that
is the same every time on the same app and data. It should state what it measured,
and also what it could not decide.

**Who benefits:**
- Teams preparing a release. Contrast failures become a readiness risk.
- Agents building or re-theming an app. They get a list of exact failures to fix
  instead of a screenshot to interpret.
- Accessibility reviews. The report gives a WCAG AA baseline for the colour and
  target-size criteria, with what it did not cover listed.

## Principles

1. **Measure the DOM, not pixels.** Contrast, colours, boxes and spacing come from
   computed styles and `getBoundingClientRect` in the rendered page. They are exact
   for a given DOM. Pixels are blurred by antialiasing, and their result changes
   with fonts and GPU.
2. **Screenshots are evidence, not the verdict.** Each finding gets a crop with the
   element boxed. The one exception is text over an image or gradient (below).
3. **Undecided is not passed.** What the engine cannot decide is listed as *not
   checked*, with the reason. This is the same rule as readiness's "not assessed in
   full".
4. **Same app, same data, same answer.** The run pins viewport, device scale,
   fonts, colour mode and seed data, and disables animations and the caret. The
   page states the database state it ran on, as the journey log does.

## What it checks

Three layers, cheapest first, and a score built on them. Layers 1 and 2 are the first deliverable.
WCAG beyond contrast adds rules to layers 1 to 3; it is listed on its own below.

### Layer 1: Static, with no app running

| Check | Source | Finding |
|---|---|---|
| Literal colour in a widget's or page's inline `style` | catalog `widgets.Style`, `pages.Style` (schema 20+) | `#hex`, `rgb()`, `hsl()` or a named colour outside a `var(--…)` |
| Literal colour in project SCSS outside the palette files | `theme/web/**/*.scss`, minus `custom-variables.scss` and the token files `mxcli theme` writes | same, per file and line |
| Atlas variable pinned to a literal | `theme/web/*.scss` | `--font-color-default: #333`, the theme skill's rule 3 |
| Class or design property the theme does not declare | catalog `Class`, `ThemeRegistry` | a class used in the model but defined nowhere in the compiled theme sources |

The widget and page rows are **lint rules** (Starlark: the lint context already
exposes `Style` and `Class`). They also run in `mxcli lint` and the scored report.
The SCSS rows read files, which Starlark rules cannot. They are collected in Go by
the report and also offered as `mxcli theme check`.

### Layer 2: Rendered, per page × role × colour mode

The page walk is `mxcli playwright check`'s: the same embedded Node and Playwright
probe, the same login per role through demo users, and the same settle logic
(`cmd/mxcli/docker/pagecheck*.go`). For each page it adds a UI probe:

- **Contrast**, with our own check (decided: no axe-core dependency). For every
  visible text node, the check takes the computed `color` and the element's chain
  of ancestors, and composites the chain the way the browser paints it:
  - **Only layers above the deepest opaque background count**, unless an element
    at or above it has `opacity` < 1, in which case the backdrop shows through and
    the layers below count too.
  - **`opacity` is composited as a group**: the subtree is rendered over
    transparent, scaled by the opacity, then laid over the backdrop. Multiplying
    the text colour's alpha instead gives a different, wrong ratio.
  - **Gradients are decided**, not skipped: their stops are explicit colours, so
    the check composites every combination of stops and midpoints and keeps the
    worst ratio.
  - It then applies the WCAG relative-luminance formula: AA is 4.5:1 for text, and
    3:1 for large text (≥ 24 px, or ≥ 18.66 px bold) and for UI component borders.
    Each failure records the element, its text, its foreground and background
    colours, the ratio and the required ratio.
- **Not checked**, and listed as such: text over a `url()` image, `image-set`,
  `conic-gradient`, a `filter` or a `mix-blend-mode`. A screenshot can then decide
  some of them (sample the text box's pixels, cluster into foreground and
  background); a result decided this way is marked *from pixels* and kept apart.
- **Icons** are non-text (WCAG 1.4.11): a glyph of an icon font (Material Icons
  or Symbols, Glyphicons, Font Awesome, Atlas) needs 3:1, and the finding names it
  as an icon, not by its ligature (`local_fire_department`).
- **The whole page counts, not the first screen.** Atlas's body scrolls, not the
  window, so text below the fold lies outside the body's box. Only an ancestor that
  clips on an axis it does not scroll (`overflow: hidden` or `clip`) hides text.
  Treating every `overflow` ≠ `visible` as a clip measured 34 text runs on
  GitPizza's home page instead of 121, and missed 11 real failures with them.
- **Skipped**, because WCAG exempts it or nobody can see it: text entirely clipped
  away by an ancestor that does not scroll (Atlas's collapsed sidebar, a
  carousel's other slides), `display: none`,
  and **inactive controls**. Mendix disables a link by class (`.mx-link.disabled`
  with `opacity: .65`), with no `disabled` or `aria-disabled` attribute, so the
  exemption must recognise the class or it is a false positive.
- **Limitation:** a translucent sticky header's ground depends on what scrolls
  under it. It is measured at scroll top, and the finding says so.
- **Colour modes:**
  - **Light** is the default.
  - **Dark** sets `prefers-color-scheme: dark` and adds `theme-dark` to `<html>`.
    These are the two ways an mxcli theme turns dark.
  - A mode the theme does not define is skipped and says so.
- **Off-palette computed colours.** Every distinct computed `color`,
  `background-color` and `border-color` is compared with the theme's tokens (the
  `:root` custom properties). Anything off-palette is listed with where it appears.
  **Colours baked into widget modules** (Data Grid 2 pager, row-select checkboxes,
  popover shadows: the theme skill's "tokens stop at Atlas Core") are reported
  too, not excluded. Each is attributed to the module whose theme source sets it,
  with the fix: override that selector in the project theme, mapped to a token.
  Users see these colours, so the app is off-palette until they are overridden.
- **Hard-coded in dark mode.** An element whose background flips between modes
  while its text colour stays the same. This is the "invisible on a dark ground"
  defect, and it is found even where contrast happens to pass.

### Layer 3: Layout (second deliverable)

From element boxes and computed styles, at desktop (1280), tablet (768) and phone
(390) width:

| Check | Rule |
|---|---|
| Horizontal scroll | `document.documentElement.scrollWidth > innerWidth` |
| Cut-off text | the text's own range rect is **partly** outside the clip box of any ancestor with `overflow` ≠ `visible`, horizontally **or vertically** (fixed heights, `line-clamp`). Tested against every clipping ancestor, not only the nearest: the cut is often in an inner wrapper while the outer box looks fine |
| Spilling text | with `overflow: visible`, the text's range rect extends past the nearest ancestor that draws a box (background or border): it runs out of a card, button or cell over its neighbour. Usual cause: an unbroken string (email, URL, ID) without `overflow-wrap` |
| Spill under a neighbour | a spilling text range that intersects a **later sibling's** box: the neighbour paints over it, so the text is lost with no ellipsis to say so. **Warning**, the worst of the three |
| Squeezed sibling | a flex item whose text box is narrower than its content (`scrollWidth > clientWidth`, or width ≈ 0) because a long sibling took the row: a count or badge cut to "13 \|" or gone. Fix is usually `min-width: 0` plus ellipsis on the long sibling |
| Detached icon | an icon (svg, icon font, disclosure triangle, bullet) and its label in one item, where the label's **first line** (`Range.getClientRects()[0]`) is not on the icon's line: their vertical centres differ by more than half a line, or the label starts at or left of the icon's x. The label was too long to sit beside its icon and wrapped under it. **Warning**: the item no longer reads as one row. Fix is usually `display: flex; flex-wrap: nowrap` on the item, `min-width: 0` and an ellipsis on the label |
| Truncated values | `text-overflow: ellipsis` (or `line-clamp`) that actually hides text (`scrollWidth > clientWidth`). **Info**, not a defect: a design choice, but the user cannot read the value. Reported per column for grids, as "cut in n of m rows" |
| Column balance | for grids, tables and grid-like rows (CSS grid or flex rows repeated down a list): per column, widest content ÷ column width, with the content's natural one-line width measured on a `white-space: nowrap` clone. A column that is **truncated** in most rows, or **wraps** to 3 or more lines and so sets the row height, while a sibling uses under ~50% of its width, is **info**. The finding says what rebalancing buys: the sibling's width cut to its widest content plus padding, the freed width given to the needy column, and the line count and table height re-estimated from the natural widths. (Written: `uiprobe/columns.js`, `--columns`, key `columns:<page>:<widget>:<column>`; HTML tables and ARIA grids, not card rows. On a Data Grid 2 built for the purpose, titles cut in 4 of 5 rows beside three columns using under a quarter of their width: 628 px freed, no row cut) |
| Edge contact | the content region (`.region-content` / `.mx-page`) has an inline padding under ~8 CSS px, so its text, buttons and boxed elements (background or border) touch the window edge. Reported **once per page**, listing what touches, not once per element. Full-bleed regions (top bar, sidebar, footer, fixed or sticky elements) are excluded, since edge to edge is their design |
| Ragged content edge | the left edges of a page's top-level blocks (title, buttons, grid text) do not share one line: they differ by more than the near-miss range, e.g. a title at 0 px above grid text at 10 px. The near-miss rule below catches 1–3 px; this one catches larger offsets between blocks. Box edges count as well as text edges, on **both** sides: a row of tiles wider than the card stacked under it is the same defect |
| Unequal siblings | repeated siblings of one kind (same widget type and class, in one row: KPI tiles, cards, buttons) whose heights or widths differ by more than 2 CSS px. Usually content-driven (one tile has a subtitle) and fixed with `align-items: stretch` or a shared min-height. **Info** (Written, ako/mxcli#2901: `layout.js`, key `layout:<page>:unequal:<container>`. A layout-grid column holding one element stands for it, so Atlas's cards in their own columns are siblings; widths are compared only between boxes of boxes (tiles, cards), as a button, chip or cell is as wide as its text. On GitPizza: KPI tiles 193–270 px wide, menu cards 581–611 px tall) |
| Fallback typeface | text whose **rendered** font, from DevTools' `CSS.getPlatformFontsForNode`, is not one of the page's fonts (the body's rendered font plus the theme's heading and monospace fonts), and above all the browser's default serif. The computed `font-family` is not enough: it names what was asked for, not what was drawn. Usual cause: a chart library that sets its own `font-family` on SVG text, naming a font that is not loaded. **Warning**. Text drawn on a `<canvas>` has no DOM and is listed as not checked |
| Touching controls | two adjacent buttons or links styled as buttons with a gap under ~4 CSS px, horizontally or vertically. They read as one control, and a mis-tap hits the neighbour. **Warning**; it also feeds the WCAG 2.5.8 target-spacing check |
| Mismatched control group | the parts of one input group (a filter's operator button, its text field, a date picker's calendar button: siblings in one `.input-group` or flex row) differ in height or in top or bottom edge by more than 1 CSS px. **Warning** (Written, ako/mxcli#2901: key `layout:<page>:mismatched:<group>`. A part is the outermost box it draws round its one control, and the parts must be joined edge to edge with a text field among them: GitPizza's search field 12 px from its cart button read as a 20 px input beside a 44 px button until both were required) |
| Overlap | two visible text or control boxes intersect (popups and overlays excluded). Floating elements (`position: fixed/sticky/absolute`) are tested too: they are where overlap comes from |
| Small targets | buttons, links and inputs under 24×24 CSS px (WCAG 2.5.8) |
| Near-miss alignment | siblings in a flex or grid container whose left edges differ by 1–3 px |
| Off-scale spacing | margin, padding or gap not on the theme's spacing scale (`--spacing-*`) |

Near-miss alignment and off-scale spacing are heuristics. They are **info**
severity, and annotations can accept them.

**Hidden is not cut off.** Text *entirely* outside its clip box is hidden on
purpose (Atlas's collapsed sidebar clips every label away) and is skipped by every
check, contrast included. Text *partly* outside is cut off and reported. Without
that split every collapsed menu is a finding.

**Data length is the real cause, so provoke it.** Test data is short; production
data is not. Two deterministic levers:

- Every layout check runs at all three widths; most spills appear only at 390.
- `--stretch-text` (off by default) applies pseudo-localisation before measuring:
  captions and data text are lengthened by about 40% (the usual allowance for
  German or Dutch translations) in the browser, then the layout checks rerun.
  Findings under it are labelled *would break with longer text*, never mixed with
  what is broken now. (Written: `uiprobe/stretch.js`, annotation
  `stretch:<page>:<check>:<widget>`. Each word repeats its own letters, so it
  gains no break opportunity. On GitPizza, with no layout finding at any width,
  it found 32, among them the demo banner cut by 186 px at 768 px, and added
  about 3 s to a 67 s run.)

Measured on a user-supplied screenshot of a Mendix data grid (8 rows × 8 equal
columns, 2× pixels): the description column was cut with an ellipsis in **8 of 8**
rows and the location column in 2 of 8, while the `Nr` column used **3%** of its
width and three others under 40%; ~600 px of idle column width sat next to the one
column that needed it. The same screenshot showed placeholder text cut at the
bottom by an inner wrapper (the outer box did not overflow), and a floating button
covering the grid's column-chooser and running off the right edge. The content
region had no margin at all: the page title's ink started at x = 1, the "Nieuwe
waarneming" button ran from x = 0 to 1999 of 2000, and the grid's row stripes and
separators from x = 2 to 1997. Only the cell padding kept the grid text 20 px in,
so the title and the grid's text also disagreed on their left edge. The row
buttons "Openen" and "Taak" touched: the first's border ended at x = 1832 and the
second's fill began at x = 1832, a gap of 0. In every grid filter, the button
part ("=", "Ab", the calendar) ran from y = 410 to 453 and the text field beside
it from 410 to 446: the button is about 19% taller (22 vs 18 CSS px), and the
bottom edges miss by about 3.5 CSS px. The dropdown filters matched the text
fields, so it is the buttons that are off. All of these are
DOM-decidable with the rules above; from pixels only the ellipsis and the column
use were measurable, and not how much text the ellipsis hides.

A second screenshot (a non-Mendix catalog page, read by eye) showed the cases the
grid did not. Its card titles are long identifiers with no spaces
(`WerkplekBeschikbaarheid_WerkbakTaak`), which cannot wrap: 6 of 18 titles run past
their card, by up to ~65 px, and 2 of those are painted over by the next card, so
the end of the name is lost without an ellipsis. In the side tree, all 5
namespace headers are cut at the panel edge without an ellipsis, and 7 of 18 rows
lose part or all of their property count to the long name beside them. Two
lessons: identifiers are the commonest unbreakable string in a model-driven app
(entity, attribute and module names), and the checks are DOM rules, not Mendix
rules, so nothing in them depends on the widget library.

A third screenshot (the same catalog app's Connect table, 9 rows) is the wrapping
form of column balance. The URL column is about 956 px wide; its widest value
fills 477 px (50%) and the median about 240 px (25%). The description column
beside it is about 355 px wide and wraps every row: 2 to 7 lines (by eye), about
37 lines in all, and it alone sets every row's height. Cutting the URL column to
its widest value plus padding frees about 450 px, which makes the description
column about 2.3× as wide and takes it to roughly half the lines and half the
table's height. Nothing is cut off and nothing overflows, so no other check sees
it; this is the case the wrap clause exists for.

A fourth screenshot (the catalog's class tree, scrolled) shows the detached icon.
Of the tree's 5 group headers, the short one (`dash:`) has its disclosure triangle
inside the label's line (triangle y 212–215, label 206–217). The other 4 are
namespace URLs: each triangle sits alone 13–17 px above its label (e.g. triangle
428–431, label 444–458), and the label starts at x = 343, under the triangle at
338–350 instead of after it. The label then runs into the panel edge (ink to 642,
border at 643) and is cut without an ellipsis. The short header is the control:
the same markup is fine until the text is long, which is why this belongs with
the data-length checks and `--stretch-text` would surface it on any tree whose
labels are only short in test data. The same page's table cards repeat the spill
cases: titles in three columns are cut mid-word, and in the fourth they run past
the card and the panel to the window edge.

A fifth pair of screenshots (a Mendix dashboard page) gave three more. Its six
KPI tiles are equally wide (313–314 px) but not equally tall: 106, 129, 106, 153,
106 and 106 px, because two carry a subtitle of one and two lines. The tile row
runs from x = 18 to the window edge at 1999, while the grid card below it runs
from 27 to 1990: the two blocks disagree by about 9 px on each side (4.5 CSS px),
and the last tile touches the window edge, where the floating button covers it.
Below, every chart's labels, tick values and axis titles are drawn in a serif
face (by eye: Times) on a page set in a sans-serif, the fallback-typeface case.

### Visual consistency score (third deliverable)

There is no validated measure of "beautiful". There are measures that track it and
that a designer would check by hand, so the report scores **visual consistency**,
not beauty. Each page and mode gets a score from 0 to 100 built from named parts.
Every part shows its formula, its target and its own score, so a low score always
names what to change. The inputs are the element boxes and computed styles the
layout layer already collects, plus one screenshot for the advisory measures.

| Part | Measure | Full marks when | Source |
|---|---|---|---|
| Palette | share of painted area (text and backgrounds, by box area) in a theme token's colour | 100% | the palette harvest |
| Type scale | share of text, by characters, whose font size is on the theme's scale (`--font-size-*`) | 100%; with no scale found, ≤ 6 distinct sizes | computed `font-size` |
| Typefaces | distinct font families and weights in use | ≤ 2 families, ≤ 3 weights | computed `font-family`, `font-weight` |
| Spacing | share of non-zero margins, paddings and gaps on the spacing scale (`--spacing-*`) | 100% | computed box model |
| Alignment | distinct left edges of content blocks per container, edges within 1 px merged, near-misses counted twice | one edge per column of the layout grid | element boxes; after Ngo et al.'s alignment measure |
| Line length | share of paragraph text whose average line holds 45–75 characters | 100% | text length ÷ (box height ÷ line height); Bringhurst's 45–75 |
| Line height | share of multi-line text with line height ≥ 1.4 × font size | 100% | computed `line-height`; WCAG 1.4.8 (AAA) asks 1.5 |
| Density | content area ÷ viewport area | 0.3–0.6 | element boxes; after Ngo et al.'s density measure |

**How the score is built:**
- **Part scores:** each part scores 100 × the share it measures. A part with a band
  scores 100 inside the band and falls off linearly outside it, reaching 0 at twice
  the distance.
- **Page score:** the mean of the parts, with equal weights by default. Weights are
  configurable, and a part can be switched off. (Written: `--score-weights
  part=weight`, 0 off, recorded in the JSON and applied to `--from`; on GitPizza,
  `palette=2,density=0` moved the app score from 80 to 81.)
- **Accepting a part:** an annotation (`score:<part>:<page>`) takes a part out of a
  page's score with a reason, for example a dashboard that is dense by design.
- **App score:** the mean over the pages checked, shown with its spread.
- **Trend:** `--baseline` with an earlier run's JSON shows the score's change per
  page and per part.

**What it is good for, and what not:**
- It is meant as a trend between releases and a comparison between pages of one
  app. An absolute number across different apps says little, and the page says so.
- It never gates readiness. It is information.

**Advisory measures**, shown with their values and no score or verdict:
- **Balance and symmetry**, from Ngo, Teo & Byrne (2003), "Modelling interface
  aesthetics": the visual weight of boxes either side of the centre lines.
- **Colourfulness**, the Hasler & Süsstrunk (2003) metric on the screenshot.
- **Visual complexity:** quadtree leaf count on the screenshot.

Reinecke et al. (CHI 2013) showed colourfulness and complexity predict users' first
impression of a page's appeal. Their model was fit to user ratings and varies by
culture, so these are estimates of appeal, not verdicts. The Aalto Interface
Metrics project computes many of these measures and is a reference for checking the
implementation's numbers.

### WCAG beyond contrast

Contrast is one success criterion of WCAG 2.2 AA. These are the others a tool can
decide mechanically, placed in the layer that can see them. Each finding names its
criterion, so the report reads as a partial WCAG audit with the uncovered criteria
stated rather than implied.

**From the model** (layer 1: lint rules, so they also run in `mxcli lint` and the
scored report, with no app running):

| Rule | Criterion | Finding |
|---|---|---|
| Image with no alternative text | 1.1.1 Non-text content | a static or dynamic image widget with an empty alternative text and not marked decorative |
| Icon-only button or link | 4.1.2 Name, role, value | a button or link with an icon, no caption and no tooltip: it has no accessible name |
| Input with no label | 1.3.1, 3.3.2 Labels | an input widget with its label hidden and no replacement label |
| Clickable container or image | 2.1.1 Keyboard, 4.1.2 | a container or image with an on-click action: a `div` to a keyboard and a screen reader unless the client adds a role and focus. Whether this Mendix version does is measured in the browser before the rule ships |
| Page title missing or shared | 2.4.2 Page titled | a page with no title, or the same title as another page |

The catalog properties each rule reads (alternative text, label visibility, caption,
tooltip, on-click action) are confirmed against Studio Pro-authored widgets before
the rule is written, as DESIGN002's `Style` was.

**From the rendered page** (layer 2, on the same walk as contrast):

| Check | Criterion | Rule |
|---|---|---|
| Component and focus contrast | 1.4.11 Non-text contrast | an input's or button's border against the ground beside it, and the focus indicator against its ground: 3:1. Same compositing as text |
| Focus visible | 2.4.7 Focus visible | tab through the page; each focused element must change its outline, box shadow, border or background |
| Focus not hidden | 2.4.11 Focus not obscured (minimum) | the focused element is not entirely covered by a sticky header or footer (`elementFromPoint` at its box) |
| Link told apart by colour only | 1.4.1 Use of colour | a link inside running text, without underline, whose colour differs from the text around it by less than 3:1 |
| Accessible name | 4.1.2, 1.1.1, 3.3.2 | buttons, links, inputs and images with an empty accessible name, from `aria-labelledby`, `aria-label`, `label[for]` or a wrapping label, `alt`, text content and `title`, in that order. This is the common subset of the accessible-name algorithm; a name it cannot compute is *not decided* |
| Page language | 3.1.1 Language of page | `<html lang>` missing or empty |
| Heading structure | 1.3.1 Info and relationships | no `h1`, more than one, or a skipped level |

**From layout** (layer 3, which already measures boxes and clipping):

| Check | Criterion | Rule |
|---|---|---|
| Target size | 2.5.8 Target size (minimum) | a pointer target smaller than 24 × 24 CSS px without 24 px of clear spacing. This replaces the layer's own tap-target threshold |
| Reflow | 1.4.10 Reflow | horizontal scroll at **320** CSS px wide (the criterion's width), besides the 390 px phone check |
| Text spacing | 1.4.12 Text spacing | apply WCAG's overrides (line height 1.5, paragraph spacing 2 em, letter spacing 0.12 em, word spacing 0.16 em), then rerun cut-off, spilling and overlapping text. A finding is text that fits only at the default spacing |
| Resize text | 1.4.4 Resize text | the same checks at 200 % text zoom |

**Not covered, and said so on the page:** whether an alternative text or label is
*meaningful*, whether the focus order makes sense, captions and audio description,
error suggestion wording, timing, motion, and anything in a flow rather than on a
page (a wizard, a dialog opened by an action). A clean result is "no automatic
WCAG failure found on N pages", never "accessible".

### Optional: Screenshot regression

`--baseline <dir>` compares each page's screenshot with an earlier run using
pixelmatch and a threshold. It reports **changed** pages, never "wrong" ones: a
change is a prompt to look. Dynamic regions (dates, ids) are masked by selector.

## Proposed CLI

This adds no MDL syntax. It is a report kind with the house style, JSON envelope,
annotations and `report all` integration.

```bash
# app already running (run --local), all navigation pages, every role with a demo user
mxcli report ui -p app.mpr --base-url http://localhost:8080 -o docs/reports/ui.html

# boot it, both modes, phone and desktop, against a known seed
mxcli report ui -p app.mpr --local --modes light,dark --viewports 390,1280 \
  --database "fresh seed 2026-12-04" -o ui.html

# static layer only (no app): lint rules + SCSS
mxcli report ui -p app.mpr --static -o ui.html

# regression against the last release's run
mxcli report ui -p app.mpr --local --baseline docs/reports/ui-v1.4 -o ui.html
```

| Flag | Meaning |
|---|---|
| `--base-url`, `--local`, `--run` | as `report tests`: use a running app, or boot one |
| `--pages`, `--roles` | default: the navigation's pages, every role with a demo user |
| `--modes` | `light`, `dark` (default: both where the theme defines dark) |
| `--viewports` | widths in CSS px (default `1280`; layout checks use all given) |
| `--evidence <n>` | crop up to n findings a page, widget boxed, failures first (written; default 8) |
| `--snapshot <dir>` | save the run as a baseline: JSON and page screenshots (written) |
| `--baseline <dir>` | earlier run's screenshots and scores for regression (written) |
| `--mask <selector>` | paint over what changes every run in the page screenshots (written) |
| `--static` | layer 1 only |
| `--stretch-text` | lengthen captions and data text by about 40% in the browser and rerun the layout checks; findings are labelled *would break with longer text* (written) |

**Annotation keys:**
- `contrast:<page>:<selector>`
- `palette:<colour>`
- `layout:<check>:<page>`
- `page:<page>`

An accepted brand colour or an intentional overlap carries a verdict and a note,
as in the other reports.

**Readiness:**
- Contrast failures on body text are a **risk** (a team may ship with them), never
  blocking.
- A page that could not be rendered says *failed: why*, as with tests.

## The page

House style, like the other reports:
- **At a glance:** pages × modes checked, contrast failures, off-palette colours,
  layout findings and not-checked items, as tiles with a status.
- **Contrast:** grouped by page and mode. Each row has the element, its text, its
  foreground and background swatches, the ratio and the required ratio, plus a
  boxed crop.
- **Palette:** the computed colours found, with swatches. Each is matched to its
  token, or marked off-palette with where it appears.
- **Dark mode:** elements that did not follow the flip.
- **Layout:** findings by check and viewport.
- **Visual consistency:** the page and app scores, each part with its formula,
  value and target, the trend against the baseline, and the advisory measures.
- **Not checked:** undecidable backgrounds, pages that need a parameter, pages that
  failed to load, and modes the theme lacks.
- **Method and limits:** WCAG criteria covered (1.4.3, 1.4.11 in part, 2.5.8) and,
  explicitly, what is not covered: meaning conveyed by colour alone, focus order,
  screen-reader semantics, motion, and everything else a person must judge.

## Spike: the contrast check against real apps

Run on 2026-12-04 before this proposal was committed (scratch only), comparing the
check above with axe-core 4.10 `color-contrast` and DevTools'
`CSS.getBackgroundColors`, on a blank 11.16.1 app with planted cases and on
GitPizza, an 11.16.1 app with its own theme.

- **Agreement:** on every element axe decides, our ratio matches axe's to two
  decimals, including the hard cases (white on `rgba(0,0,0,.5)` over white: 4.24;
  default text under `opacity: .35`: 2.19 light, 2.89 dark). Where DevTools
  resolves a background, ours is the same; DevTools resolves none for 10–13
  elements per page (buttons, text under a header), so it is a cross-check, not
  an oracle.
- **Coverage:** with gradients decided, our check decided **100% of visible text**
  on the five GitPizza pages, where axe left 10–20% *incomplete* (`bgGradient`).
  Every axe violation was also ours; our extra failures were elements axe left
  incomplete, checked by hand as real (`#6e6e6e` on about `#1a1a1a`, 3.27:1).
  The first version, which gave up on any `background-image` in the chain,
  decided **0%** of GitPizza: its page root carries a 3% grid of gradients.
- **Cost:** 7–31 ms per page for the walk.
- **Dark mode flips literal colours both ways:** a literal `#c8c8c8` fails light
  (1.54:1) and passes dark; a literal `#333` passes light and fails dark (1.5:1).
  This is what DESIGN002 is for.
- **A theme with no dark variant** gives identical results in both modes, so the
  report says "no dark mode", never "dark mode passes".
- **Wait for data:** one list page rendered 23 or 104 text elements depending on
  timing after `networkidle`. The walk must reuse page-check's settle, which
  watches the data-source requests.
- **One browser context per role:** an unlicensed runtime answered 402 on `/xas/`
  after about ten fresh contexts. Light and dark are switched with
  `page.emulateMedia` inside one context.

**Palette harvest, measured while building it** (same two apps, 2026-12-04):

- **Atlas 3 declares 376 colour tokens** (92 distinct colours in light, 95 in dark);
  GitPizza's theme 439. 180 of Atlas's are `color-mix()`, which Chromium computes as
  `color(srgb …)`, not `rgb()`: the first version counted 196 tokens, and the
  contrast walk left Atlas's primary button *not decided* for the same reason.
- **Few colours are off the palette, and each has one place to fix it.** The blank
  app's six planted inline colours were all found and traced to the container's
  inline style, the text inheriting them; its data-grid page painted none. GitPizza
  painted four, 17 uses across 8 pages in each mode: the demo banner and three
  traffic-light dots, each traced to its rule in the project's own SCSS file.
- **The browser names the declaration, not us.** DevTools'
  `CSS.getMatchedStylesForNode` gives the applied rules; the walk picks the winner
  by `!important` and order and falls back to inherited styles for `color`. A
  heuristic over the stylesheets would have to reimplement the cascade.

**Layout, the first slice, measured while building it** (GitPizza and the Spike
blank app with planted defects, 1280/768/390, 2026-12-04). Shipped: horizontal
scroll, cut off, painted over, overlap, small targets, spill and touching buttons;
the rest of the Layer 3 table is later. Each rule below was a false positive first:

- **Text is measured by its em box, not its line box.** A 24 px icon's line box is
  28 px; every icon span clipped to 24 px read as "cut by 2 px".
- **A box that scrolls hides nothing.** Atlas scrolls `.region-content`, not the
  document: counting a scroller as a clip hid every text below the fold, and a code
  block or carousel read as cut. Text is clamped to the scroller's window instead.
- **The page is not a box.** Atlas gives the body a background and the window's
  height, so every text below the first screen "spilled out of the body".
- **A fixed bar overlaps only if scrolling never frees the control:** GitPizza's
  bottom navigation covers a call-to-action at 390 px until the page scrolls.
- **Touching buttons must both look like buttons.** Mendix gives clickable
  containers `role=button`; GitPizza's menu rows and tabs sit edge to edge by design
  and were 35 of the first 40 findings. Data Grid 2's pager (`.pagination-bar`)
  joins its buttons on purpose, like a `btn-group`.
- **"Spill under a neighbour" is too narrow.** Data Grid 2's "Unable to get filter
  store" alert at 768 px is inside its own box, so it spills out of nothing — the
  box is wider than its column and the next column, positioned, paints over it. The
  check asks the browser what is on top (`elementFromPoint`) at points along each
  line, a window at a time with the page scrolled to it: *painted over*.
- **Found on Spike** (all confirmed by screenshot): the planted cut, spill and wide
  box; the filter row's operator buttons overlapping at 768 and 390; the column
  sort button 17 px tall (WCAG 2.5.8); and Data Grid 2's dropdown filter cutting
  the descenders of "Select" at every width — a 14 px box for a 20 px line.
  GitPizza: no layout finding.

**Visual consistency score, the first slice, measured while building it** (same two
apps, 2026-12-04, light mode at 1280 px). Shipped: the eight parts, the page and app
score, and `score:<part>:<page>`; weights, `--baseline` and the advisory measures are
later. The page keeps the walk's measures and the report scores them, so a formula
change re-scores an old run with `--from`.

- **Atlas declares both scales:** `--font-size-*` resolves to 12, 14, 16, 18, 22
  and 28 px; `--spacing-*` to 0, 2, 4, 8, 16, 24, 32 and 48. GitPizza's own theme
  sets text at 11 and 13 px and spaces at 6, 10, 14 and 18 without declaring a
  scale of its own, so it is measured against Atlas's and scores 34–89% on type and
  34–63% on spacing. That is the finding, not a defect of the measure: the theme
  has a scale in its head and none in its tokens.
- **Alignment must read content, not boxes.** Block children are as wide as their
  parent, so their box edges always align: the first version found nothing on
  either app. Where each child's text, image, control or drawn box starts does
  differ. It then needed three exemptions, each a false positive on GitPizza: a
  full-bleed child (a card's image, a header with a label left and a badge right)
  aligns with any line; an icon glyph is content (the KPI tile's header starts with
  one); and an axis tie goes to the left edge, or ragged text "aligned" on its
  ragged right. What remains is real: a centred build note under left-aligned
  text, two sidebar blocks 4 px apart.
- **Line length is for paragraphs.** Card titles wrapped to two lines of 10 read
  as failures until a paragraph was defined as wrapping text of 90 characters or
  more. Spike's account page then shows the one real case: its intro runs 138
  characters a line at line height 1.3.
- **Density counts objects, not glyphs.** Glyph area alone put pages at 10–36%,
  most under the 30% floor; with images, controls and boxes that draw — but not the
  page's own regions — GitPizza's menu is 84% (crowded) and its fault page 6%
  (sparse).
- **Scores:** GitPizza 67–86 over 8 pages (mean 77), pulled down by spacing and
  type off the scale; Spike 92 and 71, the second for that one paragraph. The walk
  takes 35–100 ms a page.

**Readiness and `report all`, wired** (GitPizza, 2026-12-04). `report all --ui`
runs the report against the running app (`--ui-base-url`, `--ui-role`); without
`--ui` it is listed as needing the app, and a `ui.json` already in the folder is
linked, as for performance. Readiness reads `ui.json` as a source that decides no
blocking question, so the verdict can be "ready" without it — open question 4 stays
open, answered "always a risk" for now. Its risks are one per page: open contrast
failures in each mode measured, open layout defects that hide or block content
(spill and touching stay warnings on the UI report), and a page that could not be
measured. Accepted items carry their note onto the readiness page; the palette,
dark-mode colours and the score never reach it. On GitPizza: 12 risks over 4 pages
— 4–11 contrast failures each in both modes (its theme is dark already, so the same
`#6e6e6e` text fails in both) and 1–13 "painted over" defects.

**WCAG model rules, the first three, measured while writing them** (PedApp,
Studio Pro-authored, and GitPizza, Mendix 11.16, 2026-12-04):

- **A11Y001, image alternative text.** The Image widget keeps it as the pluggable
  property `alternativeText`, found by key through each value's `TypePointer`; the
  catalog now stores it with the image's datasource (`ImageSource`). Measured in the
  browser, an empty one renders `<img alt="" role="img">`: the explicit role cancels
  the decorative reading of `alt=""`, so it is a failure, not a choice. The widget
  has no "decorative" setting. Background images and icons draw no `<img>` and are
  not checked; the older image viewers are not either, until their rendering is
  measured. PedApp: 10 findings, all on its home page; GitPizza: 10, among them the
  three the browser showed as `alt=""` beside logos and photos that have text.
- **A11Y002, button name.** Studio Pro writes an icon-only button as an `Icon`, an
  empty `CaptionTemplate` and an empty `Tooltip` (the Administration module's grid
  edit and delete buttons). The client renders the tooltip as `aria-label` and the
  icon as `aria-hidden`, so caption or tooltip is the name. No finding on the three
  apps' own modules; lint skips the Administration module, where they are.
- **A11Y005, page title.** Shared titles are not flagged: PedApp's four pairs are
  each one page in two variants (with and without a logo), and WCAG 2.4.2 asks for
  a descriptive title, not a unique one.
- **Waiting:** the unlabelled-input rule needs a Studio Pro-authored input with its
  label hidden (and one with a screen-reader label) — none of the projects at hand
  has one; the clickable-container rule needs the client's rendering measured first.

**Rendered WCAG checks, the first slice** (`wcag.js`, after the score walk, light
mode; Spike and GitPizza, Mendix 11.16, 2026-12-04): accessible name, page
language, links told apart by colour only, and headings. Component and focus
contrast, focus visible and focus not hidden are the next slice: they need the
page tabbed through, which the other checks do not.

- **Accessible name.** Hidden elements, `aria-hidden` subtrees and the demo-user
  switcher are not read; `<img alt="">` with no role is decorative, the Image
  widget's `alt="" role="img"` is not. The name is the common subset of the
  algorithm; a control it finds no name for is a finding rather than *not
  decided* — none of the controls on the two apps needed more than the subset, and
  the data grid's pager, sort and filter controls read named. Findings: the Atlas
  layout's logo (`staticImage1`) on every Spike page; GitPizza's three photos
  (`ps1Img`–`ps3Img`), its footer logo and its illustration — the same images
  A11Y001 flags from the model.
- **Language.** Both apps write `<html lang>` from the user's language; no finding.
- **Colour-only links.** No finding on either app (Atlas underlines links in text).
  Only links with 10 characters or more of text beside them in the same parent are
  running text; a link alone is told apart by where it is.
- **Headings.** WCAG does not require headings, so these are warnings (1.3.1):
  GitPizza's menu goes h1 → h3, its checkout has no h1 and its three error pages
  no heading at all; Spike's account overview goes h2 → h4 and has no h1.
- **Readiness:** open failures are one risk per page, named by check, as contrast
  and layout are; warnings (headings, a faint ring) never reach it, and a walk
  that failed is a risk of its own. On GitPizza's run: 7 risks, one per page with
  a failure — `Shop.Home`: 6 (no accessible name, focus not visible).

**Focus checks, the second slice** (`focus.js`, run in node after the other walks;
Spike and GitPizza, Mendix 11.16, 2026-12-04). The page is tabbed through from the
top until focus comes back to the first control. Each control is captured focused
and blurred, with transitions and the caret off, and the pixels are compared:

- **Pixels, not styles.** A style diff (outline, shadow, border, background) was
  tried first and agrees on these apps, but misses a ring drawn by a pseudo-element
  or a wrapper; the pixels are the indicator. The region is the control and 16 px
  around it: GitPizza's search field shows focus on its wrapper by `:focus-within`
  — a tight clip read it as invisible. A wider capture had first read the field
  `q` as visible; that was the caret and a running transition, both now off.
- **Focus visible (2.4.7).** GitPizza: the header search (`grepInput`) and the
  logo (`brand`, `role=button`) on every page, and the menu's search (`q`) —
  nothing changes. Spike: none.
- **Faint (1.4.11, a warning).** 3:1 against what was there, on at least half a
  1 px line around the control. A full line was too strict: Atlas's 2 px ring on
  a full-width button, at a fractional position, keeps its full colour on one row
  a side, and its right side is past the window. Findings: Spike's sidebar,
  language selector and sidebar toggle (Atlas's teal on the dark bar, 2.93:1);
  GitPizza's `dbgExec` (2.26:1), and two rings mostly clipped by a container.
- **Hidden (2.4.11).** Five points across the control; covered only when none is
  the control. Tabbing forward and backward on both apps: a few partly covered,
  none entirely — no finding.
- **Identity.** The walk knows a control by its element: keyed by its place, a
  fixed header's control moved as the page scrolled, the walk never saw focus
  come back, and it ran to its cap with each header control counted twice.
- **Cost.** GitPizza's eight pages: 41 s for the whole report.
- **Field boundaries (1.4.11), a warning.** Decided as a warning, not a failure:
  Atlas's default input border is about 1.4:1 on white, so as a failure it would
  put a readiness risk on every Atlas page with a form. A text field, select or
  text area passes when its best border side or its fill reaches 3:1 against
  the ancestors' background colours. Measured: GitPizza's track fields 1.40:1;
  Spike's data-grid filters 1.32:1. A bare field inside a themed search bar
  first read 1.00:1 — the bar draws the boundary — so a field that draws none is
  measured by a box hugging it (3 levels, 48 px taller, 96 px wider at most);
  GitPizza's bars sit on a translucent header over a background image and are
  not decided. Buttons are left out: a button identified by its text needs no
  boundary under 1.4.11.
- **Reflow (1.4.10) and text spacing (1.4.12), failures.** Reflow is the layout
  walk's sideways-scroll check at 320 px, run after the layout widths; Spike's
  planted 600 px container (`ctnLayWide`) is the one finding on either app.
  Text spacing runs the layout walk twice at each layout width, without and with
  WCAG's overrides, and reports text cut off or painted over only with them
  (spill is left out: it loses nothing). GitPizza: the demo banner, cut at
  768 px once its letters spread. The first run also listed every span of
  GitPizza's syntax-coloured code lines as "painted over" by the next: the hit
  test at a run's last pixel lands on its neighbour (with the fallback monospace
  font it did so at the default spacing too, in the layout check). Inline runs
  of one line container never paint over each other, and the layout walk now
  says so, for both. Cost: 52 s for GitPizza's run against 41 s.
- **Not yet: resize text (1.4.4).** Chromium zooms the page, not the text; 200 %
  page zoom of a 1280 px window is the layout at 640 px, between the 768 and
  390 px widths already checked.

The layout examples in Layer 3 come from screenshots of a further Mendix app and
a non-Mendix page, measured from the pixels, not from a run.

## Implementation Plan

| File | Change |
|---|---|
| `.claude/lint-rules/design002_inline_literal_colour.star` | Layer 1: DESIGN002, literal colours in page, layout and widget `Style`, gradient stops included (+ `lint_rules_shipped.txt`). Written and gated; its own PR |
| `cmd/mxcli/theme_check.go` (new), `cmd_theme.go` | `mxcli theme check`: SCSS literal colours, pinned Atlas variables, undeclared classes |
| `cmd/mxcli/docker/uiprobe.go` + embedded `uiprobe.js` (new) | Layer 2 and 3 probe on the page-check walk: contrast walk, palette harvest, mode flip, boxes |
| `cmd/mxcli/projectreport/ui.go`, `ui_render.go` (new) | `UIData`, `CollectUI`, `RenderUI`, method and limits |
| `cmd/mxcli/projectreport/ui_score.go` (new) | visual consistency parts, bands, weights, page and app score, trend |
| `cmd/mxcli/cmd_report_ui.go` (new) | the report kind, flags, `report all` and readiness wiring |
| `cmd/mxcli/projectreport/readiness.go` | contrast failures as risks; "not given" and "failed" sources |
| `.claude/lint-rules/a11y00*_*.star` (new) | WCAG model rules: alternative text, icon-only buttons, unlabelled inputs, clickable containers, page titles (+ `lint_rules_shipped.txt`). A11Y001, A11Y002 and A11Y005 written; `widgets_data` gains `AlternativeText` and `ImageSource` (catalog schema 56) |
| `cmd/mxcli/docker/uiprobe/wcag.js` (new), `projectreport/ui_wcag.go` (new) | the rendered WCAG checks: component and focus contrast, focus visible and not hidden, colour-only links, accessible names, language, headings. Names, language, colour-only links, headings and field boundaries written (`--wcag`, annotation `wcag:<page>:<check>:<widget>`); focus visible, faint and hidden written in `uiprobe/focus.js` (`--focus`); reflow and text spacing written on the layout walk (`wcagLayout` in `pagecheck.go`) |
| `.claude/skills/mendix/report-ui/SKILL.md` (new) | producing and reading the report; seed-data and determinism preconditions |
| `docs-site/src/tools/project-reports.md` | the new kind |

**Order:**
1. Layer 1 lint rule and `theme check`. These are useful alone and need no browser.
2. The UI probe with contrast in light mode, rendered as the report.
3. Dark mode: the mode flip, off-palette harvest and hard-coded detection.
4. Readiness wiring and `report all`.
5. WCAG beyond contrast: the model lint rules first (no browser, useful at once),
   then the rendered checks on the contrast walk.
6. Layout checks at viewports, as the second deliverable, including the WCAG
   layout criteria (target size, reflow at 320 px, text spacing, resize text).
7. The visual consistency score, from the layout layer's boxes and styles.
8. Screenshot evidence crops (written: `uiprobe/evidence.js`, `--evidence`, a
   gallery under each finding's section), `--baseline` (written: `--snapshot`
   saves a run's JSON and page screenshots, `--baseline` compares screenshots and
   scores, `--mask`; `uiprobe/pageshot.js`, `projectreport/ui_shotdiff.go`), and
   the advisory measures (written: `projectreport/ui_advisory.go`, from the first
   screen the probe takes when the score runs; colourfulness checked against an
   independent implementation on two GitPizza screens, 45.18 and 33.41, equal to
   two decimals).
9. `--stretch-text` (written: `uiprobe/stretch.js`, a second table in the layout
   section and its own tile).
10. Column balance (written: `uiprobe/columns.js`, a third table in the layout
    section, information only).
11. Score weights (written: `--score-weights`, through a `prepare` step of the
    report kinds so `--from` re-scores a saved run). Calibrating the defaults
    stays open (Open Questions, 2).

## Version Compatibility

- **No BSON is written, and no MDL syntax is added.** Layer 1 reads `Class` and
  `Style`, which the catalog has stored since schema 20, and the theme's SCSS files.
- **React and classic clients:** contrast and layout apply to both. Dark-mode
  detection relies on the `:root.theme-dark` slot that Atlas ships, so it applies
  to Mendix 10 and 11 apps with Atlas 3 and later.
- **Native mobile pages** are out of scope. They are not rendered in a browser.

## Test Plan

- **Lint rule:** run the shipped `.star` file against a stub lint context with
  inline styles:
  - `color: #333` and `background: rgb(…)` are flagged.
  - `var(--brand)` and an empty style are not.
- **`theme check`:** a fixture `theme/web` with a literal in `main.scss`, one in
  `custom-variables.scss` (allowed), and a pinned `--font-color-default`.
- **Probe, on static HTML fixtures served locally, with no Mendix needed:**
  - A known 3.9:1 pair fails.
  - A 4.6:1 pair passes.
  - Text over a gradient is *not checked*.
  - A `.theme-dark` block that leaves one hard-coded text colour is found.
  - A 20 px button is flagged.
  - A 2 px near-miss is flagged.

  Each fixture has a control that must stay clean.
- **WCAG rules:**
  - Each model rule runs against a stub lint context, with a control widget that
    passes, and against one Studio Pro-authored widget, so the property it reads is
    the one Studio Pro writes.
  - Each rendered check runs on a static fixture with a planted failure and a
    control: an icon button with no name beside one with `aria-label`; a link told
    apart only by colour beside an underlined one; a focus style removed with
    `outline: none` beside the default.
  - Text spacing: a fixed-height box whose text fits at default spacing and is cut
    off with WCAG's overrides.
- **Visual consistency:** fixtures with a known answer for each part. Examples:
  - Three font families gives a Typefaces score below full marks.
  - Text 120 characters wide falls outside the line-length band.
  - A grid of aligned cards scores full Alignment, and the same grid shifted 2 px
    does not.

  Each part is tested alone, with the others held at full marks.
- **Determinism:** the same fixture run twice gives byte-identical JSON.
- **Integration** (`-tags integration`): boot a themed test app with `run --local`,
  run `report ui` in both modes, and assert on the JSON. Use one page with a planted
  low-contrast label, with a control page beside it.
- **Render:** the markdown and HTML snapshot as in the other report tests.

## Decisions

- **Contrast is our own check, not axe-core.** It is smaller, has no MPL-2.0
  dependency to embed, and its edge cases are the ones listed as not checked.
- **Pages that need a parameter are not checked by URL.** A page opened with an
  object cannot be reached by URL. It is listed under *not checked* with the
  parameter it needs, never counted as passed — unless a journey opens it
  (ako/mxcli#2894): `--journeys-cmd` runs the journeys `report tests` and
  `report performance` already have, and a step logger that calls the module at
  `$MXCLI_UI_PROBE` gets the page on screen measured where it stands. The probe
  does not click through the app itself: which object to open, and how, is the
  journey's knowledge. The walks that act on the page (focus, longer text) are off
  there, and what the walks change is put back, because the journey continues on
  the same page. Measured on GitPizza: two drawer pages that take a product reached
  by a two-step journey, 408 and 394 text runs each, every walk but focus.
- **Page load is information, not a finding** (ako/mxcli#2903). Each page's
  TTFB, FCP, LCP, readiness, CLS, requests and weight are read when it settles,
  before the walks, and banded as Core Web Vitals; nothing reaches readiness,
  since the app runs on localhost. A journey page counts its step: the journey
  probe marks every call. Paint timings are left out there — on GitPizza a
  drawer was first credited with the menu's LCP, the document under it.
- **Colours from widget modules are findings.** Users see them, so the theme has to
  override them. Each is attributed to its module, with the selector to override.

## Open Questions

1. **Spacing scale.** Atlas's spacing variables vary by version and theme. The
   off-scale check should read the scale from the compiled CSS, not a fixed list,
   and stay silent when none is found.
2. **Score bands and weights.** The defaults above come from typography practice
   and the cited papers, not from measurements on Mendix apps. They should be
   calibrated on a few apps a designer has rated before the score is shown by
   default.
3. **axe-core for the structural WCAG rules?** Contrast is our own check by
   decision, but accessible names are where axe is most mature: the full
   accessible-name algorithm has many edge cases our subset marks *not decided*.
   Its MPL-2.0 licence is the reason it was not embedded. If the subset leaves too
   much undecided on real apps, running a user-installed axe as an optional source,
   rather than embedding it, keeps the licence out of the binary.
4. **Readiness weight.** Is a contrast failure on a primary action ever blocking, or
   always a risk?
