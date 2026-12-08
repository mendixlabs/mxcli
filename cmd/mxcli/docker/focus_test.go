// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// focusFixture plants each focus failure next to the control that must pass:
// a button whose focus shows nothing (twice, as a list would) beside one with
// a ring; a field whose own outline is off but whose wrapper shows focus
// (:focus-within) beside one where neither does; a button whose ring is too
// faint to see, and one marked by a 1 px line down one side; a button whose ring fades
// in over 5 s (measured at rest, not half-way); a link the pointer passes
// through, which is not covered by what lies under it; a button held under a
// sticky bar; a link with no size; a date field under its widget's own
// transparent click-catcher, which paints nothing and so hides nothing
// (ako/mxcli#2902: Data Grid 2's date filter read as "covered entirely by
// fDatum", itself), beside one under a white mask that does hide it, named
// as the element that covers it; and a
// nameless control in the demo-user switcher, which is not read. The page is
// long enough to scroll, so the fixed control's place on the page moves: the
// walk must still know it when focus comes back round.
const focusFixture = `<!doctype html><html lang="en"><head><style>
body { margin: 0; font: 16px Arial, sans-serif; color: #222222; background: #ffffff; }
.bar { position: fixed; top: 0; left: 0; right: 0; height: 80px; background: #333333; z-index: 10; }
.under { position: fixed; top: 20px; left: 20px; z-index: 5; }
.main { padding: 120px 20px 20px; }
button, input { display: block; margin: 12px 0; font: inherit; padding: 6px 10px; border: 1px solid #767676; background: #ffffff; }
.none:focus { outline: none; }
.ring:focus { outline: 2px solid #005fcc; outline-offset: 1px; }
.faint:focus { outline: 1px solid #eeeeee; }
.field input:focus { outline: none; }
.wrap { padding: 2px; border-radius: 4px; }
.wrap:focus-within { box-shadow: 0 0 0 2px #005fcc; }
.zero { position: absolute; width: 0; height: 0; overflow: hidden; }
.side:focus { outline: none; box-shadow: inset 1px 0 0 #005fcc; }
.slow { outline: 2px solid transparent; outline-offset: 1px; transition: outline-color 5s linear; }
.slow:focus { outline-color: #005fcc; }
.nopointer { pointer-events: none; }
</style></head><body>
<div class="bar mx-name-headerBar"></div>
<button class="under mx-name-btnUnder">Under</button>
<div class="main mx-page">
<button class="ring mx-name-btnRing">Ring</button>
<button class="none mx-name-btnNone">None</button>
<button class="none mx-name-btnNone">None</button>
<div class="field wrap mx-name-txtWrapped"><input aria-label="Wrapped" type="text"></div>
<div class="field mx-name-txtBare"><input aria-label="Bare" type="text"></div>
<button class="faint mx-name-btnFaint">Faint</button>
<button class="side mx-name-btnSide">Side</button>
<button class="slow mx-name-btnSlow">Slow</button>
<a class="nopointer mx-name-lnkNoPointer" href="#p">No pointer</a>
<a class="zero mx-name-lnkZero" href="#z"></a>
<div class="mx-name-fDatum" style="position: relative; width: 200px"><input class="ring" aria-label="Date" type="text"><div class="catcher" style="position: absolute; inset: 0"></div></div>
<div class="mx-name-fMasked" style="position: relative; width: 200px"><input class="ring" aria-label="Masked" type="text"><div class="mask" style="position: absolute; inset: -4px; background: #ffffff"></div></div>
<div class="mx-demouserswitcher"><button class="none mx-name-btnSwitcher">Switch</button></div>
<div style="height: 1600px"></div>
<button class="ring mx-name-btnEnd">End</button>
</div></body></html>`

func TestFocusWalk_FindsEachPlantedFailureAndNotItsControl(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/focus": focusFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/focus"}}, Wcag: true, Focus: true, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	var got struct {
		Findings []struct {
			Check, Criterion, Widget, Detail string
			Count                            int
		}
		Checked      struct{ Focusable int }
		FocusWalked  bool
		FocusError   string
		FocusStopped string
	}
	if err := json.Unmarshal(sigs[0].Wcag, &got); err != nil || got.FocusError != "" || !got.FocusWalked {
		t.Fatalf("wcag: %v %+v\n%s", err, got, sigs[0].Wcag)
	}
	var keys []string
	by := map[string]int{}
	crit, detail := map[string]string{}, map[string]string{}
	for _, f := range got.Findings {
		if !strings.HasPrefix(f.Check, "focus") {
			continue
		}
		k := f.Check + ":" + f.Widget
		keys = append(keys, k)
		by[k] = f.Count
		crit[k] = f.Criterion
		detail[k] = f.Detail
	}
	sort.Strings(keys)
	want := []string{"focus-faint:btnFaint", "focus-faint:btnSide", "focus-hidden:btnUnder", "focus-hidden:fMasked", "focus:btnNone", "focus:lnkZero", "focus:txtBare"}
	if strings.Join(keys, " ") != strings.Join(want, " ") {
		t.Errorf("focus findings:\n got %v\nwant %v\n%s", keys, want, sigs[0].Wcag)
	}
	if d := detail["focus-hidden:fMasked"]; !strings.Contains(d, "fMasked › div.mask") {
		t.Errorf("the masked field names the element over it: %q", d)
	}
	if d := detail["focus-hidden:btnUnder"]; d != "covered entirely by headerBar when it has focus" {
		t.Errorf("the button under the bar names the bar: %q", d)
	}
	if !strings.Contains(detail["focus:lnkZero"], "no size") {
		t.Errorf("the zero-size link: %q", detail["focus:lnkZero"])
	}
	if by["focus:btnNone"] != 2 {
		t.Errorf("the repeated button counts 2, got %d", by["focus:btnNone"])
	}
	for k, c := range map[string]string{"focus:btnNone": "2.4.7", "focus-faint:btnFaint": "1.4.11", "focus-hidden:btnUnder": "2.4.11"} {
		if crit[k] != c {
			t.Errorf("%s: criterion %q, want %s", k, crit[k], c)
		}
	}
	// Under, Ring, None ×2, Wrapped, Bare, Faint, Side, Slow, NoPointer, the
	// zero link, Date, Masked, End: the switcher's button is not counted.
	if got.Checked.Focusable != 14 {
		t.Errorf("focusable = %d, want 14", got.Checked.Focusable)
	}
	if got.FocusStopped != "" {
		t.Errorf("the walk stopped early: %s", got.FocusStopped)
	}
}

