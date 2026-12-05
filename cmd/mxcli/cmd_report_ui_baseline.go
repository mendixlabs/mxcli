// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
)

// A baseline folder, written by `report ui --snapshot <dir>` and read by
// `--baseline <dir>`: ui.json, the run as `--format json` writes it, each
// page's Shot naming its screenshot under pages/.
const uiSnapshotJSON = "ui.json"

// uiBaselineRun is a baseline folder, read.
type uiBaselineRun struct {
	dir       string
	generated string
	data      projectreport.UIData
}

func readUIBaseline(dir string) (*uiBaselineRun, error) {
	env, err := projectreport.ReadEnvelope(filepath.Join(dir, uiSnapshotJSON), "ui")
	if err != nil {
		return nil, fmt.Errorf("--baseline: %w (a folder written by report ui --snapshot)", err)
	}
	r := &uiBaselineRun{dir: dir, generated: env.Generated}
	if err := env.Decode(&r.data); err != nil {
		return nil, fmt.Errorf("--baseline: %s: %w", filepath.Join(dir, uiSnapshotJSON), err)
	}
	return r, nil
}

// compare matches this run's pages with the baseline's by URL and compares
// each page's screenshot; the scores are compared when the report renders.
func (r *uiBaselineRun) compare(d projectreport.UIData, shots map[int]*docker.PageShot, why map[int]string) *projectreport.UIBaseline {
	b := &projectreport.UIBaseline{From: r.dir, Generated: r.generated}
	if !slices.Equal(r.data.Mask, d.Mask) {
		b.Mask = r.data.Mask
		if len(b.Mask) == 0 {
			b.Mask = []string{"none"}
		}
	}
	was := map[string]projectreport.UIPage{}
	for _, p := range r.data.Pages {
		if p.URL != "" {
			was[p.URL] = p
		}
	}
	seen := map[string]bool{}
	for i, p := range d.Pages {
		if p.URL == "" {
			continue
		}
		seen[p.URL] = true
		c := projectreport.UIPageChange{Name: p.Name, Home: p.Home, URL: p.URL}
		bp, ok := was[p.URL]
		if !ok {
			c.Shot = projectreport.UIShotNew
			b.Pages = append(b.Pages, c)
			continue
		}
		c.Score = bp.Score
		c.Shot = projectreport.UIShotNotCompared
		switch {
		case p.Status != projectreport.UIPageChecked:
			c.Reason = "not measured in this run (" + nonEmptyStr(p.Reason, p.Status) + ")"
		case bp.Shot == "":
			c.Reason = "the baseline has no screenshot of it (" + nonEmptyStr(bp.Reason, bp.Status) + ")"
		case shots[i] == nil:
			c.Reason = nonEmptyStr(why[i], "no screenshot in this run")
		default:
			before, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(bp.Shot)))
			if err != nil {
				c.Reason = "the baseline screenshot: " + err.Error()
				break
			}
			after, err := base64.StdEncoding.DecodeString(shots[i].PNG)
			if err != nil {
				c.Reason = "the screenshot: " + err.Error()
				break
			}
			cmp, err := projectreport.CompareShots(before, after)
			if err != nil {
				c.Reason = err.Error()
				break
			}
			c.Compare = &cmp
			c.Shot = projectreport.UIShotUnchanged
			if cmp.Pixels > 0 {
				c.Shot = projectreport.UIShotChanged
			}
		}
		b.Pages = append(b.Pages, c)
	}
	for _, p := range r.data.Pages {
		if p.URL != "" && !seen[p.URL] {
			b.Pages = append(b.Pages, projectreport.UIPageChange{Name: p.Name, Home: p.Home, URL: p.URL, Shot: projectreport.UIShotGone})
		}
	}
	return b
}

// writeUISnapshot saves the run in dir as a baseline: each page's screenshot
// under pages/, and ui.json naming them. A comparison this run made with
// another baseline is left out: a baseline is one run.
func writeUISnapshot(dir, project string, d projectreport.UIData, shots map[int]*docker.PageShot) error {
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		return fmt.Errorf("--snapshot: %w", err)
	}
	d.Baseline = nil
	d.Pages = slices.Clone(d.Pages)
	used := map[string]bool{}
	for i := range d.Pages {
		sh := shots[i]
		if sh == nil {
			continue
		}
		png, err := base64.StdEncoding.DecodeString(sh.PNG)
		if err != nil {
			return fmt.Errorf("--snapshot: the screenshot of %s: %w", d.Pages[i].URL, err)
		}
		name := uiShotFile(d.Pages[i].URL)
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s-%d", uiShotFile(d.Pages[i].URL), n)
		}
		used[name] = true
		rel := "pages/" + name + ".png"
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), png, 0o644); err != nil {
			return fmt.Errorf("--snapshot: %w", err)
		}
		d.Pages[i].Shot = rel
	}
	env, err := projectreport.NewEnvelope("ui", project, reportNow(), version, d, projectreport.UIMethod, projectreport.UILimits, nil)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, uiSnapshotJSON), append(raw, '\n'), 0o644)
}

var uiShotUnsafe = regexp.MustCompile(`[^A-Za-z0-9]+`)

// uiShotFile is a page's screenshot file name, from its URL: "/" is home,
// "/p/menu" p-menu.
func uiShotFile(url string) string {
	s := strings.Trim(uiShotUnsafe.ReplaceAllString(url, "-"), "-")
	if s == "" {
		return "home"
	}
	return s
}

func nonEmptyStr(s, or string) string {
	if s != "" {
		return s
	}
	return or
}
