// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// serve_recovery.go recovers the watch loop from state a long-lived
// `mxbuild --serve` process keeps and only a fresh process clears.
//
// On Mendix versions where mxbuild writes web/dist itself (the prebuilt shape:
// measured on 11.12.5, and 11.14), the FIRST build in a serve process is the
// only complete one. It leaves no web/pages, web/layouts or bundler config
// behind, so every later build in the same process either
//
//   - fails, when the change regenerates a page or layout ("Could not find a part
//     of the path '…/web/pages/X.js'") — the shape legacyClientBuildHint names;
//     or
//   - SUCCEEDS with an incomplete bundle, for every other change and for no
//     change at all: dist/ is replaced by a monolithic index.js and one chunk,
//     with no pages/ and no widgets.css, so the browser 404s on every page while
//     the loop reports "applied via reload" (mendixlabs/mxcli#1580).
//
// Measured by driving mxbuild 11.12.5's /build API directly on a blank app:
//
//	build                          restartRequired   dist after it
//	1  cold                        true              13 pages, widgets.css, 5.6 KB index.js
//	2  same process, NO change     false             0 pages, no widgets.css, 683 KB index.js
//	3  same process, rm web/dist   false             same as 2
//	4  same process, rm web/       Failure           -
//	5  fresh process               true              complete again
//
// So nothing done to dist/ from outside helps, and a fresh process always does.
// What does help is done before the build: client_source_keep.go puts back the
// client source the previous build deleted, and then the incremental build is
// complete (ako/mxcli#2150, measured on 11.16.0). The restart below is what is
// left when there is no kept source, or the bundle is incomplete all the same.
// The cost of one is a ~5s start plus a cold ~18s build per change,
// against a 4s reload that serves no pages — correct beats fast.
//
// The same process also keeps a theme error past its fix, in every shape
// (mendixlabs/mxcli#1577). Measured on 11.12.5 over the same API:
//
//	broken scss                 Failure  An error occurred while compiling Theme files
//	fixed scss, same process    Failure  CE6093 The theme could not be compiled, quoting the OLD error
//	again, same process         Failure  the same
//	fresh process               Success
//
// Running the bundled Dart Sass on the generated entry point at the second step
// compiles cleanly, so the project is fine and the error is process state.

// serveProcess is the part of *ServeServer the watch loop's recovery drives — a
// seam so the recovery is testable without an mxbuild.
type serveProcess interface {
	Build(BuildRequest) (*BuildResult, error)
	Restart() error
}

// serveRecovery runs the watch loop's builds, restarting the serve process and
// building once more when a build's outcome is one only a fresh process fixes.
type serveRecovery struct {
	serve     serveProcess
	deployDir string
	out       io.Writer

	// restartPending is set when a restart failed: the process it was meant to
	// replace is gone, so the next build starts one first instead of failing
	// against nothing on every later change.
	restartPending bool

	// themeFailed is set while the CURRENT serve process's last theme compile
	// failed. A theme failure then is not trustworthy: the process may be
	// reporting the earlier error rather than the source on disk.
	themeFailed bool

	// headless: nothing serves the client (the test runner), so a build that
	// succeeds with an incomplete web/dist is a good build and is not repeated.
	headless bool

	// keep holds the client source mxbuild deletes after each build and puts
	// it back before the next, so an incremental build bundles a complete
	// client (client_source_keep.go). Nil keeps nothing.
	keep *clientSourceKeep

	// confirmedErrors is the error signature a fresh process last confirmed
	// for a suspect incremental failure (see suspectIncrementalErrors). The same
	// errors again are the model's, not the process's, and are not rechecked
	// until a build passes.
	confirmedErrors string

	// editedDuringBuild is set when the project changed while the last build
	// ran (EditedDuringBuild): the next build goes to a fresh process.
	editedDuringBuild bool
}

// EditedDuringBuild tells the recovery that the project changed while the
// build that just finished ran, so the next build must not be an incremental
// one in the same process.
//
// mxbuild --serve takes the project as it is when a build ENDS to be what that
// build built, compared by content, although the build read it at its start. A
// change that landed in between is then never built by that process: the
// follow-up build succeeds and serves what the earlier build read — a page's
// old text in dist/pages, the old classes in project.jar — and answers
// restartRequired false even for an added attribute (measured on 11.17.0 over
// the /build API, ako/mxcli#3139, #3110; see
// serve_recovery_edit_during_build_test.go). Touching the changed file does
// not help; a fresh process builds it.
func (r *serveRecovery) EditedDuringBuild() { r.editedDuringBuild = true }

