// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The cases are the contrast spike's planted page (2026-12-04), whose ratios
// axe-core 4.10 measured independently to the same two decimals. They run in
// plain node through contrastWalk({mathOnly: true}): no browser needed.
const contrastMathHarness = `
const walk = eval(require('fs').readFileSync(process.argv[2], 'utf8'));
const m = walk({ mathOnly: true });
const c = (s) => m.parse(s);
const L = (bg, extra) => Object.assign({ bg: c(bg), op: 1, image: 'none', filter: 'none', blend: 'normal' }, extra || {});
const page = [L('rgb(255, 255, 255)'), L('rgb(244, 246, 248)')]; // html, body
const cases = {
  control:   m.decide([...page, L('rgba(0, 0, 0, 0)')], c('rgb(20, 24, 31)'), 14, 400),
  lightGrey: m.decide([...page, L('rgba(0, 0, 0, 0)')], c('rgb(200, 200, 200)'), 14, 400),
  largeGrey: m.decide([...page, L('rgba(0, 0, 0, 0)')], c('rgb(148, 148, 148)'), 24, 700),
  darkGround:m.decide([...page, L('rgb(34, 34, 34)')], c('rgb(20, 24, 31)'), 14, 400),
  alphaGround:m.decide([...page, L('rgba(0, 0, 0, 0.5)')], c('rgb(255, 255, 255)'), 14, 400),
  groupOpacity:m.decide([...page, L('rgba(0, 0, 0, 0)', { op: 0.35 })], c('rgb(20, 24, 31)'), 14, 400),
  // a faint grid on the page root, under an opaque card: hidden, so decided
  gridUnderCard: m.decide([L('rgb(255, 255, 255)', { image: 'linear-gradient(rgba(255, 196, 133, 0.03) 1px, rgba(0, 0, 0, 0) 1px)' }), L('rgb(14, 14, 14)')], c('rgb(110, 110, 110)'), 13, 400),
  // the same grid with no card: decided from the stops, barely moves the ratio
  gridExposed: m.decide([L('rgb(14, 14, 14)', { image: 'linear-gradient(rgba(255, 196, 133, 0.03) 1px, rgba(0, 0, 0, 0) 1px)' }), L('rgba(0, 0, 0, 0)')], c('rgb(110, 110, 110)'), 13, 400),
  // grey text over a white-to-black gradient: its middle matches the text
  fullGradient: m.decide([...page, L('rgba(0, 0, 0, 0)', { image: 'linear-gradient(90deg, rgb(255, 255, 255), rgb(0, 0, 0))' })], c('rgb(119, 119, 119)'), 14, 400),
  // a photo behind the page, under an opaque card: hidden, so decided
  imageUnderCard: m.decide([L('rgb(255, 255, 255)', { image: 'url("hero.png")' }), L('rgb(255, 255, 255)'), L('rgba(0, 0, 0, 0)')], c('rgb(20, 24, 31)'), 14, 400),
  image:     m.decide([...page, L('rgba(0, 0, 0, 0)', { image: 'url("hero.png")' })], c('rgb(255, 255, 255)'), 14, 400),
  // an opaque card inside a translucent group: the backdrop still shows
  cardInFadedGroup: m.decide([L('rgb(0, 0, 0)'), L('rgba(0, 0, 0, 0)', { op: 0.5 }), L('rgb(255, 255, 255)')], c('rgb(0, 0, 0)'), 14, 400),
  oklch:     m.decide([...page], c('oklch(0.5 0.1 200)'), 14, 400),
  // Atlas 3's primary button: white on color-mix(), which Chromium computes
  // as color(srgb …) with channels 0..1 — #264ae5 darkened 10%.
  colorMix:  m.decide([...page, L('color(srgb 0.134 0.263 0.808)')], c('rgb(255, 255, 255)'), 14, 400),
};
console.log(JSON.stringify(cases));
`

type contrastCase struct {
	Verdict string   `json:"verdict"`
	Ratio   float64  `json:"ratio"`
	Need    float64  `json:"need"`
	Large   bool     `json:"large"`
	Ground  string   `json:"ground"`
	Why     []string `json:"why"`
}

func runContrastMath(t *testing.T) map[string]contrastCase {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	dir := t.TempDir()
	walk := filepath.Join(dir, "contrast.js")
	harness := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(walk, []byte(contrastWalkJS), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(harness, []byte(contrastMathHarness), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, harness, walk).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	got := map[string]contrastCase{}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("parsing %q: %v", out, err)
	}
	return got
}

func TestContrastWalk_RatiosMatchAxe(t *testing.T) {
	got := runContrastMath(t)
	want := map[string]struct {
		verdict string
		ratio   float64
	}{
		"control":      {"pass", 16.42},
		"lightGrey":    {"fail", 1.54},
		"largeGrey":    {"fail", 2.80}, // large text: needs 3, not 4.5
		"darkGround":   {"fail", 1.12},
		"alphaGround":  {"fail", 4.24},
		"groupOpacity": {"fail", 2.19},
	}
	for name, w := range want {
		g := got[name]
		if g.Verdict != w.verdict || g.Ratio != w.ratio {
			t.Errorf("%s: got %s %.2f, want %s %.2f", name, g.Verdict, g.Ratio, w.verdict, w.ratio)
		}
	}
	if !got["largeGrey"].Large || got["largeGrey"].Need != 3 {
		t.Errorf("24px bold is large text needing 3:1: %+v", got["largeGrey"])
	}
	if got["control"].Need != 4.5 {
		t.Errorf("body text needs 4.5:1: %+v", got["control"])
	}
}

func TestContrastWalk_BackgroundsBelowAnOpaqueLayerDoNotCount(t *testing.T) {
	got := runContrastMath(t)
	// The spike's first version gave up on any background-image in the chain
	// and decided 0% of an app whose root carries a faint grid.
	if g := got["gridUnderCard"]; g.Verdict != "fail" || g.Ground != "#0e0e0e" {
		t.Errorf("a gradient under an opaque card is hidden: %+v", g)
	}
	if g := got["gridExposed"]; g.Verdict == "unchecked" {
		t.Errorf("a gradient's stops are colours and are decided: %+v", g)
	}
	// White to black passes grey #777 in the middle: the worst stop combination
	// must be found, not the ends.
	if g := got["fullGradient"]; g.Verdict != "fail" || g.Ratio > 1.5 {
		t.Errorf("grey over a white-to-black gradient fails at the midpoint: %+v", g)
	}
	if g := got["imageUnderCard"]; g.Verdict != "pass" {
		t.Errorf("an image under an opaque card is hidden, so the text is decided: %+v", g)
	}
	if g := got["image"]; g.Verdict != "unchecked" {
		t.Errorf("text over a url() image is not checked, never passed: %+v", g)
	}
	// Black on a white card inside a 50% group over black: the group fades the
	// card towards the black backdrop, so the ground is mid grey, not white.
	if g := got["cardInFadedGroup"]; g.Ground == "#ffffff" || g.Ratio > 6 {
		t.Errorf("an opaque card inside a translucent group shows the backdrop: %+v", g)
	}
	if g := got["colorMix"]; g.Verdict != "pass" || g.Ground != "#2243ce" {
		t.Errorf("a color(srgb …) ground is read in 0..1 channels: %+v", g)
	}
	if g := got["oklch"]; g.Verdict != "unchecked" {
		t.Errorf("a colour the walk cannot parse is not checked: %+v", g)
	}
}
