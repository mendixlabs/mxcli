# chromadefs

`sql.xml` and `monokai.xml` are copied unchanged from
[chroma](https://github.com/alecthomas/chroma) v2.26.1
(`lexers/embedded/sql.xml`, `styles/monokai.xml`), MIT licensed,
Copyright (C) 2017 Alec Thomas.

They are copied so the TUI does not import `chroma/v2/lexers` or
`chroma/v2/styles`: both build a registry of every embedded definition at
package init, which cost every mxcli command about 15 ms (ako/mxcli#3393).
`highlight_3393_test.go` checks the output matches chroma's own entries.
