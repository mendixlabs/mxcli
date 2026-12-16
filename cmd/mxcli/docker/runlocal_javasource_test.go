// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"path/filepath"
	"testing"
	"time"
)

// RoosterV2 FINDINGS S11: a Java action body that did not compile failed the
// `run --local --watch` build, and fixing the body with `create or modify java
// action` never rebuilt — "the --local watch loop then kept the failed build
// until `mxcli run restart`". The body lives in javasource/, not in the model:
// a change to it alone leaves .mpr and mprcontents/ as they were (write
// elision), and the watch signal looked at nothing else.

func TestWatchSeesAJavaSourceEdit(t *testing.T) {
	dir := t.TempDir()
	mpr := filepath.Join(dir, "App.mpr")
	t0 := time.Now().Add(-time.Hour)
	touch(t, mpr, t0)
	action := filepath.Join(dir, "javasource", "myfirstmodule", "actions", "JA_Hello.java")
	touch(t, action, t0)
	base := sourceMTime(mpr)

	touch(t, action, t0.Add(time.Minute))
	if !sourceMTime(mpr).After(base) {
		t.Error("an edit to a Java action body is not a change to the watch signal")
	}

	// Control: the model signal alone does not see it, which is the defect.
	if projectSourceMTime(mpr).After(base) {
		t.Fatal("control: the model signal should not move for a Java-only edit")
	}
}

func TestWatchSeesAJarChange(t *testing.T) {
	dir := t.TempDir()
	mpr := filepath.Join(dir, "App.mpr")
	t0 := time.Now().Add(-time.Hour)
	touch(t, mpr, t0)
	base := sourceMTime(mpr)
	touch(t, filepath.Join(dir, "userlib", "lib-1.0.jar"), t0.Add(time.Minute))
	if !sourceMTime(mpr).After(base) {
		t.Error("a jar added to userlib/ is not a change")
	}
	touch(t, filepath.Join(dir, "vendorlib", "dep-2.0.jar"), t0.Add(2*time.Minute))
	if got := sourceMTime(mpr); !got.Equal(t0.Add(2 * time.Minute)) {
		t.Errorf("a jar added to vendorlib/ is not a change: %v", got)
	}
	// A non-jar file there (userlib's .RequiredLib markers) is not source.
	touch(t, filepath.Join(dir, "userlib", "lib-1.0.jar.MyModule.RequiredLib"), t0.Add(3*time.Minute))
	if got := sourceMTime(mpr); !got.Equal(t0.Add(2 * time.Minute)) {
		t.Errorf("a non-jar under userlib/ read as a change: %v", got)
	}
}

// The proxies and the System module are generated from the model by every
// build (measured on 11.17.0: a boot build rewrote every proxies/*.java and
// javasource/system/), so they are never an edit.
func TestWatchIgnoresGeneratedJava(t *testing.T) {
	dir := t.TempDir()
	mpr := filepath.Join(dir, "App.mpr")
	t0 := time.Now().Add(-time.Hour)
	touch(t, mpr, t0)
	base := sourceMTime(mpr)
	later := t0.Add(time.Minute)
	touch(t, filepath.Join(dir, "javasource", "myfirstmodule", "proxies", "Customer.java"), later)
	touch(t, filepath.Join(dir, "javasource", "myfirstmodule", "proxies", "microflows", "Microflows.java"), later)
	touch(t, filepath.Join(dir, "javasource", "system", "UserActionsRegistrar.java"), later)
	touch(t, filepath.Join(dir, "javasource", "system", "actions", "VerifyPassword.java"), later)
	if got := sourceMTime(mpr); got.After(base) {
		t.Errorf("generated Java read as a change (%v after %v)", got, base)
	}
}

// mxbuild also rewrites a Java action's own file — the generated part around
// the user code (measured on 11.17.0: the boot build dropped an unused import
// from two Marketplace actions). That is the build's output, not an edit, or
// every build that touches an action would be followed by another; a later
// edit to the same file is an edit again.
func TestWatchIgnoresJavaTheBuildRewrote(t *testing.T) {
	dir := t.TempDir()
	mpr := filepath.Join(dir, "App.mpr")
	t0 := time.Now().Add(-time.Hour)
	touch(t, mpr, t0)
	rewritten := filepath.Join(dir, "javasource", "feedbackmodule", "actions", "ValidateEmail.java")
	untouched := filepath.Join(dir, "javasource", "myfirstmodule", "actions", "JA_Hello.java")
	touch(t, rewritten, t0)
	touch(t, untouched, t0)

	base := sourceMTime(mpr)
	before := snapshotJavaSource(mpr)
	touch(t, rewritten, t0.Add(time.Minute)) // the build's rewrite
	builtAt := t0.Add(2 * time.Minute)
	scaffold := buildScaffold{}
	scaffold.recordJava(mpr, before, builtAt)

	if !sourceMTime(mpr).After(base) {
		t.Fatal("control: the unfiltered signal should see the build's rewrite")
	}
	if got := sourceMTimeExcept(mpr, scaffold); got.After(base) {
		t.Errorf("the build's rewrite of an action reads as a change (%v after %v)", got, base)
	}
	if _, ok := scaffold[filepath.ToSlash(filepath.Join("javasource", "myfirstmodule", "actions", "JA_Hello.java"))]; ok {
		t.Error("a file the build did not touch was recorded as build output")
	}

	// The fix to the body, after the build: a change.
	touch(t, rewritten, builtAt.Add(time.Second))
	if !sourceMTimeExcept(mpr, scaffold).After(base) {
		t.Error("an edit after the build to a file the build rewrote was ignored")
	}
	touch(t, untouched, builtAt.Add(2*time.Second))
	if got := sourceMTimeExcept(mpr, scaffold); !got.Equal(builtAt.Add(2 * time.Second)) {
		t.Errorf("an edit to another action was not the newest change: %v", got)
	}

	// The theme scaffold and the Java record share the map without colliding.
	scaffold["mxtest"] = builtAt
	if got := sourceMTimeExcept(mpr, scaffold); !got.Equal(builtAt.Add(2 * time.Second)) {
		t.Errorf("a theme scaffold entry changed the Java signal: %v", got)
	}
}
