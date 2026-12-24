// SPDX-License-Identifier: Apache-2.0

package marketplace

import (
	"fmt"
	"os"
	"path/filepath"
)

// stagingDirPattern names the folder an update extracts its bundled files into
// before the model change. It sits inside the project so the move into place
// is a rename on the same filesystem, which needs no free space.
const stagingDirPattern = ".mxcli-update-*"

// stagedFiles is a package's bundled files extracted into a staging folder
// inside the project, not yet in their places.
//
// An update cannot write them into place before it drops the installed
// module: DROP MODULE removes the module's themesource, javasource and
// javascriptsource folders, so it deleted every file it had just written there
// and the update still reported them installed (ako/mxcli#3311). Nor can it
// extract them only after the drop: a refused entry or a full disk would then
// leave the model updated without its files (#641). Staging keeps both: the
// extraction, which is what fails, happens before the model is touched, and the
// move after the drop is renames.
type stagedFiles struct {
	dir    string
	files  []pendingFile // dst is the file's place in the project, body unused
	staged []string      // the file's path in dir, parallel to files
}

// stagePackageFiles decides and extracts a package's bundled files into a new
// staging folder in projectDir. On failure nothing is left behind.
func stagePackageFiles(mpkPath, projectDir string) (*stagedFiles, []SkippedFile, error) {
	pending, skipped, err := decidePackageFiles(mpkPath, projectDir)
	if err != nil {
		return nil, skipped, err
	}
	abs, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, skipped, fmt.Errorf("resolve project dir: %w", err)
	}
	dir, err := os.MkdirTemp(abs, stagingDirPattern)
	if err != nil {
		return nil, skipped, fmt.Errorf("create a staging folder in the project: %w", err)
	}
	s := &stagedFiles{dir: dir}
	toStage := make([]pendingFile, len(pending))
	for i, p := range pending {
		staged := filepath.Join(dir, p.rel)
		toStage[i] = pendingFile{dst: staged, rel: p.rel, body: p.body}
		s.files = append(s.files, pendingFile{dst: p.dst, rel: p.rel})
		s.staged = append(s.staged, staged)
	}
	if err := writePendingFiles(toStage); err != nil {
		_ = os.RemoveAll(dir)
		return nil, skipped, err
	}
	return s, skipped, nil
}

// written is the sorted project-relative paths of the staged files.
func (s *stagedFiles) written() []string { return pendingRels(s.files) }

// discard removes the staging folder without installing anything.
func (s *stagedFiles) discard() { _ = os.RemoveAll(s.dir) }

// commit moves every staged file into its place in the project, replacing what
// is there, and removes the staging folder.
func (s *stagedFiles) commit() error {
	defer s.discard()
	for i, f := range s.files {
		if err := os.MkdirAll(filepath.Dir(f.dst), 0o755); err != nil {
			return fmt.Errorf("create %s: %w", filepath.Dir(f.dst), err)
		}
		if os.Rename(s.staged[i], f.dst) == nil {
			continue
		}
		// A rename can be refused where a write is not (a file held open on
		// Windows, a folder on another volume): copy instead.
		body, err := os.ReadFile(s.staged[i])
		if err != nil {
			return fmt.Errorf("read staged %s: %w", f.rel, err)
		}
		if err := writePackageFile(f.dst, body, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", f.dst, err)
		}
	}
	return nil
}
