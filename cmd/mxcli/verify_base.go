// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// verifyBaseOptions says what `verify --base <ref>` records the baselines of.
type verifyBaseOptions struct {
	project string   // the project as it is now (its path names the project in the ref too)
	ref     string   // any git revision
	stages  []string // the selected stages; only lint, mxcheck and test have a baseline
	tests   []string // absolute --tests paths, or nil for the default tests/
	// record runs `mxcli verify` with args and returns its stdout and stderr.
	record func(args []string) (stdout, stderr []byte, err error)
	extra  []string // flags passed through to the recording (--mxbuild-path)
}

// verifyBaseFiles names the baseline file of each stage that has one.
var verifyBaseFiles = map[string]string{
	verify.StageLint:    "lint.json",
	verify.StageMxCheck: "mxcheck.json",
	verify.StageTest:    "test.json",
	verify.StageReport:  "report.json", // the scores: never required, but --base compares them too
}

// verifyRecordBase returns a directory holding the baselines of the selected
// stages as they are at ref: it checks the commit out into a temporary git
// worktree, records them there with `verify --update-baseline --accept-errors`,
// and removes the worktree. The result is cached per commit, mxcli version,
// project and test set, so a second run against the same base records nothing,
// and a stage not yet cached is recorded on its own. The base's errors are
// accepted because they are what "before the change" means here.
func verifyRecordBase(o verifyBaseOptions) (string, error) {
	projectAbs, err := filepath.Abs(o.project)
	if err != nil {
		return "", err
	}
	projectAbs = verifyRealPath(projectAbs)
	projectDir := filepath.Dir(projectAbs)
	root, err := gitOutIn(projectDir, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("--base needs the project in a git repository: %v", err)
	}
	root = verifyRealPath(strings.TrimSpace(root))
	sha, err := gitOutIn(root, nil, "rev-parse", "--verify", "--quiet", o.ref+"^{commit}")
	if err != nil || strings.TrimSpace(sha) == "" {
		return "", fmt.Errorf("--base %s is not a commit in %s", o.ref, root)
	}
	sha = strings.TrimSpace(sha)
	rel, err := verifyRelInside(root, projectAbs)
	if err != nil {
		return "", fmt.Errorf("the project %s", err)
	}
	var testsRel []string
	for _, t := range o.tests {
		r, err := verifyRelInside(root, verifyRealPath(t))
		if err != nil {
			return "", fmt.Errorf("--tests %s", err)
		}
		testsRel = append(testsRel, r)
	}

	key := sha256.Sum256([]byte(Version + "\x00" + rel + "\x00" + strings.Join(testsRel, "\x00") + "\x00" + strings.Join(o.extra, "\x00")))
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("no cache directory for the base's baselines: %v", err)
	}
	dir := filepath.Join(cacheRoot, "mxcli", "verify-base", sha[:12]+"-"+hex.EncodeToString(key[:6]))

	var todo []string
	for _, s := range o.stages {
		if f := verifyBaseFiles[s]; f != "" && !verifyFileExists(filepath.Join(dir, f)) {
			todo = append(todo, s)
		}
	}
	if len(todo) == 0 {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	tmp, err := os.MkdirTemp("", "mxcli-verify-base-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	wt := filepath.Join(tmp, "base")
	if _, err := gitOutIn(root, nil, "worktree", "add", "--detach", wt, sha); err != nil {
		return "", fmt.Errorf("could not check %s out: %v", o.ref, err)
	}
	defer func() {
		_, _ = gitOutIn(root, nil, "worktree", "remove", "--force", wt)
		_, _ = gitOutIn(root, nil, "worktree", "prune")
	}()
	baseProject := filepath.Join(wt, rel)
	if !verifyFileExists(baseProject) {
		return "", fmt.Errorf("%s has no %s", o.ref, filepath.ToSlash(rel))
	}

	args := []string{"verify", "-p", baseProject, "--stages", strings.Join(todo, ","),
		"--update-baseline", "--accept-errors", "--baseline-dir", dir, "--format", "json"}
	if len(testsRel) > 0 {
		var ts []string
		for _, r := range testsRel {
			ts = append(ts, filepath.Join(wt, r))
		}
		args = append(args, "--tests", strings.Join(ts, ","))
	}
	args = append(args, o.extra...)
	stdout, stderr, rerr := o.record(args)
	var res struct {
		Stages []verify.StageResult `json:"stages"`
	}
	if err := json.Unmarshal(stdout, &res); err != nil {
		return "", fmt.Errorf("recording the baselines at %s produced no readable result: %v%s", o.ref, err, verifyTail(stderr, rerr))
	}
	for _, s := range res.Stages {
		f := verifyBaseFiles[s.Name]
		if f == "" {
			continue
		}
		switch {
		case s.Name == verify.StageTest && s.Status == verify.StatusSkipped:
			// The base has no tests: none of them fail, so every failing test now is new.
			if err := verify.WriteMxBaseline(filepath.Join(dir, f), "mxcli test", "", nil); err != nil {
				return "", err
			}
		case s.Status != verify.StatusPassed || !verifyFileExists(filepath.Join(dir, f)):
			why := s.Note
			if why == "" {
				why = s.Status
			}
			return "", fmt.Errorf("could not record the %s baseline at %s: %s", s.Name, o.ref, why)
		}
	}
	return dir, nil
}

// verifyRelInside is p relative to root, or an error when p is not inside it.
func verifyRelInside(root, p string) (string, error) {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is not inside the repository %s", p, root)
	}
	return rel, nil
}

// verifyRealPath resolves symlinks where it can (git reports the real path: on
// macOS /tmp is /private/tmp), and leaves p alone where it cannot.
func verifyRealPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
