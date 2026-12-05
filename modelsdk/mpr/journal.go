// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/mendixlabs/mxcli/internal/procalive"
)

// Journal makes a run of writes all-or-nothing: what every Writer in the process
// changes on disk while it is open can be put back with Rollback
// (mendixlabs/mxcli#1408).
//
// # Why
//
// `mxcli exec` applies a script one statement at a time, each written as it
// runs. A statement that fails at write time — after the pre-check passed — left
// every earlier statement on disk: a created module, a dropped document that the
// failing create was meant to replace. The model is valid, so nothing downstream
// notices that it is half a script.
//
// # How
//
// It is a before-image journal, not a write buffer. Writes still land as they
// always have — reconciled against what is stored, elided when they change
// nothing, carrying stored identities (ADR-0008) — so every later statement reads
// the project the earlier ones produced, and the identity rules see exactly what
// they see without a journal. What the journal adds is a copy of each file as it
// was before the run first touched it:
//
//   - the SQLite .mpr (with any -wal / -journal beside it), copied at the first
//     write to that project. Every write reaches storage through guardWrite
//     first, so the copy always predates the first change.
//   - each mprcontents/ unit file (MPR v2), copied, or noted as absent, the first
//     time the run writes, replaces or deletes it.
//
// Rollback puts the copies back and removes what the run created, which leaves
// the project byte-identical to where the run began. It must run after every
// connection to the project is closed: the .mpr is replaced underneath SQLite.
//
// The generated .java / .js source of a code action, written beside the model,
// is journaled too: its writer calls JournalFile before it writes, renames,
// moves or deletes a source file (ako/mxcli#2829). Another writer of files
// beside the model must do the same to be rolled back.
type Journal struct {
	mu      sync.Mutex
	dir     string                // holds the before-images
	dbs     map[string][]dbBackup // keyed by absolute .mpr path
	files   map[string]string     // unit file -> its copy, "" when it did not exist
	dirs    []string              // directories the run created, innermost last
	n       int
	tainted error // a copy that failed; Rollback cannot be trusted past it

	// durable is set for a journal kept in the project (BeginJournalIn): its
	// manifest lists every before-image, so a run that dies before Commit or
	// Rollback is rolled back by the next one (RecoverJournals).
	durable bool
	started time.Time
}

type dbBackup struct {
	path string // the live file: x.mpr, x.mpr-wal, x.mpr-journal
	copy string // "" when the file did not exist at the snapshot
}

var (
	journalMu     sync.Mutex
	activeJournal *Journal
)

// BeginJournal opens a journal for every write this process makes until Commit
// or Rollback. Only one can be open.
func BeginJournal() (*Journal, error) {
	journalMu.Lock()
	defer journalMu.Unlock()
	if activeJournal != nil {
		return nil, errors.New("a write journal is already open")
	}
	dir, err := os.MkdirTemp("", "mxcli-journal-")
	if err != nil {
		return nil, fmt.Errorf("open write journal: %w", err)
	}
	activeJournal = &Journal{dir: dir, dbs: map[string][]dbBackup{}, files: map[string]string{}}
	return activeJournal, nil
}

// BeginJournalIn opens a journal like BeginJournal, kept in the project at
// projectDir (.mxcli/journal/<run>/) instead of a temporary folder, with a
// manifest of its before-images written before each change it protects.
//
// A run killed between its first write and Commit or Rollback — a crash, a
// kill -9, a closed terminal — used to leave the project half-written, and its
// before-images in a temporary folder nothing looked at again. The next run
// that takes the project's write lock now finds the journal and rolls it back
// first (RecoverJournals), so a run is all or nothing even when it never ends
// (ako/mxcli#2845).
func BeginJournalIn(projectDir string) (*Journal, error) {
	journalMu.Lock()
	defer journalMu.Unlock()
	if activeJournal != nil {
		return nil, errors.New("a write journal is already open")
	}
	root := filepath.Join(projectDir, ".mxcli", "journal")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("open write journal: %w", err)
	}
	dir, err := os.MkdirTemp(root, "run-")
	if err != nil {
		return nil, fmt.Errorf("open write journal: %w", err)
	}
	j := &Journal{dir: dir, dbs: map[string][]dbBackup{}, files: map[string]string{}, durable: true, started: time.Now()}
	if err := j.saveManifest(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("open write journal: %w", err)
	}
	activeJournal = j
	return j, nil
}

