// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mendixlabs/mxcli/internal/testutil"
)

// ako/mxcli#2681: an installed or cached mx of exactly the requested version is
// taken before an mx on PATH. PATH came first, so another version's mx there
// won over the project's own, and every caller that checked the version after
// the fact refused although the right mx was installed.
func TestResolveMxForVersion_ExactInstallBeatsPath(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	setTestApplicationsDir(t, t.TempDir())
	pathDir := t.TempDir()
	onPath := filepath.Join(pathDir, mxBinaryName())
	if err := os.WriteFile(onPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", pathDir)
	cached := filepath.Join(home, ".mxcli", "mxbuild", "11.9.0", "modeler", mxBinaryName())
	if err := os.MkdirAll(filepath.Dir(cached), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cached, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveMxForVersion("", "11.9.0")
	if err != nil || got != cached {
		t.Errorf("ResolveMxForVersion(11.9.0) = %q, %v; want the cached exact version %s, not the PATH mx", got, err, cached)
	}
	// Control: with no exact install, PATH still comes before the other fallbacks.
	got, err = ResolveMxForVersion("", "12.0.0")
	if err != nil || got != onPath {
		t.Errorf("ResolveMxForVersion(12.0.0) = %q, %v; want the PATH mx %s", got, err, onPath)
	}
}
