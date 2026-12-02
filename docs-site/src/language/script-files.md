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

## Writing the Same Project from More Than One Process

A script that writes holds the project's write lock (`.mxcli/write.lock`) for its whole run, so two mxcli processes never write at once: the second waits, and gives up with exit code 75 after 60 seconds. The lock only keeps apart processes that take it. A tool that writes the project without it can replace a unit after a script has read it and before the script writes it back, and the script's write then discards that change without an error.

Setting `MXCLI_OPTIMISTIC_WRITES=1` makes mxcli refuse such a write instead. It is off by default and has no command-line flag:

```bash
MXCLI_OPTIMISTIC_WRITES=1 mxcli exec script.mdl -p app.mpr
```

With it on, rewriting a unit succeeds only if the unit is still the one the script read. Otherwise nothing is written to that unit, and the command stops with:

```text
Error: unit Microflows$Microflow Sales.ACT_Foo (...) was changed by another writer since it was read; re-run the script. ...
```

The exit code is 75 ("try again"), as for a busy project. Statements that already ran stay applied: an `exec` that fails for any other reason rolls the project back to where it started, but after a conflict that would also erase what the other writer saved, so it does not. Statements written with `CREATE OR MODIFY` can be run again as they are.

What it covers, and what it does not:

- It checks the rewrite of an existing unit in an MPR v2 project (`mprcontents/`). It does not check creating, deleting or moving a unit, and it has no effect on an MPR v1 project, where mxcli says so.
- It compares what the script read with what is stored, so it protects the time between a read and the write that follows. A unit the script never read before writing is not checked.
- It compares with what the script first read, so it can refuse a write that would have been safe (a statement that reads the unit again itself, after the other writer saved). The refused write is not lost: run the script again.
- In an interactive or piped session (`mxcli -p app.mpr < commands.mdl`), a refused write is an error line saying the statements "did not take effect", and the session goes on; the exit code of that session is not changed. `exec` and `-c` exit with 75.
- Used together with the write lock it changes nothing visible; the lock already keeps two mxcli processes apart.
- It has been measured with two mxcli processes writing one unit on Windows. It has not been tested against Studio Pro: whether Studio Pro notices a unit written this way, or overwrites it on its next save, is not known. Studio Pro still has to be closed, or `--force` used, as before.
- A process killed during a write can leave a unit whose stored hash does not match its file. `mxcli exec` warns about that at its next run, and `mxcli fix hashes` shows and repairs it.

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
