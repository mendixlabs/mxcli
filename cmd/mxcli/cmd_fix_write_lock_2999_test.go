// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/internal/projectlock"
	"github.com/spf13/cobra"
)

// ako/mxcli#2999 (mendixlabs/mxcli#2099): two `mxcli fix widgets` runs on one
// project deleted 3,948 units, a third of the app, because `fix widgets` did
// not take the write lock exec takes — and an exec started beside one went
// ahead unwarned. Every `fix` that writes now holds the project's lock: while
// another writer holds it, the run waits, then is refused with exit 75 and
// writes nothing. The read-only forms take no lock and still run.

func holdProjectLock(t *testing.T, mpr string) {
	t.Helper()
	release, err := projectlock.Acquire(mpr, projectlock.Options{Purpose: "exec other.mdl"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	old := projectWriteLockWait
	projectWriteLockWait = 200 * time.Millisecond
	t.Cleanup(func() { projectWriteLockWait = old })
}

func fixCommand(t *testing.T, c *cobra.Command, mpr string, flags map[string]string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&out)
	_ = c.Flags().Set("project", mpr)
	for k, v := range flags {
		if err := c.Flags().Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for k := range flags {
			_ = c.Flags().Set(k, c.Flags().Lookup(k).DefValue)
		}
	})
	return c, &out
}

func TestFixWidgets_WaitsForTheProjectWriteLock(t *testing.T) {
	mpr := copyPedApp(t)
	ran := false
	oldRun, oldResolve := runFixToolPreservingFormat, resolveFixToolMx
	runFixToolPreservingFormat = func(mxPath, mprPath, subcommand string, out, errOut io.Writer) (*docker.HarvestResult, error) {
		ran = true
		return &docker.HarvestResult{}, nil
	}
	resolveFixToolMx = func(string, string, string, io.Writer) (string, error) { return "mx", nil }
	t.Cleanup(func() { runFixToolPreservingFormat, resolveFixToolMx = oldRun, oldResolve })

	holdProjectLock(t, mpr)
	for _, c := range []*cobra.Command{fixWidgetsCmd, fixDesignPropertiesCmd} {
		ran = false
		cmd, _ := fixCommand(t, c, mpr, nil)
		err := cmd.RunE(cmd, nil)
		if code := exitCodeFor(err); code != exitProjectBusy {
			t.Errorf("fix %s with the lock held: exit %d (%v), want %d", c.Name(), code, err, exitProjectBusy)
		}
		if err != nil && !strings.Contains(err.Error(), "another mxcli process") {
			t.Errorf("fix %s: refusal does not say why: %v", c.Name(), err)
		}
		if ran {
			t.Errorf("fix %s ran the tool while another writer held the project", c.Name())
		}
	}
}

func TestFixHashesRepairAndPropertySets_WaitForTheProjectWriteLock(t *testing.T) {
	mpr := copyPedApp(t)
	revertOneUnit(t, mpr) // a mismatch for --repair to write
	before, _ := os.ReadFile(mpr)
	holdProjectLock(t, mpr)

	cmd, _ := fixCommand(t, fixHashesCmd, mpr, map[string]string{"repair": "true"})
	if code := exitCodeFor(cmd.RunE(cmd, nil)); code != exitProjectBusy {
		t.Errorf("fix hashes --repair with the lock held: exit %d, want %d", code, exitProjectBusy)
	}
	cmd, _ = fixCommand(t, fixPropertySetsCmd, mpr, nil)
	if code := exitCodeFor(cmd.RunE(cmd, nil)); code != exitProjectBusy {
		t.Errorf("fix property-sets with the lock held: exit %d, want %d", code, exitProjectBusy)
	}
	if after, _ := os.ReadFile(mpr); !bytes.Equal(before, after) {
		t.Error("the .mpr was written while another writer held the project")
	}

	// Control: the read-only forms take no lock, so they run.
	cmd, out := fixCommand(t, fixPropertySetsCmd, mpr, map[string]string{"dry-run": "true"})
	if err := cmd.RunE(cmd, nil); exitCodeFor(err) == exitProjectBusy {
		t.Errorf("fix property-sets --dry-run waited for the lock: %v\n%s", err, out)
	}
}
