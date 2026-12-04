// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// DESIGN002: a literal colour in an inline style is fixed in every theme and
// colour mode, so it is wrong under every theme but the one it was picked for
// (ako/mxcli#2808). Tokens — var(--…), with or without a fallback — and
// colour-free declarations are fine.
func TestDESIGN002InlineLiteralColour(t *testing.T) {
	cat, err := catalog.NewFromFile(filepath.Join(t.TempDir(), "cat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	db := cat.CatalogDB()
	page := func(id, name, style string) string {
		return `INSERT INTO pages_data (Id, Name, QualifiedName, ModuleName, Folder, Class, Style, DynamicClasses, ProjectId, SnapshotId)
			VALUES ('` + id + `', '` + name + `', 'Shop.` + name + `', 'Shop', '', '', '` + style + `', '', 'p', 's')`
	}
	widget := func(id, name, style string) string {
		return `INSERT INTO widgets_data (Id, Name, WidgetType, ContainerId, ContainerQualifiedName, ContainerType, ModuleName,
			ParentWidgetId, Depth, Class, Style, ProjectId, SnapshotId)
			VALUES ('` + id + `', '` + name + `', 'Forms$DivContainer', 'pg1', 'Shop.Order_Edit', 'PAGE', 'Shop', '', 1, '', '` + style + `', 'p', 's')`
	}
	for _, q := range []string{
		`INSERT INTO modules_data (Id, Name, Source, ProjectId, SnapshotId) VALUES ('m', 'Shop', '', 'p', 's')`,
		page("pg1", "Order_Edit", "color: red;"),
		page("pg2", "Order_View", "color: var(--brand-primary);"),
		widget("w1", "ctnHeader", "background-color: #FFF; padding: 4px"),
		widget("w2", "ctnCard", "box-shadow: 0 1px 2px rgba(0, 0, 0, .2)"),
		widget("w3", "ctnTokens", "border: 1px solid var(--line, #ccc); color: var(--text)"),
		widget("w4", "ctnPlain", "padding: 8px; font-family: Tan, serif; width: 50%"),
		widget("w5", "ctnClear", "background: transparent; color: currentColor; border-color: inherit"),
		widget("w6", "ctnHsl", "border-left: 3px solid hsl(210 50% 40%)"),
		// A gradient's stops are colours too (seen in the contrast spike for #2808);
		// a stop given as a token passes.
		widget("w8", "ctnPicture", "background-image: url(img/red.png)"),
		widget("w7", "ctnGradient", "background-image: linear-gradient(90deg, #ffffff, var(--brand, #000))"),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	r, err := linter.LoadStarlarkRule(filepath.Join("..", "..", ".claude", "lint-rules", "design002_inline_literal_colour.star"))
	if err != nil {
		t.Fatal(err)
	}
	if r.RequiredCatalogMode() != linter.CatalogFull {
		t.Error("styles are written by a full catalog build only")
	}
	var got []string
	for _, v := range r.Check(linter.NewLintContext(cat, &minimalReader{})) {
		got = append(got, v.Message)
		if !strings.Contains(v.Suggestion, "var(--") {
			t.Errorf("the suggestion names a theme token: %q", v.Suggestion)
		}
	}
	sort.Strings(got)
	want := []string{
		"Page Shop.Order_Edit has a literal colour in its style: color: red",
		"Widget ctnCard on Shop.Order_Edit has a literal colour in its style: box-shadow: rgba(0, 0, 0, .2)",
		"Widget ctnGradient on Shop.Order_Edit has a literal colour in its style: background-image: #ffffff",
		"Widget ctnHeader on Shop.Order_Edit has a literal colour in its style: background-color: #FFF",
		"Widget ctnHsl on Shop.Order_Edit has a literal colour in its style: border-left: hsl(210 50% 40%)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
