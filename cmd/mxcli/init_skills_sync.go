// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// init_skills_sync.go keeps a project's .ai-context/skills/ in step with the
// mxcli binary that serves it.
//
// The skills are embedded in the binary and written once by `mxcli init`.
// Upgrading the binary therefore did nothing to them: a project initialised on
// Monday still served Monday's guidance from Tuesday's mxcli, with no warning —
// confirmed with a binary rebuilt at 12:05 beside skills stamped the previous
// day (mxcli-formula1 §16). Stale guidance is worse than missing guidance,
// because an agent reads it with the same confidence either way, and the whole
// point of shipping skills in the binary is that the two versions agree.
//
// A project may edit, move or delete a skill, so refreshing replaces only a
// file that is a version mxcli shipped (skills_shipped.txt) and adds only a
// skill new to the project (ako/mxcli#3212). The SessionStart bootstrap script
// runs it on every session — the moment before an agent would read them.

// skillSyncResult reports what a refresh did.
type skillSyncResult struct {
	Total   int      // skills the binary carries
	Changed []string // files whose on-disk content differed (added or updated)
	Removed []string // legacy flat files retired by the directory layout
	// Kept are files under a shipped name whose content is no version mxcli
	// shipped: the project's edit, left alone (ako/mxcli#3212).
	Kept []string
	// Withheld are skills missing from a project that has no record of which
	// skills mxcli wrote into it, so a deliberate removal cannot be told from
	// a skill the project never had. Not written; --add-missing-skills does.
	Withheld []string
	// EmptiedDirs are skill folders mxcli wrote before that are now empty or
	// gone — moved away by the project — and so were not refilled.
	EmptiedDirs []string
}

// Stale reports whether anything on disk disagreed with the binary.
func (r skillSyncResult) Stale() bool { return len(r.Changed) > 0 || len(r.Removed) > 0 }

// skillDests returns every directory a project's skills are mirrored into.
//
// `.ai-context/skills/` is the vendor-neutral home and is always written.
// `.claude/skills/` is written too when the project is set up for Claude Code,
// because that is the only path it scans for skills — one level deep, `<name>/
// SKILL.md`. Before this existed a project carried 68 skills that Claude Code
// could not see at all, and routing depended entirely on a hand-maintained
// table in CLAUDE.md (issue #906).
//
// Presence of `.claude/` is the signal rather than a flag, so the SessionStart
// refresh — which has no memory of which tools were chosen at init — keeps both
// copies current without being told.
func skillDests(projectDir string) []string {
	dests := []string{filepath.Join(projectDir, ".ai-context", "skills")}
	if st, err := os.Stat(filepath.Join(projectDir, ".claude")); err == nil && st.IsDir() {
		dests = append(dests, filepath.Join(projectDir, ".claude", "skills"))
	}
	return dests
}

// syncAIContextSkills brings a project's skill directories up to date with
// the binary's embedded copies, reporting what differed. Writing only the
// files that changed keeps mtimes meaningful, so "when did this guidance last
// move" stays answerable from the filesystem.
//
// What is the project's is left alone (ako/mxcli#3212):
//
//   - a file whose content is a version mxcli shipped is refreshed; any other
//     content is the project's edit, and is kept;
//   - a skill missing from a directory is written only when it is new to the
//     project (see missingSkillPolicy) — a deleted or moved skill stays gone;
//   - a legacy flat file is retired only while it is a version mxcli shipped.
func syncAIContextSkills(projectDir string) (skillSyncResult, error) {
	return syncAIContextSkillsWith(projectDir, false)
}

// syncAIContextSkillsWith is syncAIContextSkills, writing every missing skill
// when addMissing is set (`init --sync-skills --add-missing-skills`).
func syncAIContextSkillsWith(projectDir string, addMissing bool) (skillSyncResult, error) {
	var res skillSyncResult
	policy := missingSkillPolicy(projectDir, addMissing)
	wroteBefore := skillDirsWrittenBefore(projectDir)
	res.Total = len(embeddedSkillNameList())
	seen := map[string]bool{}
	add := func(list *[]string, kind string, names []string) {
		for _, n := range names {
			if !seen[kind+n] {
				seen[kind+n] = true
				*list = append(*list, n)
			}
		}
	}
	for _, dest := range skillDests(projectDir) {
		// An empty or absent folder is new — the .claude/skills/ copy after
		// `add-tool claude`, a fresh init — and gets every skill, unless mxcli
		// wrote it before: then the project moved its skills away, and
		// refilling it would put a second copy beside theirs.
		addHere := policy
		if isEmptyOrMissingDir(dest) {
			if !addMissing && wroteBefore(dest) {
				res.EmptiedDirs = append(res.EmptiedDirs, projectRel(projectDir, dest))
				continue
			}
			addHere = skillPolicy{add: func(string) bool { return true }}
		}
		one, err := syncSkillTree(dest, addHere)
		if err != nil {
			return res, err
		}
		add(&res.Changed, "c:", one.Changed)
		add(&res.Removed, "r:", one.Removed)
		add(&res.Kept, "k:", one.Kept)
		add(&res.Withheld, "w:", one.Withheld)
	}
	sort.Strings(res.Changed)
	sort.Strings(res.Removed)
	sort.Strings(res.Kept)
	sort.Strings(res.Withheld)
	return res, nil
}

