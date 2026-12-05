// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"path/filepath"
	"testing"

	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// ako/mxcli#2848: DROP MODULE removes the module's themesource, javasource and
// javascriptsource folders with os.RemoveAll, outside the write journal, so a
// rolled-back run brought the module back without its source.
func TestRollbackRestoresTheModuleSourceFolders(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "themesource", "sales", "web", "main.scss"), "// theme\n")
	writeFile(t, filepath.Join(root, "themesource", "sales", "settings.json"), "{}\n")
	writeFile(t, filepath.Join(root, "javasource", "sales", "actions", "JA_Do.java"), "package sales.actions;\n")
	writeFile(t, filepath.Join(root, "javascriptsource", "Sales", "actions", "JS_Do.js"), "export async function JS_Do() {}\n")
	writeFile(t, filepath.Join(root, "javasource", "other", "actions", "JA_Keep.java"), "package other.actions;\n")
	before := sourceTree(t, root)

	j, err := mmpr.BeginJournal()
	if err != nil {
		t.Fatal(err)
	}
	b := &Backend{path: filepath.Join(root, "App.mpr")}
	if err := b.removeModuleSourceDirs("Sales"); err != nil {
		j.Rollback()
		t.Fatal(err)
	}
	// The control: the folders really are gone before the rollback.
	if d := treeDiff(before, sourceTree(t, root)); d == "" {
		j.Rollback()
		t.Fatal("removeModuleSourceDirs removed nothing; the test proves nothing")
	}
	if err := j.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if d := treeDiff(before, sourceTree(t, root)); d != "" {
		t.Errorf("after rollback the module's source is not as before:\n%s", d)
	}
}