// incrementalScopeErrors are the error codes an INCREMENTAL serve build has
// been seen to report for a model that a full build of the same bytes accepts
// (ako/mxcli#2064, Mendix 11.16.0, three times in one session): CE0108
// "Variable 'X' is defined but not in scope at this location", on a variable a
// call creates and a decision after it uses. `docker check` reported 0 errors
// on the same model, and the next build on a fresh serve process applied it.
// Only codes seen doing this are listed: rechecking every failure would add a
// cold build (~25 s) to every genuine error.
var incrementalScopeErrors = map[string]bool{"CE0108": true}

// suspectIncrementalErrors reports whether a failed build carries an error the
// incremental build is known to report falsely.
func suspectIncrementalErrors(res *BuildResult) bool {
	for _, p := range res.Errors() {
		if incrementalScopeErrors[p.ErrorCode] {
			return true
		}
	}
	return false
}

// errorSignature identifies a build's errors: code, message and document each.
func errorSignature(res *BuildResult) string {
	if res == nil {
		return ""
	}
	var parts []string
	for _, p := range res.Errors() {
		doc := ""
		if len(p.Locations) > 0 {
			doc = p.Locations[0].Document
		}
		parts = append(parts, p.ErrorCode+"|"+p.Message+"|"+doc)
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

func (r *serveRecovery) Build(req BuildRequest) (*BuildResult, error) {
	freshProcess := r.restartPending
	if r.restartPending {
		fmt.Fprintln(r.out, "  starting mxbuild --serve (the last restart failed)...")
		if err := r.restart(); err != nil {
			return nil, err
		}
	}
	if r.editedDuringBuild {
		r.editedDuringBuild = false
		if !freshProcess {
			return r.rebuildAfterEdit(req)
		}
	}
	before, prebuilt := readPrebuiltBundle(r.deployDir)

	restored := r.keep.restore()
	res, err := r.buildKeeping(req)
	if err != nil {
		return res, err
	}
	if freshProcess && res.OK() {
		res.ColdRestart = true // the first build of the process just started
	}
	staleTheme := r.themeFailed && isThemeFailure(res)
	r.observe(res)

	if staleTheme {
		fmt.Fprintln(r.out, "  the theme error may be stale — mxbuild --serve keeps reporting its first Sass error "+
			"(CE6093) after the SCSS is fixed; restarting mxbuild --serve to compile the theme afresh...")
		// The fresh process's answer stands either way: a theme error it
		// reports is the source's own, and current.
		return r.rebuildFresh(req)
	}

	if res.OK() {
		r.confirmedErrors = ""
		if !prebuilt || r.headless {
			return res, nil
		}
		after, _ := readPrebuiltBundle(r.deployDir)
		lost := before.lostIn(after)
		if len(lost) == 0 {
			return res, nil
		}
		fmt.Fprintf(r.out, "  mxbuild --serve's incremental build left web/dist without %s "+
			"(this Mendix version bundles the client completely only in a serve process's first build); "+
			"restarting mxbuild --serve for a full build...\n", strings.Join(lost, " and "))
		r.wakeKeep()
		fresh, err := r.rebuildFresh(req)
		if err != nil || !fresh.OK() {
			return fresh, err
		}
		// A fresh process's first build reports restartRequired even for an
		// unchanged model (measured: true on every cold build), because it has
		// no previous build to compare with. The incremental build that just
		// succeeded does, and its model is the one the cold build rewrote
		// byte-for-byte; taking the cold answer would restart the runtime — and
		// drop every browser session — on every change.
		fresh.RestartRequired, fresh.ColdRestart = res.RestartRequired, false
		return fresh, nil
	}

	if !freshProcess && suspectIncrementalErrors(res) && errorSignature(res) != r.confirmedErrors {
		return r.recheckIncrementalErrors(req, res)
	}

	if restored > 0 && !freshProcess && len(res.Errors()) == 0 && isBundleFailure(res) {
		// The bundler failed on source the keep put back, and the model has no
		// error of its own: the kept source may be stale or a copy may be bad.
		// A cold build writes all of it again.
		fmt.Fprintln(r.out, "  the app bundle did not compile from the client source kept from earlier builds; "+
			"restarting mxbuild --serve for a full build...")
		return r.rebuildFresh(req)
	}

	if legacyClientBuildHint(r.deployDir, res.Message, string(res.Raw)) != "" {
		fmt.Fprintln(r.out, "  mxbuild --serve cannot build this change incrementally (it wants client source its "+
			"first build does not leave behind); restarting mxbuild --serve for a full build...")
		// No incremental build succeeded, so the cold build's restartRequired
		// is the only answer there is, and it is marked ColdRestart: a caller
		// that cannot restart the runtime must not read it as "an entity
		// changed".
		r.wakeKeep()
		return r.rebuildFresh(req)
	}
	return res, nil
}

// recheckIncrementalErrors builds the model once more on a fresh serve
// process, after an incremental build failed with an error it is known to
// report falsely. The fresh build's answer stands: a pass is applied, and a
// failure is the model's own and is remembered so the same errors are not
// rechecked on every save.
func (r *serveRecovery) recheckIncrementalErrors(req BuildRequest, incremental *BuildResult) (*BuildResult, error) {
	var codes []string
	seen := map[string]bool{}
	for _, p := range incremental.Errors() {
		if incrementalScopeErrors[p.ErrorCode] && !seen[p.ErrorCode] {
			seen[p.ErrorCode] = true
			codes = append(codes, p.ErrorCode)
		}
	}
	fmt.Fprintf(r.out, "  the incremental build reports %s, which mxbuild --serve has reported for a model a full build accepts; "+
		"restarting mxbuild --serve for a full build to check...\n", strings.Join(codes, ", "))
	// Say what it reported: the recheck may pass, and then these lines are the
	// only record of an error nobody can otherwise find (mendixlabs/mxcli#1874).
	for _, p := range incremental.Errors() {
		if incrementalScopeErrors[p.ErrorCode] {
			fmt.Fprintf(r.out, "    %s%s: %s\n", p.ErrorCode, problemWhere(p), p.Message)
		}
	}
	fresh, err := r.rebuildFresh(req)
	if err != nil || fresh == nil {
		return fresh, err
	}
	if fresh.OK() {
		fmt.Fprintln(r.out, "  the full build passed: the incremental build's errors were mxbuild --serve's own state, not the model's")
		return fresh, nil
	}
	r.confirmedErrors = errorSignature(fresh)
	fmt.Fprintln(r.out, "  the full build fails too: these errors are the model's")
	return fresh, nil
}

// rebuildFresh replaces the serve process and builds once on the new one. Its
// RestartRequired is a first build's, so it is marked ColdRestart; a caller
// that has an incremental answer replaces both.
func (r *serveRecovery) rebuildFresh(req BuildRequest) (*BuildResult, error) {
	if err := r.restart(); err != nil {
		return nil, err
	}
	// A cold build writes every client source file, so the keep starts over:
	// nothing of a document deleted since survives in it.
	r.keep.reset()
	res, err := r.buildKeeping(req)
	if err == nil {
		r.observe(res)
		if res != nil && res.OK() {
			res.ColdRestart = true
		}
	}
	return res, err
}

// rebuildAfterEdit builds on a fresh process after a change landed during the
// previous build (EditedDuringBuild). The result is applied as a restart: the
// old process's answer is wrong for exactly this change, and a fresh process's
// first build has nothing to compare with, so nobody can say a reload is
// enough. It costs a serve start, a cold build and a runtime restart — only
// for a change that overlapped a build.
func (r *serveRecovery) rebuildAfterEdit(req BuildRequest) (*BuildResult, error) {
	fmt.Fprintln(r.out, "  the project changed while the last build ran, and mxbuild --serve takes such a change as "+
		"built without building it; building on a fresh mxbuild --serve, and restarting the runtime...")
	res, err := r.rebuildFresh(req)
	if err == nil && res != nil && res.OK() {
		res.RestartRequired = true
	}
	return res, err
}

// wakeKeep turns on a keep that started dormant because this Mendix version
// was measured not to need one, when a build shows that it does after all.
func (r *serveRecovery) wakeKeep() {
	if r.keep.wake() {
		fmt.Fprintln(r.out, "  this Mendix version was expected to build incrementally without help and did not; "+
			"mxcli keeps the client source between builds from here on")
	}
}

// buildKeeping runs one build while the keep copies aside the client source
// that build writes and then deletes.
func (r *serveRecovery) buildKeeping(req BuildRequest) (*BuildResult, error) {
	watching := r.keep.active()
	stop := r.keep.watch()
	res, err := r.serve.Build(req)
	stop(err == nil && res != nil && res.OK())
	if watching && err == nil && webDirInUse(res) {
		// Windows refuses to delete a file or directory another process has
		// open, and the keep was reading web/ while mxbuild rebuilt it. The
		// keep is given up rather than raced again: builds go back to the full
		// rebuild per change, which is slow and always worked.
		fmt.Fprintln(r.out, "  deployment/web was in use while mxbuild rebuilt it; mxcli no longer keeps the client source "+
			"between builds in this run (changes take a full build again), and builds once more...")
		r.keep.disable()
		return r.serve.Build(req)
	}
	return res, err
}

// bundleCompileMessage is mxbuild's message when its bundler fails.
const bundleCompileMessage = "Compilation of the app bundle failed"

// isBundleFailure reports whether a failed build failed in the bundler.
func isBundleFailure(res *BuildResult) bool {
	return res != nil && !res.OK() &&
		(strings.Contains(res.Message, bundleCompileMessage) || strings.Contains(string(res.Raw), bundleCompileMessage))
}

func (r *serveRecovery) restart() error {
	r.themeFailed = false // whatever the old process held went with it
	if err := r.serve.Restart(); err != nil {
		r.restartPending = true
		return fmt.Errorf("restarting mxbuild --serve: %w", err)
	}
	r.restartPending = false
	return nil
}

// observe records what a build says about the current process's theme state.
// A non-theme failure leaves it as it was: the process still holds whatever it
// held.
func (r *serveRecovery) observe(res *BuildResult) {
	switch {
	case res == nil:
	case res.OK():
		r.themeFailed = false
	case isThemeFailure(res):
		r.themeFailed = true
	}
}

// themeCompileMessage is mxbuild's message for a theme that failed to compile
// in this build; CE6093 is the consistency error a later build reports for it.
const themeCompileMessage = "An error occurred while compiling Theme files"

// isThemeFailure reports whether a failed build failed on the theme.
func isThemeFailure(res *BuildResult) bool {
	if res == nil || res.OK() {
		return false
	}
	if strings.Contains(res.Message, themeCompileMessage) {
		return true
	}
	for _, p := range res.Errors() {
		if p.ErrorCode == "CE6093" || strings.Contains(p.Message, themeCompileMessage) {
			return true
		}
	}
	return false
}

// prebuiltBundle is what a prebuilt-shape web/dist holds that the incremental
// serve build loses.
type prebuiltBundle struct {
	pages      int  // page modules under dist/pages
	widgetsCSS bool // dist/widgets.css
}

// readPrebuiltBundle reads the bundle when the deployment is the prebuilt shape,
// and reports false for every other shape: in the rollup shape dist is written
// by mxcli's own bundler (recoverMissingPages' business), and the classic client
// has no dist at all.
func readPrebuiltBundle(deployDir string) (prebuiltBundle, bool) {
	if planWebClient(deployDir) != webClientPrebuilt {
		return prebuiltBundle{}, false
	}
	dist := filepath.Join(deployDir, "web", "dist")
	var b prebuiltBundle
	_ = filepath.WalkDir(filepath.Join(dist, "pages"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".js") {
			b.pages++
		}
		return nil
	})
	if fi, err := os.Stat(filepath.Join(dist, "widgets.css")); err == nil && !fi.IsDir() {
		b.widgetsCSS = true
	}
	return b, true
}

// lostIn names what the bundle had before a build and no longer has. Only a
// total loss counts: a change that deletes one page legitimately shrinks
// dist/pages, while every page vanishing at once is the incomplete bundle.
func (b prebuiltBundle) lostIn(after prebuiltBundle) []string {
	var lost []string
	if b.pages > 0 && after.pages == 0 {
		lost = append(lost, fmt.Sprintf("dist/pages (%d page modules)", b.pages))
	}
	if b.widgetsCSS && !after.widgetsCSS {
		lost = append(lost, "dist/widgets.css")
	}
	// widgets.css alone going is not this defect's signature — an app whose
	// last styled pluggable widget was just removed loses it legitimately.
	if b.pages == 0 || after.pages > 0 {
		return nil
	}
	return lost
}

// problemWhere is " at <document>" for a problem's first location, or "".
func problemWhere(p BuildProblem) string {
	for _, l := range p.Locations {
		switch {
		case l.Module != "" && l.Document != "":
			return " at " + l.Module + " " + l.Document
		case l.Document != "":
			return " at " + l.Document
		}
	}
	return ""
}
