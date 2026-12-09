// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// wcagFixture plants each failure the WCAG walk decides next to the control
// that must pass: an icon button whose only text is aria-hidden beside one
// with a tooltip (the client's aria-label), one with only a title, one with a
// caption and a link named by its image's alt; an image the Image widget
// renders with alt="" role="img" beside a decorative alt="" and a named one;
// an input with no label beside a labelled, an aria-labelledby and a wrapped
// one; an image with role=presentation; a link in running text told apart by
// colour only beside an underlined one, a bold one and one standing alone;
// headings that start at h2 and skip h3; and a nameless button that is
// display:none, visibility:hidden, inside aria-hidden or in the demo-user
// switcher. The page has no lang.
const wcagFixture = `<!doctype html><html><head><style>
body { font: 16px Arial, sans-serif; color: #222222; }
a { color: #333333; text-decoration: none; }
</style></head><body><div class="mx-page">
<h2>Order</h2>
<h4 class="mx-name-hdrSkip">Details</h4>
<button class="mx-name-btnIcon"><span class="glyphicon glyphicon-pencil" aria-hidden="true">✎</span></button>
<button class="mx-name-btnIcon"><span class="glyphicon glyphicon-pencil" aria-hidden="true">✎</span></button>
<button class="mx-name-btnTip" aria-label="Edit order"><span class="glyphicon" aria-hidden="true"></span></button>
<button class="mx-name-btnSave">Save</button>
<button class="mx-name-btnTitle" title="Delete"><span aria-hidden="true"></span></button>
<a class="mx-name-lnkLogo" href="#h"><img alt="Home" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7" width="20" height="20"></a>
<div class="mx-name-imgNoName"><img alt="" role="img" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7" width="20" height="20"></div>
<div class="mx-name-imgDeco"><img alt="" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7" width="20" height="20"></div>
<div class="mx-name-imgLogo"><img alt="Shop logo" role="img" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7" width="20" height="20"></div>
<div class="mx-name-txtNoLabel"><input type="text"></div>
<div class="mx-name-txtLabelled"><label for="amt">Amount</label><input id="amt" type="text"></div>
<div class="mx-name-txtLabelledBy"><span id="lblQty">Quantity</span><input aria-labelledby="lblQty" type="text"></div>
<div class="mx-name-imgPres"><img role="presentation" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7" width="20" height="20"></div>
<div class="mx-name-txtWrapped"><label>Note <input type="text"></label></div>
<p>Read the <a class="mx-name-lnkColour" href="#t">terms and conditions</a> before you order.</p>
<p>Read the <a class="mx-name-lnkLine" href="#t" style="text-decoration: underline">privacy statement</a> before you order.</p>
<p>Read the <a class="mx-name-lnkBold" href="#t" style="font-weight: 700">delivery times</a> before you order.</p>
<div><a class="mx-name-lnkAlone" href="#t">Back to the menu</a></div>
<button class="mx-name-btnHidden" style="display: none"></button>
<button class="mx-name-btnInvisible" style="visibility: hidden; width: 20px; height: 20px"></button>
<div aria-hidden="true"><button class="mx-name-btnAriaHidden"></button></div>
<div class="mx-demouserswitcher"><button class="mx-name-btnSwitcher"></button></div>
</div></body></html>`

// wcagClean is the control page: a language, one h1 and no level skipped.
const wcagClean = `<!doctype html><html lang="en"><body><div class="mx-page">
<h1>Menu</h1><h2>Pizzas</h2><h3>Margherita</h3><h2>Drinks</h2>
<button class="mx-name-btnOrder">Order</button>
<a class="mx-name-lnkMore" href="#m">More</a>
</div></body></html>`

type wcagFinding struct {
	Check, Criterion, Widget, Detail string
	Count                            int
}

func probeWcag(t *testing.T, url string) (out struct {
	Lang     string
	Findings []wcagFinding
	Checked  struct{ Controls, Links, Headings, Fields int }
	Headings []int
	Error    string
}) {
	t.Helper()
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: url}}, Wcag: true, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	if len(sigs[0].Wcag) == 0 {
		t.Fatalf("no WCAG findings returned")
	}
	if err := json.Unmarshal(sigs[0].Wcag, &out); err != nil || out.Error != "" {
		t.Fatalf("wcag: %v %s\n%s", err, out.Error, sigs[0].Wcag)
	}
	return out
}

