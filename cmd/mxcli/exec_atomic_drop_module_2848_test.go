// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#2848: a failed exec rolled back a DROP MODULE in the model but not
// the module's source folders, which stayed deleted.
func TestExecRollsBackDropModuleSourceFolders(t *testing.T) {
	for _, fx := range atomicFixtures {
		t.Run(fx.name, func(t *testing.T) {
			dir := copyFixtureTree(t, fx.src)
			mpr := filepath.Join(dir, fx.mpr)
			// A module with a Java action, so it has source folders to remove.
			if err := runScriptOn(t, mpr, "create module Drop2848;\n"+
				"create java action Drop2848.JA_Hello() returns String as $$\nreturn \"hi\";\n$$;\n"); err != nil {
				t.Fatalf("setup: %v", err)
			}
			src := filepath.Join(dir, "javasource", "drop2848", "actions", "JA_Hello.java")
			if _, err := os.Stat(src); err != nil {
				t.Fatalf("setup wrote no source: %v", err)
			}
			before := hashTree(t, dir)

			err := runScriptOn(t, mpr, "drop module Drop2848;\ndrop entity Drop2848x.DoesNotExist;\n")
			if err == nil || !strings.Contains(err.Error(), "Nothing was written") {
				t.Fatalf("the script's last statement fails; got %v", err)
			}
			if diff := diffTrees(before, hashTree(t, dir)); diff != "" {
				t.Errorf("a failed exec left the project changed:\n%s", diff)
			}
		})
	}
}

// THE CONTROL: the same drop on its own removes the module's source folder, so
// the test above does not pass because the drop never touches it.
func TestExecDropModuleRemovesTheSourceFolder(t *testing.T) {
	fx := atomicFixtures[len(atomicFixtures)-1]
	dir := copyFixtureTree(t, fx.src)
	mpr := filepath.Join(dir, fx.mpr)
	if err := runScriptOn(t, mpr, "create module Drop2848;\n"+
		"create java action Drop2848.JA_Hello() returns String as $$\nreturn \"hi\";\n$$;\n"); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := runScriptOn(t, mpr, "drop module Drop2848;\n"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "javasource", "drop2848")); !os.IsNotExist(err) {
		t.Errorf("the module's javasource folder is still there (stat err %v)", err)
	}
}
