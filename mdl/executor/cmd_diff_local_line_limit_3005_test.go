// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// diffLocalManyUnits commits nothing, then adds n enumeration units, so a
// diff-local against HEAD reports n new documents.
func diffLocalManyUnits(t *testing.T, n int) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	proj := t.TempDir()
	writeEnumUnit(t, proj, "Base")
	gitIn(t, proj, "init", "-q")
	gitIn(t, proj, "add", "-A")
	gitIn(t, proj, "commit", "-q", "-m", "base")
	for i := range n {
		id := fmt.Sprintf("6b6b6b6b-1111-2222-3333-%012d", i)
		unit := filepath.Join(proj, "mprcontents", "6b", "6b", id+".mxunit")
		if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
			t.Fatal(err)
		}
		data, err := bson.Marshal(map[string]any{
			"$Type":  "Enumerations$Enumeration",
			"Name":   fmt.Sprintf("Status%d", i),
			"Values": []any{int32(3), map[string]any{"$Type": "Enumerations$EnumerationValue", "Name": "V"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(unit, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(proj, "mprcontents")
}

func diffLocalExecutor(contentsDir string) (*Executor, *bytes.Buffer) {
	out := &bytes.Buffer{}
	e := New(out)
	e.backend = &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		VersionFunc:     func() types.MPRVersion { return 2 },
		ContentsDirFunc: func() string { return contentsDir },
	}
	return e, out
}

// ako/mxcli#3005 (mendixlabs/mxcli#2105): diff-local runs outside Execute, so
// the output guard kept the 10,000-line limit of the statement before it and
// nothing read whether it had cut the output: 477 of 800 new microflows were
// shown, the last cut mid-statement, exit 0. A diff is bounded by the change
// set, as a module dump is by its module: it has no default limit, and an
// explicit MXCLI_OUTPUT_LINE_LIMIT that cuts it is an error.
func TestDiffLocal_OutputIsNotSilentlyCut_3005(t *testing.T) {
	const n = 30
	contents := diffLocalManyUnits(t, n)

	t.Run("no default limit", func(t *testing.T) {
		t.Setenv("MXCLI_OUTPUT_LINE_LIMIT", "")
		e, out := diffLocalExecutor(contents)
		// The limit a previous statement left on the guard, as CONNECT does
		// for the CLI; a small one stands in for the 10,000 lines.
		e.guard.reset(20)
		if err := e.DiffLocal("HEAD", DiffOptions{}); err != nil {
			t.Fatalf("DiffLocal: %v", err)
		}
		got := out.String()
		for i := range n {
			if !strings.Contains(got, fmt.Sprintf("Status%d ", i)) && !strings.Contains(got, fmt.Sprintf("Status%d\n", i)) {
				t.Errorf("document Status%d missing from the output", i)
			}
		}
		if !strings.Contains(got, fmt.Sprintf("%d new", n)) {
			t.Errorf("summary missing or wrong:\n%s", lastLines(got, 3))
		}
	})

	t.Run("explicit limit is an error", func(t *testing.T) {
		t.Setenv("MXCLI_OUTPUT_LINE_LIMIT", "20")
		e, _ := diffLocalExecutor(contents)
		err := e.DiffLocal("HEAD", DiffOptions{})
		if err == nil || !strings.Contains(err.Error(), "output truncated") {
			t.Fatalf("want the truncation error, got %v", err)
		}
	})
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
