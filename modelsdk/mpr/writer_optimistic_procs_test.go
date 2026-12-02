// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/internal/projectlock"
)

// Real multi-process concurrency test for optimistic unit writes
// (mendixlabs/mxcli#2015). Two OS processes (this test binary re-executed) loop on
// the SAME unit of a copy of testdata/pedapp: each attempt opens the project,
// reads the unit, adds a field unique to the process and the attempt, writes the
// unit back, closes. At the end the parent counts the writes that returned
// success but whose field is not in the stored unit: lost updates.
//
// Variants: option off, option on, and the project write lock (the same
// internal/projectlock the exec command takes) held for each whole attempt.
//
// Opt-in, because it spawns processes and takes a while (about a minute at 100):
//
//	MPR_RACE_ITERS=100 go test ./modelsdk/mpr -run TestOptimisticAcrossProcesses -v -count=1
//
// Without MPR_RACE_ITERS, or under -short, it is skipped. What it asserts: with
// the project write lock nothing is lost and nothing fails; with the option on,
// nothing a process was told it wrote is missing from the unit, whatever else
// happened. The rows without either are measurements: how much the unprotected
// path loses on this machine is logged, not asserted.

const raceWorkerEnv = "MPR_RACE_WORKER"

type raceResult struct {
	Written   []string `json:"written"`
	Conflicts int      `json:"conflicts"`
	OtherErrs int      `json:"other_errs"`
	ErrSample string   `json:"err_sample"`
}

func raceUnit(t testing.TB, project string) string {
	r, err := Open(project)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	units, err := r.ListUnitsByType("Microflows$Microflow")
	if err != nil || len(units) == 0 {
		t.Fatalf("no microflow unit in fixture: %v", err)
	}
	return units[0].ID
}

