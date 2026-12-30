// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// ako/mxcli#3363: a project without a verify baseline was given the classic gate
// list, and nothing in it said that one call could replace check, exec, lint and
// docker check. An agent that skipped the bootstrap step never learned verify
// existed. The classic list now names the step that switches it.
func TestClassicGatesPointToTheVerifyBaseline_3363(t *testing.T) {
	without := generateClaudeMD("Demo", "Demo.mpr")
	sec := without[strings.Index(without, "## The gates, in order"):]
	sec = sec[:strings.Index(sec[3:], "\n## ")+3]
	want := "./mxcli verify -p Demo.mpr --update-baseline"
	if !strings.Contains(sec, want) {
		t.Errorf("the classic gate section does not name %q:\n%s", want, sec)
	}
	// The hint is outside the gate block: the list itself stays the classic one.
	if strings.Contains(gateBlock(t, without), "verify") {
		t.Errorf("the hint leaked into the gate block:\n%s", gateBlock(t, without))
	}
	// A project that has the baseline is already on verify: no hint.
	with := generateClaudeMDIn(projectWithBaseline(t), "Demo", "Demo.mpr")
	if strings.Contains(with, "--update-baseline") && strings.Contains(with, "to replace") {
		t.Errorf("a project with a baseline is told to record one")
	}
}
