// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#3221 (upstream mendixlabs/mxcli#2236): `mxcli git commit` took
// only -m, so a multi-line message written to a file had to go through the
// shell's $(cat …), which quotes poorly in PowerShell and in command lines an
// agent builds. -F/--file reads it from a file, or from stdin with -F -.
func runGitCommitCmd(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	resetCmdFlags(gitCommitCmd)
	t.Cleanup(func() { resetCmdFlags(gitCommitCmd); rootCmd.SetIn(nil) })
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetIn(strings.NewReader(stdin))
	rootCmd.SetArgs(append([]string{"git", "commit"}, args...))
	err := rootCmd.ExecuteContext(context.Background())
	return out.String(), err
}

func headMessage(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%B").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(string(out), "\n")
}

func TestGitCommit_MessageFromFile(t *testing.T) {
	const msg = "Subject line\n\nBody line 1\nBody line 2\n\nCo-Authored-By: A <a@example.com>"
	for _, tc := range []struct {
		name  string
		stdin string
		file  func(dir string) string
	}{
		{"file", "", func(dir string) string {
			p := filepath.Join(t.TempDir(), "msg.txt")
			if err := os.WriteFile(p, []byte(msg+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return p
		}},
		{"stdin", msg + "\n", func(string) string { return "-" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, mprPath := doctorNoteRepo(t)
			doctorEnv(t, dir)
			if err := os.WriteFile(filepath.Join(dir, "change.txt"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := runGitCommitCmd(t, tc.stdin, "-F", tc.file(dir), "-p", mprPath)
			if err != nil {
				t.Fatalf("commit -F: %v\n%s", err, out)
			}
			if got := headMessage(t, dir); got != msg {
				t.Errorf("commit message = %q, want %q", got, msg)
			}
			if !strings.Contains(out, `"Subject line"`) {
				t.Errorf("the report must name the subject line:\n%s", out)
			}
		})
	}
}

func TestGitCommit_MessageFlagsRefused(t *testing.T) {
	dir, mprPath := doctorNoteRepo(t)
	doctorEnv(t, dir)
	empty := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(empty, []byte(" \n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"both", []string{"-m", "x", "-F", empty}, "message"},
		{"neither", nil, "message"},
		{"empty file", []string{"-F", empty}, "empty"},
		{"missing file", []string{"-F", filepath.Join(dir, "nope.txt")}, "nope.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runGitCommitCmd(t, "", append(tc.args, "-p", mprPath)...)
			if err == nil {
				t.Fatalf("want an error\n%s", out)
			}
			if !strings.Contains(err.Error()+out, tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}
