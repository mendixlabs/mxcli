# Plan

`mxcli plan` predicts, from the scripts alone, what several MDL scripts touch and
where two of them collide. It needs no project and executes nothing, so it is
cheap to run before `mxcli exec a.mdl b.mdl ...`, for example when scripts were
written by different people or agents. `mxcli exec` with several files runs it
itself first and refuses a predicted conflict; `--no-plan` turns that off (see
[Script Files](../language/script-files.md)).

```bash
mxcli plan a.mdl b.mdl [more.mdl ...]
```

The files are read in the order given, which is the order they would be applied
in. Each script is parsed and every statement is reduced to what it touches: a
document, or one property or member of a document.

## Findings

| Level | Meaning |
|-------|---------|
| `CONFLICT` | The same property of the same element is set by two scripts, a document is rewritten by both, a script uses something another one drops or renames before it, or a script needs a document created by a script that comes after it. |
| `ORDER` | Both are fine, but the apply order decides the result (inserts at the same anchor, a grant applied before the document is rewritten). |
| `DEPENDS` | A script uses a document that another one creates, and the order is right. |

Changes to different elements of the same document compose, and are not
reported.

## Example

```mdl
mdl 1;
create or modify persistent entity Shop."Customer" ("Name": String(100));
```

```mdl
mdl 1;
create or modify persistent entity Shop."Customer" ("Email": String(200));
```

Saved as `a.mdl` and `c.mdl`, the two rewrite the same entity:

```text
$ mxcli plan a.mdl c.mdl
== what each script touches
  a.mdl#1 replace domainmodel:Shop/entity:Customer []
  c.mdl#1 replace domainmodel:Shop/entity:Customer []
== findings
  CONFLICT a.mdl#1 replace domainmodel:Shop/entity:Customer  <>  c.mdl#1 replace domainmodel:Shop/entity:Customer :: same element created/replaced/dropped by both
```

## Options and exit status

| Option | Effect |
|--------|--------|
| `--findings-only` | Print only the findings, not what each script touches. |
| `--strict` | Exit 3 when a statement type is not modelled by the planner. |

| Exit status | Meaning |
|-------------|---------|
| 0 | No conflict. |
| 1 | At least one `CONFLICT`. |
| 2 | Usage error, or a file could not be read or parsed. |
| 3 | With `--strict`: no conflict, but a statement was not modelled. |

Statements of a type the planner does not model are listed after the findings
and are treated as touching the whole module.

## Limits

`plan` is a warning tool, not a guarantee that scripts do not conflict.

- Inserts into a microflow or nanoflow `alter` are reported as `CONFLICT`; in a
  page or workflow they are reported as `ORDER`.
- `replace body of $L` collides with any other `alter` of the same flow, which is
  probably a false positive in some cases.
- A string containing a dot and no space is read as a reference, which can
  produce a false positive.
- `alter entity` followed by `drop entity` of the same entity is not reported.
- Only whole-module statements (`module:*`) are listed as not modelled.
- Page `insert`, `move`, `wrap` and layout changes, workflow outcomes and paths,
  navigation and menus, security, and domain model associations have no test
  coverage yet.
