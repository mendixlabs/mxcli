// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// ako/mxcli#2829: exec's write journal covered the model only. A code action's
// generated source — javasource/<module>/actions/X.java,
// javascriptsource/<module>/actions/X.js — was written, renamed, moved and
// deleted beside it, so a rolled-back run left a .java with no action, kept a
// body edit whose action was put back, or lost a dropped action's source for
// good, while exec said "the project is as it was before exec".

// sourceTree is every file and directory under root: a file maps to its
// contents, a directory to "<dir>".
func sourceTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			tree[filepath.ToSlash(rel)] = "<dir>"
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		tree[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func treeDiff(before, after map[string]string) string {
	var out []string
	for k, v := range before {
		if w, ok := after[k]; !ok {
			out = append(out, "missing: "+k)
		} else if w != v {
			out = append(out, "changed: "+k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			out = append(out, "left behind: "+k)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func TestRollbackRestoresCodeActionSource(t *testing.T) {
	root := t.TempDir()
	// What a project already holds: an action of each kind to change, rename,
	// move and drop.
	writeFile(t, filepath.Join(root, "javasource", "sales", "actions", "JA_Keep.java"), "package sales.actions;\n// BEGIN USER CODE\nold\n// END USER CODE\n")
	writeFile(t, filepath.Join(root, "javasource", "sales", "actions", "JA_Rename.java"), "package sales.actions;\npublic class JA_Rename {}\n")
	writeFile(t, filepath.Join(root, "javasource", "sales", "actions", "JA_Move.java"), "package sales.actions;\npublic class JA_Move {}\n")
	writeFile(t, filepath.Join(root, "javasource", "sales", "actions", "JA_Drop.java"), "package sales.actions;\npublic class JA_Drop {}\n")
	writeFile(t, filepath.Join(root, "javascriptsource", "sales", "actions", "JS_Rename.js"), "export async function JS_Rename() {}\n")
	writeFile(t, filepath.Join(root, "javascriptsource", "sales", "actions", "JS_Move.js"), "export async function JS_Move() {}\n")
	writeFile(t, filepath.Join(root, "javascriptsource", "sales", "actions", "JS_Drop.js"), "export async function JS_Drop() {}\n")
	before := sourceTree(t, root)

	j, err := mmpr.BeginJournal()
	if err != nil {
		t.Fatal(err)
	}
	b := &Backend{path: filepath.Join(root, "App.mpr")}
	steps := []struct {
		name string
		run  func() error
	}{
		{"new java action in a new module folder", func() error {
			return b.WriteJavaSourceFile("Billing", "JA_New", `return "new";`, nil, nil, nil, nil, "")
		}},
		{"changed java body", func() error {
			return b.WriteJavaSourceFile("Sales", "JA_Keep", `return "edited";`, nil, nil, nil, nil, "")
		}},
		{"renamed java action", func() error { return b.RenameJavaSourceFile("Sales", "JA_Rename", "JA_Renamed") }},
		{"java action moved to a new module", func() error {
			_, err := b.MoveJavaSourceFile("Sales", "Archive", "JA_Move")
			return err
		}},
		{"dropped java action", func() error { return b.DeleteJavaSourceFile("Sales", "JA_Drop") }},
		{"new javascript action", func() error {
			return b.WriteJavaScriptSourceFile("Billing", "JS_New", "return 1;", nil, nil)
		}},
		{"renamed javascript action", func() error { return b.RenameJavaScriptSourceFile("Sales", "JS_Rename", "JS_Renamed") }},
		{"javascript action moved to a new module", func() error {
			_, err := b.MoveJavaScriptSourceFile("Sales", "Archive", "JS_Move")
			return err
		}},
		{"dropped javascript action", func() error { return b.DeleteJavaScriptSourceFile("Sales", "JS_Drop") }},
	}
	for _, s := range steps {
		if err := s.run(); err != nil {
			j.Rollback()
			t.Fatalf("%s: %v", s.name, err)
		}
	}
	if d := treeDiff(before, sourceTree(t, root)); d == "" {
		j.Rollback()
		t.Fatal("the steps changed nothing on disk; the test proves nothing")
	}

	if !j.Touched() {
		t.Error("the journal recorded none of the source changes, so exec would not even try to roll them back")
	}
	if err := j.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if d := treeDiff(before, sourceTree(t, root)); d != "" {
		t.Errorf("after rollback the source tree is not as before:\n%s", d)
	}
}

// Without a journal the writers behave as before: nothing is recorded, nothing
// is refused.
func TestCodeActionSourceWritesWithoutAJournal(t *testing.T) {
	root := t.TempDir()
	b := &Backend{path: filepath.Join(root, "App.mpr")}
	if err := b.WriteJavaSourceFile("Billing", "JA_New", `return "new";`, nil, nil, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "javasource", "billing", "actions", "JA_New.java")); err != nil {
		t.Errorf("the source was not written: %v", err)
	}
}
