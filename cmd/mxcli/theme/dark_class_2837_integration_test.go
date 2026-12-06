//go:build integration

// SPDX-License-Identifier: Apache-2.0

package theme

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// ako/mxcli#2837: Mendix's theme/web/_theme-dark.scss declares the Atlas
// variables on `:root.theme-dark` — specificity (0,2,0). A single installed
// theme declares its Atlas map on a bare `:root` (0,1,0), so the moment a
// switcher (or `report ui`'s dark pass) set `theme-dark` on <html>, Mendix's
// stock blue won whatever the variant, and buttons repainted #5065c2.
//
// The symptom lives in the compiled stylesheet, so this compiles the real
// main.scss with the Sass mxbuild ships and resolves the cascade for <html>.

// mendixDarkStub is the part of Mendix's _theme-dark.scss that matters: it
// sets an Atlas variable at :root.theme-dark.
const mendixDarkStub = ":root.theme-dark {\n  --brand-primary: color-mix(in srgb, #264ae5, rgb(30, 30, 30) 25%);\n}\n"

func TestDarkClass_ThemeOutranksMendixThemeDark(t *testing.T) {
	sass := findSass(t)
	themes, err := List("")
	if err != nil {
		t.Fatal(err)
	}
	for _, th := range themes {
		for _, v := range []Variant{VariantAuto, VariantLight, VariantDark} {
			t.Run(th.Name+"/"+string(v), func(t *testing.T) {
				dir := newProject(t)
				write(t, filepath.Join(dir, "theme", "web", "_theme-dark.scss"), mendixDarkStub)
				write(t, filepath.Join(dir, "theme", "web", "_theme-neutral.scss"), "")
				if _, err := Apply(dir, th.Name, Options{Variant: v}); err != nil {
					t.Fatal(err)
				}
				css := parseCSS(compileSass(t, sass, dir))

				for _, scheme := range []string{"light", "dark"} {
					got := css.resolve("--brand-primary", []string{"theme-dark"}, scheme)
					if got != "var(--mxt-brand)" {
						t.Errorf("class theme-dark, OS %s: --brand-primary is %q, want the theme's var(--mxt-brand)", scheme, got)
					}
				}
				// The class selects the theme's own dark palette: under auto it
				// matches what an OS in dark mode gets with no class at all.
				if v == VariantAuto {
					want := css.resolve("--mxt-brand", nil, "dark")
					for _, scheme := range []string{"light", "dark"} {
						if got := css.resolve("--mxt-brand", []string{"theme-dark"}, scheme); got != want {
							t.Errorf("class theme-dark, OS %s: --mxt-brand is %q, want the dark palette's %q", scheme, got, want)
						}
					}
				}
			})
		}
	}
}

// A set of themes scopes each palette on a class, which already outweighs
// Mendix's block; kept as the control that the resolver reads both cases.
func TestDarkClass_SetOutranksMendixThemeDark(t *testing.T) {
	sass := findSass(t)
	themes, err := List("")
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) < 2 {
		t.Skip("needs two themes")
	}
	names := []string{themes[0].Name, themes[1].Name}
	dir := newProject(t)
	write(t, filepath.Join(dir, "theme", "web", "_theme-dark.scss"), mendixDarkStub)
	write(t, filepath.Join(dir, "theme", "web", "_theme-neutral.scss"), "")
	if _, err := ApplySet(dir, names, Options{Variant: VariantAuto}); err != nil {
		t.Fatal(err)
	}
	css := parseCSS(compileSass(t, sass, dir))
	for _, classes := range [][]string{{"theme-dark"}, {"theme-dark", skinClass(names[1])}} {
		if got := css.resolve("--brand-primary", classes, "light"); got != "var(--mxt-brand)" {
			t.Errorf("classes %v: --brand-primary is %q, want var(--mxt-brand)", classes, got)
		}
	}
}