// journalManifest is what a durable journal records on disk: whose run it is,
// and every before-image Rollback would put back.
type journalManifest struct {
	Version int                         `json:"version"`
	PID     int                         `json:"pid"`
	Host    string                      `json:"host"`
	Started time.Time                   `json:"started"`
	Files   map[string]string           `json:"files"` // file -> its copy, "" when it did not exist
	Dirs    []string                    `json:"dirs"`  // directories the run created, innermost last
	DBs     map[string][]manifestBackup `json:"dbs"`   // .mpr -> its database files
}

type manifestBackup struct {
	Path string `json:"path"`
	Copy string `json:"copy"`
}

const journalManifestName = "manifest.json"

// saveManifest writes the manifest atomically — a temporary file synced and
// renamed over the old one — so a crash leaves the previous complete manifest
// or the new one, never half of one. The caller holds j.mu, or owns j alone.
func (j *Journal) saveManifest() error {
	host, _ := os.Hostname()
	m := journalManifest{Version: 1, PID: os.Getpid(), Host: host, Started: j.started,
		Files: j.files, Dirs: j.dirs, DBs: map[string][]manifestBackup{}}
	for p, bs := range j.dbs {
		for _, b := range bs {
			m.DBs[p] = append(m.DBs[p], manifestBackup{Path: b.path, Copy: b.copy})
		}
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	tmp := filepath.Join(j.dir, journalManifestName+".tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(j.dir, journalManifestName))
}

// RecoveredRun is a run that died with its journal open and was rolled back.
type RecoveredRun struct {
	PID     int
	Started time.Time
}

// RecoverJournals rolls back every durable journal under projectDir whose run
// is gone, and removes it. Call it with the project's write lock held and the
// project not yet opened: the .mpr may be replaced. A journal still owned by a
// live process on this host is left alone, as is the one this process has
// open. A journal that cannot be rolled back is kept and reported, so the
// caller can refuse to write over a half-written project.
func RecoverJournals(projectDir string) ([]RecoveredRun, error) {
	root := filepath.Join(projectDir, ".mxcli", "journal")
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read write journals: %w", err)
	}
	host, _ := os.Hostname()
	var open string
	if j := currentJournal(); j != nil {
		open = j.dir
	}
	var recovered []RecoveredRun
	var errs []error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if dir == open {
			continue
		}
		data, rerr := os.ReadFile(filepath.Join(dir, journalManifestName))
		if errors.Is(rerr, os.ErrNotExist) {
			// The manifest is written before the first change, so a journal
			// without one changed nothing.
			_ = os.RemoveAll(dir)
			continue
		}
		if rerr != nil {
			errs = append(errs, fmt.Errorf("read write journal %s: %w", dir, rerr))
			continue
		}
		var m journalManifest
		if err := json.Unmarshal(data, &m); err != nil {
			errs = append(errs, fmt.Errorf("read write journal %s: %w", dir, err))
			continue
		}
		if m.Host == host && m.PID != os.Getpid() && procalive.Alive(m.PID) {
			continue
		}
		dbs := map[string][]dbBackup{}
		for p, bs := range m.DBs {
			for _, b := range bs {
				dbs[p] = append(dbs[p], dbBackup{path: b.Path, copy: b.Copy})
			}
		}
		if rerrs := restoreAll(m.Files, m.Dirs, dbs); len(rerrs) > 0 {
			errs = append(errs, fmt.Errorf("roll back the interrupted run in %s: %w", dir, errors.Join(rerrs...)))
			continue
		}
		_ = os.RemoveAll(dir)
		recovered = append(recovered, RecoveredRun{PID: m.PID, Started: m.Started})
	}
	return recovered, errors.Join(errs...)
}

func currentJournal() *Journal {
	journalMu.Lock()
	defer journalMu.Unlock()
	return activeJournal
}

func (j *Journal) close() {
	journalMu.Lock()
	if activeJournal == j {
		activeJournal = nil
	}
	journalMu.Unlock()
	_ = os.RemoveAll(j.dir)
}

// Touched reports whether the run wrote anything that Rollback would restore.
func (j *Journal) Touched() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.dbs) > 0 || len(j.files) > 0
}

// Commit keeps what the run wrote and discards the before-images.
func (j *Journal) Commit() { j.close() }

// Rollback restores every journaled file to its state before the run. Every
// connection to the journaled projects must be closed first.
func (j *Journal) Rollback() error {
	defer j.close()
	j.mu.Lock()
	defer j.mu.Unlock()
	var errs []error
	if j.tainted != nil {
		errs = append(errs, fmt.Errorf("write journal incomplete: %w", j.tainted))
	}
	errs = append(errs, restoreAll(j.files, j.dirs, j.dbs)...)
	return errors.Join(errs...)
}

