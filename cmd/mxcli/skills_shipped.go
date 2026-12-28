// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	_ "embed"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
)

// skills_shipped.go tells a skill file mxcli may refresh from one a project
// has made its own (ako/mxcli#3212) — the lint rules' policy (#1615) applied
// to the skills, which until then were overwritten whatever they held.

// shippedSkillsFile lists every version of every skill file mxcli has shipped.
const shippedSkillsFile = "skills_shipped.txt"

//go:embed skills_shipped.txt
var shippedSkillsText string

// skillFirstShippedFile dates each skill's first appearance on main.
const skillFirstShippedFile = "skills_first_shipped.txt"

//go:embed skills_first_shipped.txt
var skillFirstShippedText string

// parseTwoColumn reads "a b" lines, skipping blanks and # comments.
func parseTwoColumn(text string, each func(a, b string)) {
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if f := strings.Fields(line); len(f) == 2 {
			each(f[0], f[1])
		}
	}
}

// shippedSkillHashes maps a skill file's path (relative to the skills
// directory, slash-separated) to the hashes of the versions mxcli shipped.
var shippedSkillHashes = sync.OnceValue(func() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	parseTwoColumn(shippedSkillsText, func(h, rel string) {
		if out[rel] == nil {
			out[rel] = map[string]bool{}
		}
		out[rel][h] = true
	})
	return out
})

// skillFirstShipped maps a skill name to the day (YYYY-MM-DD) it first
// appeared on main.
var skillFirstShipped = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	parseTwoColumn(skillFirstShippedText, func(day, name string) { out[name] = day })
	return out
})

// isShippedSkillVersion reports whether content is a version of rel that
// mxcli shipped, and so is mxcli's to replace.
func isShippedSkillVersion(rel string, content []byte) bool {
	return shippedSkillHashes()[rel][lintRuleHash(content)]
}

// embeddedSkillFiles lists every file the binary carries under skills/,
// relative to it and slash-separated, sorted.
func embeddedSkillFiles() ([]string, error) {
	var out []string
	err := fs.WalkDir(skillsFS, "skills", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		out = append(out, strings.TrimPrefix(p, "skills/"))
		return nil
	})
	sort.Strings(out)
	return out, err
}

// skillOf is the skill a file belongs to: its top directory, or "" for a
// file at the root of the skills directory (README.md).
func skillOf(rel string) string {
	if i := strings.IndexByte(rel, '/'); i > 0 {
		return rel[:i]
	}
	return ""
}

// embeddedSkillNameList is the skills the binary carries, sorted.
func embeddedSkillNameList() []string {
	files, _ := embeddedSkillFiles()
	seen := map[string]bool{}
	var out []string
	for _, rel := range files {
		if n := skillOf(rel); n != "" && path.Base(rel) == "SKILL.md" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}