func TestWcagWalk_FindsEachPlantedFailureAndNotItsControl(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/wcag": wcagFixture, "/clean": wcagClean})
	got := probeWcag(t, srv.URL+"/wcag")
	var keys []string
	by := map[string]wcagFinding{}
	for _, f := range got.Findings {
		k := f.Check + ":" + f.Widget
		keys = append(keys, k)
		by[k] = f
	}
	sort.Strings(keys)
	want := []string{
		"h1:page", "heading-skip:hdrSkip", "lang:html", "link:lnkColour",
		"name:btnIcon", "name:imgNoName", "name:txtNoLabel",
	}
	if strings.Join(keys, " ") != strings.Join(want, " ") {
		t.Errorf("findings:\n got %v\nwant %v", keys, want)
	}
	for k, c := range map[string]string{
		"name:btnIcon": "4.1.2", "name:imgNoName": "1.1.1", "name:txtNoLabel": "3.3.2",
		"lang:html": "3.1.1", "link:lnkColour": "1.4.1", "h1:page": "1.3.1", "heading-skip:hdrSkip": "1.3.1",
	} {
		if !strings.Contains(by[k].Criterion, c) {
			t.Errorf("%s: criterion %q, want %s", k, by[k].Criterion, c)
		}
	}
	if by["name:btnIcon"].Count != 2 {
		t.Errorf("the repeated icon button counts 2, got %d", by["name:btnIcon"].Count)
	}
	if d := by["heading-skip:hdrSkip"].Detail; !strings.Contains(d, "h2 is followed by h4") {
		t.Errorf("heading skip detail %q", d)
	}
	if d := by["name:imgNoName"].Detail; d != "an image with no accessible name" {
		t.Errorf("image detail %q", d)
	}
	if d := by["link:lnkColour"].Detail; !strings.Contains(d, ":1") {
		t.Errorf("link detail names the ratio: %q", d)
	}
	// Three links in running text, one standing alone.
	if got.Checked.Links != 3 {
		t.Errorf("links in running text = %d, want 3", got.Checked.Links)
	}

	clean := probeWcag(t, srv.URL+"/clean")
	if len(clean.Findings) != 0 || clean.Lang != "en" || len(clean.Headings) != 4 {
		t.Errorf("the control page: %+v", clean)
	}
}

