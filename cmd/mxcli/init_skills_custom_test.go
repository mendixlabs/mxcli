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

// The skill sync used to treat every skill file as generated: an edited
// SKILL.md was overwritten with the stock one, a deleted or moved skill was
// written back, and a customised flat file was deleted for its name alone — on
// every session start, through the bootstrap hook (ako/mxcli#3212). These
// tests hold the sync to the lint rules' policy: only a version mxcli shipped
// is mxcli's to replace.

// markShipped records content as a version mxcli shipped for rel, for the
// duration of the test — a stand-in for an older release's file.
func markShipped(t *testing.T, rel string, content []byte) {
	t.Helper()
	m := shippedSkillHashes()
	h := lintRuleHash(content)
	had := m[rel] != nil && m[rel][h]
	if m[rel] == nil {
		m[rel] = map[string]bool{}
	}
	m[rel][h] = true
	t.Cleanup(func() {
		if !had {
			delete(m[rel], h)
		}
	})
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// initedProject is a project a current mxcli initialised: every skill
// written and the stamp recording them.
func initedProject(t *testing.T) (dir, skillsDir string) {
	t.Helper()
	dir = t.TempDir()
	if _, err := syncAIContextSkills(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := writeToolingStamp(dir); err != nil {
		t.Fatal(err)
	}
	return dir, filepath.Join(dir, ".ai-context", "skills")
}

func TestSkillSync_KeepsEditedSkill(t *testing.T) {
	dir, skillsDir := initedProject(t)
	name := embeddedSkillNames(t)[0]
	path := filepath.Join(skillsDir, skillPath(name))
	edited := append(readFile(t, path), []byte("\nOur team's own note.\n")...)
	writeFile(t, path, edited)

	res, err := syncAIContextSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); !bytes.Equal(got, edited) {
		t.Fatal("the sync overwrote an edited skill")
	}
	if !slices.Contains(res.Kept, filepath.ToSlash(skillPath(name))) {
		t.Errorf("Kept = %v, want it to name the edited file", res.Kept)
	}
	if slices.Contains(res.Changed, filepath.ToSlash(skillPath(name))) {
		t.Errorf("the edited file is reported as refreshed: %v", res.Changed)
	}
}

func TestSkillSync_RefreshesVersionMxcliShipped(t *testing.T) {
	dir, skillsDir := initedProject(t)
	name := embeddedSkillNames(t)[0]
	rel := filepath.ToSlash(skillPath(name))
	old := []byte("# " + name + " as an older mxcli shipped it\n")
	markShipped(t, rel, old)
	path := filepath.Join(skillsDir, skillPath(name))
	writeFile(t, path, old)

	res, err := syncAIContextSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := skillsFS.ReadFile("skills/" + rel)
	if got := readFile(t, path); !bytes.Equal(got, want) {
		t.Fatal("a stock older version was not refreshed")
	}
	if !slices.Contains(res.Changed, rel) {
		t.Errorf("Changed = %v, want %s", res.Changed, rel)
	}
}

func TestSkillSync_DoesNotRecreateDeletedOrMovedSkill(t *testing.T) {
	dir, skillsDir := initedProject(t)
	names := embeddedSkillNames(t)
	deleted, moved := names[0], names[1]
	if err := os.RemoveAll(filepath.Join(skillsDir, deleted)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(skillsDir, moved), filepath.Join(dir, "team-skills-"+moved)); err != nil {
		t.Fatal(err)
	}

	res, err := syncAIContextSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{deleted, moved} {
		if exists(filepath.Join(skillsDir, n)) {
			t.Errorf("%s was written back after the project removed it", n)
		}
	}
	if len(res.Changed) != 0 {
		t.Errorf("Changed = %v, want nothing", res.Changed)
	}
	// The stamp records them as offered, so this is a removal, not a gap to
	// report: the "no record" notice would be false.
	if len(res.Withheld) != 0 {
		t.Errorf("Withheld = %v, want nothing", res.Withheld)
	}
}

func TestSkillSync_AddsSkillNewToTheProject(t *testing.T) {
	dir, skillsDir := initedProject(t)
	name := embeddedSkillNames(t)[0]
	// The project's mxcli predates this skill: absent from disk and the stamp.
	s := readToolingStamp(dir)
	s.Skills = slices.DeleteFunc(slices.Clone(s.Skills), func(n string) bool { return n == name })
	putStamp(t, dir, *s)
	if err := os.RemoveAll(filepath.Join(skillsDir, name)); err != nil {
		t.Fatal(err)
	}

	if _, err := syncAIContextSkills(dir); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(skillsDir, skillPath(name))) {
		t.Fatal("a skill new to the project was not added")
	}
	if _, err := writeToolingStamp(dir); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(readToolingStamp(dir).Skills, name) {
		t.Error("the stamp does not record the added skill")
	}
}

