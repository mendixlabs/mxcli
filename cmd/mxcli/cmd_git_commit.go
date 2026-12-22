// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mendixlabs/mxcli/modelsdk/mpr"
	"github.com/spf13/cobra"
)

// cmd_git_commit.go: `mxcli git commit` is the commit Studio Pro would have
// made, for when the agent (or CI) commits instead: it repairs the
// ContentsHash index, stages everything except the files Studio Pro never
// commits, commits, and attaches the mx_metadata note — the one sequence that
// leaves the repository the way Studio Pro expects to find it. The single
// steps are `mxcli fix hashes`, plain git, and `mxcli git note`.

var gitCommitCmd = &cobra.Command{
	Use:   "commit (-m <message> | -F <file>) -p <project.mpr>",
	Short: "Commit the working tree the way Studio Pro does: hashes, staging, note",
	Long: `Commit every change with the steps Studio Pro's own commit wraps:

  1. the .mpr's ContentsHash index is repaired against the unit files first —
     a hash that drifted (typically from a git checkout of a single file) is
     rewritten from the file, which is the source of truth; MISSING or ORPHAN
     entries have no automatic repair and refuse the commit;
  2. everything is staged, then the files Studio Pro never commits are
     unstaged again: project-settings.user.json, *.mpr.lock, *.mpr.bak, and
     the project's own .mendix-cache/, deployment/, theme-cache/ and .mxcli/
     beside the .mpr (a folder of the same name further down is committed);
  3. git commit runs with your message and your git identity;
     -F <file> reads a longer message (subject, body, trailers) from a file,
     or from stdin with -F -, as git commit -F does;
  4. the mx_metadata note is computed from the new commit and attached, so
     Studio Pro can version-check it and show what changed.

--tracked-only stages less in step 2: the model (the .mpr and mprcontents/,
new documents included), the changes to files git already tracks, and what
you staged yourself — but no new untracked file outside the model, such as a
scratch script left in the project folder. The files it leaves out are listed.

--push pushes the branch and the notes ref together (git push alone loses the
note the next time Studio Pro fetches). The commit is refused while Studio Pro
has the project open (<project>.mpr.lock).

Exits non-zero when the commit did not happen, or when its note could not be
attached afterwards (the commit itself stays; re-run 'mxcli git note').
MPR v2 projects only (the note needs the unit index; Mendix 10.18 and later).`,
	Example: `  mxcli git commit -m "Add order history page" -p app.mpr
  mxcli git commit -m "Fix stock filter" -p app.mpr --push
  mxcli git commit -m "WIP" -p app.mpr --dry-run
  mxcli git commit -m "Add Thing" -p app.mpr --tracked-only
  mxcli git commit -F msg.txt -p app.mpr
  printf 'Subject\n\nBody\n' | mxcli git commit -F - -p app.mpr`,
	Args:          cobra.NoArgs,
	RunE:          runGitCommit,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	gitCommitCmd.Flags().StringP("message", "m", "", "commit message")
	gitCommitCmd.Flags().StringP("file", "F", "", "read the commit message from a file (- for stdin)")
	gitCommitCmd.MarkFlagsMutuallyExclusive("message", "file")
	gitCommitCmd.MarkFlagsOneRequired("message", "file")
	gitCommitCmd.Flags().StringP("project", "p", "", "path to the Mendix project (.mpr)")
	_ = gitCommitCmd.MarkFlagRequired("project")
	gitCommitCmd.Flags().Bool("push", false, "push the branch and the notes ref to their remote afterwards")
	gitCommitCmd.Flags().Bool("dry-run", false, "report what would be committed; commit nothing and leave your staging as it is")
	gitCommitCmd.Flags().Bool("tracked-only", false, "stage the model, tracked files and what you staged, but no new untracked file outside the model")
	gitCmd.AddCommand(gitCommitCmd)
}

func runGitCommit(cmd *cobra.Command, _ []string) error {
	message, err := commitMessage(cmd)
	if err != nil {
		return err
	}
	push, _ := cmd.Flags().GetBool("push")
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	trackedOnly, _ := cmd.Flags().GetBool("tracked-only")
	project, _ := cmd.Flags().GetString("project")
	return commitRunWith(project, message, commitOptions{push: push, dryRun: dryRun, trackedOnly: trackedOnly}, cmd.OutOrStdout())
}

