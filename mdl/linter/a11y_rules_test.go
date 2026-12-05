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

// a11yCatalog is a catalog with one page of each case the WCAG model rules
// decide, and a control beside each (docs/11-proposals/PROPOSAL_report_ui.md,
// "WCAG beyond contrast").
func a11yCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.NewFromFile(filepath.Join(t.TempDir(), "cat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	page := func(id, name, title string) string {
		return `INSERT INTO pages_data (Id, Name, QualifiedName, ModuleName, Folder, Title, Class, Style, DynamicClasses, ProjectId, SnapshotId)
			VALUES ('` + id + `', '` + name + `', 'Shop.` + name + `', 'Shop', '', '` + title + `', '', '', '', 'p', 's')`
	}
	widget := func(id, name, typ, caption, tooltip, alt, source string) string {
		return `INSERT INTO widgets_data (Id, Name, WidgetType, ContainerId, ContainerQualifiedName, ContainerType, ModuleName,
			ParentWidgetId, Depth, Class, Style, Caption, Tooltip, AlternativeText, ImageSource, ProjectId, SnapshotId)
			VALUES ('` + id + `', '` + name + `', '` + typ + `', 'pg1', 'Shop.Order_Edit', 'PAGE', 'Shop', '', 1, '', '',
			'` + caption + `', '` + tooltip + `', '` + alt + `', '` + source + `', 'p', 's')`
	}
	const img = "com.mendix.widget.web.image.Image"
	for _, q := range []string{
		`INSERT INTO modules_data (Id, Name, Source, ProjectId, SnapshotId) VALUES ('m', 'Shop', '', 'p', 's')`,
		page("pg1", "Order_Edit", "Edit order"),
		page("pg2", "Order_Popup", ""),
		page("pg3", "Order_View", "Edit order"), // shared with Order_Edit: not a WCAG failure
		widget("i1", "imgLogo", img, "", "", "Shop logo", "image"),
		widget("i2", "imgHero", img, "", "", "", "imageUrl"),
		widget("i3", "imgPhoto", img, "", "", "", "image"),
		widget("i4", "imgBackdrop", img, "", "", "", "background"),
		widget("i5", "imgIcon", img, "", "", "", "icon"),
		widget("b1", "btnSave", "Forms$ActionButton", "Save", "", "", ""),
		widget("b2", "btnEdit", "Forms$ActionButton", "", "", "", ""),
		widget("b3", "btnMenu", "Forms$SidebarToggleButton", "", "Toggle menu", "", ""),
		widget("b4", "lnkMore", "Forms$LinkButton", "", "", "", ""),
		widget("t1", "text1", "Forms$DynamicText", "", "", "", ""),
	} {
		if _, err := cat.CatalogDB().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return cat
}

func runA11YRule(t *testing.T, cat *catalog.Catalog, file string) []linter.Violation {
	t.Helper()
	r, err := linter.LoadStarlarkRule(filepath.Join("..", "..", ".claude", "lint-rules", file))
	if err != nil {
		t.Fatal(err)
	}
	if r.Category() != "design" || linter.CategoryOf(r.ID()) != "Design" {
		t.Errorf("%s: category %q scores as %q, want design", r.ID(), r.Category(), linter.CategoryOf(r.ID()))
	}
	return r.Check(linter.NewLintContext(cat, &minimalReader{}))
}

func a11yMessages(t *testing.T, vs []linter.Violation, criterion string) []string {
	t.Helper()
	var got []string
	for _, v := range vs {
		got = append(got, v.Message)
		if !strings.Contains(v.Message, criterion) {
			t.Errorf("the finding names its WCAG criterion %s: %q", criterion, v.Message)
		}
	}
	sort.Strings(got)
	return got
}

// A11Y001: the Image widget renders an empty alternative text as
// <img alt="" role="img">, an image with no name. A background image and an
// icon draw no <img>.
func TestA11Y001ImageWithoutAlternativeText(t *testing.T) {
	got := a11yMessages(t, runA11YRule(t, a11yCatalog(t), "a11y001_image_alternative_text.star"), "1.1.1")
	if len(got) != 2 || !strings.Contains(got[0], "imgHero") || !strings.Contains(got[1], "imgPhoto") {
		t.Errorf("got %q, want imgHero and imgPhoto", got)
	}
}

// A11Y002: a button with no caption and no tooltip has no accessible name;
// its icon is aria-hidden, and a tooltip renders as aria-label (measured on
// Spike, Mendix 11.16).
func TestA11Y002ButtonWithoutName(t *testing.T) {
	got := a11yMessages(t, runA11YRule(t, a11yCatalog(t), "a11y002_button_name.star"), "4.1.2")
	if len(got) != 2 || !strings.Contains(got[0], "btnEdit") || !strings.Contains(got[1], "lnkMore") {
		t.Errorf("got %q, want btnEdit and lnkMore", got)
	}
}

// A11Y005: a page with no title. A title shared with another page is not a
// failure of 2.4.2 and is not flagged.
func TestA11Y005PageWithoutTitle(t *testing.T) {
	got := a11yMessages(t, runA11YRule(t, a11yCatalog(t), "a11y005_page_title.star"), "2.4.2")
	if len(got) != 1 || !strings.Contains(got[0], "Shop.Order_Popup") {
		t.Errorf("got %q, want Shop.Order_Popup only", got)
	}
}