// findSass returns the Sass compiler bundled with an installed mxbuild.
func findSass(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("MXCLI_SASS"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	matches, _ := filepath.Glob(filepath.Join(home, ".mxcli", "mxbuild", "*", "modeler", "tools", "sass", runtime.GOOS+"-"+arch, "sass"))
	if len(matches) == 0 {
		t.Skip("no mxbuild with a bundled sass; run `mxcli setup mxbuild` or set MXCLI_SASS")
	}
	sort.Strings(matches)
	return matches[len(matches)-1]
}

func compileSass(t *testing.T, sass, dir string) string {
	t.Helper()
	web := filepath.Join(dir, "theme", "web")
	cmd := exec.Command(sass, "--no-source-map", "--load-path="+web, filepath.Join(web, "main.scss"))
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("sass: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("sass: %v", err)
	}
	return string(out)
}

// cssDecl is one custom-property declaration with the context that decides
// whether, and how strongly, it applies to <html>.
type cssDecl struct {
	selector string // one selector of the rule's list
	media    string // the enclosing @media prelude, "" at top level
	name     string
	value    string
	order    int
}

type cssSheet []cssDecl

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// parseCSS reads the compiled stylesheet: top-level rules and rules one @media
// deep, which is all Sass emits for these themes.
func parseCSS(src string) cssSheet {
	src = cssComment.ReplaceAllString(src, "")
	var out cssSheet
	var walk func(s, media string)
	walk = func(s, media string) {
		for {
			open := strings.IndexByte(s, '{')
			if open < 0 {
				return
			}
			prelude := strings.TrimSpace(s[:open])
			if i := strings.LastIndexByte(prelude, ';'); i >= 0 { // @import/@charset lines
				prelude = strings.TrimSpace(prelude[i+1:])
			}
			depth, end := 0, -1
			for i := open; i < len(s); i++ {
				switch s[i] {
				case '{':
					depth++
				case '}':
					depth--
				}
				if depth == 0 {
					end = i
					break
				}
			}
			if end < 0 {
				return
			}
			body := s[open+1 : end]
			s = s[end+1:]
			switch {
			case strings.HasPrefix(prelude, "@media"):
				walk(body, strings.TrimSpace(strings.TrimPrefix(prelude, "@media")))
			case strings.HasPrefix(prelude, "@"):
				// @font-face and the like declare nothing on <html>.
			default:
				for _, d := range strings.Split(body, ";") {
					name, value, ok := strings.Cut(d, ":")
					name = strings.TrimSpace(name)
					if !ok || !strings.HasPrefix(name, "--") {
						continue
					}
					for _, sel := range strings.Split(prelude, ",") {
						out = append(out, cssDecl{selector: strings.TrimSpace(sel), media: media,
							name: name, value: strings.TrimSpace(value), order: len(out)})
					}
				}
			}
		}
	}
	walk(src, "")
	return out
}

var rootPart = regexp.MustCompile(`:not\(\.([\w-]+)\)|\.([\w-]+)|(:root)`)

// matchRoot reports whether a selector matches <html> carrying classes, and
// its specificity (every part here is class-weight). Only `:root`, `.x` and
// `:not(.x)` compounds are understood; anything else does not match.
func matchRoot(sel string, classes []string) (bool, int) {
	if !strings.HasPrefix(sel, ":root") {
		return false, 0
	}
	has := map[string]bool{}
	for _, c := range classes {
		has[c] = true
	}
	rest, spec := sel, 0
	for rest != "" {
		m := rootPart.FindStringSubmatchIndex(rest)
		if m == nil || m[0] != 0 {
			return false, 0
		}
		g := rootPart.FindStringSubmatch(rest)
		switch {
		case g[1] != "":
			if has[g[1]] {
				return false, 0
			}
		case g[2] != "":
			if !has[g[2]] {
				return false, 0
			}
		}
		spec++
		rest = rest[m[1]:]
	}
	return true, spec
}

func mediaMatches(media, osScheme string) bool {
	if media == "" {
		return true
	}
	m := regexp.MustCompile(`prefers-color-scheme:\s*(\w+)`).FindStringSubmatch(media)
	return m != nil && m[1] == osScheme
}

// resolve returns the cascaded value of a custom property on <html>.
func (s cssSheet) resolve(name string, classes []string, osScheme string) string {
	best, bestSpec, bestOrder := "", -1, -1
	for _, d := range s {
		if d.name != name || !mediaMatches(d.media, osScheme) {
			continue
		}
		ok, spec := matchRoot(d.selector, classes)
		if !ok {
			continue
		}
		if spec > bestSpec || (spec == bestSpec && d.order > bestOrder) {
			best, bestSpec, bestOrder = d.value, spec, d.order
		}
	}
	return best
}
