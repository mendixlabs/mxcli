# DROP CONSUMED ODATA SERVICE

## Synopsis

```sql
drop consumed odata service Module.Name;
```

## Description

Removes a consumed OData service (OData client) from the project. Its external
entities are deleted with it. Pages, microflows and associations that use those
entities are left with broken references.

Dropping and recreating a client is **not** the way to pick up a changed
`$metadata`. To refresh the contract and keep the external entities, see
[Refreshing a Changed OData Contract](refresh-odata-contract.md).

## Parameters

`Module.Name`
:   The qualified name of the consumed OData service.

## Examples

```sql
drop consumed odata service Sales.SalesApi;
```

## See Also

[Refreshing a Changed OData Contract](refresh-odata-contract.md),
[OData and Integration Statements](README.md)
