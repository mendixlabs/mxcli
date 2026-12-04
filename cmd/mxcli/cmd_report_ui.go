// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
	"github.com/spf13/cobra"
)

var reportUICmd = newReportKindCmd(reportKindSpec{
	name:  "ui",
	short: "Text contrast of every page in the running app, measured against WCAG AA",
	long: `Load every page of a running app that can be opened by URL and measure the
contrast of each visible text run against WCAG AA (4.5:1, or 3:1 for large
text), with the colours as the browser paints them: partly transparent
backgrounds, opacity and gradients included.

The app must be running (mxcli run --local). Pages are found in the model: the
home page, then each page with a URL and no parameter at /p/<url>. A page that
needs a parameter or has no URL is listed as not checked, with why. Text over an
image, a filter or a blend mode is listed as not decided, never as passed.

Sign-in is as 'mxcli playwright check': --role R for the project's demo user
with that user role, --user/--password, or with only -p a demo user (an
administrator first). One browser session measures every page.

This is the first part of the UI report (docs/11-proposals/PROPOSAL_report_ui.md):
light mode only, no palette or layout checks yet.

Annotation keys: contrast:<page>:<widget> (the page "home" for the root), with
status accepted, fixed or open and a note.`,
	example: `  mxcli run --local --detach -p app.mpr
  mxcli report ui -p app.mpr -o ui.html
  mxcli report ui -p app.mpr --role User --format json -o ui.json
  mxcli report ui --from ui.json --annotations ui-notes.yaml -o ui.html
  mxcli report ui -p app.mpr --pages /p/menu,/p/checkout -o ui.md`,
	flags: func(cmd *cobra.Command) {
		cmd.Flags().String("base-url", "http://localhost:8080", "App URL (default: the port of a live 'mxcli run --local' for -p, else APP_PORT in .docker/.env)")
		cmd.Flags().StringSlice("pages", nil, "Measure only these paths (comma-separated, e.g. /p/menu,/), instead of every page the model can open")
		cmd.Flags().String("role", "", "Sign in as the project's demo user with this user role")
		cmd.Flags().String("user", "", "Sign in as this user")
		cmd.Flags().String("password", "", "Password for --user")
		cmd.Flags().Duration("wait", time.Duration(docker.DefaultPageWaitMs)*time.Millisecond, "Longest a page may keep loading after it mounts before it is measured")
	},
	collect: collectUIReport,
	render:  projectreport.RenderUI,
})

func init() {
	reportCmd.AddCommand(reportUICmd)
}

func collectUIReport(cmd *cobra.Command, projectPath string) (*projectreport.Envelope, error) {
	user, _ := cmd.Flags().GetString("user")
	password, _ := cmd.Flags().GetString("password")
	role, _ := cmd.Flags().GetString("role")
	wait, _ := cmd.Flags().GetDuration("wait")
	only, _ := cmd.Flags().GetStringSlice("pages")
	if user != "" && role != "" {
		return nil, fmt.Errorf("--user and --role are alternatives; pass one")
	}

	var plan []projectreport.UIPage
	if len(only) > 0 {
		for _, p := range only {
			pg := projectreport.UIPage{Name: p, URL: p, Status: projectreport.UIPageChecked}
			if p == "/" || p == "" {
				pg = projectreport.UIPage{Home: true, URL: "/", Status: projectreport.UIPageChecked}
			}
			plan = append(plan, pg)
		}
	} else {
		exec, cleanup, err := openReportCatalog(projectPath, "full")
		if err != nil {
			return nil, err
		}
		plan, err = projectreport.UIPagePlan(exec.Catalog())
		cleanup()
		if err != nil {
			return nil, err
		}
	}

	var targets []string
	var idx []int // plan index of each target
	for i, p := range plan {
		if p.Status == projectreport.UIPageChecked {
			targets = append(targets, p.URL)
			idx = append(idx, i)
		}
	}
	base := checkBaseURL(cmd, projectPath)
	d := projectreport.UIData{BaseURL: base, Mode: "light"}
	if len(targets) > 0 {
		res, err := docker.RunPageCheck(docker.PageCheckOptions{
			BaseURL: base, Targets: targets, ProjectPath: projectPath,
			User: user, Password: password, Role: role,
			// A page with a console error or a warning banner still rendered,
			// and its text is measured; the verdict lines go to stderr as
			// progress, since stdout may carry the report.
			Spec:     docker.CheckSpec{AllowConsoleErrors: true},
			Contrast: true, ColorScheme: "light",
			WaitMs: int(wait.Milliseconds()),
			Stdout: os.Stderr, Stderr: os.Stderr,
		})
		if err != nil {
			return nil, err
		}
		for j, s := range res.Signals {
			uiApplySignals(&plan[idx[j]], s, res.Fails[j])
			if s.SignedInAs != "" {
				d.SignedInAs = s.SignedInAs
			}
		}
	}
	d.Pages = plan
	return projectreport.NewEnvelope("ui", reportProjectName(projectPath), reportNow(), version, d,
		projectreport.UIMethod, projectreport.UILimits, nil)
}

// uiApplySignals records one page's probe result. A page counts as measured
// when its own content was on screen and the walk ran: not the sign-in form,
// not a page the user was refused, not somewhere else, not still loading.
func uiApplySignals(p *projectreport.UIPage, s docker.PageSignals, fails []string) {
	c := s.Contrast
	switch {
	case s.NeedsLogin(), s.AccessDenied(), s.Unsettled, s.Status >= 400, s.WrongPage(), c == nil, c.Error != "":
		p.Status = projectreport.UIPageFailed
		reason := strings.Join(fails, "; ")
		if c != nil && c.Error != "" {
			reason = strings.TrimPrefix(reason+"; ", "; ") + "the contrast walk failed: " + c.Error
		}
		if reason == "" {
			reason = "the page could not be measured"
		}
		p.Reason = reason
		return
	}
	p.Checked, p.Passed, p.Failed, p.UndecidedCount, p.Skipped = c.Checked, c.Passed, c.FailedCount, c.UncheckedCount, c.Skipped
	for _, f := range c.Failed {
		p.Failures = append(p.Failures, projectreport.UIContrast{
			UIContrastText: projectreport.UIContrastText{Widget: f.Widget, Tag: f.Tag, Text: f.Text},
			Ratio:          f.Ratio, Need: f.Need, Large: f.Large, Icon: f.Icon, FG: f.FG, Ground: f.Ground,
			Gradient: f.Gradient, Px: f.Px, Weight: f.Weight,
		})
	}
	for _, u := range c.Unchecked {
		p.Undecided = append(p.Undecided, projectreport.UIContrastText{Widget: u.Widget, Tag: u.Tag, Text: u.Text, Why: u.Why})
	}
}
