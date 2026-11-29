// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
)

// ako/mxcli#2681: the commands that run mx on the user's project to write its
// model — the marketplace post-install repairs and `install
// --allow-format-change`'s module-import — took whatever mx the resolver found,
// another Mendix version's included, and `fix --mx` ran the PATH mx when the
// named folder held none.

func stubModelWriterMx(t *testing.T, mxPath, mxVersion string) {
	t.Helper()
	origResolve, origVersion := modelWriterResolveMx, modelWriterMxVersion
	t.Cleanup(func() { modelWriterResolveMx, modelWriterMxVersion = origResolve, origVersion })
	modelWriterResolveMx = func(string, string) (string, error) { return mxPath, nil }
	modelWriterMxVersion = func(string) string { return mxVersion }
}

func TestMxForModelWrite_RefusesAnotherRelease(t *testing.T) {
	stubModelWriterMx(t, "/usr/local/bin/mx", "11.6.3")
	_, err := mxForModelWrite("11.12.5")
	if err == nil {
		t.Fatal("another release's mx was accepted for writing an 11.12.5 model")
	}
	for _, want := range []string{"is Mendix 11.6.3, but the project is Mendix 11.12.5", "mxcli setup mxbuild --version 11.12.5"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal lacks %q: %v", want, err)
		}
	}
	stubModelWriterMx(t, "/usr/local/bin/mx", "")
	if _, err := mxForModelWrite("11.12.5"); err == nil || !strings.Contains(err.Error(), "cannot tell which Mendix version") {
		t.Errorf("an mx of unknown version was accepted: %v", err)
	}
	// Control: the project's release, build number aside.
	stubModelWriterMx(t, "/cache/11.12.5/mx", "11.12.5.1234")
	if got, err := mxForModelWrite("11.12.5"); err != nil || got != "/cache/11.12.5/mx" {
		t.Errorf("the project's own release was refused: %q, %v", got, err)
	}
}

// The repairs are skipped, with the manual commands, rather than run by
// another version's mx.
func TestPostInstallRepairs_SkippedForAnotherReleasesMx(t *testing.T) {
	stubModelWriterMx(t, "/usr/local/bin/mx", "11.6.3")
	origRun := postInstallRunTool
	t.Cleanup(func() { postInstallRunTool = origRun })
	ran := 0
	postInstallRunTool = func(_, _, _ string, _, _ io.Writer) (*docker.HarvestResult, error) {
		ran++
		return nil, nil
	}
	var out bytes.Buffer
	runPostInstallRepairs(&out, &out, "/p/app.mpr", "11.12.5", moduleRepairs)
	if ran != 0 {
		t.Errorf("a repair ran %d time(s) with another release's mx", ran)
	}
	for _, want := range []string{"is Mendix 11.6.3, but the project is Mendix 11.12.5", "post-install repairs did not run", "mxcli fix widgets -p /p/app.mpr"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

// `fix --mx <folder>` runs only an mx that folder holds.
func TestFixOverrideMx_MustHoldAnMx(t *testing.T) {
	empty := t.TempDir()
	stubModelWriterMx(t, "/usr/local/bin/mx", "11.12.5")
	if _, err := fixOverrideMx(empty, "11.12.5"); err == nil || !strings.Contains(err.Error(), "no mx in "+empty) {
		t.Errorf("want a refusal naming %s, got %v", empty, err)
	}
	// Control: an mx under the named folder is used.
	dir := t.TempDir()
	mx := filepath.Join(dir, "modeler", "mx")
	if err := os.MkdirAll(filepath.Dir(mx), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mx, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	stubModelWriterMx(t, mx, "11.12.5")
	if got, err := fixOverrideMx(dir, "11.12.5"); err != nil || got != mx {
		t.Errorf("an mx under --mx was refused: %q, %v", got, err)
	}
}
