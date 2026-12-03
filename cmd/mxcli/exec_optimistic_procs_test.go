// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// mendixlabs/mxcli#2015, with the compiled binary: real processes writing one
// project at once. Opt-in, because it needs a built mxcli and spawns processes:
//
//	MXCLI_OPT_BIN=/path/to/mxcli go test ./cmd/mxcli -run TestOptimisticBinary -v -count=1
//
// Optional: MXCLI_OPT_STMTS (statements per process, default 40).
//
// mxcli has no switch to run exec without the project write lock, so the
// processes that write without it are the piped-stdin session (`mxcli -p x < file`,
// which does not take the lock) and, in the last test, a writer inside the test
// process. A statement of a session reports "Created entity" when it is run; the
// write of the domain model lands later and reports its own failure ("did not
// take effect"), so "created" is not the same as "written", and the question the
// tests ask is whether what was reported lost went unreported.

func optBinary(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("MXCLI_OPT_BIN")
	if bin == "" || testing.Short() {
		t.Skip("real-process test: set MXCLI_OPT_BIN to a built mxcli to run it")
	}
	return bin
}

func optStatements() int {
	if n, err := strconv.Atoi(os.Getenv("MXCLI_OPT_STMTS")); err == nil && n > 0 {
		return n
	}
	return 40
}

type binRun struct {
	stdout, stderr string
	code           int
}

func runBinary(t *testing.T, bin string, env []string, stdin string, args ...string) binRun {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", bin, err)
	}
	return binRun{out.String(), errb.String(), code}
}

// optProject is a copy of the fixture with an empty module Opt2015 in it; it
// returns the project and the id of that module's domain model unit.
func optProject(t *testing.T, bin string) (path, domainModel string) {
	t.Helper()
	dir := copyFixtureTree(t, "../../testdata/testapp-views")
	path = filepath.Join(dir, "TestApp.mpr")
	before := domainModelIDs(t, path)
	setup := filepath.Join(dir, "setup.mdl")
	if err := os.WriteFile(setup, []byte("mdl 1;\ncreate module Opt2015;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := runBinary(t, bin, nil, "", "exec", "-p", path, setup); r.code != 0 {
		t.Fatalf("setup: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for id := range domainModelIDs(t, path) {
		if !before[id] {
			return path, id
		}
	}
	t.Fatal("the new module has no domain model unit")
	return "", ""
}

func domainModelIDs(t *testing.T, path string) map[string]bool {
	t.Helper()
	r, err := mpr.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	units, err := r.ListUnitsByType("DomainModels$DomainModel")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, u := range units {
		ids[string(u.ID)] = true
	}
	return ids
}

func entityScript(who string, n int) string {
	var sb strings.Builder
	sb.WriteString("mdl 1;\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&sb, "create persistent entity Opt2015.E%s_%d (Name: String(100));\n", who, i)
	}
	return sb.String()
}

var entityName = regexp.MustCompile(`Opt2015\.E[A-Z]_\d+`)

func finalEntities(t *testing.T, bin, path string) map[string]bool {
	t.Helper()
	r := runBinary(t, bin, nil, "", "-p", path, "-c", "show entities in Opt2015")
	if r.code != 0 {
		t.Fatalf("show entities: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	got := map[string]bool{}
	for _, m := range entityName.FindAllString(r.stdout, -1) {
		got[m] = true
	}
	return got
}

func createdIn(out string) []string {
	var created []string
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "Created entity: "); ok {
			created = append(created, rest)
		}
	}
	return created
}

// Two sessions without the write lock, writing entities into one module (one
// domain model unit) at once. With the option off the loss is silent; with it on
// every loss is reported.
func TestOptimisticBinary_TwoUnlockedSessions(t *testing.T) {
	bin := optBinary(t)
	n := optStatements()
	for _, on := range []bool{false, true} {
		name := map[bool]string{false: "option off", true: "option ON"}[on]
		t.Run(name, func(t *testing.T) {
			path, _ := optProject(t, bin)
			env := []string{mpr.OptimisticWritesEnv + "=" + map[bool]string{false: "", true: "1"}[on]}
			runs := make([]binRun, 2)
			var wg sync.WaitGroup
			for i, who := range []string{"A", "B"} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					runs[i] = runBinary(t, bin, env, entityScript(who, n), "-p", path)
				}()
			}
			wg.Wait()

			final := finalEntities(t, bin, path)
			created, missing, reported := 0, 0, 0
			for _, r := range runs {
				reported += strings.Count(r.stdout+r.stderr, "did not take effect")
				for _, e := range createdIn(r.stdout) {
					created++
					if !final[e] {
						missing++
					}
				}
			}
			t.Logf("%s: %d statements reported created, %d in the project, %d missing, %d failures reported", name, created, len(final), missing, reported)
			if on && missing > 0 && reported == 0 {
				t.Errorf("%d entities reported created are missing and no failure was reported: silent loss", missing)
			}
			if on && reported > 0 {
				joined := runs[0].stdout + runs[1].stdout
				if !strings.Contains(joined, "was changed by another writer since it was read; re-run the script") {
					t.Errorf("failures reported without the conflict message:\n%s", joined)
				}
			}
			rep := verifyHashes(t, path)
			if !rep.Clean() {
				t.Errorf("ContentsHash index does not match the files after the run: %+v", rep)
			}
		})
	}
}

