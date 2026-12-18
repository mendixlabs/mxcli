# ALTER ENTITY

## Synopsis

    ALTER ENTITY module.name ADD ATTRIBUTE attribute_definition

    ALTER ENTITY module.name DROP ATTRIBUTE attribute_name

    ALTER ENTITY module.name MODIFY ATTRIBUTE attribute_definition

    ALTER ENTITY module.name RENAME ATTRIBUTE old_name TO new_name

    ALTER ENTITY module.name ADD INDEX [ index_name ] ( column [ ASC | DESC ] [, ...] )

    ALTER ENTITY module.name DROP INDEX index_name

    ALTER ENTITY module.name SET DOCUMENTATION 'text'

## Description

`ALTER ENTITY` modifies an existing entity without replacing it entirely. This is useful for incremental changes to a domain model -- adding a new attribute, removing an obsolete one, renaming for clarity, or managing indexes.

Each `ALTER ENTITY` statement performs exactly one operation. To make multiple changes, issue multiple statements.

The `ADD ATTRIBUTE` operation appends a new attribute to the entity. Attribute definitions follow the same syntax as in `CREATE ENTITY`: a name, a data type, and optional constraints (`NOT NULL`, `UNIQUE`, `DEFAULT`).

The `DROP ATTRIBUTE` operation removes an attribute by name. Dropping an attribute also removes any validation rules and index entries that reference it.

The `MODIFY ATTRIBUTE` operation changes the type or constraints of an existing attribute. The attribute name must already exist in the entity. The full attribute definition (type and constraints) replaces the current one.

The `RENAME ATTRIBUTE` operation changes an attribute's name and rewrites every reference Mendix stores as a reference — microflow create and change activity members, page attribute widgets, and the entity's own validation and access rules — reporting how many documents it touched. Renaming onto a name the entity already uses is refused.

XPath constraints are rewritten too, even though they name the attribute as a bare step. Each constraint's target entity is known from where it is stored — a retrieve names its entity, a widget data source names its entity, an access rule lives inside one — and every further hop is an association or entity named in the path, so `[Phone = '...']` and `[Sales.Order_Customer/Sales.Customer/Phone = '...']` both follow the rename while another entity's identically-named attribute does not. A constraint mxcli cannot resolve is listed in a warning and left exactly as it was.

One kind of use is **not** rewritten: microflow expressions (`$obj/Phone`), where a bare name is only resolvable from the type of what precedes it. The command prints a note saying so, and `mx check` reports the leftovers as CE0117.

The `ADD INDEX` and `DROP INDEX` operations manage database indexes. `ADD INDEX` takes an optional index name followed by one or more columns, each with an optional `ASC` or `DESC` sort direction; `DROP INDEX` takes the index name.

The `SET DOCUMENTATION` operation replaces the entity's documentation string.

## Parameters

**module.name**
: The qualified name of the entity to modify, in the form `Module.EntityName`.

**attribute_definition**
: An attribute name followed by a colon, data type, and optional constraints. Same syntax as in `CREATE ENTITY`.

**attribute_name**
: The name of an existing attribute to drop.

**old_name**
: The current name of the attribute to rename.

**new_name**
: The new name for the attribute.

**column**
: An attribute name for the index, optionally followed by `ASC` or `DESC`.

**index_name**
: The name of an index. Optional when adding an index; required when dropping one.

**text**
: A single-quoted string to use as the entity's documentation.

## Examples

### Add new attributes

```sql
mdl 1;
ALTER ENTITY Sales.Customer ADD ATTRIBUTE Phone: String(50);
ALTER ENTITY Sales.Customer ADD ATTRIBUTE Notes: String(unlimited);
```

### Drop an attribute

```sql
ALTER ENTITY Sales.Customer DROP ATTRIBUTE Notes;
```

### Modify an attribute's type

```sql
ALTER ENTITY Sales.Customer MODIFY ATTRIBUTE Phone: String(100) NOT NULL;
```

### Rename an attribute

```sql
ALTER ENTITY Sales.Customer RENAME ATTRIBUTE Phone TO PhoneNumber;
```

### Add an index

```sql
ALTER ENTITY Sales.Customer
    ADD INDEX (Email);
```

### Add a composite index with sort direction

```sql
ALTER ENTITY Sales.Order
    ADD INDEX (CustomerId, OrderDate DESC);
```

### Drop an index

```sql
ALTER ENTITY Sales.Customer DROP INDEX idx_customer_email;
```

### Set documentation

```sql
ALTER ENTITY Sales.Customer
    SET DOCUMENTATION 'Customer master data for the sales module.';
```

### Set position

Reposition an entity on the domain model canvas:

```sql
ALTER ENTITY Sales.Customer
    SET POSITION (100, 200);
```

## Notes

- Each `ALTER ENTITY` statement performs a single operation. Chain multiple statements for multiple changes.
- `RENAME ATTRIBUTE` updates references in microflows, pages and access rules, rewrites XPath constraints, and rewrites flow expressions (`$obj/Attr`, `$currentObject/Attr` in a list operation) where the path provably reaches the renamed entity or a specialization of it. An expression whose path cannot be resolved is listed and left unchanged. Message definition members exposing the attribute keep their exposed name and follow the attribute's new name (no CE6524). Page and snippet expressions (conditional visibility, text templates) are not rewritten; use `LIST IMPACT OF` to find the documents to check.
- `DROP` removes the attribute's validation rules and index entries automatically.

## See Also

[CREATE ENTITY](create-entity.md), [DROP ENTITY](drop-entity.md)
