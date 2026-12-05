// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
)

// shotOf is a 200×100 white screenshot with a dot of colour c at 10, 10.
func shotOf(t *testing.T, c color.RGBA) *docker.PageShot {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y := 10; y < 14; y++ {
		for x := 10; x < 14; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return &docker.PageShot{PNG: base64.StdEncoding.EncodeToString(b.Bytes()), Width: 200, Height: 100}
}

// A run saved with --snapshot reads back as a baseline, and a later run is
// compared with it page by page, matched by URL: changed, unchanged, new,
// gone, and not compared with why.
func TestUIBaseline_SnapshotThenCompare(t *testing.T) {
	red, blue := color.RGBA{220, 30, 30, 255}, color.RGBA{30, 30, 220, 255}
	checked := projectreport.UIPageChecked
	dir := filepath.Join(t.TempDir(), "v1")
	then := projectreport.UIData{Mask: []string{".clock"}, Pages: []projectreport.UIPage{
		{Name: "Shop.Home", Home: true, URL: "/", Status: checked},
		{Name: "Shop.Menu", URL: "/p/menu", Status: checked},
		{Name: "Shop.Old", URL: "/p/old", Status: checked},
		{Name: "Shop.Track", URL: "/p/track", Status: checked},
		{Name: "Shop.Order", Status: projectreport.UIPageNotChecked, Reason: "needs a parameter"},
	}}
	if err := writeUISnapshot(dir, "Shop", then, map[int]*docker.PageShot{0: shotOf(t, red), 1: shotOf(t, red), 2: shotOf(t, red), 3: shotOf(t, red)}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "home.png")); err != nil {
		t.Errorf("the home page's screenshot: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "p-menu.png")); err != nil {
		t.Errorf("the menu's screenshot: %v", err)
	}

	earlier, err := readUIBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := projectreport.UIData{Pages: []projectreport.UIPage{
		{Name: "Shop.Home", Home: true, URL: "/", Status: checked},
		{Name: "Shop.Menu", URL: "/p/menu", Status: checked},
		{Name: "Shop.Fresh", URL: "/p/fresh", Status: checked},
		{Name: "Shop.Track", URL: "/p/track", Status: projectreport.UIPageFailed, Reason: "the sign-in form"},
		{Name: "Shop.Order", Status: projectreport.UIPageNotChecked, Reason: "needs a parameter"},
	}}
	b := earlier.compare(now, map[int]*docker.PageShot{0: shotOf(t, blue), 1: shotOf(t, red), 2: shotOf(t, red)}, nil)
	got := map[string]projectreport.UIPageChange{}
	var order []string
	for _, c := range b.Pages {
		got[c.URL] = c
		order = append(order, c.URL)
	}
	want := map[string]string{"/": "changed", "/p/menu": "unchanged", "/p/fresh": "new", "/p/track": "not compared", "/p/old": "gone"}
	for url, state := range want {
		if got[url].Shot != state {
			t.Errorf("%s: %q, want %q (%s)", url, got[url].Shot, state, got[url].Reason)
		}
	}
	if len(order) != 5 || order[4] != "/p/old" {
		t.Errorf("pages in this run's order, then the gone ones: %v", order)
	}
	if c := got["/"].Compare; c == nil || c.Pixels != 16 || len(c.Regions) != 1 {
		t.Errorf("the home page's change: %+v", c)
	}
	if r := got["/p/track"].Reason; r != "not measured in this run (the sign-in form)" {
		t.Errorf("why the track page is not compared: %q", r)
	}
	if len(b.Mask) != 1 || b.Mask[0] != ".clock" {
		t.Errorf("the baseline's other mask is reported: %v", b.Mask)
	}
	if b.From != dir || b.Generated == "" {
		t.Errorf("from %q, generated %q", b.From, b.Generated)
	}

	if _, err := readUIBaseline(t.TempDir()); err == nil {
		t.Errorf("an empty folder reads as a baseline")
	}
}