// boundaryFixture plants a field whose boundary is too faint to find it
// (WCAG 1.4.11, a warning) next to the fields that must pass: Atlas's default
// input border on white; a field whose dark border reaches 3:1; one marked
// only by a dark bottom border; one with no border but a fill that stands out
// from the dark panel it sits on; a dark border on that dark panel (faint:
// the background is the panel's, not the page's); a translucent black border,
// composited before it is measured, at 0.6 (passes) and 0.2 (faint); a select
// with the faint border; a disabled and a read-only field, which are exempt; a
// field over a background image, which is not decided; a checkbox, drawn by
// the browser; a bare field in a box whose border is the field's boundary, at
// 3:1, faint, and on an image (not decided); a bare field in a card, too big
// to be its box; a grey field on white veiled black and then white, the layers
// composited from the bottom up (#c0c0c0 behind, 2:1: faint; the other way
// round it would be white, 3.95:1); and a select whose arrow is a background
// image, measured all the same.
// Colours from color-mix(), which Chromium computes as color(srgb …), not
// rgb() (ako/mxcli#2899): a border mixed to about #868686 (3.7:1, passes) and one
// mixed nearly white (faint); a dark border on a mixed dark panel (faint: the
// panel is behind it, not the page); and an oklch() border, a space the walk
// does not convert, which is not decided rather than read as no border; so
// are a field on an oklch() panel and one with an oklch() fill.
const boundaryFixture = `<!doctype html><html lang="en"><head><style>
body { margin: 0; font: 16px Arial, sans-serif; color: #222222; background: #ffffff; }
input, select { display: block; margin: 8px; padding: 6px; font: inherit; background: #ffffff; }
.faint { border: 1px solid #ced4da; }
.ok { border: 1px solid #767676; }
.under { border: none; border-bottom: 2px solid #555555; }
.panel { background: #333333; padding: 8px; }
.fill { border: none; background: #d0d0d0; }
.darkline { border: 1px solid #444444; background: #333333; color: #ffffff; }
.alpha { border: 1px solid rgba(0, 0, 0, 0.6); }
.box { display: inline-flex; margin: 8px; padding: 4px; }
.box input { border: none; background: transparent; margin: 0; }
.boxok { border: 1px solid #767676; }
.boxfaint { border: 1px solid #ced4da; }
.alphafaint { border: 1px solid rgba(0, 0, 0, 0.2); }
.card { border: 1px solid #767676; padding: 60px; margin: 8px; }
.card input { border: none; background: transparent; }
.veil { background: rgba(0, 0, 0, 0.5); padding: 4px; }
.mist { background: rgba(255, 255, 255, 0.5); padding: 4px; }
.arrow { background: #ffffff url("data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7") no-repeat right center; }
.mix { border: 1px solid color-mix(in srgb, #222222 55%, #ffffff); }
.mixfaint { border: 1px solid color-mix(in srgb, #222222 10%, #ffffff); }
.mixpanel { background: color-mix(in srgb, #333333 100%, #ffffff); padding: 8px; }
.oklch { border: 1px solid oklch(0.2 0 0); }
.photo { background-image: linear-gradient(#ffffff, #eeeeee); padding: 8px; }
</style></head><body><div class="mx-page"><h1>Fields</h1>
<div class="mx-name-txtFaint"><input aria-label="Faint" class="faint"></div>
<div class="mx-name-txtFaint"><input aria-label="Faint" class="faint"></div>
<div class="mx-name-txtOk"><input aria-label="Ok" class="ok"></div>
<div class="mx-name-txtUnder"><input aria-label="Under" class="under"></div>
<div class="panel"><div class="mx-name-txtFill"><input aria-label="Fill" class="fill"></div>
<div class="mx-name-txtDarkLine"><input aria-label="Dark line" class="darkline"></div></div>
<div class="mx-name-txtAlpha"><input aria-label="Alpha" class="alpha"></div>
<div class="mx-name-txtAlphaFaint"><input aria-label="Alpha faint" class="alphafaint"></div>
<div class="mx-name-txtReadOnly"><input aria-label="Read-only" class="faint" readonly></div>
<div class="card"><div class="mx-name-txtInCard"><input aria-label="In a card"></div></div>
<div class="mx-name-selFaint"><select aria-label="Size" class="faint"><option>M</option></select></div>
<div class="mx-name-txtDisabled"><input aria-label="Disabled" class="faint" disabled></div>
<div class="photo"><div class="mx-name-txtPhoto"><input aria-label="Photo" class="faint" style="background: transparent"></div></div>
<div class="box boxok"><span>⌕</span><div class="mx-name-txtInBox"><input aria-label="In a box"></div></div>
<div class="box boxfaint"><span>⌕</span><div class="mx-name-txtInFaintBox"><input aria-label="In a faint box"></div></div>
<div class="photo"><div class="box boxfaint" style="background: #ffffff"><span>⌕</span><div class="mx-name-txtBoxOverPhoto"><input aria-label="Box over a photo"></div></div></div>
<div class="veil"><div class="mist"><div class="mx-name-txtLayers"><input aria-label="Layers" style="border: none; background: #808080"></div></div></div>
<div class="mx-name-selArrow"><select aria-label="Arrow" class="ok arrow"><option>M</option></select></div>
<div class="mx-name-txtMix"><input aria-label="Mixed" class="mix"></div>
<div class="mx-name-txtMixFaint"><input aria-label="Mixed faint" class="mixfaint"></div>
<div class="mixpanel"><div class="mx-name-txtMixPanel"><input aria-label="Dark line on a mixed panel" class="darkline"></div></div>
<div class="mx-name-txtOklch"><input aria-label="Oklch" class="oklch"></div>
<div style="background: oklch(0.3 0 0); padding: 8px"><div class="mx-name-txtOklchPanel"><input aria-label="On an oklch panel" class="ok"></div></div>
<div class="mx-name-txtOklchFill"><input aria-label="Oklch fill" class="ok" style="background: oklch(0.95 0 0)"></div>
<div class="mx-name-cbFaint"><input type="checkbox" aria-label="Agree" class="faint"></div>
</div></body></html>`

func TestWcagWalk_FieldBoundary(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/boundary": boundaryFixture})
	got := probeWcag(t, srv.URL+"/boundary")
	var keys []string
	by := map[string]wcagFinding{}
	for _, f := range got.Findings {
		k := f.Check + ":" + f.Widget
		keys = append(keys, k)
		by[k] = f
	}
	sort.Strings(keys)
	want := []string{"boundary:selFaint", "boundary:txtAlphaFaint", "boundary:txtDarkLine", "boundary:txtFaint", "boundary:txtInCard", "boundary:txtInFaintBox", "boundary:txtLayers", "boundary:txtMixFaint", "boundary:txtMixPanel"}
	if strings.Join(keys, " ") != strings.Join(want, " ") {
		t.Errorf("findings:\n got %v\nwant %v", keys, want)
	}
	if f := by["boundary:txtFaint"]; f.Criterion != "1.4.11" || f.Count != 2 || !strings.Contains(f.Detail, "1.4") {
		t.Errorf("the faint field: %+v", f)
	}
	if d := by["boundary:txtInFaintBox"].Detail; !strings.HasPrefix(d, "its box's border") {
		t.Errorf("the field in a faint box is measured by the box: %q", d)
	}
	// Faint, Faint, Ok, Under, Fill, DarkLine, Alpha, AlphaFaint, InCard,
	// Size, InBox, InFaintBox, Layers, Arrow, Mix, MixFaint, MixPanel: the
	// disabled and read-only fields, the two on an image, the three in
	// oklch() and the checkbox are not measured.
	if got.Checked.Fields != 17 {
		t.Errorf("fields measured = %d, want 17", got.Checked.Fields)
	}
}