// restoreAll puts back what a journal recorded: the files, then removes the
// directories the run created (only empty ones), then the databases.
func restoreAll(files map[string]string, dirs []string, dbs map[string][]dbBackup) []error {
	var errs []error
	for path, copy := range files {
		if err := restoreFile(path, copy); err != nil {
			errs = append(errs, err)
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i]) // only succeeds when empty, as deleteUnit does
	}
	for _, backups := range dbs {
		for _, b := range backups {
			if err := restoreFile(b.path, b.copy); err != nil {
				errs = append(errs, err)
			}
		}
		// The shared-memory index describes the WAL just replaced; SQLite
		// rebuilds it on the next open.
		if len(backups) > 0 {
			_ = os.Remove(backups[0].path + "-shm")
		}
	}
	return errs
}

// journalDB snapshots a project's database before its first write in the run.
func journalDB(mprPath string) error {
	j := currentJournal()
	if j == nil {
		return nil
	}
	abs, err := filepath.Abs(mprPath)
	if err != nil {
		abs = mprPath
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, done := j.dbs[abs]; done {
		return nil
	}
	var backups []dbBackup
	for _, p := range []string{abs, abs + "-wal", abs + "-journal"} {
		c, err := j.backup(p)
		if err != nil {
			j.tainted = err
			return fmt.Errorf("write journal: %w", err)
		}
		backups = append(backups, dbBackup{path: p, copy: c})
	}
	j.dbs[abs] = backups
	return j.recorded()
}

// JournalFile records the state of a file beside the model — a code action's
// generated source under javasource/ or javascriptsource/ — before the run
// first writes, renames, moves or deletes it, and the folders a write is about
// to create. Call it before the change, with the path the change touches (both
// ends of a rename or move). Rollback then restores it like a unit file.
//
// The journal covered only the model, so a rolled-back exec left a code
// action's source written, renamed or deleted while it reported the project
// as it was (ako/mxcli#2829). Without an open journal it does nothing.
func JournalFile(path string) error {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return journalFile(path)
}

// journalFile records a unit file's state before the run first changes it.
func journalFile(path string) error {
	j := currentJournal()
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, done := j.files[path]; done {
		return nil
	}
	// Directories the write is about to create, outermost first.
	var missing []string
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil || d == filepath.Dir(d) {
			break
		}
		missing = append([]string{d}, missing...)
	}
	c, err := j.backup(path)
	if err != nil {
		j.tainted = err
		return fmt.Errorf("write journal: %w", err)
	}
	j.files[path] = c
	j.dirs = append(j.dirs, missing...)
	return j.recorded()
}

// recorded saves the manifest of a durable journal after a new before-image
// is in it, before the caller changes the file it protects. A manifest that
// cannot be saved taints the journal and refuses the write: going on would
// change a file a crash could not put back. The caller holds j.mu.
func (j *Journal) recorded() error {
	if !j.durable {
		return nil
	}
	if err := j.saveManifest(); err != nil {
		j.tainted = err
		return fmt.Errorf("write journal: %w", err)
	}
	return nil
}

// backup copies path into the journal and returns the copy, or "" when path
// does not exist.
func (j *Journal) backup(path string) (string, error) {
	src, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer src.Close()
	j.n++
	dst := filepath.Join(j.dir, strconv.Itoa(j.n))
	if err := copyTo(dst, src); err != nil {
		return "", fmt.Errorf("copy %s: %w", path, err)
	}
	return dst, nil
}

// restoreFile puts a before-image back, or removes a file the run created. The
// copy is written beside the target and renamed over it, so a failure part-way
// leaves the file the run wrote rather than a truncated one.
func restoreFile(path, copy string) error {
	if copy == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("roll back %s: %w", path, err)
		}
		return nil
	}
	src, err := os.Open(copy)
	if err != nil {
		return fmt.Errorf("roll back %s: %w", path, err)
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("roll back %s: %w", path, err)
	}
	tmp := path + ".rollback"
	if err := copyTo(tmp, src); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("roll back %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("roll back %s: %w", path, err)
	}
	return nil
}

func copyTo(dst string, src io.Reader) error {
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Close()
		return err
	}
	// On disk before the change it protects, so a crash cannot leave a
	// manifest pointing at a copy the OS had not written yet.
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
