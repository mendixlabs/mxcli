// SPDX-License-Identifier: Apache-2.0

package version

// Writers of an .mpr whose _SchemaHash is recorded here.
const (
	WriterMx        = "mx"         // Studio Pro's mx / mxbuild (create-project, convert)
	WriterMendixCLI = "Mendix CLI" // the `mendix` command-line tool, v2
)

// SchemaHashInfo is what a recorded _SchemaHash says about a project.
type SchemaHashInfo struct {
	Version string // the Mendix version the schema belongs to
	Writer  string // the tool known to write this value for that version
}

// knownSchemaHashes are _SchemaHash values measured on projects written by a
// known tool. The value depends on the tool as well as the version: Mendix CLI
// v2 writes a different one for 11.17.0 than mx does, for a project it created
// or converted, and the converted project builds and runs under mx (ako/mxcli
// #2945). So a hash that differs from mx's is not by itself an unconverted
// project. A cache, not a rule: a version missing here says nothing.
var knownSchemaHashes = map[string]SchemaHashInfo{
	"{SHA256}5Fk35jOyzj+cWnJe9ZkGWQjMEzsge3nIzS2zxH9jp6M=": {"11.13.0", WriterMx},
	"{SHA256}o9B9S8lorV9RD5gY9B6j1bJp4ALW87u4newnreIbRAg=": {"11.14.0", WriterMx},
	"{SHA256}nocVe9UKnzKzM1HE85kXlvJT1XjAm26MNDShJ9aXLN8=": {"11.17.0", WriterMx},
	"{SHA256}it82zwGFeH2mKcRIvREsMZdSl225aNbaUJK0O/oWbuY=": {"11.17.0", WriterMendixCLI},
}

// KnownSchemaHash reports the version and writing tool a recorded _SchemaHash
// belongs to.
func KnownSchemaHash(hash string) (SchemaHashInfo, bool) {
	info, ok := knownSchemaHashes[hash]
	return info, ok
}

// SchemaHashMatchesVersion reports whether hash is a recorded value for
// version, written by any known tool.
func SchemaHashMatchesVersion(hash, version string) bool {
	info, ok := knownSchemaHashes[hash]
	return ok && info.Version == version
}
