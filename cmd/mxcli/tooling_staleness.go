// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// tooling_staleness.go says when a project's skills, bundled lint rules or
// commands are behind the running mxcli (ako/mxcli#3212) — the opposite skew
// from tooling_stamp.go's warning.
//
// A stale bundled rule both invents findings (QUAL004 on testflows the new
// rule exempts) and hides fixes (QUAL004 silent on uncalled Java actions the
// new rule reports), and a project synced the day before looks current, so a
// wrong verdict reads as a verdict on the code. The SessionStart hook syncs at
// session start, but not when a newer binary is used afterwards, and not in a
// project that predates the hook.
//
// The check compares contents, not versions: dev builds carry no orderable
// version, and they are what a fix is verified with. It is a dry run of
// `init --sync-skills`, so it reports exactly what that command would change —
// nothing the project edited, moved or deleted, since the sync keeps those.

// toolingStaleness is what `init --sync-skills` would change.
type toolingStaleness struct {
	SkillFiles []string // skill files a sync would refresh
	NewSkills  []string // skills a sync would add
	LintRules  []string // bundled lint rules a sync would write
	Commands   []string // bundled commands a sync would write
}

func (s toolingStaleness) empty() bool {
	return len(s.SkillFiles)+len(s.NewSkills)+len(s.LintRules)+len(s.Commands) == 0
}

// checkToolingStaleness dry-runs the sync. It returns nothing for a project
// without mxcli tooling, and skips the comparison when the stamp already
// names this binary and every skill it carries: a sync from it ran, and
// there is nothing newer to bring.
func checkToolingStaleness(projectDir string) toolingStaleness {
	var out toolingStaleness
	stamp := readToolingStamp(projectDir)
	skillsDir := filepath.Join(projectDir, ".ai-context", "skills")
	if stamp == nil && isEmptyOrMissingDir(skillsDir) {
		return out // not set up by mxcli init
	}
	if stamp != nil && stamp.Version == currentMxcliVersion() &&
		len(mergeSorted(stamp.Skills, embeddedSkillNameList())) == len(stamp.Skills) {
		return out
	}

	policy := missingSkillPolicy(projectDir, false)
	newSkills := map[string]bool{}
	files := map[string]bool{}
	for _, dest := range skillDests(projectDir) {
		if isEmptyOrMissingDir(dest) {
			continue // a sync would fill it; not a stale copy anyone reads
		}
		res, err := syncSkillTreeTo(dest, policy, true)
		if err != nil {
			continue
		}
		for _, rel := range res.Changed {
			if name := skillOf(rel); name != "" && !exists(filepath.Join(dest, name, "SKILL.md")) {
				newSkills[name] = true
			} else {
				files[rel] = true
			}
		}
	}
	out.SkillFiles = sortedKeys(files)
	out.NewSkills = sortedKeys(newSkills)

	if dir := filepath.Join(projectDir, ".claude", "lint-rules"); !isEmptyOrMissingDir(dir) {
		if res, err := writeBundledLintRulesTo(dir, true); err == nil {
			out.LintRules = res.Written
		}
	}
	cmds := map[string]bool{}
	for _, dir := range commandDests(projectDir) {
		if isEmptyOrMissingDir(dir) {
			continue
		}
		if res, err := syncBundledCommandsTo(dir, true); err == nil {
			for _, n := range res.Written {
				cmds[n] = true
			}
		}
	}
	out.Commands = sortedKeys(cmds)
	return out
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// writeToolingStalenessNotice names what is behind, so the notice points at
// the file behind a surprising result rather than saying "out of date".
func writeToolingStalenessNotice(w io.Writer, s toolingStaleness) {
	var parts []string
	add := func(n int, what string, names []string) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s (%s)", n, what, abridge(names)))
		}
	}
	add(len(s.LintRules), "bundled lint rule(s)", s.LintRules)
	add(len(s.SkillFiles), "skill file(s)", s.SkillFiles)
	add(len(s.NewSkills), "new skill(s)", s.NewSkills)
	add(len(s.Commands), "bundled command(s)", s.Commands)
	fmt.Fprintf(w, "Note: this project's mxcli tooling is behind this mxcli: %s.\n", strings.Join(parts, "; "))
	fmt.Fprintln(w, "  Refresh: mxcli init --sync-skills (files the project edited, moved or deleted are kept as they are)")
}

var toolingStaleOnce sync.Once

// warnIfToolingStale prints the notice at most once per process. It takes
// the -p value: a .mpr path or a project directory.
func warnIfToolingStale(w io.Writer, projectPath string) {
	if projectPath == "" {
		return
	}
	dir := projectPath
	if st, err := os.Stat(projectPath); err != nil || !st.IsDir() {
		dir = filepath.Dir(projectPath)
	}
	if staleBinaryStamp(dir) != nil {
		return // the binary is the old side; that warning says what to do
	}
	s := checkToolingStaleness(dir)
	if s.empty() {
		return
	}
	toolingStaleOnce.Do(func() { writeToolingStalenessNotice(w, s) })
}
