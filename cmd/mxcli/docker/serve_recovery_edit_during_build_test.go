// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"io"
	"strings"
	"testing"
)

// `run --local --watch`: a change that lands while a build runs is never built
// (ako/mxcli#3139 a page edit, ako/mxcli#3110 a Java action body; upstream
// mendixlabs/mxcli#2175, #2165). The follow-up build runs and reports success,
// but serves what the earlier build read.
//
// The defect is in mxbuild --serve. Measured on 11.17.0 by driving its /build
// API directly, no watch loop involved, on a blank app with a page and a Java
// action; "during" is an edit 0.7 s into the build:
//
//	change                                     follow-up build, same process
//	page heading B1, then B2 during its build   dist/pages has B1, i18n has B2
//	  touch the page's .mxunit, build again     still B1
//	  a clean page edit afterwards (E1)         E1: a later change is built
//	  the same, then a FRESH serve process      B2's successor is in dist/pages
//	Java body jv3 during a page build           project.jar keeps jv2, restartRequired false
//	attribute added during a page build         restartRequired false (true when added cleanly)
//
// So the process takes the project as it is when the build ends to be what it
// built, by content (a touch does not help): only a fresh process builds the
// change, and the same process's restartRequired cannot be trusted for it.
// Live, `run wait` then reported "applied via reload" for a page whose bundle
// had the old text, and a `test --attach` run got the old Java class's answer.

// A build during which the project changed is followed by one on a fresh
// process, applied as a restart.
func TestServeRecovery_EditDuringBuildRebuildsOnFreshProcess(t *testing.T) {
	f := &scriptedServe{build: func(proc, nth int) (*BuildResult, error) {
		// The same process answers the follow-up with a reload: what it
		// answered for the lost attribute.
		return buildOK(false), nil
	}}
	var out strings.Builder
	r := &serveRecovery{serve: f, deployDir: t.TempDir(), out: &out, headless: true}

	if _, err := r.Build(BuildRequest{}); err != nil {
		t.Fatal(err)
	}
	r.EditedDuringBuild()
	res, err := r.Build(BuildRequest{})
	if err != nil || !res.OK() {
		t.Fatalf("Build = %+v, %v", res, err)
	}
	if f.restarts != 1 {
		t.Fatalf("restarts = %d, want 1: the process that built while the project changed takes the change as "+
			"built, so only a fresh one builds it", f.restarts)
	}
	if !res.RestartRequired {
		t.Fatal("the follow-up must be applied as a restart: the old process said reload for an added attribute, " +
			"and a fresh process's first build cannot tell what changed")
	}
	if got := out.String(); !strings.Contains(got, "fresh mxbuild --serve") {
		t.Fatalf("the extra cost must be explained in the log, got:\n%s", got)
	}

	// It is one build's worth: the next change builds incrementally again.
	before := f.restarts
	res, err = r.Build(BuildRequest{})
	if err != nil || res.RestartRequired || f.restarts != before {
		t.Fatalf("the build after the recovery must be an ordinary one: %+v, %v, restarts %d -> %d",
			res, err, before, f.restarts)
	}
}

// Control: a build with no change during it is followed by an incremental one.
func TestServeRecovery_NoEditDuringBuildStaysIncremental(t *testing.T) {
	f := &scriptedServe{build: func(_, _ int) (*BuildResult, error) { return buildOK(false), nil }}
	r := &serveRecovery{serve: f, deployDir: t.TempDir(), out: io.Discard, headless: true}
	for range 2 {
		if _, err := r.Build(BuildRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	if f.restarts != 0 {
		t.Fatalf("restarts = %d, want 0", f.restarts)
	}
}
