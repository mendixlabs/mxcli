// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// CONV029 (ako/mxcli#2954) on the real catalog schema.

type mktFixture struct {
	t   *testing.T
	cat *catalog.Catalog
	n   int
	dir string
}

func newMktFixture(t *testing.T) *mktFixture {
	t.Helper()
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	f := &mktFixture{t: t, cat: cat, dir: t.TempDir()}
	// A built catalog always has references; the rule treats an empty refs
	// table as "not built" and stays silent.
	f.ref("App.Home", "App.Other", "call")
	return f
}

func (f *mktFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.cat.CatalogDB().Exec(sql, args...); err != nil {
		f.t.Fatalf("%v\n%s", err, sql)
	}
}

func (f *mktFixture) id() string { f.n++; return fmt.Sprintf("id-%d", f.n) }

func (f *mktFixture) module(name, source string, microflows ...string) {
	f.exec(`INSERT INTO modules_data (Id, Name, QualifiedName, Source) VALUES (?, ?, ?, ?)`, f.id(), name, name, source)
	for _, mf := range microflows {
		f.exec(`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, MicroflowType) VALUES (?, ?, ?, ?, 'MICROFLOW')`,
			f.id(), mf, name+"."+mf, name)
	}
}

func (f *mktFixture) ref(src, tgt, kind string) {
	f.exec(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetName, RefKind) VALUES ('MICROFLOW', ?, ?, 'MICROFLOW', ?, ?)`,
		f.id(), src, tgt, kind)
}

func (f *mktFixture) widgetClass(module, class string) {
	f.exec(`INSERT INTO widgets_data (Id, Name, WidgetType, ModuleName, Class) VALUES (?, 'w', 'Forms$Container', ?, ?)`,
		f.id(), module, class)
}

func (f *mktFixture) pluggable(module, widgetID string) {
	f.exec(`INSERT INTO widgets_data (Id, Name, WidgetType, ModuleName) VALUES (?, 'grid', ?, ?)`,
		f.id(), widgetID, module)
}

func (f *mktFixture) designProps(module, body string) {
	dir := filepath.Join(f.dir, "themesource", module, "web")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "design-properties.json"), []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *mktFixture) scss(module, body string) {
	dir := filepath.Join(f.dir, "themesource", module, "web")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.scss"), []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *mktFixture) unused() []string {
	ctx := linter.NewLintContextFromDB(f.cat.CatalogDB())
	var out []string
	for _, v := range (&UnusedMarketplaceModuleRule{projectDir: f.dir}).Check(ctx) {
		out = append(out, v.Location.Module)
	}
	return out
}

func TestUnusedMarketplaceModule_InstalledNeverReferenced(t *testing.T) {
	f := newMktFixture(t)
	f.module("Shop", "", "ACT_Order")
	f.module("WebActions", "Marketplace v2.11.0", "JS_ScrollTo")
	f.module("CommunityCommons", "Marketplace v10.0.0", "StringLength")
	f.ref("Shop.ACT_Order", "CommunityCommons.StringLength", "call") // control: referenced
	f.ref("Shop.ACT_Order", "Shop.ACT_Order", "call")
	if got, want := f.unused(), []string{"WebActions"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unused = %v, want %v", got, want)
	}
}

func TestUnusedMarketplaceModule_UsedThroughAUsedMarketplaceModule(t *testing.T) {
	// WorkflowCommons is used by the app and itself calls NanoflowCommons, so
	// NanoflowCommons is used. A module referenced only by an UNUSED one is not.
	f := newMktFixture(t)
	f.module("Shop", "", "ACT_Order")
	f.module("WorkflowCommons", "Marketplace v4.11.0", "Inbox")
	f.module("NanoflowCommons", "Marketplace v6.0.0", "Wait")
	f.module("FeedbackModule", "Marketplace v4.0.2", "Show")
	f.module("Encryption", "Marketplace v6.0.0", "Encrypt")
	f.ref("Shop.ACT_Order", "WorkflowCommons.Inbox", "snippet_call")
	f.ref("WorkflowCommons.Inbox", "NanoflowCommons.Wait", "call")
	f.ref("FeedbackModule.Show", "Encryption.Encrypt", "call")
	if got, want := f.unused(), []string{"Encryption", "FeedbackModule"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unused = %v, want %v", got, want)
	}
}

func TestUnusedMarketplaceModule_NavigationAndSettingsCount(t *testing.T) {
	// A reference from outside every module — a menu item, an after-startup
	// setting — uses the module.
	f := newMktFixture(t)
	f.module("Administration", "Marketplace v4.3.2", "Account_Overview")
	f.module("BusinessEvents", "Marketplace v3.12.2", "Startup")
	f.ref("Navigation", "Administration.Account_Overview", "menu_item")
	f.ref("Settings", "BusinessEvents.Startup", "settings")
	if got := f.unused(); len(got) != 0 {
		t.Fatalf("unused = %v, want none", got)
	}
}

func TestUnusedMarketplaceModule_UsedThroughItsCSSClasses(t *testing.T) {
	// Atlas_Web_Content's page templates leave class names on pages, not
	// references. A module whose classes the app's widgets carry is used; one
	// whose classes no app widget carries is not, styles or not.
	f := newMktFixture(t)
	f.module("Shop", "", "ACT_Order")
	f.module("Atlas_Web_Content", "Marketplace v4.1.0", "LoginNanoflow")
	f.module("FeedbackModule", "Marketplace v4.0.2", "Show")
	f.scss("atlas_web_content", "// a comment .notaclass\n.pageheader-subtitle { color: red; }\n.card-title, .other { }\n")
	f.scss("feedbackmodule", ".feedback-button { margin: 0; }\n")
	f.widgetClass("Shop", "card pageheader-subtitle")
	f.widgetClass("FeedbackModule", "feedback-button") // the module's own widget does not count
	if got, want := f.unused(), []string{"FeedbackModule"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unused = %v, want %v", got, want)
	}
}

func TestUnusedMarketplaceModule_UsedThroughThePluggableWidgetsItStyles_3299(t *testing.T) {
	// ako/mxcli#3299: Data Widgets is used through its pluggable widgets. A
	// Data grid 2 on a page references none of the module's documents and
	// carries none of its classes, yet removing the module removes the
	// grid's styling and its design properties. The module declares them in
	// its own themesource design-properties.json, keyed by widget ID.
	const grid = "com.mendix.widget.web.datagrid.Datagrid"
	const gallery = "com.mendix.widget.web.gallery.Gallery"
	const dataWidgetsProps = `{"` + grid + `": [{"name": "Striped", "type": "Toggle", "class": "datagrid-striped"}], "` + gallery + `": []}`

	t.Run("a grid on an app page", func(t *testing.T) {
		f := newMktFixture(t)
		f.module("Shop", "", "ACT_Order")
		f.module("DataWidgets", "Marketplace v3.8.1", "Reset_Filter")
		f.designProps("datawidgets", dataWidgetsProps)
		f.pluggable("Shop", grid)
		if got := f.unused(); len(got) != 0 {
			t.Fatalf("unused = %v, want none: the app's Data grid 2 uses Data Widgets", got)
		}
	})
	t.Run("a grid on a page of a Marketplace module the app uses", func(t *testing.T) {
		f := newMktFixture(t)
		f.module("Shop", "", "ACT_Order")
		f.module("Administration", "Marketplace v4.3.2", "Account_Overview")
		f.module("DataWidgets", "Marketplace v3.8.1", "Reset_Filter")
		f.designProps("datawidgets", dataWidgetsProps)
		f.ref("Navigation", "Administration.Account_Overview", "menu_item")
		f.pluggable("Administration", gallery)
		if got := f.unused(); len(got) != 0 {
			t.Fatalf("unused = %v, want none: a used module's Gallery uses Data Widgets", got)
		}
	})
	t.Run("controls", func(t *testing.T) {
		// No grid anywhere, a grid only in an unused Marketplace module, and
		// a module whose properties name a widget no page has: all unused.
		f := newMktFixture(t)
		f.module("Shop", "", "ACT_Order")
		f.module("DataWidgets", "Marketplace v3.8.1", "Reset_Filter")
		f.module("FeedbackModule", "Marketplace v4.0.2", "Show")
		f.module("Charts", "Marketplace v5.0.0", "GetData")
		f.designProps("datawidgets", dataWidgetsProps)
		f.designProps("charts", `{"com.mendix.widget.web.linechart.LineChart": []}`)
		f.pluggable("FeedbackModule", grid)
		f.pluggable("Shop", "com.mendix.widget.web.combobox.Combobox")
		if got, want := f.unused(), []string{"Charts", "DataWidgets", "FeedbackModule"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("unused = %v, want %v", got, want)
		}
	})
}

func TestUnusedMarketplaceModule_NoRefsTableIsSilent(t *testing.T) {
	// Without references the catalog was not built in full; reporting every
	// module as unused would be wrong. The catalog-mode check reports that.
	f := newMktFixture(t)
	f.exec(`DELETE FROM refs`)
	f.module("WebActions", "Marketplace v2.11.0", "JS_ScrollTo")
	if got := f.unused(); len(got) != 0 {
		t.Fatalf("unused = %v, want none", got)
	}
}

func TestUnusedMarketplaceModule_ModuleWithoutDocumentsIsNotReported(t *testing.T) {
	f := newMktFixture(t)
	f.module("DataWidgetsOnly", "Marketplace v1.0.0")
	if got := f.unused(); len(got) != 0 {
		t.Fatalf("unused = %v, want none", got)
	}
}

func TestThemeClasses_IgnoresNumbersAndComments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "themesource", "m", "web")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "$w: 0.5rem; // .commented\n@import 'x.scss';\n.btn-x:hover { opacity: .8; }\n&.is-on, > .child { }\n"
	if err := os.WriteFile(filepath.Join(path, "a.scss"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := themeClasses(dir, "M")
	want := map[string]bool{"btn-x": true, "is-on": true, "child": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("classes = %v, want %v", got, want)
	}
}