// commitMessage is -m's message, or the message -F names: a file, or stdin
// for "-" (ako/mxcli#3221). The message is passed to git as written; git
// applies its usual whitespace cleanup, as for git commit -F.
func commitMessage(cmd *cobra.Command) (string, error) {
	if !cmd.Flags().Changed("file") {
		message, _ := cmd.Flags().GetString("message")
		return message, nil
	}
	file, _ := cmd.Flags().GetString("file")
	var data []byte
	var err error
	if file == "-" {
		data, err = io.ReadAll(cmd.InOrStdin())
	} else {
		data, err = os.ReadFile(file)
	}
	if err != nil {
		return "", fmt.Errorf("read the commit message: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("the commit message from %s is empty", file)
	}
	return string(data), nil
}

// commitOptions are `mxcli git commit`'s switches.
type commitOptions struct {
	push, dryRun bool
	// trackedOnly stages no new untracked file outside the model
	// (ako/mxcli#3177).
	trackedOnly bool
}

// commitRun is the command without its wiring.
func commitRun(mprPath, message string, push, dryRun bool, out io.Writer) error {
	return commitRunWith(mprPath, message, commitOptions{push: push, dryRun: dryRun}, out)
}

func commitRunWith(mprPath, message string, opts commitOptions, out io.Writer) error {
	push, dryRun := opts.push, opts.dryRun
	if dryRun && push {
		return errors.New("--dry-run and --push cannot be combined: a dry run commits nothing to push")
	}
	abs, err := filepath.Abs(mprPath)
	if err != nil {
		return err
	}
	// The lock guard, honouring the same overrides every mxcli write honours:
	// a lock Studio Pro left behind on a crash must not deadlock the user.
	if !mpr.AllowWritesWhileStudioProOpen && os.Getenv(mpr.AllowStudioProOpenEnv) != "1" {
		if lock, mod := mpr.StudioProLockFile(abs); lock != "" {
			return mpr.NewStudioProOpenError(abs, lock, mod)
		}
	}
	repo, err := openGitNoteRepo(mprPath)
	if err != nil {
		return err
	}
	defer repo.Close()
	root := repo.Root

	// An unresolved merge must stop here: `git add -A` below would stage the
	// conflict markers and commit them, which plain git refuses.
	if unmerged := strings.TrimSpace(gitOutOr(root, "ls-files", "--unmerged")); unmerged != "" {
		return errors.New("refusing to commit: the merge has unresolved conflicts (git ls-files --unmerged lists the files); resolve them first, or commit the merge from Studio Pro")
	}

	// 1. Hashes first: the repair rewrites the .mpr, which is staged below.
	//    A dry run writes nothing, so it verifies only and reports the drift.
	repair := !dryRun
	if err := fixHashes(mprPath, repair, out); err != nil {
		switch {
		case errors.Is(err, errHashIssuesRemain) && dryRun:
			fmt.Fprintln(out, "ContentsHash drift found; a real commit would repair it from the files on disk.")
		case errors.Is(err, errHashIssuesRemain):
			return errors.New("refusing to commit: the ContentsHash index has MISSING or ORPHAN entries, which have no automatic repair (see above)")
		default:
			return err
		}
	}

	// 2. Stage everything, then unstage what Studio Pro never commits. A dry
	//    run stages into a copy of the index: resetting the real one afterwards
	//    unstaged whatever the user had staged before running it.
	var env []string
	if dryRun {
		idx, cleanup, err := indexCopy(root)
		if err != nil {
			return fmt.Errorf("copy the index for the dry run: %w", err)
		}
		defer cleanup()
		env = []string{"GIT_INDEX_FILE=" + idx}
	}
	git := func(args ...string) (string, error) { return gitOutInEnv(root, env, nil, args...) }
	if opts.trackedOnly {
		if err := stageTrackedOnly(git, root, repo.MPRPath, out); err != nil {
			return err
		}
	} else if _, err := git("add", "-A"); err != nil {
		return fmt.Errorf("stage changes: %w", err)
	}
	// -z: paths come back NUL-separated, so spaces and quotes stay inside one path.
	cached, _ := git("diff", "--cached", "--name-only", "-z")
	staged := nulFields(cached)
	projDir := path.Dir(repo.MPRPath) // the project's folder in the repository; "." at its root
	var junk []string
	for _, f := range staged {
		if isJunkPath(f, projDir) {
			junk = append(junk, f)
		}
	}
	if len(junk) > 0 {
		if _, err := git(append([]string{"reset", "-q", "--"}, junk...)...); err != nil {
			return fmt.Errorf("unstage files Studio Pro never commits: %w", err)
		}
		fmt.Fprintf(out, "Left out %d file(s) Studio Pro never commits (project-settings.user.json, *.mpr.lock, caches).\n", len(junk))
	}
	if len(staged) == len(junk) {
		fmt.Fprintln(out, "nothing to commit, working tree clean")
		return nil
	}
	kept := make([]string, 0, len(staged)-len(junk))
	for _, f := range staged {
		if !isJunkPath(f, projDir) {
			kept = append(kept, f)
		}
	}
	fmt.Fprintf(out, "Staged %d file(s):\n", len(kept))
	shown := kept
	if len(shown) > 10 {
		shown = shown[:10]
	}
	for _, f := range shown {
		fmt.Fprintf(out, "  %s\n", f)
	}
	if len(kept) > 10 {
		fmt.Fprintf(out, "  … and %d more\n", len(kept)-10)
	}

	if dryRun {
		fmt.Fprintln(out, "Dry run: committed nothing; what you had staged is unchanged.")
		return nil
	}

	// 3. The commit itself, with the user's message and identity.
	if _, err := gitOutIn(root, nil, "commit", "-m", message); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}
	head := strings.TrimSpace(gitOutOr(root, "rev-parse", "HEAD"))
	branch := strings.TrimSpace(gitOutOr(root, "symbolic-ref", "--quiet", "--short", "HEAD"))
	// The subject line names the commit; a -F message's body would print
	// as one long quoted string of \n escapes.
	subject, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	fmt.Fprintf(out, "Committed %s %q.\n", shortCommit(head), strings.TrimSpace(subject))

	// 4. The note, computed from the commit that now exists. The commit is
	// already made, so a failure here must say so — the note is attachable
	// later, and a CI retry must not make a second commit.
	if err := annotateCommits(out, repo, []string{head}, branch, true, false); err != nil {
		return fmt.Errorf("committed %s, but attaching the note failed (%v) — run 'mxcli git note -p %s --write' to attach it", shortCommit(head), err, mprPath)
	}

	return pushBranchAndNotes(out, root, branch, push)
}

