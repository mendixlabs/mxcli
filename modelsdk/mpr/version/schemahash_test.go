// SPDX-License-Identifier: Apache-2.0

package version

import "testing"

// ako/mxcli#2945: _SchemaHash depends on the tool that wrote the project as
// well as the Mendix version. Mendix CLI v2 writes a different value for 11.17.0
// than mx does, and a project it converted is converted; read against mx's
// value alone it looked unconverted.
func TestKnownSchemaHash_2945(t *testing.T) {
	for _, tc := range []struct {
		hash, version, writer string
	}{
		{"{SHA256}nocVe9UKnzKzM1HE85kXlvJT1XjAm26MNDShJ9aXLN8=", "11.17.0", WriterMx},
		{"{SHA256}it82zwGFeH2mKcRIvREsMZdSl225aNbaUJK0O/oWbuY=", "11.17.0", WriterMendixCLI},
		{"{SHA256}5Fk35jOyzj+cWnJe9ZkGWQjMEzsge3nIzS2zxH9jp6M=", "11.13.0", WriterMx},
	} {
		got, ok := KnownSchemaHash(tc.hash)
		if !ok || got.Version != tc.version || got.Writer != tc.writer {
			t.Errorf("KnownSchemaHash(%s) = %+v, %v; want %s by %s", tc.hash, got, ok, tc.version, tc.writer)
		}
	}
	if _, ok := KnownSchemaHash("{SHA256}unknown="); ok {
		t.Error("an unrecorded hash must not be recognised")
	}

	// Both 11.17.0 values say the project is at 11.17.0's schema.
	for _, h := range []string{"{SHA256}nocVe9UKnzKzM1HE85kXlvJT1XjAm26MNDShJ9aXLN8=", "{SHA256}it82zwGFeH2mKcRIvREsMZdSl225aNbaUJK0O/oWbuY="} {
		if !SchemaHashMatchesVersion(h, "11.17.0") {
			t.Errorf("%s: want it to match 11.17.0 whichever tool wrote it", h)
		}
	}
	if SchemaHashMatchesVersion("{SHA256}5Fk35jOyzj+cWnJe9ZkGWQjMEzsge3nIzS2zxH9jp6M=", "11.17.0") {
		t.Error("11.13.0's hash must not match 11.17.0")
	}
}
