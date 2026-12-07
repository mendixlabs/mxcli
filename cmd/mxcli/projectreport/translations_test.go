// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"strings"
	"testing"
)

// text inserts one translation of a text: doc and module own it, elem and ctx
// tell it from the document's other texts.
func (f *fixture) text(doc, objType, module, elem, ctx, lang, value string) {
	f.exec(`INSERT INTO strings (QualifiedName, ObjectType, StringValue, StringContext, Language, ElementId, ModuleName, WidgetId)
		VALUES (?, ?, ?, ?, ?, ?, ?, '')`, doc, objType, value, ctx, lang, elem, module)
}

// translationsFixture: Shop is the app's, Admin is from the Marketplace. The
// app has en_US (default), nl_NL (completeness checked) and de_DE; fr_FR
// texts are in the model though the language is not configured.
func translationsFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.module("Shop", "")
	f.module("Admin", "Marketplace v4.3.2")
	cap := "Forms$Caption"
	// Shop.Home: four texts.
	f.text("Shop.Home", "PAGE", "Shop", "e1", cap, "en_US", "Order now")
	f.text("Shop.Home", "PAGE", "Shop", "e1", cap, "nl_NL", "Nu bestellen")
	f.text("Shop.Home", "PAGE", "Shop", "e1", cap, "de_DE", "Jetzt bestellen")
	f.text("Shop.Home", "PAGE", "Shop", "e1", cap, "fr_FR", "Commander")
	f.text("Shop.Home", "PAGE", "Shop", "e2", cap, "en_US", "{1} items in your cart")
	f.text("Shop.Home", "PAGE", "Shop", "e2", cap, "nl_NL", "artikelen in je mandje") // lost {1}
	f.text("Shop.Home", "PAGE", "Shop", "e3", cap, "en_US", "Pizza")
	f.text("Shop.Home", "PAGE", "Shop", "e3", cap, "nl_NL", "Pizza") // same as the default
	f.text("Shop.Home", "PAGE", "Shop", "e4", cap, "en_US", "{1}")   // no words to translate
	// Shop.Status: an enumeration, nothing translated.
	f.text("Shop.Status", "ENUMERATION", "Shop", "v1", "Enumerations$EnumerationValue.Caption", "en_US", "Open")
	// Project-level system texts count as the app's.
	f.text("System texts", "SYSTEM_TEXT_COLLECTION", "", "s1", "Texts$SystemText", "en_US", "Required")
	f.text("System texts", "SYSTEM_TEXT_COLLECTION", "", "s1", "Texts$SystemText", "nl_NL", "Verplicht")
	f.text("System texts", "SYSTEM_TEXT_COLLECTION", "", "s1", "Texts$SystemText", "de_DE", "Pflichtfeld")
	// The Marketplace module: listed apart, not counted in the headline.
	f.text("Admin.Users", "PAGE", "Admin", "a1", cap, "en_US", "Users")
	f.text("Admin.Users", "PAGE", "Admin", "a1", cap, "nl_NL", "Gebruikers")
	f.text("Admin.Users", "PAGE", "Admin", "a2", cap, "en_US", "New user")
	// A page template: copied into pages when used, never shown itself.
	f.text("Shop.Tpl", "PAGE_TEMPLATE", "Shop", "t1", cap, "en_US", "Template title")
	// Documentation (no language) is not a translatable text.
	f.text("Shop.Act", "MICROFLOW", "Shop", "m1", "Microflows$Microflow.Documentation", "", "Does a thing")
	return f
}

var trLanguages = TranslationsInput{Default: "en_US", Languages: []TrConfigured{
	{Code: "en_US"}, {Code: "nl_NL", CheckCompleteness: true}, {Code: "de_DE"}}}

