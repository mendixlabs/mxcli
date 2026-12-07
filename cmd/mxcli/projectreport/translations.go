// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// The translations report says how far each configured language is translated
// (ako/mxcli#2911), read from the catalog's strings table: one row per
// translatable text per language that has a value. A text is one place in the
// model (a document, an element, a property); it is missing in a language
// that has no row for it. Measured on 11.16.1: `mx check` reports no error
// for a missing translation, completeness checking on or off, so nothing else
// in the pipeline catches one.

// TranslationsInput is what the command passes in besides the catalog: the
// project settings' languages, which the catalog does not hold.
type TranslationsInput struct {
	Scope     ScopeOptions
	Default   string
	Languages []TrConfigured
}

// TrConfigured is one language the project settings configure.
type TrConfigured struct {
	Code              string
	CheckCompleteness bool
}

// TranslationsData is the collected translations report.
type TranslationsData struct {
	Scope     Scope        `json:"scope"`
	Default   string       `json:"defaultLanguage"`
	Languages []TrLanguage `json:"languages"`
	// Modules is the module × language matrix; "" is the project's own
	// documents (navigation, system texts).
	Modules []TrModule `json:"modules"`
	// Missing lists the app's untranslated texts per language and document,
	// most first, at most trMissingCap rows per language.
	Missing       []TrMissing     `json:"missing"`
	MissingCapped int             `json:"missingCapped,omitempty"`
	Placeholders  []TrPlaceholder `json:"placeholders"`
	Stray         []TrStray       `json:"stray"`
	// Templates is the texts in page templates and building blocks: copied
	// into a page when it is made, never shown themselves, so not counted.
	Templates int `json:"templates"`
}

// TrLanguage is one configured language's completeness. The counts are the
// app's modules and the project's documents; Outside* are the rest
// (Marketplace modules, excluded ones).
type TrLanguage struct {
	Code              string `json:"code"`
	Default           bool   `json:"default,omitempty"`
	CheckCompleteness bool   `json:"checkCompleteness,omitempty"`
	Texts             int    `json:"texts"`
	Translated        int    `json:"translated"`
	Missing           int    `json:"missing"`
	// NoWords counts the missing texts with no letter in them ("{1}", "|"):
	// missing all the same, but a copy is their translation.
	NoWords int `json:"noWords"`
	// SameAsDefault counts translations identical to the default text, with
	// a letter in them: a name may be, an untranslated sentence copied
	// across is not. Information only.
	SameAsDefault  int `json:"sameAsDefault"`
	OutsideTexts   int `json:"outsideTexts"`
	OutsideMissing int `json:"outsideMissing"`
}

// TrModule is one module's texts and what each language misses.
type TrModule struct {
	Module  string         `json:"module"`
	App     bool           `json:"app"`
	Texts   int            `json:"texts"`
	Missing map[string]int `json:"missing"`
}

// TrMissing is a document's untranslated texts in one language.
type TrMissing struct {
	Language   string   `json:"language"`
	Document   string   `json:"document"`
	ObjectType string   `json:"objectType"`
	Count      int      `json:"count"`
	Examples   []string `json:"examples,omitempty"` // default-language texts, a few
}

// TrPlaceholder is a translation whose {n} placeholders differ from the
// default text's: the runtime fills the placeholders it finds, so a value is
// lost or one shows as "{2}".
type TrPlaceholder struct {
	Language   string `json:"language"`
	Document   string `json:"document"`
	Default    string `json:"default"`
	Translated string `json:"translated"`
}

// TrStray is a language with texts in the model that the project settings do
// not configure: nobody sees them, and nothing checks them.
type TrStray struct {
	Language string   `json:"language"`
	Texts    int      `json:"texts"`
	Modules  []string `json:"modules"`
}

const trMissingCap = 100

var placeholderRe = regexp.MustCompile(`\{\d+\}`)

