// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// --quick is check, exec (with --apply) and build against a watched app. With
// none running it says so and runs the default stages: booting one (~40 s) is
// slower than the default it replaces.
func TestVerifyQuickPlan(t *testing.T) {
	cases := []struct {
		name                 string
		quick, watched       bool
		apply, scripts       bool
		stagesSet            bool
		through              string
		want, note           string // note: a substring, "" for none
	}{
		{"quick with a watched app", true, true, true, true, false, "", "check,exec,build", ""},
		{"quick without --apply", true, true, false, true, false, "", "check,build", ""},
		{"quick without scripts", true, true, false, false, false, "", "check,build", ""},
		{"quick, no app: the default stages", true, false, true, true, false, "", "check,exec,lint,mxcheck", "no run --local --watch app"},
		{"quick and --stages", true, true, false, false, true, "", "ERR", ""},
		{"quick and --through", true, true, false, false, false, "build", "ERR", ""},
		{"the default with a watched app names --quick", false, true, true, true, false, "", "check,exec,lint,mxcheck", "--quick"},
		{"the default without one says nothing", false, false, true, true, false, "", "check,exec,lint,mxcheck", ""},
		{"an explicit set with a watched app says nothing", false, true, false, false, true, "", "lint", ""},
	}
	for _, c := range cases {
		var stages []string
		if c.stagesSet {
			stages = []string{"lint"}
		}
		sel, note, err := verifyQuickPlan(c.quick, c.watched, stages, c.stagesSet, c.through, c.apply, c.scripts, "App.mpr")
		got := strings.Join(sel, ",")
		if err != nil {
			got = "ERR"
		}
		if got != c.want {
			t.Errorf("%s: stages %q, want %q (%v)", c.name, got, c.want, err)
		}
		if c.note == "" && note != "" || c.note != "" && !strings.Contains(note, c.note) {
			t.Errorf("%s: note %q, want %q", c.name, note, c.note)
		}
	}
}

// A project on the verify gates iterates with the quick check; one on the
// classic list has no verify to iterate with.
func TestGeneratedClaudeMDNamesTheQuickCheck(t *testing.T) {
	if md := generateClaudeMDIn(projectWithBaseline(t), "Demo", "Demo.mpr"); !strings.Contains(md, "verify --quick --apply") {
		t.Error("the verify gate list does not name the quick check")
	}
	if md := generateClaudeMD("Demo", "Demo.mpr"); strings.Contains(md, "--quick") {
		t.Error("the classic gate list names --quick, which needs verify's baselines to make sense")
	}
}
