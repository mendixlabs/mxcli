// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// ako/mxcli#3393: chroma's lexers and styles packages build their registries
// of every embedded lexer and style at package init — 7.6 and 7.0 ms of the
// ~25 ms init of EVERY mxcli command, for a highlighter only the TUI uses.
// The binary must not link them; the TUI builds its one lexer and one style
// on first use.
func TestHighlight3393_BinaryDoesNotLinkChromaRegistries(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out, err := exec.Command(goBin, "list", "-deps", "github.com/mendixlabs/mxcli/cmd/mxcli").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if pkg == "github.com/alecthomas/chroma/v2/lexers" || pkg == "github.com/alecthomas/chroma/v2/styles" {
			t.Errorf("mxcli links %s, whose init loads every embedded definition on each command", pkg)
		}
	}
}

// The lazily built lexer and style highlight exactly as chroma's registry
// entries do. (The registries are imported here, in a test, which does not
// put them in the binary.)
func TestHighlight3393_SameOutputAsChromaRegistry(t *testing.T) {
	src := "-- Entity Shop.Order\nCREATE PERSISTENT ENTITY Shop.Order (\n  Number: Integer,\n  Note: String(200) DEFAULT 'it''s'\n);\nSELECT Name FROM CATALOG.ENTITIES WHERE Name LIKE '%Order%' LIMIT 10;\n"
	lexer := lexers.Get("sql")
	style := styles.Get("monokai")
	it, err := lexer.Tokenise(nil, src)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	if err := formatters.Get("terminal256").Format(&want, style, it); err != nil {
		t.Fatal(err)
	}
	if got := HighlightMDL(src); got != want.String() {
		t.Errorf("HighlightMDL differs from chroma's sql+monokai:\n got %q\nwant %q", got, want.String())
	}
	if got := HighlightSQL(src); got != want.String() {
		t.Errorf("HighlightSQL differs from chroma's sql+monokai")
	}
	if !strings.Contains(want.String(), "\x1b[") {
		t.Fatal("control: chroma produced no colour at all")
	}
}
