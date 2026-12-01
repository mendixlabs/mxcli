# Refreshing a Changed OData Contract

A consumed OData service keeps a copy of the service's `$metadata` (its
contract), so the project builds without the service running. When the service
changes, for example it gains an entity set or a property, that copy is stale.
Refreshing takes two statements.

## Steps

```sql
mdl 1;
-- 1. Re-read $metadata into the client.
create or modify consumed odata service Sales.SalesApi (
  ODataVersion: OData4,
  MetadataUrl: 'https://api.example.com/odata/$metadata',
  Timeout: 300,
  ServiceUrl: Sales.SalesApiLocation
);

-- 2. Update the external entities from the new contract.
create or modify external entities from Sales.SalesApi;
```

Step 1 is the client's own statement, run again. If you do not have it,
`describe consumed odata service Sales.SalesApi` prints it. `MetadataUrl` may
be a URL or a local file such as `'./contracts/sales-metadata.xml'`; refresh the
file first if that is where the contract lives.

Step 2 takes the same options as the first import: `into Module` and
`entities (Name1, Name2)`. Existing external entities are updated in place and
keep their names, so pages and microflows that use them keep working. New
entity sets in the contract become new external entities.

## What the output means

| Output of step 1 | Meaning |
|------------------|---------|
| `Modified OData client: …` and `Refreshed $metadata: N entity types, M actions` | The contract changed. The client now holds the new one. |
| `Unchanged OData client: …` | The contract is the same as the cached one. Nothing was written. |
| `Warning: could not refresh $metadata: …` | The contract could not be read. The old cached contract is kept. Fix the URL or file and run it again. |

## What does not refresh

- **`alter consumed odata service … set (MetadataUrl: …)`** only stores the new
  URL. It does not read `$metadata`, so the cached contract and the external
  entities stay as they were. It prints a note saying so. Run the two steps above
  after it.
- **`drop consumed odata service`** followed by `create` is not a refresh. Dropping
  the client deletes its external entities, and every page, microflow and
  association that used them breaks. See [DROP CONSUMED ODATA
  SERVICE](drop-odata-client.md).

## See Also

[OData and Integration Statements](README.md),
[DROP CONSUMED ODATA SERVICE](drop-odata-client.md)