// stageTrackedOnly is step 2 under --tracked-only: the changes to files git
// already tracks, deletions included, and the whole model — the .mpr and its
// mprcontents/, where a new document is a new untracked unit file — but no
// other new file. A scratch script an agent left in the project folder landed
// in the app's history with `git add -A` (ako/mxcli#3177). What the user
// staged stays staged. The untracked files left out are named, as an agent
// running unattended reads the output, not the working tree.
func stageTrackedOnly(git func(...string) (string, error), root, mprRel string, out io.Writer) error {
	if _, err := git("add", "-u"); err != nil {
		return fmt.Errorf("stage tracked changes: %w", err)
	}
	model := []string{mprRel}
	contents := path.Join(path.Dir(mprRel), "mprcontents")
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(contents))); err == nil {
		model = append(model, contents)
	}
	if _, err := git(append([]string{"add", "-A", "--"}, model...)...); err != nil {
		return fmt.Errorf("stage the model: %w", err)
	}
	others, _ := git("ls-files", "--others", "--exclude-standard", "-z")
	left := nulFields(others)
	if len(left) == 0 {
		return nil
	}
	fmt.Fprintf(out, "Left out %d untracked file(s) outside the model (--tracked-only):\n", len(left))
	shown := left
	if len(shown) > 10 {
		shown = shown[:10]
	}
	for _, f := range shown {
		fmt.Fprintf(out, "  %s\n", f)
	}
	if len(left) > 10 {
		fmt.Fprintf(out, "  … and %d more\n", len(left)-10)
	}
	return nil
}

// indexCopy copies the repository's index to a temporary file, for a
// GIT_INDEX_FILE that a dry run can stage into without touching the real one.
// With no index yet, the path is left free for git to create it.
func indexCopy(root string) (string, func(), error) {
	p, err := gitOut(root, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", nil, err
	}
	src := strings.TrimSpace(p)
	if !filepath.IsAbs(src) {
		src = filepath.Join(root, src)
	}
	f, err := os.CreateTemp("", "mxcli-dry-run-index-*")
	if err != nil {
		return "", nil, err
	}
	tmp := f.Name()
	cleanup := func() { _ = os.Remove(tmp) }
	data, err := os.ReadFile(src)
	switch {
	case errors.Is(err, os.ErrNotExist):
		f.Close()
		cleanup() // an empty file is not a valid index
		return tmp, cleanup, nil
	case err != nil:
		f.Close()
		cleanup()
		return "", nil, err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		cleanup()
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return tmp, cleanup, nil
}

// nulFields splits git's -z output (NUL-separated, no quoting) into paths.
func nulFields(s string) []string {
	var out []string
	for _, f := range strings.Split(s, "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// isJunkPath reports whether a repo-relative path is one of the files Studio
// Pro never commits. The files match by name at any level and without case,
// the way Studio Pro matches its own lock file (whose .gitignore entry is
// lowercase). The folders are the project's own, the ones Studio Pro, mxbuild
// and mxcli create directly in projDir (the project's folder relative to the
// repository root, "." at the root): matched at any depth, a user folder of
// the same name, resources/deployment/ say, was silently left out of the
// commit.
func isJunkPath(rel, projDir string) bool {
	f := filepath.ToSlash(rel)
	base := path.Base(f)
	switch {
	case strings.EqualFold(base, "project-settings.user.json"):
		return true
	case strings.HasSuffix(strings.ToLower(base), ".mpr.lock"), strings.HasSuffix(strings.ToLower(base), ".mpr.bak"):
		return true
	// `mxcli git merge` writes the plan template beside the .mpr for the
	// human to edit; it is working material, never project content.
	case strings.HasSuffix(strings.ToLower(base), ".merge-plan.json"):
		return true
	}
	inProject := f
	if projDir != "." && projDir != "" {
		prefix := projDir + "/"
		if len(f) <= len(prefix) || !strings.EqualFold(f[:len(prefix)], prefix) {
			return false
		}
		inProject = f[len(prefix):]
	}
	folder, rest, inFolder := strings.Cut(inProject, "/")
	if !inFolder || rest == "" {
		return false
	}
	switch strings.ToLower(folder) {
	case ".mendix-cache", "deployment", "theme-cache", ".mxcli":
		return true
	}
	return false
}
