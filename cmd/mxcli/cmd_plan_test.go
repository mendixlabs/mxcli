// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `mxcli plan` ends in os.Exit, so these run the real main() in a child process
// (runMainStreams / TestRunMainHelper) and read the exit status and both streams.
// Exit status: 0 nothing to report, 1 a CONFLICT, 2 usage or parse error, 3 with
// --strict when a statement is not modelled.

func writePlanScripts(t *testing.T, bodies ...string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for i, b := range bodies {
		p := filepath.Join(dir, string(rune('a'+i))+".mdl")
		if err := os.WriteFile(p, []byte("mdl 1;\n"+b+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return dir, paths
}

func TestPlanCommandExitCodes(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns mxcli")
	}
	const (
		entA     = `create persistent entity MyModule.Customer ("Name": String(10));`
		entB     = `create persistent entity MyModule.Order ("Number": String(10));`
		entA2    = `create persistent entity MyModule.Customer ("Email": String(10));`
		sweep    = `alter entities add attribute Note: String(10);`
		badParse = `this is not mdl at all ((`
	)
	cases := []struct {
		name      string
		flags     []string
		scripts   []string
		wantCode  int
		wantOut   []string
		wantNoOut []string
		wantErr   string
	}{
		{"disjoint scripts exit 0", nil, []string{entA, entB}, 0,
			[]string{"== what each script touches", "== findings", "none: the scripts compose in any order"}, nil, ""},
		{"a conflict exits 1", nil, []string{entA, entA2}, 1,
			[]string{"CONFLICT", "both create the same element"}, nil, ""},
		{"a conflict exits 1 with --findings-only", []string{"--findings-only"}, []string{entA, entA2}, 1,
			[]string{"== findings", "CONFLICT"}, []string{"== what each script touches"}, ""},
		{"--findings-only on a clean run exits 0", []string{"--findings-only"}, []string{entA, entB}, 0,
			[]string{"== findings", "none: the scripts compose"}, []string{"== what each script touches"}, ""},
		{"unmodelled statement without --strict exits 0", nil, []string{sweep, entA}, 0,
			[]string{"not modelled: 1 statement(s)"}, nil, ""},
		{"unmodelled statement with --strict exits 3", []string{"--strict"}, []string{sweep, entA}, 3,
			[]string{"not modelled: 1 statement(s)"}, nil, ""},
		{"--strict on a fully modelled run exits 0", []string{"--strict"}, []string{entA, entB}, 0,
			nil, []string{"not modelled"}, ""},
		{"a conflict wins over --strict", []string{"--strict"}, []string{entA + "\n" + sweep, entA2}, 1,
			[]string{"CONFLICT", "not modelled"}, nil, ""},
		{"a parse error exits 2", nil, []string{entA, badParse}, 2,
			nil, nil, "parse error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, paths := writePlanScripts(t, c.scripts...)
			res := runMainStreams(t, dir, append(append([]string{"plan"}, c.flags...), paths...)...)
			if res.exitCode != c.wantCode {
				t.Fatalf("exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", res.exitCode, c.wantCode, res.stdout, res.stderr)
			}
			for _, w := range c.wantOut {
				if !strings.Contains(res.stdout, w) {
					t.Errorf("stdout lacks %q:\n%s", w, res.stdout)
				}
			}
			for _, w := range c.wantNoOut {
				if strings.Contains(res.stdout, w) {
					t.Errorf("stdout has %q:\n%s", w, res.stdout)
				}
			}
			if c.wantErr != "" && !strings.Contains(res.stderr, c.wantErr) {
				t.Errorf("stderr lacks %q:\n%s", c.wantErr, res.stderr)
			}
		})
	}

	t.Run("fewer than two scripts exits 2", func(t *testing.T) {
		dir, paths := writePlanScripts(t, entA)
		res := runMainStreams(t, dir, "plan", paths[0])
		if res.exitCode != 2 || !strings.Contains(res.stderr, "at least two scripts") {
			t.Fatalf("exit = %d, stderr = %q, want 2 and the usage error", res.exitCode, res.stderr)
		}
		res = runMainStreams(t, dir, "plan")
		if res.exitCode != 2 {
			t.Fatalf("no arguments: exit = %d, want 2", res.exitCode)
		}
	})
	t.Run("a missing file exits 2", func(t *testing.T) {
		dir, paths := writePlanScripts(t, entA)
		res := runMainStreams(t, dir, "plan", paths[0], filepath.Join(dir, "missing.mdl"))
		if res.exitCode != 2 || !strings.Contains(res.stderr, "read ") {
			t.Fatalf("exit = %d, stderr = %q, want 2 and a read error", res.exitCode, res.stderr)
		}
	})
}
