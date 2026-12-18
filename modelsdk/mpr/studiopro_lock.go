// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mendixlabs/mxcli/internal/procalive"
)

// Studio Pro open-project guard (mendixlabs/mxcli#849).
//
// Studio Pro keeps the model in memory and does not reload it when another
// process changes the files. A write mxcli makes while the project is open is
// silently discarded the next time Studio Pro saves: the write succeeds, `mx
// check` passes, and the change is gone. So every write that would reach storage
// is refused while Studio Pro has the project open, unless the caller opted out
// (exec --force, or MXCLI_ALLOW_STUDIO_PRO_OPEN=1). Reads are never refused, and
// a write that reconciliation elides as a no-op never gets here, so re-running a
// script that is already applied keeps working.
//
// The signal is the lock file Studio Pro creates beside the .mpr while the
// project is open and removes on close: `<project>.mpr.lock`. Studio Pro's own
// generated .gitignore lists it (with the project name LOWER-cased — TestApp's
// says `testapp.mpr.lock` beside `TestApp.mpr`), so the name is matched without
// regard to case. A Studio Pro that crashed leaves the file behind; the message
// says so and how to proceed, because failing toward noise is the point — the
// failure this guards against is silent.

// AllowWritesWhileStudioProOpen disables the guard for this process. It is the
// `--force` of the CLI; nothing sets it implicitly.
var AllowWritesWhileStudioProOpen bool

// AllowStudioProOpenEnv is the environment variable that disables the guard,
// for commands that have no --force of their own (REPL, -c, other writers).
const AllowStudioProOpenEnv = "MXCLI_ALLOW_STUDIO_PRO_OPEN"

// StudioProOpenError reports a refused write.
type StudioProOpenError struct {
	MprPath  string
	LockPath string
	LockTime time.Time
	// LockPID is the ProcessId the lock file names, 0 when it names none
	// readable; LockPIDRunning whether a process of that id runs on this
	// machine (ako/mxcli#3170).
	LockPID        int
	LockPIDRunning bool
}

func (e *StudioProOpenError) Error() string {
	head := fmt.Sprintf("refusing to write %s: Studio Pro has this project open (lock file %s, last modified %s). "+
		"Studio Pro does not reload the model from disk, so its next save would silently discard this change. ",
		filepath.Base(e.MprPath), e.LockPath, e.LockTime.Format(time.RFC3339))
	override := fmt.Sprintf("re-run with --force (exec) or %s=1 to write anyway", AllowStudioProOpenEnv)
	switch {
	case e.LockPID > 0 && !e.LockPIDRunning:
		// The refusal stays: the choice to write is the caller's. But an
		// agent cannot tell a crash's leftover from an open project, and the
		// lock can (ako/mxcli#3170).
		return head + fmt.Sprintf("The lock names process %d, which is not running on this machine: "+
			"probably left behind by a Studio Pro crash. Delete the lock file, or %s",
			e.LockPID, override)
	case e.LockPID > 0:
		return head + fmt.Sprintf("The lock names process %d, which is running: "+
			"close the project in Studio Pro and retry, or write through Studio Pro with --mcp", e.LockPID)
	}
	return head + "Close the project in Studio Pro and retry, or write through Studio Pro with --mcp. " +
		"If Studio Pro is not running (a lock left behind by a crash), delete the lock file, or " + override
}

// NewStudioProOpenError is the refusal for mprPath's lock file at lock,
// with the process the lock names looked up (ako/mxcli#3170).
func NewStudioProOpenError(mprPath, lock string, mod time.Time) *StudioProOpenError {
	pid := lockProcessID(lock)
	return &StudioProOpenError{MprPath: mprPath, LockPath: lock, LockTime: mod,
		LockPID: pid, LockPIDRunning: pid > 0 && procalive.Alive(pid)}
}

// lockProcessID reads the ProcessId Studio Pro writes into its lock file
// ({"SessionId":"…","ProcessId":1234}); 0 when there is none to read.
func lockProcessID(lockPath string) int {
	data, err := os.ReadFile(lockPath)
	if err != nil {
		return 0
	}
	var lock struct {
		ProcessId int
	}
	if json.Unmarshal(data, &lock) != nil || lock.ProcessId <= 0 {
		return 0
	}
	return lock.ProcessId
}

// StudioProLockFile returns the path of the Studio Pro lock file beside mprPath,
// or "" when there is none.
func StudioProLockFile(mprPath string) (string, time.Time) {
	if mprPath == "" {
		return "", time.Time{}
	}
	dir, base := filepath.Split(mprPath)
	if dir == "" {
		dir = "."
	}
	want := base + ".lock"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", time.Time{}
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(e.Name(), want) {
			continue
		}
		var mod time.Time
		if info, err := e.Info(); err == nil {
			mod = info.ModTime()
		}
		return filepath.Join(dir, e.Name()), mod
	}
	return "", time.Time{}
}

// CheckStudioProOpen is the guard for a command that writes many units in a
// run that cannot stop half-way cleanly: it asks once, before the run starts,
// so the refusal is one message and the project untouched (ako/mxcli#2366).
func CheckStudioProOpen(mprPath string) error { return studioProOpenGuard(mprPath) }

// lockedAs maps a copy's .mpr (absolute) to the project whose lock decides for
// it. See GuardAsProject.
var lockedAs sync.Map

// GuardAsProject makes a write to the copy at copyMpr refused exactly when one
// to the project at projectMpr would be, and the refusal name the project's lock
// file and its time. diff runs a script on a scratch copy to show what exec
// would write; the copy carried the lock along with the rest of the folder, so
// the refusal named a lock in a temp folder, stamped with when the copy was
// made (ako/mxcli#2922). Call the returned func once the copy is gone.
func GuardAsProject(copyMpr, projectMpr string) (release func()) {
	key := absPath(copyMpr)
	lockedAs.Store(key, absPath(projectMpr))
	return func() { lockedAs.Delete(key) }
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// studioProOpenGuard is called immediately before a write reaches storage.
func studioProOpenGuard(mprPath string) error {
	if AllowWritesWhileStudioProOpen || os.Getenv(AllowStudioProOpenEnv) == "1" {
		return nil
	}
	if project, ok := lockedAs.Load(absPath(mprPath)); ok {
		mprPath = project.(string)
	}
	lock, mod := StudioProLockFile(mprPath)
	if lock == "" {
		return nil
	}
	return NewStudioProOpenError(mprPath, lock, mod)
}

// guardWrite applies the guard to this writer's project. Every write passes
// here before it changes anything, which is also what lets an open Journal copy
// the .mpr before the first change (journal.go).
func (w *Writer) guardWrite() error {
	if w.simulating {
		return ErrSimulatedWrite
	}
	if err := studioProOpenGuard(w.reader.path); err != nil {
		return err
	}
	return journalDB(w.reader.path)
}
