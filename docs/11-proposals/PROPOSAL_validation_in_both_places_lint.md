---
title: Lint the missing half of two-layer validation
status: draft
date: 2026-12-08
---

# Proposal: Lint the missing half of two-layer validation

Refs ako/mxcli#2931.

## Problem Statement

Validation in a Mendix app has two layers, and each covers what the other cannot:

| Layer | Serves | Holds because |
|-------|--------|---------------|
| Entity `unique` / `required` rules | the data | they run on every commit, through every path — pages, other microflows, REST/OData, import mappings, Java actions; `unique` is the only check that survives two sessions saving at once |
| `VAL_` microflows | the user | feedback next to the field, messages that explain the context, checks across fields and objects |

Until #2931 CONV015 flagged the first layer outright, contradicting ARCH003, which
asks for a unique, required business key. CONV015 now leaves unique and required
rules alone and notes only the other rule kinds (regex, range, max length) at info
level. That removes the contradiction but enforces neither half. This proposal adds
two rules that report an entity or form where **one layer is present and the other
is missing**.

## Proposed rules

### A. A form edits a unique attribute with no friendly check (user half missing)

An attribute with an entity `unique` rule is bound to an input widget on a page, and
the save path of that page (the action microflow of a save button, or the page's
default save) calls no `VAL_` microflow that checks the attribute. The user then sees
the generic commit error (the rule's static message as a page-level error, or a
validation exception) instead of a message next to the field.

Data it needs, all already in the catalog:

- `attributes_for(entity)` — `is_unique`;
- `widgets()` — `attribute_ref` of input widgets, `container_qualified_name`,
  `microflow_ref` of buttons on the same page;
- `refs_from(microflow)` — whether the save microflow, directly or one call down,
  calls a microflow whose name has a validation prefix (CONV024's
  `validation_prefixes` setting, default `VAL_`).

"Checks the attribute" is the hard part: a `VAL_` microflow that exists but checks
other fields would pass. Phase 1 accepts any validation call on the save path
(cheap, few false positives, misses partial validation); phase 2 looks for the
attribute in the `VAL_` microflow's activities (a retrieve constrained on it, or a
validation feedback on it), which needs the full catalog.

Severity: info. A unique attribute set by the system (a generated number) and never
typed by a user is not on a form and is not reported.

### B. A `VAL_` microflow guarantees what the entity does not (data half missing)

A `VAL_` microflow checks that an attribute is present (`!= empty`) or unique (a
retrieve on the same entity constrained on the attribute, followed by a decision on
the result), and the entity has no `required` / `unique` rule for it. The guarantee
then holds only for callers that go through that microflow, and a uniqueness check
in a microflow races.

Data it needs: the `VAL_` microflow's activities and their expressions (full catalog,
as CONV024 reads them), and `attributes_for`.

Severity: warning for uniqueness (a race, and a data-quality defect), info for
presence.

## Scope and non-goals

- Neither rule checks the **messages** themselves, or that a page shows the feedback
  next to the right widget.
- Nanoflow validation counts as the user half where it calls a `VAL_` nanoflow; the
  rules read both.
- No change to ARCH003 or CONV015 beyond #2931.

## Open questions

1. Rule B's pattern match (retrieve + decision) is heuristic. Is a measured
   false-positive rate on TestApp and a customer-shaped app (e.g. the 9.24 project
   in #2931) the bar for warning severity, with info until then?
2. Rule A on pages with no explicit save button (a data view's default save via the
   footer): is the page's own save action in the catalog, or does it need a new
   column?
3. Should both be one rule (CONV015's successor reporting both halves) or two IDs?
   Two IDs keep severities and suppressions independent; the proposal assumes two.

## Testing

Each rule gets a fixture-DB test in `mdl/linter/` in the style of
`conv015_business_key_2931_test.go` (an entity with each layer alone, both, and
neither — the last as control), and a live run on a copy of a Studio Pro-authored
project to measure false positives before choosing the severity.
