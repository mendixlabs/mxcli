// SPDX-License-Identifier: Apache-2.0

package marketplace

import (
	"os"
	"path/filepath"
	"testing"
)

// ako/mxcli#3311 (upstream mendixlabs/mxcli#2252): since #641 the update wrote
// the new version's bundled files before it dropped the installed module, and
// DROP MODULE removes the module's themesource, javasource and javascriptsource
// folders. So every file the new version ships under those folders was written
// and then deleted, while the update reported them installed and exited 0.
// Nanoflow Commons 7.4.2 -> 8.0.1 lost all 741 of its JavaScript files.
func TestPerformUpdate_KeepsTheNewVersionsBundledFiles(t *testing.T) {
	target := copyFixture(t)
	projectDir := filepath.Dir(target)

	// A file only the old version had: the drop is still what clears it.
	stale := filepath.Join(projectDir, "javasource", "administration", "actions", "Old.java")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("class Old {}"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := PerformUpdate(target, copyFixture(t), payloadMpk(t), "Administration",
		"4.3.2", "9.9.9", "11111111-1111-1111-1111-111111111111", testBackend)
	if err != nil {
		t.Fatalf("PerformUpdate: %v", err)
	}
	if len(res.FilesInstalled) != 3 {
		t.Errorf("FilesInstalled = %v, want the 3 bundled files", res.FilesInstalled)
	}
	for rel, want := range map[string]string{
		"javasource/administration/actions/A.java": "class A {}",
		"javasource/administration/actions/B.java": "class B {}",
		"themesource/administration/web/main.scss": "// styling",
	} {
		got, err := os.ReadFile(filepath.Join(projectDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("%s is missing after the update, which reported it installed: %v", rel, err)
			continue
		}
		if string(got) != want {
			t.Errorf("%s = %q, want the package's %q", rel, got, want)
		}
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the old version's Old.java survived the update (%v)", err)
	}
	// Nothing the update staged is left in the project.
	entries, _ := os.ReadDir(projectDir)
	for _, e := range entries {
		if matched, _ := filepath.Match(stagingDirPattern, e.Name()); matched {
			t.Errorf("staging folder %s was left in the project", e.Name())
		}
	}
}
