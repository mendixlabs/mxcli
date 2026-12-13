// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// mendixlabs/mxcli#2118: with a relative -p — the form the generated
// CLAUDE.md shows — exec refused every write ("write journal: … is outside the
// project"). The durable journal records files relative to the project, and
// the writer handed it unit paths built from the relative -p, which cannot be
// made relative to the absolute project folder.

// runScriptAt runs script as `exec -p mprPath` does, from the working
// directory cwd, with mprPath as given (relative to cwd or not).
func runScriptAt(t *testing.T, cwd, mprPath, script string) error {
	t.Helper()
	t.Chdir(cwd)
	exec := executor.New(io.Discard)
	exec.SetBackendFactory(newBackendFactory())
	conn, _ := visitor.Build("connect local '" + visitor.QuoteString(mprPath) + "';")
	if err := exec.ExecuteProgram(conn); err != nil {
		exec.Close()
		t.Fatalf("connect: %v", err)
	}
	prog, errs := visitor.Build(script)
	if len(errs) > 0 {
		exec.Close()
		t.Fatalf("parse: %v", errs)
	}
	return runScriptAtomically(exec, prog, mprPath)
}

func TestExecWithARelativeProjectPath(t *testing.T) {
	for _, fx := range atomicFixtures {
		for _, from := range []string{"inside", "parent"} {
			t.Run(fx.name+"/"+from, func(t *testing.T) {
				dir := copyFixtureTree(t, fx.src)
				cwd, mpr := dir, fx.mpr
				if from == "parent" {
					cwd, mpr = filepath.Dir(dir), filepath.Join(filepath.Base(dir), fx.mpr)
				}
				before := hashTree(t, dir)

				// A failing script is rolled back, through the durable journal.
				err := runScriptAt(t, cwd, mpr, "create module Rel2118;\n"+
					"create persistent entity Rel2118.Thing (Name: String(100));\n"+
					"drop entity Rel2118.DoesNotExist;\n")
				if err == nil || !strings.Contains(err.Error(), "Nothing was written") {
					t.Fatalf("failing script: err = %v, want a rollback", err)
				}
				if diff := diffTrees(before, hashTree(t, dir)); diff != "" {
					t.Fatalf("the rollback left the project changed:\n%s", diff)
				}

				// A succeeding script is written.
				if err := runScriptAt(t, cwd, mpr, "create module Rel2118;\n"+
					"create persistent entity Rel2118.Thing (Name: String(100));\n"); err != nil {
					t.Fatalf("exec with -p %s: %v", mpr, err)
				}
				if diffTrees(before, hashTree(t, dir)) == "" {
					t.Fatal("a successful exec wrote nothing")
				}
			})
		}
	}
}