// A stamp written before the skills list existed: the build day decides.
func TestSkillSync_StampWithoutSkillListUsesBuildDay(t *testing.T) {
	dir, skillsDir := initedProject(t)
	names := embeddedSkillNames(t)
	var older, newer string
	for _, n := range names {
		d := skillFirstShipped()[n]
		if d == "" {
			continue
		}
		if older == "" && d < "2026-06-01" {
			older = n
		}
		if newer == "" && d >= "2026-09-01" {
			newer = n
		}
	}
	if older == "" || newer == "" {
		t.Skip("no skills on both sides of the cut-off")
	}
	putStamp(t, dir, toolingStamp{Version: "v0.30.0", Built: "2026-08-01T10:00:00Z", Written: "2026-08-02"})
	for _, n := range []string{older, newer} {
		if err := os.RemoveAll(filepath.Join(skillsDir, n)); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := syncAIContextSkills(dir); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(skillsDir, older)) {
		t.Errorf("%s shipped before the stamp's build and was removed by the project; it was written back", older)
	}
	if !exists(filepath.Join(skillsDir, skillPath(newer))) {
		t.Errorf("%s shipped after the stamp's build and was not added", newer)
	}
}

// No stamp and skills already on disk: nothing says which were removed on
// purpose, so none is written; the report names them and the flag adds them.
func TestSkillSync_NoStampWithholdsMissingSkills(t *testing.T) {
	dir, skillsDir := initedProject(t)
	if err := os.Remove(filepath.Join(dir, toolingStampRel)); err != nil {
		t.Fatal(err)
	}
	name := embeddedSkillNames(t)[0]
	if err := os.RemoveAll(filepath.Join(skillsDir, name)); err != nil {
		t.Fatal(err)
	}

	res, err := syncAIContextSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(skillsDir, name)) {
		t.Fatal("a missing skill was written into a project with no record of its skills")
	}
	if !slices.Contains(res.Withheld, name) {
		t.Errorf("Withheld = %v, want %s", res.Withheld, name)
	}
	var out bytes.Buffer
	reportSkillSync(&out, res)
	if !strings.Contains(out.String(), "--add-missing-skills") {
		t.Errorf("the report should say how to add them:\n%s", out.String())
	}

	if _, err := syncAIContextSkillsWith(dir, true); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(skillsDir, skillPath(name))) {
		t.Error("--add-missing-skills did not add the skill")
	}
}

// A destination directory that does not exist yet is new to the project — the
// `.claude/skills/` copy after `add-tool claude` — and gets every skill.
func TestSkillSync_NewDestinationGetsEverySkill(t *testing.T) {
	dir, _ := initedProject(t)
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := syncAIContextSkills(dir); err != nil {
		t.Fatal(err)
	}
	for _, n := range embeddedSkillNames(t) {
		if !exists(filepath.Join(dir, ".claude", "skills", skillPath(n))) {
			t.Errorf("%s missing from the new .claude/skills/", n)
		}
	}
}

func TestSkillSync_RetiresOnlyStockFlatFiles(t *testing.T) {
	dir, skillsDir := initedProject(t)
	names := embeddedSkillNames(t)
	stock, custom := names[0]+".md", names[1]+".md"
	stockContent := []byte("# flat " + names[0] + " as mxcli shipped it\n")
	markShipped(t, stock, stockContent)
	writeFile(t, filepath.Join(skillsDir, stock), stockContent)
	writeFile(t, filepath.Join(skillsDir, custom), []byte("# our own notes under an old name\n"))

	res, err := syncAIContextSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(skillsDir, stock)) {
		t.Error("a stock flat file was not retired")
	}
	if !exists(filepath.Join(skillsDir, custom)) {
		t.Error("a customised flat file was deleted for its name")
	}
	if !slices.Contains(res.Kept, custom) {
		t.Errorf("Kept = %v, want %s", res.Kept, custom)
	}
}

