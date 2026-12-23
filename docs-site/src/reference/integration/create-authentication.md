# CREATE AUTHENTICATION

## Synopsis

```text
[ /** description */ ]
CREATE [ OR MODIFY ] AUTHENTICATION module.Name
    [ FOLDER 'folder/path' ]
    BASIC ( Username: @module.Constant, Password: @module.Constant )

[ /** description */ ]
CREATE [ OR MODIFY ] AUTHENTICATION module.Name
    [ FOLDER 'folder/path' ]
    OAUTH CLIENT CREDENTIALS (
        ClientId: @module.Constant,
        ClientSecret: @module.Constant,
        TenantId: @module.Constant,
        TokenEndPoint: @module.Constant
        [, Scopes: ( 'scope' [, ...] ) ]
        [, Audience: 'text' ]
        [, ProviderName: 'text' ]
        [, WellKnownEndPoint: 'text' ]
    )

LIST AUTHENTICATIONS [ IN module ]
DESCRIBE AUTHENTICATION module.Name
DROP AUTHENTICATION [ IF EXISTS ] module.Name
```

## Description

Creates an authentication document: one set of outbound credentials that
activities refer to by name instead of repeating them. Authentication documents
are a Mendix 11.18 beta feature. On an older project the statement is refused
before anything is written (`MDL-VERSION01`).

Every credential is a **String constant**. Studio Pro stores the constant's
qualified name, not a value, so each credential is written `@Module.Constant`,
and the statement is refused when the constant does not exist or is not a
String.

`OR MODIFY` updates an existing document in place. It keeps the document's
identity, its Excluded flag, and its documentation when the statement has no
doc comment. Changing the detail type (basic to client credentials) replaces the
details.

`DESCRIBE` prints the `create or modify` statement that recreates the document.
Executing that output unchanged writes nothing. A document whose detail type
mxcli does not write (OAuth 2.0 authorization code) is described as a comment.

## Parameters

`BASIC`
:   Username and password. Both are required.

`OAUTH CLIENT CREDENTIALS`
:   An OAuth 2.0 client-credentials grant. ClientId, ClientSecret, TenantId and
    TokenEndPoint are required. Without TenantId, mx check reports CE0166.

`Scopes: ( 'scope', ... )`
:   Optional. The scopes requested from the token endpoint.

`Audience`, `ProviderName`, `WellKnownEndPoint`
:   Optional text.

`ExportLevel: Hidden | API`
:   Optional. Only for an add-on module; left out, the stored level is kept.

## Catalog

The `authentications` table lists the documents with their type and scopes.
Each constant a document reads is a `read` edge in `refs`, so
`show references to Module.Constant` names the documents that use it.

## Examples

```sql
mdl 1;
create constant Billing.ApiUser ( Type: String, DefaultValue: 'svc' );
create constant Billing.ApiPassword ( Type: String, DefaultValue: '' );

/** Invoice API */
create authentication Billing.InvoiceApi basic (
  Username: @Billing.ApiUser,
  Password: @Billing.ApiPassword
);
```

## See Also

- `mxcli syntax authentication`
- [CREATE CONSTANT](../domain-model/create-constant.md)