// skillDirsWrittenBefore reports whether mxcli wrote skills into a folder
// before. The stamp's folder list says so; a stamp from before that list
// shows earlier tooling, so every folder counts; with no stamp, skills in
// another folder are the sign.
func skillDirsWrittenBefore(projectDir string) func(dest string) bool {
	s := readToolingStamp(projectDir)
	// Read before the sync writes anything, so filling one new folder does
	// not make the next one look written-before.
	var filled []string
	for _, d := range skillDests(projectDir) {
		if !isEmptyOrMissingDir(d) {
			filled = append(filled, d)
		}
	}
	return func(dest string) bool {
		switch {
		case s != nil && s.SkillDirs != nil:
			return slices.Contains(s.SkillDirs, projectRel(projectDir, dest))
		case s != nil:
			return true
		}
		return slices.ContainsFunc(filled, func(d string) bool { return d != dest })
	}
}

// missingSkillPolicy decides whether a skill absent from the project is new
// to it (written) or was removed or moved by the project (left absent).
//
//   - The stamp lists the skills mxcli has offered the project: one on the
//     list and absent was removed; one not on it is new.
//   - A stamp from before that list: a skill that first shipped before the
//     stamp's build day was offered then, so it was removed; a later one is new.
//   - No stamp: nothing says which, so nothing is written (Withheld).
func missingSkillPolicy(projectDir string, addMissing bool) skillPolicy {
	if addMissing {
		return skillPolicy{add: func(string) bool { return true }}
	}
	s := readToolingStamp(projectDir)
	switch {
	case s == nil:
		return skillPolicy{add: func(string) bool { return false }, noRecord: true}
	case s.Skills != nil:
		offered := map[string]bool{}
		for _, n := range s.Skills {
			offered[n] = true
		}
		return skillPolicy{add: func(name string) bool { return !offered[name] }}
	default:
		day := stampBuildDay(*s)
		first := skillFirstShipped()
		return skillPolicy{add: func(name string) bool {
			f := first[name]
			return f == "" || day == "" || f >= day
		}}
	}
}

// skillPolicy says whether a skill missing from a directory is written.
// noRecord marks the no-stamp case, where a skill left out is reported as
// Withheld; elsewhere one left out was removed by the project, and is not.
type skillPolicy struct {
	add      func(name string) bool
	noRecord bool
}

// stampBuildDay is the day (YYYY-MM-DD) the binary that wrote the stamp was
// built: its build time, its nightly tag, or failing both the day it wrote.
func stampBuildDay(s toolingStamp) string {
	d := buildDate(s.Built)
	if d == "" {
		if v := parseMxcliVersion(s.Version); v.kind == versionNightly {
			d = v.date
		}
	}
	if len(d) == 8 {
		return d[:4] + "-" + d[4:6] + "-" + d[6:]
	}
	return s.Written
}

// isEmptyOrMissingDir reports whether dir does not exist or has no entries.
func isEmptyOrMissingDir(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err != nil || len(entries) == 0
}

// syncSkillTree brings one destination directory up to date; addMissing says
// whether a skill absent from it is written.
func syncSkillTree(skillsDir string, addMissing skillPolicy) (skillSyncResult, error) {
	return syncSkillTreeTo(skillsDir, addMissing, false)
}