// CollectTranslations reads every translatable text and its translations.
func CollectTranslations(q Querier, in TranslationsInput) (*TranslationsData, error) {
	scope, err := LoadScope(q, in.Scope)
	if err != nil {
		return nil, err
	}
	d := &TranslationsData{Scope: scope, Default: in.Default,
		Missing: []TrMissing{}, Placeholders: []TrPlaceholder{}, Stray: []TrStray{}}
	rs, err := rows(q, `SELECT QualifiedName, ObjectType, StringValue, StringContext, Language, ElementId, ModuleName
		FROM strings WHERE Language <> ''`)
	if err != nil {
		return nil, err
	}
	type text struct {
		doc, objType, module string
		values               map[string]string
	}
	texts := map[string]*text{}
	var order []string
	templates := map[string]bool{}
	configured := map[string]bool{}
	for _, l := range in.Languages {
		configured[l.Code] = true
	}
	stray := map[string]*TrStray{}
	for _, r := range rs {
		key := r["QualifiedName"] + "\x00" + r["ElementId"] + "\x00" + r["StringContext"]
		if r["ObjectType"] == "PAGE_TEMPLATE" || r["ObjectType"] == "BUILDING_BLOCK" {
			templates[key] = true
			continue
		}
		lang := r["Language"]
		if !configured[lang] {
			s := stray[lang]
			if s == nil {
				s = &TrStray{Language: lang}
				stray[lang] = s
			}
			s.Texts++
			if m := nonEmpty(r["ModuleName"], "(project)"); !containsStr(s.Modules, m) {
				s.Modules = append(s.Modules, m)
			}
			continue
		}
		t := texts[key]
		if t == nil {
			t = &text{doc: r["QualifiedName"], objType: r["ObjectType"], module: r["ModuleName"], values: map[string]string{}}
			texts[key] = t
			order = append(order, key)
		}
		t.values[lang] = r["StringValue"]
	}
	d.Templates = len(templates)
	for _, s := range stray {
		sort.Strings(s.Modules)
		d.Stray = append(d.Stray, *s)
	}
	sort.Slice(d.Stray, func(i, j int) bool {
		if d.Stray[i].Texts != d.Stray[j].Texts {
			return d.Stray[i].Texts > d.Stray[j].Texts
		}
		return d.Stray[i].Language < d.Stray[j].Language
	})

	// The project's own documents have no module and count as the app's.
	inApp := func(module string) bool { return module == "" || scope.InApp(module) }
	langs := make([]TrLanguage, len(in.Languages))
	for i, l := range in.Languages {
		langs[i] = TrLanguage{Code: l.Code, Default: l.Code == in.Default, CheckCompleteness: l.CheckCompleteness}
	}
	mods := map[string]*TrModule{}
	type docLang struct{ lang, doc string }
	missing := map[docLang]*TrMissing{}
	for _, key := range order {
		t := texts[key]
		app := inApp(t.module)
		m := mods[t.module]
		if m == nil {
			m = &TrModule{Module: t.module, App: app, Missing: map[string]int{}}
			mods[t.module] = m
		}
		m.Texts++
		def := t.values[in.Default]
		for i := range langs {
			l := &langs[i]
			v, ok := t.values[l.Code]
			if !app {
				l.OutsideTexts++
				if !ok {
					l.OutsideMissing++
					m.Missing[l.Code]++
				}
				continue
			}
			l.Texts++
			if !ok {
				l.Missing++
				m.Missing[l.Code]++
				shown := nonEmpty(def, firstValue(t.values))
				if !hasLetter(shown) {
					l.NoWords++
				}
				k := docLang{l.Code, t.doc}
				mi := missing[k]
				if mi == nil {
					mi = &TrMissing{Language: l.Code, Document: t.doc, ObjectType: t.objType}
					missing[k] = mi
				}
				mi.Count++
				mi.Examples = trExample(mi.Examples, shown)
				continue
			}
			l.Translated++
			if l.Default || def == "" {
				continue
			}
			if v == def && hasLetter(def) {
				l.SameAsDefault++
			}
			if placeholderSet(v) != placeholderSet(def) {
				d.Placeholders = append(d.Placeholders, TrPlaceholder{Language: l.Code, Document: t.doc, Default: def, Translated: v})
			}
		}
	}
	d.Languages = langs
	for _, m := range mods {
		d.Modules = append(d.Modules, *m)
	}
	sort.Slice(d.Modules, func(i, j int) bool {
		a, b := d.Modules[i], d.Modules[j]
		if a.App != b.App {
			return a.App
		}
		return a.Module < b.Module
	})
	rank := map[string]int{}
	for i, l := range in.Languages {
		rank[l.Code] = i
	}
	all := make([]TrMissing, 0, len(missing))
	for _, m := range missing {
		all = append(all, *m)
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Language != b.Language {
			return rank[a.Language] < rank[b.Language]
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Document < b.Document
	})
	per := map[string]int{}
	for _, m := range all {
		if per[m.Language] >= trMissingCap {
			d.MissingCapped++
			continue
		}
		per[m.Language]++
		d.Missing = append(d.Missing, m)
	}
	sort.SliceStable(d.Placeholders, func(i, j int) bool {
		a, b := d.Placeholders[i], d.Placeholders[j]
		if a.Language != b.Language {
			return rank[a.Language] < rank[b.Language]
		}
		return a.Document < b.Document
	})
	return d, nil
}

