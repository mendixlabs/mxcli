// SPDX-License-Identifier: Apache-2.0

package marketplace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// ako/mxcli#641 (split out of #602): `marketplace install` and `update` wrote the
// module into the model and only then extracted the package's bundled files. A
// failure during extraction — a refused entry, a permission error, a full disk —
// exited 1 with the module already in the model and none of its files on disk.
// `mx check` reported 0 errors and a build succeeded, and a re-install declined
// with "already installed", so nothing flagged or repaired the state.
//
// The fix makes the model change the commit point: the files are extracted
// first, and a failed extraction puts back every file it touched, so the
// project is exactly as it was.

// payloadMpk is a package with more than one bundled file, so a failure on the
// second write has a first write to undo.
func payloadMpk(t *testing.T) string {
	t.Helper()
	return buildMPK(t, map[string]string{
		"javasource/administration/actions/A.java": "class A {}",
		"javasource/administration/actions/B.java": "class B {}",
		"themesource/administration/web/main.scss": "// styling",
	})
}

// failNthWrite makes the Nth bundled-file write fail, as a full disk would, and
// restores the real writer when the test ends.
func failNthWrite(t *testing.T, n int) {
	t.Helper()
	real := writePackageFile
	calls := 0
	writePackageFile = func(name string, data []byte, perm os.FileMode) error {
		calls++
		if calls == n {
			return errors.New("injected: no space left on device")
		}
		return real(name, data, perm)
	}
	t.Cleanup(func() { writePackageFile = real })
}

func hasModule(t *testing.T, mprPath, name string) bool {
	t.Helper()
	for _, m := range listFixtureModules(t, mprPath) {
		if m.name == name {
			return true
		}
	}
	return false
}

func TestPerformInstall_FailedExtractionLeavesTheProjectUntouched(t *testing.T) {
	target := copyFixture(t)
	execMDL(t, target, "drop module Administration;")
	before := projectDigest(t, target)

	failNthWrite(t, 2)
	_, err := PerformInstall(target, copyFixture(t), payloadMpk(t), "Administration",
		"4.3.2", "00000000-0000-0000-0000-000000000000", testBackend)
	if err == nil {
		t.Fatal("PerformInstall succeeded with an extraction that failed")
	}
	// Digest before reading the model back: opening a project refreshes the
	// derived caches under .mxcli/.
	if after := projectDigest(t, target); after != before {
		t.Fatalf("a failed install changed the project:\n%s", digestDiff(before, after))
	}
	if hasModule(t, target, "Administration") {
		t.Fatalf("the model lists the module after its files failed to install (%v)", err)
	}
}

// The control: the same install without the injected failure does land, so the
// test above is not passing because the install never works.
func TestPerformInstall_ExtractionControl(t *testing.T) {
	target := copyFixture(t)
	execMDL(t, target, "drop module Administration;")

	res, err := PerformInstall(target, copyFixture(t), payloadMpk(t), "Administration",
		"4.3.2", "00000000-0000-0000-0000-000000000000", testBackend)
	if err != nil {
		t.Fatalf("PerformInstall: %v", err)
	}
	if !hasModule(t, target, "Administration") {
		t.Fatal("the model does not list the installed module")
	}
	if len(res.FilesInstalled) != 3 {
		t.Errorf("FilesInstalled = %v, want the 3 bundled files", res.FilesInstalled)
	}
}

