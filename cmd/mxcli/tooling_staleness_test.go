// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// syncedProject is a Claude Code project a current mxcli synced, with a stamp
// naming a different (older) mxcli, so the staleness check does not take its
// "stamp is current" shortcut.
func syncedProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{".claude/lint-rules", ".claude/commands"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := syncProjectTooling(dir); err != nil {
		t.Fatal(err)
	}
	s := readToolingStamp(dir)
	s.Version = "v0.1.0"
	putStamp(t, dir, *s)
	return dir
}

func TestToolingStaleness_CurrentProjectIsSilent(t *testing.T) {
	dir := syncedProject(t)
	if s := checkToolingStaleness(dir); !s.empty() {
		t.Fatalf("a current project is reported stale: %+v", s)
	}
}

// ako/mxcli#3212, third instance: a stale orphaned_elements.star hid a fix.
// The notice names the rule.
func TestToolingStaleness_NamesStaleBundledLintRule(t *testing.T) {
	dir := syncedProject(t)
	writeFile(t, filepath.Join(dir, ".claude", "lint-rules", exampleRule), v0270ExampleRule(t))

	s := checkToolingStaleness(dir)
	if !slices.Equal(s.LintRules, []string{exampleRule}) {
		t.Fatalf("LintRules = %v, want [%s]", s.LintRules, exampleRule)
	}
	var out bytes.Buffer
	writeToolingStalenessNotice(&out, s)
	for _, want := range []string{exampleRule, "mxcli init --sync-skills"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("notice lacks %q:\n%s", want, out.String())
		}
	}
}

func TestToolingStaleness_NamesStaleSkillFile(t *testing.T) {
	dir := syncedProject(t)
	name := embeddedSkillNames(t)[0]
	rel := name + "/SKILL.md"
	old := []byte("# as an older mxcli shipped it\n")
	markShipped(t, rel, old)
	writeFile(t, filepath.Join(dir, ".claude", "skills", filepath.FromSlash(rel)), old)

	s := checkToolingStaleness(dir)
	if !slices.Equal(s.SkillFiles, []string{rel}) {
		t.Fatalf("SkillFiles = %v, want [%s]", s.SkillFiles, rel)
	}
}

// What the project made its own is not stale: the sync would keep it, so a
// notice about it could never be cleared.
func TestToolingStaleness_IgnoresEditedMovedAndDeleted(t *testing.T) {
	dir := syncedProject(t)
	names := embeddedSkillNames(t)
	skills := filepath.Join(dir, ".claude", "skills")

	edited := filepath.Join(skills, names[0], "SKILL.md")
	writeFile(t, edited, append(readFile(t, edited), []byte("\nours\n")...))
	if err := os.RemoveAll(filepath.Join(skills, names[1])); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(skills, names[2]), filepath.Join(dir, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	rule := filepath.Join(dir, ".claude", "lint-rules", exampleRule)
	writeFile(t, rule, append(readFile(t, rule), []byte("\n# ours\n")...))

	if s := checkToolingStaleness(dir); !s.empty() {
		t.Fatalf("customisations reported as stale: %+v", s)
	}
}

func TestToolingStaleness_NamesSkillNewToProject(t *testing.T) {
	dir := syncedProject(t)
	name := embeddedSkillNames(t)[0]
	s := readToolingStamp(dir)
	s.Skills = slices.DeleteFunc(slices.Clone(s.Skills), func(n string) bool { return n == name })
	putStamp(t, dir, *s)
	for _, d := range []string{".claude", ".ai-context"} {
		if err := os.RemoveAll(filepath.Join(dir, d, "skills", name)); err != nil {
			t.Fatal(err)
		}
	}

	got := checkToolingStaleness(dir)
	if !slices.Equal(got.NewSkills, []string{name}) {
		t.Fatalf("NewSkills = %v, want [%s]", got.NewSkills, name)
	}
}

// The check is a dry run: it must not write what it reports.
func TestToolingStaleness_WritesNothing(t *testing.T) {
	dir := syncedProject(t)
	rule := filepath.Join(dir, ".claude", "lint-rules", exampleRule)
	writeFile(t, rule, v0270ExampleRule(t))
	_ = checkToolingStaleness(dir)
	if !bytes.Equal(readFile(t, rule), v0270ExampleRule(t)) {
		t.Fatal("the staleness check rewrote a rule")
	}
}

func TestToolingStaleness_NoToolingIsSilent(t *testing.T) {
	if s := checkToolingStaleness(t.TempDir()); !s.empty() {
		t.Fatalf("a project without mxcli tooling is reported stale: %+v", s)
	}
}