// TestRaceWorker is the child process; it does nothing in a normal run.
func TestRaceWorker(t *testing.T) {
	id := os.Getenv(raceWorkerEnv)
	if id == "" {
		t.Skip("child of TestOptimisticAcrossProcesses only")
	}
	project := os.Getenv("MPR_RACE_PROJECT")
	unit := os.Getenv("MPR_RACE_UNIT")
	iters, _ := strconv.Atoi(os.Getenv("MPR_RACE_ITERS"))
	gap, _ := strconv.Atoi(os.Getenv("MPR_RACE_GAP_US"))
	mode := os.Getenv("MPR_RACE_OPT")
	useLock := os.Getenv("MPR_RACE_LOCK") == "1"
	rng := rand.New(rand.NewSource(time.Now().UnixNano() ^ int64(os.Getpid())))

	var res raceResult
	note := func(err error) {
		if _, ok := err.(*UnitConflictError); ok {
			res.Conflicts++
			return
		}
		res.OtherErrs++
		if res.ErrSample == "" {
			res.ErrSample = err.Error()
		}
	}
	for i := 0; i < iters; i++ {
		func() {
			if useLock {
				release, err := projectlock.Acquire(project, projectlock.Options{Purpose: "race " + id, Wait: 2 * time.Minute})
				if err != nil {
					note(err)
					return
				}
				defer release()
			}
			w, err := NewWriter(project)
			if err != nil {
				note(err)
				return
			}
			defer w.Close()
			w.SetOptimisticUnitWrites(mode == "1")
			if err := w.reader.buildUnitCache(); err != nil {
				note(err)
				return
			}
			raw, err := w.reader.GetRawUnitBytes(unit)
			if err != nil {
				note(err)
				return
			}
			var doc bson.D
			if err := bson.Unmarshal(raw, &doc); err != nil {
				note(err)
				return
			}
			name := fmt.Sprintf("Zz%s_%03d", id, i)
			doc = append(doc, bson.E{Key: name, Value: int32(i)})
			out, err := bson.Marshal(doc)
			if err != nil {
				note(err)
				return
			}
			if gap > 0 { // the time a real script spends between reading and writing
				time.Sleep(time.Duration(rng.Intn(gap+1)) * time.Microsecond)
			}
			if err := w.UpdateRawUnit(unit, out); err != nil {
				note(err)
				return
			}
			res.Written = append(res.Written, name)
		}()
	}
	b, _ := json.Marshal(res)
	if err := os.WriteFile(os.Getenv("MPR_RACE_OUT"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyTree(t testing.TB, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

type raceOutcome struct {
	Name                                  string
	Successes, Lost, Conflicts, OtherErrs int
	Elapsed                               time.Duration
	ErrSample                             string
}

func runRace(t *testing.T, name string, mode string, lock bool, gapUS, iters int) raceOutcome {
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "testdata", "pedapp"), root)
	project := filepath.Join(root, "PedApp.mpr")
	unit := raceUnit(t, project)

	start := time.Now()
	type child struct {
		cmd *exec.Cmd
		out string
		buf *strings.Builder
	}
	var kids []child
	for _, id := range []string{"A", "B"} {
		outFile := filepath.Join(root, "res-"+id+".json")
		cmd := exec.Command(os.Args[0], "-test.run=^TestRaceWorker$", "-test.count=1")
		cmd.Env = append(os.Environ(),
			raceWorkerEnv+"="+id,
			"MPR_RACE_PROJECT="+project, "MPR_RACE_UNIT="+unit,
			"MPR_RACE_ITERS="+strconv.Itoa(iters), "MPR_RACE_GAP_US="+strconv.Itoa(gapUS),
			"MPR_RACE_OUT="+outFile,
			"MPR_RACE_OPT="+mode,
			"MPR_RACE_LOCK="+map[bool]string{true: "1", false: "0"}[lock],
		)
		sb := &strings.Builder{}
		cmd.Stdout, cmd.Stderr = sb, sb
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		kids = append(kids, child{cmd, outFile, sb})
	}
	out := raceOutcome{Name: name}
	var written []string
	for _, k := range kids {
		if err := k.cmd.Wait(); err != nil {
			t.Fatalf("worker failed: %v\n%s", err, k.buf.String())
		}
		var res raceResult
		b, err := os.ReadFile(k.out)
		if err != nil {
			t.Fatalf("no result: %v\n%s", err, k.buf.String())
		}
		if err := json.Unmarshal(b, &res); err != nil {
			t.Fatal(err)
		}
		written = append(written, res.Written...)
		out.Conflicts += res.Conflicts
		out.OtherErrs += res.OtherErrs
		if out.ErrSample == "" {
			out.ErrSample = res.ErrSample
		}
	}
	out.Elapsed = time.Since(start)

	r, err := Open(project)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	raw, err := r.GetRawUnitBytes(unit)
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, e := range doc {
		have[e.Key] = true
	}
	out.Successes = len(written)
	for _, n := range written {
		if !have[n] {
			out.Lost++
		}
	}
	return out
}

func TestOptimisticAcrossProcesses(t *testing.T) {
	if testing.Short() || os.Getenv(raceWorkerEnv) != "" || os.Getenv("MPR_RACE_ITERS") == "" {
		t.Skip("multi-process race measurement: set MPR_RACE_ITERS (e.g. 100) to run")
	}
	iters := 40
	if v, err := strconv.Atoi(os.Getenv("MPR_RACE_ITERS")); err == nil && v > 0 {
		iters = v
	}
	t.Logf("2 processes x %d attempts each on one unit of a copy of testdata/pedapp", iters)
	t.Logf("%-34s %9s %5s %9s %9s %8s", "variant", "succeeded", "lost", "conflicts", "othererrs", "elapsed")
	for _, gap := range []int{0, 5000} {
		for _, v := range []struct {
			name string
			mode string
			lock bool
		}{
			{"option off, no lock", "0", false},
			{"option ON, no lock", "1", false},
			{"option off, WITH lock", "0", true},
			{"option ON, WITH lock", "1", true},
		} {
			o := runRace(t, v.name, v.mode, v.lock, gap, iters)
			t.Logf("%-34s %9d %5d %9d %9d %8s  gap<=%dus %s", fmt.Sprintf("%s", o.Name), o.Successes, o.Lost, o.Conflicts, o.OtherErrs, o.Elapsed.Round(time.Millisecond), gap, o.ErrSample)
			if v.lock && o.Lost != 0 {
				t.Errorf("%s: lock variant lost %d", v.name, o.Lost)
			}
			if v.mode == "1" && o.Lost != 0 {
				t.Errorf("%s: %d writes reported as done are missing from the unit", v.name, o.Lost)
			}
			if v.mode == "1" && !v.lock && o.OtherErrs != 0 {
				t.Errorf("%s: %d errors other than conflicts: %s", v.name, o.OtherErrs, o.ErrSample)
			}
		}
	}
}
