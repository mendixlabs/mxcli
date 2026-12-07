// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
)

// runUIJourneys runs the journey command with the journey probe module at
// $MXCLI_UI_PROBE, and returns what it measured (ako/mxcli#2894). The
// journey log the command writes for the other reports goes to a scratch
// file: here only the pages count.
func runUIJourneys(command string, opts docker.ProbeOptions) ([]docker.JourneyProbe, error) {
	dir, err := os.MkdirTemp("", "mxcli-ui-journeys-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	module := filepath.Join(dir, "ui-probe.cjs")
	if err := docker.WriteJourneyProbe(module, opts); err != nil {
		return nil, err
	}
	logPath := filepath.Join(dir, "ui.jsonl")
	fmt.Fprintf(os.Stderr, "Running the journeys; each page a step opens is measured where it stands\n")
	c := osexec.Command("sh", "-c", command)
	c.Env = append(os.Environ(), "MXCLI_UI_PROBE="+module, "MXCLI_UI_LOG="+logPath,
		"MXCLI_JOURNEY_LOG="+filepath.Join(dir, "journeys.jsonl"))
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	runErr := c.Run()
	if _, err := os.Stat(logPath); err != nil {
		return nil, fmt.Errorf("the journeys measured no page (%v): the step logger must call "+
			"require(process.env.MXCLI_UI_PROBE).probe(page, pages, {journey, step}) when $MXCLI_UI_PROBE is set", runErr)
	}
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: journey command exited with %v; reporting the pages it reached\n", runErr)
	}
	return docker.ReadJourneyProbes(logPath)
}

// uiApplyJourneyProbes measures each page the plan could not open by URL with
// what a journey found on it. A page the probe opened by URL keeps that
// result: it was loaded as itself, with nothing a journey did before it. A
// page still not checked says no journey opened it. It returns a warning for
// each measured page the model does not have.
func uiApplyJourneyProbes(plan []projectreport.UIPage, probes []docker.JourneyProbe, scss *projectreport.SCSSIndex) []string {
	byName := map[string]int{}
	for i, p := range plan {
		if p.Name != "" {
			byName[p.Name] = i
		}
	}
	var warn []string
	for _, jp := range probes {
		i, ok := byName[jp.Page]
		if !ok {
			warn = append(warn, fmt.Sprintf("journey %s, step %s measured %s, which is not a page in this model", jp.Journey, jp.Step, jp.Page))
			continue
		}
		p := &plan[i]
		if p.Status != projectreport.UIPageNotChecked {
			continue
		}
		p.Via = fmt.Sprintf("journey %s, step %s", jp.Journey, jp.Step)
		p.Reason = ""
		if jp.Error != "" {
			p.Status, p.Reason = projectreport.UIPageFailed, "the probe failed: "+jp.Error
			continue
		}
		p.Status = projectreport.UIPageChecked
		uiApplySignals(p, jp.Signals, docker.EvaluatePage(jp.Signals, docker.CheckSpec{AllowConsoleErrors: true}), scss)
	}
	for i := range plan {
		if p := &plan[i]; p.Status == projectreport.UIPageNotChecked {
			if p.Reason == "" {
				p.Reason = "no journey opened it"
			} else {
				p.Reason += "; no journey opened it"
			}
		}
	}
	return warn
}
