// SPDX-License-Identifier: Apache-2.0

package theme

import (
	"io/fs"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// ako/mxcli#2896: every shipped theme wired form placeholders to
// --mxt-ink-faint (2.6:1 on white in signal) and the input border to
// --mxt-line (1.3:1), so `report ui` flagged every page of every themed app.
// The test follows the Atlas wiring to the token each one actually resolves to,
// in both palettes of every embedded theme, and applies WCAG's ratios: 4.5:1
// for placeholder text (1.4.3) and 3:1 for a field's boundary (1.4.11), against
// every background a field sits on.
func TestShippedThemesMeetFieldContrast(t *testing.T) {
	themes, err := List("")
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) == 0 {
		t.Fatal("no themes embedded")
	}
	// The backgrounds a field is drawn over: its own fill and the containers
	// around it.
	backgrounds := []string{"--mxt-surface", "--mxt-ground", "--mxt-surface-alt"}
	checks := []struct {
		wiring string // the Atlas or widget variable the theme maps
		file   string
		min    float64
	}{
		{"--form-input-placeholder-color", "_mxcli-atlas-map.scss", 4.5},
		{"--wdf-input-placeholder-color", "_mxcli-widgets.scss", 4.5},
		{"--form-input-border-color", "_mxcli-atlas-map.scss", 3},
	}
	for _, th := range themes {
		web := path.Join(assetsRoot, th.Name, "files", "theme", "web")
		readWeb := func(name string) string {
			b, err := fs.ReadFile(assetsFS, path.Join(web, name))
			if err != nil {
				t.Fatalf("%s: %v", th.Name, err)
			}
			return string(b)
		}
		primary := hexTokens(readWeb("custom-variables.scss"))
		partial := readWeb("_mxcli-" + th.Name + ".scss")
		m := regexp.MustCompile(`(?s)@mixin\s+mxcli-` + regexp.QuoteMeta(th.Name) + `-(dark|light)\s*\{(.*?)\n\}`).FindStringSubmatch(partial)
		if m == nil {
			t.Fatalf("%s: no alt-palette mixin", th.Name)
		}
		alt := hexTokens(m[2])
		for k, v := range primary {
			if _, ok := alt[k]; !ok {
				alt[k] = v // the mixin restates only what differs
			}
		}
		palettes := map[string]map[string]string{"default": primary, m[1]: alt}

		for _, c := range checks {
			token := wiredToken(t, readWeb(c.file), c.wiring)
			for pname, pal := range palettes {
				fg, ok := pal[token]
				if !ok {
					t.Errorf("%s %s: %s maps to %s, which the palette does not declare", th.Name, pname, c.wiring, token)
					continue
				}
				for _, bg := range backgrounds {
					r := contrastRatio(fg, pal[bg])
					if r < c.min {
						t.Errorf("%s %s: %s -> %s %s on %s %s is %.2f:1, want >= %.1f:1",
							th.Name, pname, c.wiring, token, fg, bg, pal[bg], r, c.min)
					}
				}
			}
		}
	}
}

var hexTokenRe = regexp.MustCompile(`(--mxt-[a-z0-9-]+)\s*:\s*(#[0-9a-fA-F]{6})\b`)

func hexTokens(s string) map[string]string {
	out := map[string]string{}
	for _, m := range hexTokenRe.FindAllStringSubmatch(s, -1) {
		out[m[1]] = strings.ToLower(m[2])
	}
	return out
}

// wiredToken returns the --mxt-* token a variable is set to with var().
func wiredToken(t *testing.T, scss, variable string) string {
	t.Helper()
	m := regexp.MustCompile(regexp.QuoteMeta(variable) + `\s*:\s*var\((--mxt-[a-z0-9-]+)\)`).FindStringSubmatch(scss)
	if m == nil {
		t.Fatalf("%s is not wired to an --mxt-* token", variable)
	}
	return m[1]
}

func contrastRatio(a, b string) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relativeLuminance(hex string) float64 {
	ch := func(i int) float64 {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(0) + 0.7152*ch(1) + 0.0722*ch(2)
}
