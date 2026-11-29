// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestWriteProjectTree_IsCompact holds #2601: the desktop app cuts a plugin
// command's output at 4 MB, and a large app's indented tree was 4.5 MB, so the
// companion pane got half a JSON document. Indentation was about half the
// bytes; nothing that reads the tree needs it.
func TestWriteProjectTree_IsCompact(t *testing.T) {
	tree := []*TreeNode{{
		Label: "Sales", Type: "module", QualifiedName: "Sales",
		Children: []*TreeNode{{Label: "Home", Type: "page", QualifiedName: "Sales.Home", Describable: true}},
	}}
	var buf bytes.Buffer
	if err := writeProjectTree(&buf, tree); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	want := `[{"label":"Sales","type":"module","qualifiedName":"Sales","children":[{"label":"Home","type":"page","qualifiedName":"Sales.Home","describable":true}]}]` + "\n"
	if out != want {
		t.Fatalf("project-tree output is not compact:\n got %q\nwant %q", out, want)
	}
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("want one line, got %d", strings.Count(out, "\n"))
	}
}
