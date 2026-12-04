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
	Checked  struct{ Controls, Links, Headings int }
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
