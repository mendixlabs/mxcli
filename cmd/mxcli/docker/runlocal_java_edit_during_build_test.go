// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const javaActionTemplate = `package myfirstmodule.actions;

%s
import com.mendix.systemwideinterfaces.core.IContext;

public class JA_Probe extends CustomJavaAction<java.lang.String>
{
	@java.lang.Override
	public java.lang.String executeAction() throws Exception
	{
		// BEGIN USER CODE
		%s
		// END USER CODE
	}

	// BEGIN EXTRA CODE
	// END EXTRA CODE
}
`

func writeJavaAt(t *testing.T, path, imports, body string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	src := []byte(fmt.Sprintf(javaActionTemplate, imports, body))
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// TestJavaEditDuringBuildIsBuilt is ako/mxcli#3108 (upstream
// mendixlabs/mxcli#2164): a hand edit to a Java action's user code that landed
// while a model build ran was recorded as the build's own rewrite of the file,
// so no build followed and `run wait` timed out. mxbuild rewrites only the
// generated part around the user code; an edit inside BEGIN/END USER CODE is the
// user's, whenever it lands.
func TestJavaEditDuringBuildIsBuilt(t *testing.T) {
	dir := t.TempDir()
	mpr := filepath.Join(dir, "App.mpr")
	t0 := time.Now().Add(-time.Hour)
	touch(t, mpr, t0)
	action := filepath.Join(dir, "javasource", "myfirstmodule", "actions", "JA_Probe.java")
	writeJavaAt(t, action, "import java.util.List;", `return "ok";`, t0)

	base := sourceMTime(mpr)
	before := snapshotJavaSource(mpr)
	// The edit lands while the build runs.
	edited := t0.Add(time.Minute)
	writeJavaAt(t, action, "import java.util.List;", `return "okB1";`, edited)
	builtAt := t0.Add(2 * time.Minute)
	scaffold := buildScaffold{}
	scaffold.recordJava(mpr, before, builtAt)

	if got := sourceMTimeExcept(mpr, scaffold); !got.After(base) {
		t.Errorf("an edit to the user code during a build was taken for the build's rewrite: no build follows")
	}

	// Control: the build's own rewrite (an import dropped, the user code as it
	// was) is still not an edit.
	writeJavaAt(t, action, "import java.util.List;", `return "okB1";`, t0)
	base = sourceMTime(mpr)
	before = snapshotJavaSource(mpr)
	writeJavaAt(t, action, "", `return "okB1";`, t0.Add(time.Minute))
	scaffold = buildScaffold{}
	scaffold.recordJava(mpr, before, builtAt)
	if got := sourceMTimeExcept(mpr, scaffold); got.After(base) {
		t.Errorf("the build's rewrite of the generated part read as an edit (%v after %v)", got, base)
	}
}