// A page where nothing takes focus: the walk runs, finds nothing and says so
// rather than failing.
func TestFocusWalk_NothingToFocus(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/px": `<!doctype html><html><body style="margin:0;background:#ff0000"><div style="width:20px;height:20px;background:#0000ff"></div></body></html>`})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/px"}}, Wcag: true, Focus: true, ColorScheme: "light", WaitMs: 1000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	// Nothing on the page takes focus: the walk ran and found nothing.
	var got struct {
		Checked     struct{ Focusable int }
		FocusWalked bool
		FocusError  string
	}
	if err := json.Unmarshal(sigs[0].Wcag, &got); err != nil || !got.FocusWalked || got.FocusError != "" || got.Checked.Focusable != 0 {
		t.Fatalf("an empty page: %v %+v", err, got)
	}
}

// The walk's PNG decoder reads back what Go's encoder wrote. Go's encoder
// picks a filter per row, and on this image uses all five (the test checks
// that it did), where a browser's screenshots of a test page may never use
// the Average or Paeth filter; a decoder wrong on either would misread real
// screenshots.
func TestFocusWalk_DecoderReadsEveryFilter(t *testing.T) {
	node := resolveNodeForScript("")
	if node == "" {
		t.Skip("no node")
	}
	const w, h = 61, 47
	for _, alpha := range []bool{false, true} {
		rng := rand.New(rand.NewSource(1))
		want := make([]color.NRGBA, w*h)
		m := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				var c color.NRGBA
				switch y % 5 {
				case 0:
					c = color.NRGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255}
				case 1:
					c = color.NRGBA{uint8(x * 4), uint8(x * 3), uint8(x * 2), 255}
				case 2:
					c = color.NRGBA{uint8(y * 5), uint8(y * 3), uint8(y), 255}
				case 3:
					c = color.NRGBA{uint8((x + y) * 3), uint8((x + 2*y) * 2), uint8(x*y + 1), 255}
				default:
					c = color.NRGBA{uint8(x*x + y), uint8(x * y), uint8(y*y + x), 255}
				}
				if alpha {
					c.A = uint8((x*7 + y*13) % 256)
				}
				m.SetNRGBA(x, y, c)
				want[y*w+x] = c
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, m); err != nil {
			t.Fatal(err)
		}
		if !alpha {
			if used := pngFilters(t, buf.Bytes(), 3, w); len(used) != 5 {
				t.Fatalf("the encoder used filters %v, not all five: the test proves less than it says", used)
			}
		}
		dir := t.TempDir()
		script := "const walk = " + strings.TrimSpace(focusWalkJS) + ";\n" +
			"walk(null, { decodeOnly: true }).then(({ decode }) => {\n" +
			"  const d = decode(Buffer.from(require('fs').readFileSync(process.argv[2])));\n" +
			"  process.stdout.write(JSON.stringify({ w: d.w, h: d.h, px: Buffer.from(d.data).toString('base64') }));\n" +
			"});\n"
		path, img := filepath.Join(dir, "decode.cjs"), filepath.Join(dir, "in.png")
		if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(img, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(node, path, img).Output()
		if err != nil {
			t.Fatalf("node: %v", err)
		}
		var got struct {
			W, H int
			Px   string
		}
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		px, _ := base64.StdEncoding.DecodeString(got.Px)
		if got.W != w || got.H != h || len(px) != w*h*4 {
			t.Fatalf("alpha=%v: decoded %dx%d, %d bytes", alpha, got.W, got.H, len(px))
		}
		bad := 0
		for i, c := range want {
			if px[i*4] != c.R || px[i*4+1] != c.G || px[i*4+2] != c.B || px[i*4+3] != c.A {
				bad++
			}
		}
		if bad > 0 {
			t.Errorf("alpha=%v: %d of %d pixels decoded wrong", alpha, bad, w*h)
		}
	}
}

// pngFilters lists the row filters a PNG uses.
func pngFilters(t *testing.T, b []byte, bpp, w int) []int {
	t.Helper()
	var idat []byte
	for p := 8; p+8 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[p:]))
		if string(b[p+4:p+8]) == "IDAT" {
			idat = append(idat, b[p+8:p+8+n]...)
		}
		p += 12 + n
	}
	r, err := zlib.NewReader(bytes.NewReader(idat))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for i := 0; i < len(raw); i += w*bpp + 1 {
		seen[int(raw[i])] = true
	}
	var used []int
	for f := range seen {
		used = append(used, f)
	}
	sort.Ints(used)
	return used
}
