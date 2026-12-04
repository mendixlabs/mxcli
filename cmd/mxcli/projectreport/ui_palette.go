// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The palette part of `report ui`: every colour a page paints is compared with
// the theme's colour tokens (the colour-valued custom properties on :root), and
// each colour off the palette is traced to the declaration that set it — an
// inline style, a rule of the project theme, a rule of a theme module, or a
// pluggable widget's own CSS — with the fix that belongs to that source.

// UIPalette is the palette walk of one page in one mode.
type UIPalette struct {
	Tokens   int               `json:"tokens"` // colour tokens; 0 = the theme declares no palette
	Distinct int               `json:"distinct"`
	Painted  int               `json:"painted"`
	Exact    int               `json:"exact"`
	Tint     int               `json:"tint"`
	OffCount int               `json:"offCount"`
	Off      []UIPaletteColour `json:"off,omitempty"`
	Palette  []UIPaletteToken  `json:"palette,omitempty"`
}

// UIPaletteToken is one colour of the theme's palette and the tokens naming it.
type UIPaletteToken struct {
	Colour string   `json:"colour"`
	Names  []string `json:"names"`
}

// UIPaletteColour is one colour off the palette on one page.
type UIPaletteColour struct {
	Colour   string             `json:"colour"` // #rrggbb, "@50%" when translucent
	Uses     int                `json:"uses"`
	Props    []string           `json:"props"`
	Examples []UIPaletteExample `json:"examples,omitempty"`
}

// UIPaletteExample is one element painted with it, and what set it.
type UIPaletteExample struct {
	Prop   string          `json:"prop"`
	Widget string          `json:"widget"`
	Tag    string          `json:"tag"`
	Source UIPaletteSource `json:"source"`
}

// UIPaletteSource is the declaration the browser applied. Files are the
// project's SCSS files that write the colour as a literal, found at collect
// time; empty for an inline style or a widget's own CSS.
type UIPaletteSource struct {
	Kind      string   `json:"kind"` // inline, rule, default, unknown
	Widget    string   `json:"widget,omitempty"`
	Selector  string   `json:"selector,omitempty"`
	Sheet     string   `json:"sheet,omitempty"`
	Value     string   `json:"value,omitempty"`
	Inherited bool     `json:"inherited,omitempty"`
	Files     []string `json:"files,omitempty"`
}

// SCSSIndex finds the theme's SCSS files that write a colour as a literal:
// theme/web for the project's own theme, themesource/<module>/web for the
// modules'. Only .scss files are read: they are what the theme compiles.
type SCSSIndex struct {
	files map[string]string // project-relative slash path -> lower-cased content
}

// NewSCSSIndex reads the project's theme SCSS once.
func NewSCSSIndex(projectDir string) *SCSSIndex {
	ix := &SCSSIndex{files: map[string]string{}}
	for _, root := range []string{"theme", "themesource"} {
		base := filepath.Join(projectDir, root)
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".scss") {
				return nil
			}
			rel, _ := filepath.Rel(projectDir, p)
			rel = filepath.ToSlash(rel)
			if !strings.HasPrefix(rel, "theme/web/") && !(strings.HasPrefix(rel, "themesource/") && strings.Contains(rel, "/web/")) {
				return nil
			}
			if b, err := os.ReadFile(p); err == nil {
				ix.files[rel] = strings.ToLower(string(b))
			}
			return nil
		})
	}
	return ix
}

