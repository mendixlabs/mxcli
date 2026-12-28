# CREATE XML SCHEMA

## Synopsis

```text
[ /** description */ ]
CREATE [ OR MODIFY ] XML SCHEMA [ IF NOT EXISTS ] module.Name
    [ FOLDER 'folder/path' ]
    FROM FILE 'path/to/schema.xsd'
    [ CONTENT $$ <xsd:schema …> … </xsd:schema> $$ ]
```

## Description

Creates an XML schema document from an `.xsd` file, as importing the file in Studio Pro does. The document holds the schema text and nothing derived from it: Studio Pro reads the schema itself when an import or export mapping is built over it (`WITH XML SCHEMA module.Name`).

`FROM FILE` reads the file. A relative path names a file next to the script, then one in the working directory. The file's absolute path is recorded on the document, as Studio Pro records the path it imported from.

With `CONTENT` the file is **not** read: the path is only recorded, and the text after `CONTENT` is the schema. This is the form `DESCRIBE XML SCHEMA` writes, so a description re-creates the document without the original file.

The text must be a well-formed XML Schema (root `<xsd:schema>` in the `http://www.w3.org/2001/XMLSchema` namespace). Its `targetNamespace` is read and stored. A schema that includes, imports or redefines another **file** (an `xsd:include` / `xsd:import` with a `schemaLocation`) is refused: Studio Pro stores each such file as part of the document, which this statement does not do yet. Inline the other file into one schema instead. An `xsd:import` naming only a namespace is accepted.

If `OR MODIFY` is specified and the XML schema already exists, it is rewritten in place, keeping its identity so that mappings over it stay valid. `OR REPLACE` is accepted as a synonym.

## Parameters

`module.Name`
:   The qualified name of the XML schema.

`FOLDER 'folder/path'`
:   Optional. Places the document in the specified Studio Pro folder, creating missing folders. On `CREATE OR MODIFY` this **moves** an existing document; omitting the clause leaves placement alone. See [MOVE](../organization/move.md).

`/** description */`
:   Optional. The documentation of the document. On `CREATE OR MODIFY`, leaving it out keeps the stored documentation.

`FROM FILE 'path'`
:   The `.xsd` to import. Required, also with `CONTENT`, where it is the path recorded on the document.

`CONTENT $$…$$`
:   Optional. The schema text itself; the file is not read. A quoted string (`'…'`, with `''` for a quote) also works.

## Examples

### Import an .xsd

```sql
CREATE XML SCHEMA Orders.XSD_Orders
    FOLDER 'Integration'
    FROM FILE 'schemas/orders.xsd';
```

### Inline schema (what DESCRIBE writes)

```sql
CREATE OR MODIFY XML SCHEMA Orders.XSD_Order
    FROM FILE 'orders.xsd'
    CONTENT $$<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" targetNamespace="http://www.example.com/">
  <xsd:element name="GetOrder">
    <xsd:complexType>
      <xsd:sequence>
        <xsd:element name="OrderId" type="xsd:long" />
      </xsd:sequence>
    </xsd:complexType>
  </xsd:element>
</xsd:schema>$$;
```

### List, describe and drop

```sql
mdl 1;
LIST XML SCHEMAS IN Orders;
DESCRIBE XML SCHEMA Orders.XSD_Order;
DROP XML SCHEMA IF EXISTS Orders.XSD_Order;
```

## See Also

- [CREATE IMPORT MAPPING](create-import-mapping.md) and [CREATE EXPORT MAPPING](create-export-mapping.md) — `WITH XML SCHEMA module.Name`
- [CREATE JSON STRUCTURE](create-json-structure.md) — the JSON counterpart
