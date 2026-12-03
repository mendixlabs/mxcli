# Script Files

MDL statements can be saved in `.mdl` files and executed as scripts. This is the primary way to automate Mendix model changes.

## File Format

- **Extension:** `.mdl`
- **Encoding:** UTF-8
- **Language header:** a script starts with `mdl 1;`, the MDL language version it is written in (`mxcli fmt --upgrade --header` adds it to an older script)
- **Statement termination:** every statement ends with a semicolon (`;`)

A typical script file:

```sql
mdl 1;
-- setup_domain_model.mdl
-- Creates the Sales domain model

CREATE ENUMERATION Sales.OrderStatus (
  Draft 'Draft',
  Pending 'Pending',
  Confirmed 'Confirmed',
  Shipped 'Shipped'
);

CREATE PERSISTENT ENTITY Sales.Customer (
  Name: String(200) NOT NULL,
  Email: String(200) UNIQUE
);

CREATE PERSISTENT ENTITY Sales.Order (
  OrderDate: DateTime NOT NULL,
  Status: Enumeration(Sales.OrderStatus) DEFAULT 'Draft'
);

CREATE ASSOCIATION Sales.Order_Customer
  FROM Sales.Customer
  TO Sales.Order
  TYPE Reference;
```

## Execution Modes

mxcli supports several ways to execute MDL. All modes open a single connection to the project — there is no per-command overhead.

### Script File

Use `mxcli exec` to run a `.mdl` file:

```bash
mxcli exec setup_domain_model.mdl -p /path/to/app.mpr
```

### Several Script Files

Pass several files to apply them in the order given, in one run:

```bash
mxcli exec -p /path/to/app.mpr domain.mdl microflows.mdl pages.mdl
```

The batch takes the project's write lock once, opens one connection, verifies the
project's hashes once and keeps one write journal, so it is faster than one
`mxcli exec` per file and no other writer can slip in between the scripts. Each
script's checks run right before it is applied, so a script can use what an earlier
one created.

| Flag | Effect |
|------|--------|
| *(none)* | All or nothing: a failure in any script rolls back every script already applied. |
| `--skip-failed` | Undo only the script that fails (or is refused, or conflicts) and skip it; scripts that do not depend on it stay applied, and a script that needs it is skipped in turn. Exits 1 and lists what was skipped. |
| `--continue-on-error` | Keep going after a failed statement or script; nothing is rolled back. |
| `--no-plan` | Skip the conflict prediction. |

Before anything is written the scripts are put through [`mxcli plan`](../tools/plan.md);
a predicted conflict (the same property of one element set by two scripts, a script
that uses what an earlier one drops) refuses the batch and writes nothing.
Standard input (`-` ) cannot be mixed with other files, and several files need
`--project`.

### Inline Commands (`-c`)

Pass one or more semicolon-separated commands with the `-c` flag:

```bash
# Single command
mxcli -p app.mpr -c "LIST ENTITIES"

# Multiple commands in one connection
mxcli -p app.mpr -c "DESCRIBE ENTITY Sales.Customer; DESCRIBE ENTITY Sales.Order; LIST MICROFLOWS IN Sales"
```

This is the fastest way for AI agents to batch multiple queries — all commands share a single connection.

### Stdin Piping

When stdin is a pipe (not a terminal), mxcli reads commands from it in quiet mode (no banner, no prompts):

```bash
# Pipe from echo
echo "LIST ENTITIES; LIST MICROFLOWS" | mxcli -p app.mpr

# Pipe from file
mxcli -p app.mpr < commands.mdl

# Pipe from heredoc
mxcli -p app.mpr <<'EOF'
DESCRIBE ENTITY Sales.Customer;
DESCRIBE ENTITY Sales.Order;
LIST MICROFLOWS IN Sales;
EOF
```

### From the REPL

Use `EXECUTE SCRIPT` inside an interactive session:

```sql
CONNECT LOCAL '/path/to/app.mpr';
EXECUTE SCRIPT './scripts/setup_domain_model.mdl';
```

## Syntax Checking

You can validate a script without connecting to a project:

```bash
# Syntax only (--no-project: do not auto-detect an .mpr in this directory)
mxcli check script.mdl --no-project

# Syntax + reference validation (requires project)
mxcli check script.mdl -p app.mpr --references
```

Syntax checking catches parse errors, unknown keywords, and common anti-patterns before execution.

## Comments in Scripts

Scripts support the same [comment syntax](./comments.md) as interactive MDL:

```sql
-- Single-line comment
/* Multi-line comment */
/** Documentation comment (attached to next element) */
```
