// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend"
	modelsdkbackend "github.com/mendixlabs/mxcli/mdl/backend/modelsdk"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	mmpk "github.com/mendixlabs/mxcli/modelsdk/widgets/mpk"
	"github.com/mendixlabs/mxcli/sdk/widgets/mpk"
)

// ako/mxcli#2767 (upstream mendixlabs/mxcli#2025): a stored custom widget
// holding a text template its editorConfig hides for its values is CE0463,
// and no script could repair it: re-running the page reported "Unchanged".
// Measured on 11.12.6 with a widget whose package came to hide `textDays`
// after the page was written: the statement as describe prints it was kept
// whole by the passthrough, and one that left `textDays` out was patched, and
// the patch kept every property both of its builds agreed on — both build a
// hidden template as null, so the stored text stayed.

const (
	// Shows textDays in correspondence games.
	clockShownConfig = `"use strict";
function t(e, o) { e.forEach(function (e) {
  e.properties && (e.properties = e.properties.filter(function (e) { return o.indexOf(e.key) < 0 }));
  e.propertyGroups && t(e.propertyGroups, o) }) }
exports.getProperties = function (e, r) { e.isCorrespondence || t(r, ["textDays"]); return r; };`
	// A later version of the package: textDays is always hidden.
	clockHiddenConfig = `"use strict";
function t(e, o) { e.forEach(function (e) {
  e.properties && (e.properties = e.properties.filter(function (e) { return o.indexOf(e.key) < 0 }));
  e.propertyGroups && t(e.propertyGroups, o) }) }
exports.getProperties = function (e, r) { t(r, ["textDays"]); return r; };`
)

const clock2767XML = `<?xml version="1.0" encoding="utf-8" ?>
<widget id="test.clock.Clock" pluginWidget="true" xmlns="http://www.mendix.com/widget/1.0/">
  <name>Clock</name>
  <properties>
    <propertyGroup caption="General">
      <propertyGroup caption="Mode">
        <property key="isCorrespondence" type="boolean" defaultValue="false"><caption>Correspondence</caption><description/></property>
        <property key="textDays" type="textTemplate" required="false"><caption>Days</caption><description/>
          <translations><translation lang="en_US">DaysLeft</translation></translations></property>
      </propertyGroup>
    </propertyGroup>
  </properties>
</widget>`

func installClock2767(t *testing.T, projectDir, editorConfig string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(projectDir, "widgets"), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []struct{ name, body string }{
		{"package.xml", `<package><clientModule name="Clock" version="1.0.0"><widgetFiles><widgetFile path="Clock.xml"/></widgetFiles></clientModule></package>`},
		{"Clock.xml", clock2767XML},
		{"Clock.editorConfig.js", editorConfig},
	} {
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, f.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "widgets", "Clock.mpk"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	mpk.ClearCache()
	mmpk.ClearCache()
	t.Cleanup(func() { mpk.ClearCache(); mmpk.ClearCache() })
}

func connect2767(t *testing.T, project string) *Executor {
	t.Helper()
	exec := New(&bytes.Buffer{})
	exec.SetBackendFactory(func() backend.FullBackend { return modelsdkbackend.New() })
	run(t, exec, "CONNECT LOCAL '"+visitor.QuoteString(project)+"'")
	return exec
}

const clock2767Page = `create or modify page MyFirstModule.Clocks (Title: 'Clocks', Layout: Atlas_Core.Atlas_Default) {
  clock c5 (isCorrespondence: true%s)
};`

// storedDaysTemplate is the stored textDays TextTemplate of c5.
func storedDaysTemplate(t *testing.T, exec *Executor) any {
	t.Helper()
	doc := storedUnitDoc(t, exec, unitIDByName(t, exec, "page", "Clocks"))
	return bsonValue(widgetProp(t, namedDoc(t, doc, "c5"), "textDays"), "TextTemplate")
}

// rewrite2767 writes c5 with its days text under the shown configuration,
// installs config, and runs rerun against the stored page.
func rewrite2767(t *testing.T, config, rerun string) any {
	t.Helper()
	project := projectFixture(t)
	installClock2767(t, filepath.Dir(project), clockShownConfig)
	exec := connect2767(t, project)
	run(t, exec, sprintf2767(", textDays: 'Days left'"))
	if storedDaysTemplate(t, exec) == nil {
		t.Fatal("setup: textDays was not written while shown, so the rewrite shows nothing")
	}
	exec.Close()

	installClock2767(t, filepath.Dir(project), config)
	exec = connect2767(t, project)
	t.Cleanup(func() { exec.Close() })
	run(t, exec, rerun)
	return storedDaysTemplate(t, exec)
}

func sprintf2767(rest string) string {
	return clock2767Page[:len(clock2767Page)-len("%s)\n};")] + rest + ")\n};"
}

func TestRewriteNullsAStoredTemplateTheEditorHides(t *testing.T) {
	for _, tc := range []struct{ name, rerun string }{
		// describe's own text: the passthrough keeps the stored widget whole.
		{"unchanged statement", sprintf2767(", textDays: 'Days left'")},
		// textDays left out: the patch keeps what both builds agree on.
		{"statement without the property", sprintf2767("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rewrite2767(t, clockHiddenConfig, tc.rerun); got != nil {
				t.Errorf("textDays is hidden by the installed package, but the rewrite kept its stored template %v (CE0463)", got)
			}
		})
	}
}