func TestShippedSkillHashes_CoverEmbeddedSkills(t *testing.T) {
	shipped := shippedSkillHashes()
	files, err := embeddedSkillFiles()
	if err != nil || len(files) == 0 {
		t.Fatalf("no embedded skill files: %v", err)
	}
	for _, rel := range files {
		b, _ := skillsFS.ReadFile("skills/" + rel)
		h := lintRuleHash(b)
		if !shipped[rel][h] {
			t.Errorf("%s: this version is not in cmd/mxcli/%s; append the line\n%s %s",
				rel, shippedSkillsFile, h, rel)
		}
	}
}

func TestSkillFirstShipped_CoversEmbeddedSkills(t *testing.T) {
	first := skillFirstShipped()
	for _, n := range embeddedSkillNames(t) {
		if first[n] == "" {
			t.Errorf("%s has no line in cmd/mxcli/%s; append\nYYYY-MM-DD %s (the day it merges)",
				n, skillFirstShippedFile, n)
		}
	}
}

func putStamp(t *testing.T, dir string, s toolingStamp) {
	t.Helper()
	b, err := jsonMarshalStamp(s)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, toolingStampRel), b)
}

// A skills folder mxcli wrote before and the project then moved away (or
// emptied) is not refilled: the project's copy lives elsewhere now. The sync
// says so instead, and --add-missing-skills restores it.
func TestSkillSync_DoesNotRefillMovedSkillsFolder(t *testing.T) {
	dir, skillsDir := initedProject(t)
	if err := os.Rename(skillsDir, filepath.Join(dir, "team-skills")); err != nil {
		t.Fatal(err)
	}

	res, err := syncAIContextSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(skillsDir, skillPath(embeddedSkillNames(t)[0]))) {
		t.Fatal("the sync refilled a skills folder the project moved away")
	}
	if !slices.Contains(res.EmptiedDirs, ".ai-context/skills") {
		t.Errorf("EmptiedDirs = %v, want .ai-context/skills", res.EmptiedDirs)
	}
	var out bytes.Buffer
	printEmptiedSkillDirs(&out, res.EmptiedDirs)
	if !strings.Contains(out.String(), ".ai-context/skills") || !strings.Contains(out.String(), "--add-missing-skills") {
		t.Errorf("the report should name the folder and the way back:\n%s", out.String())
	}

	if _, err := syncAIContextSkillsWith(dir, true); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(skillsDir, skillPath(embeddedSkillNames(t)[0]))) {
		t.Error("--add-missing-skills did not restore the folder")
	}
}

// An older stamp has no folder list; it still shows mxcli wrote
// .ai-context/skills (init always does), so an empty one was moved.
func TestSkillSync_OlderStampDoesNotRefillEmptiedFolder(t *testing.T) {
	dir, skillsDir := initedProject(t)
	putStamp(t, dir, toolingStamp{Version: "v0.30.0", Built: "2026-08-01T10:00:00Z", Written: "2026-08-02"})
	if err := os.RemoveAll(skillsDir); err != nil {
		t.Fatal(err)
	}
	if _, err := syncAIContextSkills(dir); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(skillsDir, skillPath(embeddedSkillNames(t)[0]))) {
		t.Fatal("the sync refilled an emptied skills folder of a stamped project")
	}
}

// No stamp, but skills in another folder: earlier tooling, so an empty folder
// is listed rather than filled.
func TestSkillSync_NoStampWithSkillsElsewhereDoesNotFillEmptyFolder(t *testing.T) {
	dir, skillsDir := initedProject(t)
	if err := os.Remove(filepath.Join(dir, toolingStampRel)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = skillsDir
	if _, err := syncAIContextSkills(dir); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, ".claude", "skills", skillPath(embeddedSkillNames(t)[0]))) {
		t.Fatal("an empty folder was filled in a project with earlier, unstamped tooling")
	}
}

// The stamp records the folders, so the next sync knows which are new.
func TestWriteToolingStamp_RecordsSkillFolders(t *testing.T) {
	dir, _ := initedProject(t)
	if got := readToolingStamp(dir).SkillDirs; !slices.Equal(got, []string{".ai-context/skills"}) {
		t.Fatalf("SkillDirs = %v, want [.ai-context/skills]", got)
	}
}
