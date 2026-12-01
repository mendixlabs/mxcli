# DROP CONSUMED ODATA SERVICE

## Synopsis

```sql
drop consumed odata service Module.Name;
```

## Description

Removes a consumed OData service (OData client) from the project. Every external
entity imported from it is deleted with it, in every module (including entities
imported `into` another module), together with their associations. The statement
lists each entity it drops and warns about the microflows and pages that use them;
those are left with broken references (CE1613 in `mx check`). The warnings come
from the catalog, so they appear once `refresh catalog` has been run.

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