func TestPerformUpdate_FailedExtractionLeavesTheOldVersion(t *testing.T) {
	target := copyFixture(t)
	// The project already has an older copy of one bundled file: a failed
	// update must leave that copy, not the new one and not nothing.
	old := filepath.Join(filepath.Dir(target), "javasource", "administration", "actions", "A.java")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("class A { /* 4.3.2 */ }"), 0o644); err != nil {
		t.Fatal(err)
	}
	versionBefore := moduleVersion(t, target, "Administration")
	before := projectDigest(t, target)

	failNthWrite(t, 2)
	_, err := PerformUpdate(target, copyFixture(t), payloadMpk(t), "Administration",
		"4.3.2", "9.9.9", "11111111-1111-1111-1111-111111111111", testBackend)
	if err == nil {
		t.Fatal("PerformUpdate succeeded with an extraction that failed")
	}
	if !errors.Is(err, ErrUpdateNotStarted) {
		t.Errorf("the error should say nothing was changed, got: %v", err)
	}
	if after := projectDigest(t, target); after != before {
		t.Fatalf("a failed update changed the project:\n%s", digestDiff(before, after))
	}
	if got := moduleVersion(t, target, "Administration"); got != versionBefore {
		t.Errorf("module version is %q after a failed update, want the old %q", got, versionBefore)
	}
}

func TestPerformUpdate_ExtractionControl(t *testing.T) {
	target := copyFixture(t)
	if _, err := PerformUpdate(target, copyFixture(t), payloadMpk(t), "Administration",
		"4.3.2", "9.9.9", "11111111-1111-1111-1111-111111111111", testBackend); err != nil {
		t.Fatalf("PerformUpdate: %v", err)
	}
	if got := moduleVersion(t, target, "Administration"); got != "9.9.9" {
		t.Errorf("module version is %q after the update, want 9.9.9", got)
	}
}

// A refused entry is the failure #602 actually hit. Whatever order the archive
// lists its entries in, nothing may be written before the refusal.
func TestInstallPackageFiles_RefusedEntryWritesNothing(t *testing.T) {
	dir := t.TempDir()
	mpk := buildMPK(t, map[string]string{
		"javasource/a/A.java": "class A {}",
		"javasource/a/B.java": "class B {}",
		"../evil.txt":         "x",
	})
	if _, _, err := InstallPackageFiles(mpk, dir); err == nil {
		t.Fatal("InstallPackageFiles accepted a traversal entry")
	}
	if _, err := os.Stat(filepath.Join(dir, "javasource")); !os.IsNotExist(err) {
		t.Fatalf("files were written before the refusal (stat javasource: %v)", err)
	}
}

// A write that fails partway puts back what it replaced and removes what it
// created, including the directories it had to make.
func TestInstallPackageFiles_FailedWriteRestoresTheProject(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "javasource", "administration", "actions", "A.java")
	if err := os.MkdirAll(filepath.Dir(keep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keep, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}

	for n := 1; n <= 3; n++ {
		t.Run(fmt.Sprintf("write %d fails", n), func(t *testing.T) {
			failNthWrite(t, n)
			if _, _, err := InstallPackageFiles(payloadMpk(t), dir); err == nil {
				t.Fatal("InstallPackageFiles succeeded with a failed write")
			}
			if b, err := os.ReadFile(keep); err != nil || string(b) != "original" {
				t.Fatalf("the project's own A.java was not restored: %q, %v", b, err)
			}
			for _, gone := range []string{
				filepath.Join(dir, "javasource", "administration", "actions", "B.java"),
				filepath.Join(dir, "themesource"),
			} {
				if _, err := os.Stat(gone); !os.IsNotExist(err) {
					t.Errorf("%s was left behind (%v)", strings.TrimPrefix(gone, dir), err)
				}
			}
		})
	}
}

func moduleVersion(t *testing.T, mprPath, name string) string {
	t.Helper()
	for _, m := range listFixtureModules(t, mprPath) {
		if m.name == name {
			return m.version
		}
	}
	t.Fatalf("no module %s", name)
	return ""
}

// digestDiff names the files two projectDigests disagree on.
func digestDiff(before, after string) string {
	in := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, l := range strings.Split(s, "\n") {
			m[l] = true
		}
		return m
	}
	b, a := in(before), in(after)
	var out []string
	for l := range b {
		if !a[l] {
			out = append(out, "- "+l)
		}
	}
	for l := range a {
		if !b[l] {
			out = append(out, "+ "+l)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}
