// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#3176 (mendixlabs/mxcli#2211): `init --sync-skills` refreshed the
// skills and lint rules and left .claude/commands/ as an older mxcli wrote it —
// a stale command kept its old syntax, a deleted one stayed deleted, a new one
// never arrived. Commands now follow the lint rules' policy (#1615).
func TestSyncProjectTooling_SyncsBundledCommands_Issue3176(t *testing.T) {
	dir := newSyncProject(t)
	cmds := filepath.Join(dir, ".claude", "commands")
	old, err := os.ReadFile(filepath.Join("testdata", "commands", "check-script.2026-10-01.md"))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := commandsFS.ReadFile("commands/check-script.md")
	if bytes.Equal(old, want) {
		t.Fatal("control: the fixture should be an older version than this binary's")
	}
	mustWrite(t, filepath.Join(cmds, "check-script.md"), string(old))           // a version mxcli shipped
	mustWrite(t, filepath.Join(cmds, "explore.md"), "OUR OWN EXPLORE\n")        // the project's edit
	mustWrite(t, filepath.Join(cmds, "team-deploy.md"), "the team's command\n") // not a bundled name
	// create-crud.md is missing: deleted, or added after this project's mxcli.

	res, err := syncProjectTooling(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, filepath.Join(cmds, "check-script.md")); got != string(want) {
		t.Error("a shipped version of check-script.md was not refreshed")
	}
	if _, err := os.Stat(filepath.Join(cmds, "create-crud.md")); err != nil {
		t.Error("a missing bundled command was not restored")
	}
	if got := mustRead(t, filepath.Join(cmds, "explore.md")); got != "OUR OWN EXPLORE\n" {
		t.Error("an edited bundled command was overwritten")
	}
	if got := mustRead(t, filepath.Join(cmds, "team-deploy.md")); got != "the team's command\n" {
		t.Error("the project's own command was touched")
	}
	written := strings.Join(res.Commands, ",")
	if !strings.Contains(written, ".claude/commands/check-script.md") || !strings.Contains(written, ".claude/commands/create-crud.md") {
		t.Errorf("Commands = %v", res.Commands)
	}
	if strings.Join(res.CommandsKept, ",") != ".claude/commands/explore.md" {
		t.Errorf("CommandsKept = %v", res.CommandsKept)
	}
	var out bytes.Buffer
	reportToolingSync(&out, &out, res)
	if !strings.Contains(out.String(), "bundled command(s)") || !strings.Contains(out.String(), "Kept 1 edited bundled command") {
		t.Errorf("report does not mention the commands:\n%s", out.String())
	}

	// A second sync has nothing left to do.
	res2, err := syncProjectTooling(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Commands) != 0 {
		t.Errorf("second sync rewrote %v", res2.Commands)
	}
}

// Without a tool folder there is no command directory to sync into.
func TestSyncProjectTooling_NoToolFolderNoCommands_Issue3176(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Bare")
	mustWrite(t, filepath.Join(dir, "Bare.mpr"), "")
	if _, err := syncProjectTooling(dir); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{".claude", ".opencode"} {
		if _, err := os.Stat(filepath.Join(dir, tool, "commands")); err == nil {
			t.Errorf("%s/commands was created in a project without %s", tool, tool)
		}
	}
}

func TestShippedCommandHashes_CoverEmbeddedCommands(t *testing.T) {
	names, err := bundledCommandNames()
	if err != nil || len(names) == 0 {
		t.Fatalf("no bundled commands: %v", err)
	}
	shipped := shippedCommandHashes()
	for _, name := range names {
		content, _ := commandsFS.ReadFile("commands/" + name)
		if h := lintRuleHash(content); !shipped[name][h] {
			t.Errorf("%s: this version is not in cmd/mxcli/%s; append the line\n%s  %s",
				name, shippedCommandsFile, h, name)
		}
	}
}