// Control: while the package shows textDays, the stored text is kept.
func TestRewriteKeepsAStoredTemplateTheEditorShows(t *testing.T) {
	got := rewrite2767(t, clockShownConfig, sprintf2767(", textDays: 'Days left'"))
	if got == nil {
		t.Fatal("textDays is shown, but the rewrite nulled its stored template")
	}
	if d, ok := got.(bson.D); !ok || !bytes.Contains(mustMarshal2767(t, d), []byte("Days left")) {
		t.Errorf("textDays is shown, but its stored text is gone: %v", got)
	}
}

func mustMarshal2767(t *testing.T, d bson.D) []byte {
	t.Helper()
	b, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Studio Pro stores an EMPTY template in a hidden property (ako/TestApp's
// Image widgets, `imageUrl` while the data source is a static image), and mx
// accepts it: only a template with text is the CE0463 to repair. Treating the
// empty one as such rewrote three unchanged TestApp pages.
func TestTemplateHasText(t *testing.T) {
	text := func(s string) bson.D {
		return bson.D{{Key: "$Type", Value: "Texts$Text"}, {Key: "Items", Value: bson.A{int32(3),
			bson.D{{Key: "$Type", Value: "Texts$Translation"}, {Key: "LanguageCode", Value: "en_US"}, {Key: "Text", Value: s}}}}}
	}
	empty := bson.D{{Key: "$Type", Value: "Forms$ClientTemplate"},
		{Key: "Fallback", Value: bson.D{{Key: "$Type", Value: "Texts$Text"}, {Key: "Items", Value: bson.A{int32(3)}}}},
		{Key: "Parameters", Value: bson.A{int32(2)}},
		{Key: "Template", Value: bson.D{{Key: "$Type", Value: "Texts$Text"}, {Key: "Items", Value: bson.A{int32(3)}}}}}
	withText := bson.D{{Key: "$Type", Value: "Forms$ClientTemplate"}, {Key: "Template", Value: text("Days left")}}
	blank := bson.D{{Key: "$Type", Value: "Forms$ClientTemplate"}, {Key: "Template", Value: text("")}}
	for name, tc := range map[string]struct {
		v    any
		want bool
	}{"null": {nil, false}, "empty": {empty, false}, "empty translation": {blank, false}, "text": {withText, true}} {
		if got := templateHasText(tc.v); got != tc.want {
			t.Errorf("%s: templateHasText = %v, want %v", name, got, tc.want)
		}
	}
}