// syncSkillTreeTo is syncSkillTree; with dryRun it writes and deletes nothing
// and reports what it would do.
func syncSkillTreeTo(skillsDir string, addMissing skillPolicy, dryRun bool) (skillSyncResult, error) {
	var res skillSyncResult

	if !dryRun {
		if err := os.MkdirAll(skillsDir, 0o755); err != nil {
			return res, fmt.Errorf("creating %s: %w", skillsDir, err)
		}
	}
	files, err := embeddedSkillFiles()
	if err != nil {
		return res, fmt.Errorf("reading embedded skills: %w", err)
	}

	// Per skill: present on disk, and whether its SKILL.md is the project's
	// own. A customised skill gets no files added to it — its author decides
	// what it holds.
	present := map[string]bool{}
	custom := map[string]bool{}
	withheld := map[string]bool{}
	for _, name := range embeddedSkillNameList() {
		res.Total++
		rel := name + "/SKILL.md"
		have, err := os.ReadFile(filepath.Join(skillsDir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		present[name] = true
		want, _ := skillsFS.ReadFile("skills/" + rel)
		custom[name] = !bytes.Equal(have, want) && !isShippedSkillVersion(rel, have)
	}
	// A skill still in the pre-#906 flat layout, as mxcli shipped it, was
	// offered to the project: its directory replaces it, and the flat file is
	// then retired. An edited flat file keeps the skill the project's.
	isMissingButFlatStock := func(name string) bool {
		have, err := os.ReadFile(filepath.Join(skillsDir, name+".md"))
		return err == nil && isShippedSkillVersion(name+".md", have)
	}

	for _, rel := range files {
		name := skillOf(rel)
		target := filepath.Join(skillsDir, filepath.FromSlash(rel))
		want, err := skillsFS.ReadFile("skills/" + rel)
		if err != nil {
			return res, fmt.Errorf("reading embedded skill %s: %w", rel, err)
		}
		have, readErr := os.ReadFile(target)
		switch {
		case readErr == nil:
			if bytes.Equal(have, want) {
				continue
			}
			if !isShippedSkillVersion(rel, have) {
				res.Kept = append(res.Kept, rel)
				continue
			}
		case !os.IsNotExist(readErr):
			return res, readErr
		case name == "":
			// A file at the root (README.md): no skill to have removed.
		case present[name]:
			if custom[name] {
				continue
			}
		case !addMissing.add(name) && !isMissingButFlatStock(name):
			if addMissing.noRecord {
				withheld[name] = true
			}
			continue
		}
		if !dryRun {
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return res, err
			}
			if err := os.WriteFile(target, want, 0o644); err != nil {
				return res, fmt.Errorf("writing %s: %w", target, err)
			}
		}
		res.Changed = append(res.Changed, rel)
		if name != "" && path.Base(rel) == "SKILL.md" {
			present[name] = true
		}
	}
	for n := range withheld {
		res.Withheld = append(res.Withheld, n)
	}

	removed, kept := retireFlatSkills(skillsDir, present, dryRun)
	res.Removed = removed
	res.Kept = append(res.Kept, kept...)
	sort.Strings(res.Changed)
	sort.Strings(res.Removed)
	sort.Strings(res.Kept)
	sort.Strings(res.Withheld)
	return res, nil
}

// retireFlatSkills deletes the pre-#906 flat `<name>.md` files this binary used
// to write, once `<name>/SKILL.md` has replaced them.
//
// Without this, every project upgraded from an older mxcli keeps 67 orphaned
// files that no longer match the shipped guidance, sitting beside the ones that
// do. An agent reading the directory cannot tell which is current.
//
// Only a file that is a version mxcli shipped under that name is removed, and
// only when the replacement directory is present. A flat file with any other
// content is the project's — edited, or its own skill under an old name — and
// is kept (ako/mxcli#3212: it used to be deleted for its name alone).
func retireFlatSkills(skillsDir string, present map[string]bool, dryRun bool) (removed, kept []string) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, nil
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		if !present[name] {
			continue // not a skill this binary ships, or its replacement is absent
		}
		path := filepath.Join(skillsDir, e.Name())
		have, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if !isShippedSkillVersion(e.Name(), have) {
			kept = append(kept, e.Name())
			continue
		}
		if dryRun {
			removed = append(removed, e.Name())
		} else if err := os.Remove(path); err == nil {
			removed = append(removed, e.Name())
		}
	}
	return removed, kept
}

// reportSkillSync prints a one-line summary, and nothing at all when the project
// was already current — this runs on every session start, so silence is the
// common case and the only acceptable one.
func reportSkillSync(w io.Writer, res skillSyncResult) {
	if len(res.Changed) > 0 {
		fmt.Fprintf(w, "Refreshed %d file(s) across %d skills to match this mxcli: %s\n",
			len(res.Changed), res.Total, abridge(res.Changed))
	}
	if len(res.Removed) > 0 {
		fmt.Fprintf(w, "Retired %d file(s) superseded by the <name>/SKILL.md layout: %s\n",
			len(res.Removed), abridge(res.Removed))
	}
	// Said once: the stamp records them as offered, so the next sync does not
	// withhold them again — it leaves them absent, as a removal.
	if len(res.Withheld) > 0 {
		fmt.Fprintf(w, "Did not add %d skill(s) this project lacks: with no record of which skills mxcli wrote here, a removed one cannot be told from a new one: %s\n",
			len(res.Withheld), abridge(res.Withheld))
		fmt.Fprintln(w, "  To add them: mxcli init --sync-skills --add-missing-skills")
	}
}

// printEmptiedSkillDirs names the skill folders a sync did not refill. Said
// once per mxcli, like the kept files: the project chose to move them.
func printEmptiedSkillDirs(w io.Writer, dirs []string) {
	if len(dirs) > 0 {
		fmt.Fprintf(w, "Did not refill %s: mxcli wrote skills there before, and the folder is now empty or gone (moved elsewhere?).\n",
			strings.Join(dirs, ", "))
		fmt.Fprintln(w, "  To restore it: mxcli init --sync-skills --add-missing-skills")
	}
}

// printKeptSkills names the skill files a sync left to the project. Like the
// kept lint rules, it is said once per mxcli, not on every session start.
func printKeptSkills(w io.Writer, kept []string) {
	if len(kept) > 0 {
		fmt.Fprintf(w, "Kept %d edited skill file(s) — this mxcli's version was not written; delete the file to take it: %s\n",
			len(kept), abridge(kept))
	}
}

// abridge renders a file list without turning a first-run or post-upgrade
// refresh into a wall of 68 names. The count above it is the number that
// matters; the names are there to answer "which one moved" on the ordinary
// one-or-two-file refresh.
func abridge(names []string) string {
	const max = 6
	if len(names) <= max {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:max], ", "), len(names)-max)
}