// Find returns the files that write colour (#rrggbb, or #rrggbb@NN% for a
// translucent one) as #rrggbb, #rgb, rgb() or rgba(), sorted.
func (ix *SCSSIndex) Find(colour string) []string {
	if ix == nil {
		return nil
	}
	h, alpha := colour, ""
	if i := strings.Index(colour, "@"); i >= 0 {
		h, alpha = colour[:i], strings.TrimSuffix(colour[i+1:], "%")
	}
	r, g, b, ok := parseHex(h)
	if !ok {
		return nil
	}
	var pats []string
	rgb := fmt.Sprintf(`rgba?\(\s*%d\s*,\s*%d\s*,\s*%d\s*`, r, g, b)
	if alpha == "" {
		pats = append(pats, `#`+h[1:]+`\b`, rgb+`\)`)
		if h[1] == h[2] && h[3] == h[4] && h[5] == h[6] {
			pats = append(pats, `#`+string([]byte{h[1], h[3], h[5]})+`\b`)
		}
	} else {
		// rgba(0,0,0,.5) and rgba(0, 0, 0, 0.5): the alpha as written.
		a, _ := strconv.Atoi(alpha)
		frac := strings.TrimPrefix(strconv.FormatFloat(float64(a)/100, 'f', -1, 64), "0")
		pats = append(pats, rgb+`,\s*0?`+regexp.QuoteMeta(frac)+`\s*\)`)
	}
	re := regexp.MustCompile(strings.Join(pats, "|"))
	var out []string
	for p, body := range ix.files {
		if re.MatchString(body) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// scssModule is the theme module a file belongs to: themesource/<module>/...,
// "" for the project's own theme.
func scssModule(path string) string {
	if rest, ok := strings.CutPrefix(path, "themesource/"); ok {
		if i := strings.Index(rest, "/"); i > 0 {
			return rest[:i]
		}
	}
	return ""
}

func parseHex(h string) (int, int, int, bool) {
	if len(h) != 7 || h[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(h[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff), true
}

// nearestToken is the palette colour closest to colour (CIE76 ΔE in Lab), and
// the distance: under ~2.3 a person cannot tell them apart.
func nearestToken(colour string, pal []UIPaletteToken) (UIPaletteToken, float64) {
	h := colour
	if i := strings.Index(h, "@"); i >= 0 {
		h = h[:i]
	}
	l1, a1, b1, ok := hexLab(h)
	best, dist := UIPaletteToken{}, math.Inf(1)
	if !ok {
		return best, dist
	}
	for _, t := range pal {
		l2, a2, b2, ok := hexLab(t.Colour)
		if !ok {
			continue
		}
		if d := math.Sqrt((l1-l2)*(l1-l2) + (a1-a2)*(a1-a2) + (b1-b2)*(b1-b2)); d < dist {
			best, dist = t, d
		}
	}
	return best, dist
}

func hexLab(h string) (float64, float64, float64, bool) {
	r, g, b, ok := parseHex(h)
	if !ok {
		return 0, 0, 0, false
	}
	lin := func(v int) float64 {
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	R, G, B := lin(r), lin(g), lin(b)
	x := (0.4124*R + 0.3576*G + 0.1805*B) / 0.95047
	y := 0.2126*R + 0.7152*G + 0.0722*B
	z := (0.0193*R + 0.1192*G + 0.9505*B) / 1.08883
	f := func(t float64) float64 {
		if t > 0.008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz), true
}

// uiPaletteState is "" when the palette was not measured, "none" when it was
// and the theme declares no colour tokens, and "measured" otherwise.
func uiPaletteState(d UIData) string {
	measured, tokens, failed := false, 0, false
	for _, p := range d.Pages {
		for _, r := range []*UIModeResult{&p.UIModeResult, p.Dark} {
			if r != nil && r.Palette != nil {
				measured = true
				tokens += r.Palette.Tokens
			}
			if r != nil && r.PaletteError != "" {
				failed = true
			}
		}
	}
	switch {
	case !measured && !failed:
		return ""
	case tokens == 0 && !failed:
		// A walk that failed read no tokens; that is not a theme without any.
		return "none"
	}
	return "measured"
}

// uiOffColour is one colour off the palette across the whole app.
type uiOffColour struct {
	colour   string
	modes    map[string]bool
	props    map[string]bool
	pages    map[string]bool
	uses     int
	examples []UIPaletteExample
	palette  []UIPaletteToken
}

// uiOffColours gathers the off-palette colours of every page and mode, one
// entry per colour, the most widely used first.
func uiOffColours(d UIData, darkOn bool) []*uiOffColour {
	by := map[string]*uiOffColour{}
	for _, p := range d.Pages {
		for _, m := range uiModes(p, darkOn) {
			if m.r.Palette == nil {
				continue
			}
			for _, c := range m.r.Palette.Off {
				e := by[c.Colour]
				if e == nil {
					e = &uiOffColour{colour: c.Colour, modes: map[string]bool{}, props: map[string]bool{}, pages: map[string]bool{}}
					by[c.Colour] = e
				}
				e.modes[m.name] = true
				e.pages[uiPageLabel(p)] = true
				e.uses += c.Uses
				for _, pr := range c.Props {
					e.props[pr] = true
				}
				if e.palette == nil {
					e.palette = m.r.Palette.Palette
				}
				for _, ex := range c.Examples {
					if len(e.examples) < 3 && !uiSameSource(e.examples, ex) {
						e.examples = append(e.examples, ex)
					}
				}
			}
		}
	}
	out := make([]*uiOffColour, 0, len(by))
	for _, e := range by {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].pages) != len(out[j].pages) {
			return len(out[i].pages) > len(out[j].pages)
		}
		if out[i].uses != out[j].uses {
			return out[i].uses > out[j].uses
		}
		return out[i].colour < out[j].colour
	})
	return out
}

func uiSameSource(have []UIPaletteExample, ex UIPaletteExample) bool {
	for _, h := range have {
		if h.Source.Kind == ex.Source.Kind && h.Source.Selector == ex.Source.Selector && h.Source.Widget == ex.Source.Widget {
			return true
		}
	}
	return false
}

// uiSourceText says where a colour is set, and the fix that belongs there.
func uiSourceText(s UIPaletteSource) (where, fix string) {
	inh := ""
	if s.Inherited {
		inh = ", inherited by the text"
	}
	switch {
	case s.Kind == "inline":
		return "inline style on `" + nonEmpty(s.Widget, "?") + "`" + inh,
			"Replace the inline colour with a theme class or token; lint rule DESIGN002 lists every inline colour in the model."
	case s.Kind == "rule" && strings.Contains(s.Sheet, "widgets"):
		return "a pluggable widget's own CSS: `" + s.Selector + "` in `" + s.Sheet + "`" + inh,
			"Override `" + s.Selector + "` in the project theme (`theme/web/main.scss`), mapped to a token."
	case s.Kind == "rule":
		where = "rule `" + s.Selector + "`" + inh
		mod := ""
		for _, f := range s.Files {
			if m := scssModule(f); m != "" {
				mod = m
			}
		}
		switch {
		case mod != "":
			where += " from module `" + mod + "` (`" + strings.Join(s.Files, "`, `") + "`)"
			fix = "Override `" + s.Selector + "` in the project theme (`theme/web/main.scss`), mapped to a token: the module's own files are replaced when it is updated."
		case len(s.Files) > 0:
			where += " in `" + strings.Join(s.Files, "`, `") + "`"
			fix = "Use a token there instead of the literal."
		default:
			where += " in `" + nonEmpty(s.Sheet, "a stylesheet") + "`"
			fix = "Find the literal in the theme and use a token instead."
		}
		return where, fix
	case s.Kind == "default":
		return "the browser's default style" + inh, "Set the colour in the theme, from a token."
	}
	return "not found", "Find where the colour is set with the browser's developer tools."
}

// uiPaletteSection lists the colours off the theme palette, or says why there
// is no palette to check against.
func uiPaletteSection(d UIData, ann *Annotations, darkOn bool, state string) (Section, int, int) {
	s := Section{ID: "palette", Title: "Colours outside the theme palette",
		Intro: "The palette is the theme's colour tokens: the colour-valued custom properties on `:root`, read in each mode. Every colour a page paints — text, backgrounds, borders — is compared with them; a token at another opacity counts as the token. A colour that is not a token does not change with the theme, so it drifts from the brand and breaks in the other colour mode. Each is traced to the declaration the browser applied, with the fix that belongs there."}
	if state == "none" {
		s.Blocks = []Block{Callout{Kind: "warn", Text: "The theme declares no colour tokens (no colour-valued custom properties on `:root`), so there is no palette to check against. Nothing here means the colours are consistent."}}
		return s, 0, 0
	}
	t := Table{Columns: []string{"Colour", "Used as", "Where", "Set by", "Nearest token", "Fix", "Status"}}
	open, total := 0, 0
	for _, c := range uiOffColours(d, darkOn) {
		total++
		key := "palette:" + c.colour
		status, cls := uiStatus(ann, key)
		if !uiAccepted(ann, key) {
			open++
		}
		var modes, props []string
		for _, m := range []string{"light", "dark"} {
			if c.modes[m] {
				modes = append(modes, m)
			}
		}
		for p := range c.props {
			props = append(props, p)
		}
		sort.Strings(props)
		var wheres, fixes []string
		for _, ex := range c.examples {
			// A rule names no widget: two widgets it paints read the same.
			w, f := uiSourceText(ex.Source)
			if !contains(wheres, w) {
				wheres = append(wheres, w)
			}
			if !contains(fixes, f) {
				fixes = append(fixes, f)
			}
		}
		near := ""
		if tok, dist := nearestToken(c.colour, c.palette); len(tok.Names) > 0 {
			near = fmt.Sprintf("nearest token `%s` (`%s`, ΔE %.1f)", tok.Names[0], tok.Colour, dist)
		}
		where := count(len(c.pages), "page", "pages") + ", " + strings.Join(modes, ", ")
		t.Rows = append(t.Rows, []string{"`" + c.colour + "`", strings.Join(props, ", ") + fmt.Sprintf(" (%d×)", c.uses),
			where, strings.Join(wheres, "; "), near, strings.Join(fixes, " "), status})
		t.Classes = append(t.Classes, []string{"", "", "", "", "", "", cls})
	}
	var failed []string
	for _, p := range d.Pages {
		for _, m := range uiModes(p, darkOn) {
			if m.r.PaletteError != "" {
				failed = append(failed, uiGroupLabel(p)+" ("+m.name+"): "+m.r.PaletteError)
			}
		}
	}
	if total == 0 {
		s.Blocks = []Block{Para{Text: "Every colour the measured pages paint is one of the theme's tokens."}}
	} else {
		s.Blocks = []Block{t}
	}
	if len(failed) > 0 {
		s.Blocks = append(s.Blocks, Callout{Kind: "warn", Text: "The palette could not be read on: " + strings.Join(failed, "; ") + ". Those pages are not in the table."})
	}
	return s, open, total
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