// Two `exec` processes, which take the write lock: nothing is lost and nothing
// fails, with the option off or on. The option changes nothing next to the lock.
func TestOptimisticBinary_TwoExecsWithTheLockAreUnaffected(t *testing.T) {
	bin := optBinary(t)
	n := optStatements()
	for _, on := range []bool{false, true} {
		name := map[bool]string{false: "option off", true: "option ON"}[on]
		t.Run(name, func(t *testing.T) {
			path, _ := optProject(t, bin)
			env := []string{mpr.OptimisticWritesEnv + "=" + map[bool]string{false: "", true: "1"}[on]}
			runs := make([]binRun, 2)
			var wg sync.WaitGroup
			for i, who := range []string{"A", "B"} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					script := filepath.Join(filepath.Dir(path), "s"+who+".mdl")
					if err := os.WriteFile(script, []byte(entityScript(who, n)), 0o644); err != nil {
						t.Error(err)
						return
					}
					runs[i] = runBinary(t, bin, env, "", "exec", "-p", path, script)
				}()
			}
			wg.Wait()
			for i, r := range runs {
				if r.code != 0 {
					t.Errorf("exec %d: exit %d\n%s%s", i, r.code, r.stdout, r.stderr)
				}
			}
			if final := finalEntities(t, bin, path); len(final) != 2*n {
				t.Errorf("%d entities in the project, want %d", len(final), 2*n)
			}
		})
	}
}

// An `exec` with the option on against a writer that does not take the lock (one
// inside this test, committing to the same domain model every few
// milliseconds): when exec is refused it exits 75 with the conflict message, says
// that it did not roll back, and nothing the other writer committed is lost.
func TestOptimisticBinary_ExecAgainstAnUnlockedWriter(t *testing.T) {
	bin := optBinary(t)
	n := optStatements()
	sawConflict := false
	for attempt := 1; attempt <= 6 && !sawConflict; attempt++ {
		path, unit := optProject(t, bin)
		script := filepath.Join(filepath.Dir(path), "s.mdl")
		if err := os.WriteFile(script, []byte(entityScript("X", n)), 0o644); err != nil {
			t.Fatal(err)
		}

		stop := make(chan struct{})
		done := make(chan []string)
		go func() { done <- otherWriterLoop(t, path, unit, stop) }()
		r := runBinary(t, bin, []string{mpr.OptimisticWritesEnv + "=1"}, "", "exec", "-p", path, script)
		close(stop)
		confirmed := <-done

		final := finalEntities(t, bin, path)
		switch r.code {
		case 0:
			if len(final) != n {
				t.Errorf("exec exited 0 but %d of %d entities are in the project", len(final), n)
			}
		case exitUnitConflict:
			sawConflict = true
			for _, want := range []string{"was changed by another writer since it was read; re-run the script", "Not rolled back"} {
				if !strings.Contains(r.stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
				}
			}
			if strings.Contains(r.stderr, "Nothing was written") {
				t.Errorf("exec claims to have rolled back after a conflict:\n%s", r.stderr)
			}
		default:
			t.Fatalf("exec exited %d, want 0 or 75:\n%s%s", r.code, r.stdout, r.stderr)
		}
		if lost := markersMissing(t, path, confirmed); len(lost) > 0 {
			t.Errorf("attempt %d: %d of the other writer's %d committed changes are gone: %v", attempt, len(lost), len(confirmed), lost)
		}
		if rep := verifyHashes(t, path); !rep.Clean() {
			t.Errorf("attempt %d: ContentsHash index does not match the files: %+v", attempt, rep)
		}
		t.Logf("attempt %d: exec exit %d, other writer committed %d changes, %d entities in the project", attempt, r.code, len(confirmed), len(final))
	}
	if !sawConflict {
		t.Log("no conflict happened in 6 attempts; the exit-75 path is covered by TestExecWithOptimisticWritesRefusesAndKeepsTheOtherWritersChange")
	}
}

// otherWriterLoop commits one marker at a time to the Opt2015 domain model until
// stop is closed, through its own writer with the option on, and returns the
// markers whose write returned success.
func otherWriterLoop(t *testing.T, path, unit string, stop <-chan struct{}) []string {
	var confirmed []string
	for i := 0; ; i++ {
		select {
		case <-stop:
			return confirmed
		default:
		}
		time.Sleep(5 * time.Millisecond)
		func() {
			w, err := mpr.NewWriter(path)
			if err != nil {
				return
			}
			defer w.Close()
			w.SetOptimisticUnitWrites(true)
			raw, err := w.Reader().GetRawUnitBytes(unit)
			if err != nil {
				return
			}
			var doc bson.D
			if bson.Unmarshal(raw, &doc) != nil {
				return
			}
			name := fmt.Sprintf("ZzMark%04d", i)
			out, err := bson.Marshal(append(doc, bson.E{Key: name, Value: int32(i)}))
			if err != nil {
				return
			}
			if w.UpdateRawUnit(unit, out) == nil {
				confirmed = append(confirmed, name)
			}
		}()
	}
}

func markersMissing(t *testing.T, path string, confirmed []string) []string {
	t.Helper()
	r, err := mpr.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	units, err := r.ListUnitsByType("DomainModels$DomainModel")
	if err != nil {
		t.Fatal(err)
	}
	var lost []string
	for _, name := range confirmed {
		found := false
		for _, u := range units {
			if bytes.Contains(u.Contents, append([]byte(name), 0)) {
				found = true
			}
		}
		if !found {
			lost = append(lost, name)
		}
	}
	return lost
}

func verifyHashes(t *testing.T, path string) *mpr.ContentsHashReport {
	t.Helper()
	r, err := mpr.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	rep, err := r.VerifyContentsHashes()
	if err != nil {
		t.Fatal(err)
	}
	return rep
}