// trExample keeps up to three examples, words before identifiers: a
// sentence tells a reader which text it is, an icon name or a path does not.
func trExample(ex []string, s string) []string {
	if !hasLetter(s) || containsStr(ex, s) {
		return ex
	}
	words := func(t string) bool { return strings.Contains(strings.TrimSpace(t), " ") }
	if len(ex) < 3 {
		return append(ex, s)
	}
	if words(s) {
		for i, e := range ex {
			if !words(e) {
				ex[i] = s
				return ex
			}
		}
	}
	return ex
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// placeholderSet is a text's distinct placeholders, sorted, as one string.
func placeholderSet(s string) string {
	found := placeholderRe.FindAllString(s, -1)
	sort.Strings(found)
	var out []string
	for i, p := range found {
		if i == 0 || found[i-1] != p {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

func firstValue(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if m[k] != "" {
			return m[k]
		}
	}
	return ""
}

// TranslationsMethod and TranslationsLimits are the page's method and limits.
var (
	TranslationsMethod = []string{
		"Every translatable text in the model, from the catalog's `strings` table (`refresh catalog full`): one per place — a document, an element in it and the property — with a value per language that has one. A text is missing in a configured language when that language has no value for it.",
		"The languages are the project settings' (`describe settings`). The headline counts the app's modules and the project's own documents (navigation, system texts); Marketplace modules and excluded ones are counted apart, since their translations come with the module.",
		"Page templates and building blocks are not counted: they are copied into a page when it is made and never shown themselves.",
		"A placeholder mismatch is a translation whose `{n}` placeholders are not the default text's.",
	}
	TranslationsLimits = []string{
		"Whether a translation is right: a text translated into the wrong language, or copied across unchanged, counts as translated (copies are counted as same as the default).",
		"Text the model does not hold: a microflow's string expressions, data in the database, and texts inside JavaScript or custom widgets.",
		"Measured on 11.16.1: `mx check` reports no error for a missing translation, completeness checking on or off.",
	}
)

// RenderTranslations is the page.
func RenderTranslations(env *Envelope, ann *Annotations) (Doc, error) {
	var d TranslationsData
	if err := env.Decode(&d); err != nil {
		return Doc{}, err
	}
	doc := Doc{Title: "Translations", Subtitle: "How far each language is translated"}
	var others []TrLanguage
	for _, l := range d.Languages {
		if !l.Default {
			others = append(others, l)
		}
	}
	behind := 0
	worst := -1.0
	for _, l := range others {
		if l.Missing > 0 {
			if n, ok := ann.Peek("language:" + l.Code); !ok || !trAccepted(n) {
				behind++
			}
		}
		if p := pctOf(l.Translated, l.Texts); worst < 0 || p < worst {
			worst = p
		}
	}
	switch {
	case len(others) == 0:
		doc.Lede = "The app configures only its default language" + trDefaultName(d) + ": there is nothing to translate."
	case behind == 0:
		doc.Lede = fmt.Sprintf("Every configured language is complete in the app's modules (%s besides the default).", count(len(others), "language", "languages"))
	default:
		doc.Lede = fmt.Sprintf("%s of %d not fully translated in the app's modules; the least is %.0f%% done.", count(behind, "language", "languages"), len(others), worst)
	}
	totalMissing, totalPh := 0, len(d.Placeholders)
	for _, l := range others {
		totalMissing += l.Missing
	}
	doc.Stats = []Stat{
		{Label: "languages", Value: fmt.Sprint(len(d.Languages)), Note: "configured, the default included"},
		{Label: "missing translations", Value: fmt.Sprint(totalMissing), Note: "in the app's modules, all languages together", Status: statusIf(false, behind > 0)},
		{Label: "placeholder mismatches", Value: fmt.Sprint(totalPh), Status: statusIf(false, totalPh > 0)},
		{Label: "languages not configured", Value: fmt.Sprint(len(d.Stray)), Note: "texts in the model nobody sees", Status: statusIf(false, len(d.Stray) > 0)},
	}

	// Languages.
	lt := Table{Columns: []string{"Language", "Texts", "Translated", "Missing", "of which no words", "Same as default", "Marketplace and excluded, missing", "Status"}}
	for _, l := range d.Languages {
		code := "`" + l.Code + "`"
		switch {
		case l.Default:
			code += " (default)"
		case l.CheckCompleteness:
			code += " (completeness checked)"
		}
		status, cls := "complete", "ok"
		if l.Missing > 0 {
			status, cls = "open", "warn"
			if n, ok := ann.Get("language:" + l.Code); ok {
				status = joinNote(nonEmpty(n.Status, "open"), n.Note, "")
				if trAccepted(n) {
					cls = "info"
				}
			}
		}
		pct := fmt.Sprintf("%d (%.0f%%)", l.Translated, pctOf(l.Translated, l.Texts))
		outside := ""
		if l.OutsideTexts > 0 {
			outside = fmt.Sprintf("%d of %d", l.OutsideMissing, l.OutsideTexts)
		}
		lt.Rows = append(lt.Rows, []string{code, fmt.Sprint(l.Texts), pct, fmt.Sprint(l.Missing), fmt.Sprint(l.NoWords), fmt.Sprint(l.SameAsDefault), outside, status})
		lt.Classes = append(lt.Classes, []string{"", "num", "num", "num", "num", "num", "num", cls})
		lt.Bars = append(lt.Bars, []*Bar{nil, nil, {Pct: pctOf(l.Translated, l.Texts), Status: trBarStatus(l)}, nil, nil, nil, nil, nil})
	}
	langBlocks := []Block{lt}
	if len(others) == 0 {
		langBlocks = append(langBlocks, Para{Text: doc.Lede})
	}
	if d.Templates > 0 {
		langBlocks = append(langBlocks, Para{Text: fmt.Sprintf("Not counted: %s in page templates and building blocks, which are copied into a page when it is made.", count(d.Templates, "text", "texts"))})
	}
	doc.Sections = append(doc.Sections, Section{ID: "languages", Title: "Languages",
		Intro:  "Per configured language, the app's texts and how many have a translation. A text with no words (`{1}`, a separator) is missing all the same; a copy is its translation. Accept a language that ships incomplete with `--annotations` (`language:<code>`, status `accepted`).",
		Blocks: langBlocks})

	// Module × language.
	if len(others) > 0 && len(d.Modules) > 0 {
		cols := []string{"Module", "Texts"}
		for _, l := range others {
			cols = append(cols, l.Code+" missing")
		}
		mt := Table{Columns: cols}
		for _, m := range d.Modules {
			name := "`" + nonEmpty(m.Module, "(project)") + "`"
			group := "The app's modules"
			if !m.App {
				group = "Marketplace and excluded"
			}
			row := []string{name, fmt.Sprint(m.Texts)}
			cls := []string{"", "num"}
			for _, l := range others {
				n := m.Missing[l.Code]
				row = append(row, fmt.Sprint(n))
				c := "num"
				switch {
				case !m.App: // theirs to translate: no verdict
				case n > 0:
					c += " warn"
				default:
					c += " ok"
				}
				cls = append(cls, c)
			}
			mt.Rows = append(mt.Rows, row)
			mt.Classes = append(mt.Classes, cls)
			mt.Groups = append(mt.Groups, group)
		}
		doc.Sections = append(doc.Sections, Section{ID: "modules", Title: "By module",
			Intro: "`(project)` is the project's own documents: navigation, system texts.", Blocks: []Block{mt}})
	}

	// Missing.
	if len(others) > 0 {
		var mb []Block
		if len(d.Missing) == 0 {
			mb = append(mb, Para{Text: "Nothing is missing in the app's modules."})
		} else {
			t := Table{Columns: []string{"Document", "Type", "Missing", "For example"}}
			for _, m := range d.Missing {
				var ex []string
				for _, e := range m.Examples {
					ex = append(ex, "“"+trShort(e)+"”")
				}
				t.Rows = append(t.Rows, []string{"`" + m.Document + "`", strings.ToLower(strings.ReplaceAll(m.ObjectType, "_", " ")), fmt.Sprint(m.Count), strings.Join(ex, ", ")})
				t.Classes = append(t.Classes, []string{"", "", "num", ""})
				t.Groups = append(t.Groups, "`"+m.Language+"`")
			}
			mb = append(mb, t)
			if d.MissingCapped > 0 {
				mb = append(mb, Para{Text: fmt.Sprintf("%s more not listed (at most %d per language).", count(d.MissingCapped, "document", "documents"), trMissingCap)})
			}
		}
		code := "<lang>"
		if len(others) > 0 {
			code = others[0].Code
		}
		mb = append(mb, Para{Text: "To fill them: `mxcli -p app.mpr -c \"describe translations without marketplace for " + code + "\" > " + code + ".mdl` writes every text with its current translation, an empty one where it is missing; fill those in and run the file with `mxcli exec`."})
		doc.Sections = append(doc.Sections, Section{ID: "missing", Title: "Missing translations",
			Intro: "The app's documents with untranslated texts, per language, most first.", Blocks: mb})
	}

	// Placeholders.
	if len(d.Placeholders) > 0 {
		t := Table{Columns: []string{"Document", "Default text", "Translation"}}
		for _, p := range d.Placeholders {
			t.Rows = append(t.Rows, []string{"`" + p.Document + "`", trShort(p.Default), trShort(p.Translated)})
			t.Groups = append(t.Groups, "`"+p.Language+"`")
		}
		doc.Sections = append(doc.Sections, Section{ID: "placeholders", Title: "Placeholders",
			Intro:  "Translations whose `{n}` placeholders are not the default text's: a value is lost, or shows as `{n}`. Accept them per language with `placeholders:<code>`.",
			Blocks: []Block{t}})
	}

	// Stray languages.
	if len(d.Stray) > 0 {
		t := Table{Columns: []string{"Language", "Texts", "Modules"}}
		for _, s := range d.Stray {
			t.Rows = append(t.Rows, []string{"`" + s.Language + "`", fmt.Sprint(s.Texts), strings.Join(s.Modules, ", ")})
			t.Classes = append(t.Classes, []string{"", "num", ""})
		}
		doc.Sections = append(doc.Sections, Section{ID: "stray", Title: "Languages not configured",
			Intro:  "Translations in the model for languages the project settings do not have: nobody sees them and nothing checks them. Usually they came with a Marketplace module; add the language in the project settings, or leave them.",
			Blocks: []Block{t}})
	}
	return Frame(env, ann, doc), nil
}

func trAccepted(n Note) bool {
	switch strings.ToLower(n.Status) {
	case "accepted", "intended", "fixed":
		return true
	}
	return false
}

func trBarStatus(l TrLanguage) string {
	switch {
	case l.Missing == 0:
		return "good"
	case pctOf(l.Translated, l.Texts) >= 90:
		return "warn"
	}
	return "bad"
}

func trDefaultName(d TranslationsData) string {
	if d.Default == "" {
		return ""
	}
	return " (`" + d.Default + "`)"
}

func pctOf(n, of int) float64 {
	if of == 0 {
		return 100
	}
	return 100 * float64(n) / float64(of)
}

// trShort keeps a text to one short line.
func trShort(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}

// readinessTranslations: a risk per language with untranslated texts in the
// app's modules, and per language with placeholder mismatches. Accepted ones
// move to Accepted.
func readinessTranslations(d *TranslationsData, ann *Annotations, risk func(src, key, text string), accept func(src, key, text, note string)) {
	ph := map[string]int{}
	for _, p := range d.Placeholders {
		ph[p.Language]++
	}
	item := func(key, text string) {
		if n, ok := ann.Peek(key); ok && trAccepted(n) {
			if !strings.EqualFold(n.Status, "fixed") {
				accept("translations", key, text, joinNote(n.Status, n.Note, ""))
			}
			return
		}
		risk("translations", key, text)
	}
	for _, l := range d.Languages {
		if l.Missing > 0 {
			item("language:"+l.Code, fmt.Sprintf("`%s`: %d of %d texts in the app's modules not translated", l.Code, l.Missing, l.Texts))
		}
		if n := ph[l.Code]; n > 0 {
			item("placeholders:"+l.Code, fmt.Sprintf("`%s`: %s whose placeholders differ from the default text's", l.Code, count(n, "translation", "translations")))
		}
	}
}
