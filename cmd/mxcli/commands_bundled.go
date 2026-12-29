// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// commands_bundled.go brings a project's bundled slash commands up to date on
// `init --sync-skills` (ako/mxcli#3176).
//
// The sync refreshed the skills and the lint rules and never touched
// .claude/commands/: after an mxcli update agents kept running commands that
// spelled statements the language no longer has, deleted commands stayed
// deleted, and new ones never arrived. The policy is the lint rules' (#1615): a
// file that is a version mxcli shipped is the stock command and is brought up to
// date, any other content under a bundled name is the project's edit and is
// kept, and a missing one is written.

// shippedCommandsFile lists every version of every bundled command mxcli has
// shipped.
const shippedCommandsFile = "commands_shipped.txt"

//go:embed commands_shipped.txt
var shippedCommandsText string

var shippedCommandHashes = sync.OnceValue(func() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(shippedCommandsText))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if out[fields[1]] == nil {
			out[fields[1]] = map[string]bool{}
		}
		out[fields[1]][fields[0]] = true
	}
	return out
})

// bundledCommandNames are the command files this binary embeds, sorted.
func bundledCommandNames() ([]string, error) {
	var names []string
	err := fs.WalkDir(commandsFS, "commands", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			names = append(names, path.Base(p))
		}
		return nil
	})
	sort.Strings(names)
	return names, err
}

// bundledCommandWrite is what bringing one directory's commands up to date did.
type bundledCommandWrite struct {
	Written []string // created, or refreshed from a version mxcli shipped
	Kept    []string // edited by the project, and left alone
}

// syncBundledCommands writes this binary's bundled commands into dir, creating
// it: a shipped version is refreshed, an edited one kept, a missing one written.
// A command the project added under a name of its own is never touched.
func syncBundledCommands(dir string) (bundledCommandWrite, error) {
	return syncBundledCommandsTo(dir, false)
}

// syncBundledCommandsTo is syncBundledCommands; with dryRun it writes nothing
// and reports what it would write.
func syncBundledCommandsTo(dir string, dryRun bool) (bundledCommandWrite, error) {
	var res bundledCommandWrite
	names, err := bundledCommandNames()
	if err != nil {
		return res, err
	}
	if !dryRun {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return res, err
		}
	}
	shipped := shippedCommandHashes()
	for _, name := range names {
		want, err := commandsFS.ReadFile("commands/" + name)
		if err != nil {
			return res, err
		}
		target := filepath.Join(dir, name)
		have, readErr := os.ReadFile(target)
		switch {
		case readErr == nil:
			h := lintRuleHash(have)
			if h == lintRuleHash(want) {
				continue
			}
			if !shipped[name][h] {
				res.Kept = append(res.Kept, name)
				continue
			}
		case os.IsNotExist(readErr):
		default:
			return res, readErr
		}
		if dryRun {
			res.Written = append(res.Written, name)
			continue
		}
		if err := os.WriteFile(target, want, 0o644); err != nil {
			return res, fmt.Errorf("writing %s: %w", target, err)
		}
		res.Written = append(res.Written, name)
	}
	return res, nil
}

// commandDests are the command directories init writes for the tools the
// project was set up with: Claude Code's and OpenCode's, where their tool
// folder exists.
func commandDests(projectDir string) []string {
	var dests []string
	for _, tool := range []string{".claude", ".opencode"} {
		if st, err := os.Stat(filepath.Join(projectDir, tool)); err == nil && st.IsDir() {
			dests = append(dests, filepath.Join(projectDir, tool, "commands"))
		}
	}
	return dests
}