func TestCollectTranslations(t *testing.T) {
	f := translationsFixture(t)
	d, err := CollectTranslations(f.cat, trLanguages)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]TrLanguage{}
	for _, l := range d.Languages {
		by[l.Code] = l
	}
	// The app's texts: Shop.Home's four, Shop.Status's one, the system text.
	want := map[string][3]int{"en_US": {6, 6, 0}, "nl_NL": {6, 4, 2}, "de_DE": {6, 2, 4}}
	for code, w := range want {
		l := by[code]
		if l.Texts != w[0] || l.Translated != w[1] || l.Missing != w[2] {
			t.Errorf("%s: texts %d translated %d missing %d, want %v", code, l.Texts, l.Translated, l.Missing, w)
		}
	}
	if !by["en_US"].Default || !by["nl_NL"].CheckCompleteness || by["de_DE"].CheckCompleteness {
		t.Errorf("flags: %+v", d.Languages)
	}
	// "{1}" has no words: missing, and counted apart.
	if by["nl_NL"].NoWords != 1 || by["de_DE"].NoWords != 1 {
		t.Errorf("no words: nl %d de %d", by["nl_NL"].NoWords, by["de_DE"].NoWords)
	}
	if by["nl_NL"].SameAsDefault != 1 {
		t.Errorf("same as default: %d", by["nl_NL"].SameAsDefault)
	}
	// The Marketplace module, apart.
	if by["nl_NL"].OutsideTexts != 2 || by["nl_NL"].OutsideMissing != 1 || by["de_DE"].OutsideMissing != 2 {
		t.Errorf("outside: nl %d/%d de %d", by["nl_NL"].OutsideTexts, by["nl_NL"].OutsideMissing, by["de_DE"].OutsideMissing)
	}
	if d.Templates != 1 {
		t.Errorf("templates %d", d.Templates)
	}
	if len(d.Stray) != 1 || d.Stray[0].Language != "fr_FR" || d.Stray[0].Texts != 1 {
		t.Errorf("stray %+v", d.Stray)
	}
	if len(d.Placeholders) != 1 || d.Placeholders[0].Language != "nl_NL" || d.Placeholders[0].Document != "Shop.Home" {
		t.Errorf("placeholders %+v", d.Placeholders)
	}
	// Missing, per language and document, the app's only.
	got := map[string]int{}
	for _, m := range d.Missing {
		got[m.Language+" "+m.Document] = m.Count
	}
	wantMissing := map[string]int{"nl_NL Shop.Home": 1, "nl_NL Shop.Status": 1, "de_DE Shop.Home": 3, "de_DE Shop.Status": 1}
	if len(got) != len(wantMissing) {
		t.Errorf("missing %v, want %v", got, wantMissing)
	}
	for k, n := range wantMissing {
		if got[k] != n {
			t.Errorf("missing %s = %d, want %d", k, got[k], n)
		}
	}
	mods := map[string]TrModule{}
	for _, m := range d.Modules {
		mods[m.Module] = m
	}
	if m := mods["Admin"]; m.App || m.Texts != 2 || m.Missing["de_DE"] != 2 {
		t.Errorf("Admin row %+v", m)
	}
	if m := mods[""]; !m.App || m.Texts != 1 || m.Missing["nl_NL"] != 0 {
		t.Errorf("project row %+v", m)
	}
}

// One language: nothing to translate, and the page says so.
func TestTranslationsOneLanguage(t *testing.T) {
	f := translationsFixture(t)
	d, err := CollectTranslations(f.cat, TranslationsInput{Default: "en_US", Languages: []TrConfigured{{Code: "en_US"}}})
	if err != nil {
		t.Fatal(err)
	}
	md := renderTranslations(t, *d, nil)
	mustContain(t, md, "only its default language")
	// The stray languages are still listed: they are texts nobody sees.
	mustContain(t, md, "`nl_NL`", "`fr_FR`")
}

// Examples prefer words: an icon name or a path says less than a sentence.
func TestTranslationExamples(t *testing.T) {
	var ex []string
	for _, s := range []string{"folder_open", "{1}", "/assets/a.png", "tag", "Order now", "Kitchen online", "x_y"} {
		ex = trExample(ex, s)
	}
	if got := strings.Join(ex, "|"); got != "Order now|Kitchen online|tag" {
		t.Errorf("examples %q", got)
	}
}

func renderTranslations(t *testing.T, d TranslationsData, ann *Annotations) string {
	t.Helper()
	env, _ := NewEnvelope("translations", "Shop", "now", "t", d, TranslationsMethod, TranslationsLimits, nil)
	doc, err := RenderTranslations(env, ann)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	_ = RenderMarkdown(&b, doc)
	return b.String()
}

func TestRenderTranslations(t *testing.T) {
	f := translationsFixture(t)
	d, err := CollectTranslations(f.cat, trLanguages)
	if err != nil {
		t.Fatal(err)
	}
	md := renderTranslations(t, *d, &Annotations{Items: map[string]Note{
		"language:de_DE": {Status: "accepted", Note: "German ships in the next release"}}})
	mustContain(t, md,
		"## Languages",
		"| `nl_NL` (completeness checked) | 6 | 4 (67%) | 2 |",
		"German ships in the next release",
		"## Missing translations",
		"`Shop.Status`",
		"describe translations without marketplace for nl_NL",
		"## Placeholders",
		"{1} items in your cart",
		"## Languages not configured",
		"`fr_FR`",
		"page templates and building blocks",
	)
}

func TestReadinessTranslations(t *testing.T) {
	f := translationsFixture(t)
	d, err := CollectTranslations(f.cat, trLanguages)
	if err != nil {
		t.Fatal(err)
	}
	ann := map[string]*Annotations{"translations": {Items: map[string]Note{
		"language:de_DE": {Status: "accepted", Note: "next release"}}}}
	r := ComputeReadiness(ReadinessInput{Translations: d, Annotations: ann})
	risks := map[string]bool{}
	for _, it := range r.Risks {
		if it.Source == "translations" {
			risks[it.Key] = true
		}
	}
	if !risks["language:nl_NL"] || risks["language:de_DE"] || risks["language:en_US"] || !risks["placeholders:nl_NL"] {
		t.Errorf("risks %v", risks)
	}
	accepted := false
	for _, it := range r.Accepted {
		accepted = accepted || it.Key == "language:de_DE"
	}
	if !accepted {
		t.Errorf("de_DE not accepted: %+v", r.Accepted)
	}
	for _, s := range r.Sources {
		if s.Kind == "translations" && (!s.Assessed || s.Decides) {
			t.Errorf("source %+v", s)
		}
	}
	// Not given: not assessed, and it decides nothing.
	r = ComputeReadiness(ReadinessInput{})
	for _, s := range r.Sources {
		if s.Kind == "translations" && (s.Assessed || s.Decides) {
			t.Errorf("not given: %+v", s)
		}
	}
}
