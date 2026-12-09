// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// skippedDirs are directories of a project folder the scratch copy leaves out:
// version-control metadata, build output and package caches. Exec reads none of
// them and writes none of them, and together they are most of a project folder's
// size once it has been built or deployed.
var skippedDirs = map[string]bool{
	".git":           true,
	".svn":           true,
	"deployment":     true,
	"releases":       true,
	"packages":       true, // deployment packages (.mpk) exported by Studio Pro: build output, never read or written by exec
	"node_modules":   true,
	".mendix-cache":  true,
	".mendix-cache2": true,
	"theme-cache":    true, // compiled theme, written by mx check and builds, never by exec
}

// isOtherProjectCheckout reports whether dir, a folder inside the project, is
// another checkout of a Mendix project: it has its own .git (a worktree's .git
// file or a clone's .git folder) and an .mpr. Agents keep git worktrees under
// .claude/worktrees, each a full copy of the project, and copying them made
// diff not finish (ako/mxcli#2924); a script run against this project neither
// reads nor writes another one. Both marks are required: a git submodule
// (under javasource, say) is part of what exec writes, and a folder that
// merely holds an .mpr is ordinary content.
func isOtherProjectCheckout(dir string) bool {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".mpr") {
			return true
		}
	}
	return false
}

// copyProject copies the project folder src into dst, which must not exist.
//
// Everything is a real copy rather than a link: exec writes the .mpr, the unit
// files and, for some statements, files next to the project (java and
// javascript sources, theme files), and a hard link or a symlinked directory
// would carry such a write back into the project being diffed. A symlink in the
// project is copied as a symlink, which is the one exception, and the same one
// `cp -a` makes.
//
// The folder dst is created in is left out too: it is the scratch folder, and
// it sits inside the project when TMPDIR does, where copying it would copy the
// copy into itself until the path is too long.
func copyProject(src, dst string) error {
	dstParent, err := os.Stat(filepath.Dir(dst))
	if err != nil {
		return err
	}

	// Directories and symlinks are created while walking, in walk order, so a
	// file's directory always exists before the file is copied. Regular files go
	// to a pool of workers: a project is thousands of small files (a unit each),
	// and on Windows the per-file cost (open, create, antivirus scan) dwarfs the
	// bytes, so copying them one by one was most of a diff's time.
	type job struct {
		from, to string
		perm     os.FileMode
	}
	workers := runtime.NumCPU() * 4
	if workers > 32 {
		workers = 32
	}
	if workers < 4 {
		workers = 4
	}
	jobs := make(chan job, 256)
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex
	setErr := func(err error) {
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}
	failed := func() bool {
		errMu.Lock()
		defer errMu.Unlock()
		return firstErr != nil
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if failed() {
					continue // drain
				}
				if err := copyFile(j.from, j.to, j.perm); err != nil {
					setErr(err)
				}
			}
		}()
	}

	walkErr := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if failed() {
			return errors.New("copy failed")
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch mode := info.Mode(); {
		case mode&os.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case info.IsDir():
			if rel != "." && (skippedDirs[info.Name()] || os.SameFile(info, dstParent) || isOtherProjectCheckout(p)) {
				return filepath.SkipDir
			}
			return os.MkdirAll(target, 0o755)
		case mode.IsRegular():
			jobs <- job{from: p, to: target, perm: mode.Perm()}
			return nil
		default:
			return nil // sockets, devices: nothing exec reads
		}
	})
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return walkErr
}

// removeAllParallel removes dir like os.RemoveAll, removing the children of the
// first `depth` levels concurrently. Anything it cannot remove that way is left
// to a final os.RemoveAll, which also reports the error.
func removeAllParallel(dir string, depth int) error {
	if depth > 0 {
		if entries, err := os.ReadDir(dir); err == nil {
			var wg sync.WaitGroup
			sem := make(chan struct{}, 32)
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				wg.Add(1)
				sem <- struct{}{}
				go func(p string) {
					defer wg.Done()
					defer func() { <-sem }()
					_ = removeAllParallel(p, depth-1)
				}(filepath.Join(dir, e.Name()))
			}
			wg.Wait()
		}
	}
	return os.RemoveAll(dir)
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("copy %s: %w", src, err)
	}
	return out.Close()
}
