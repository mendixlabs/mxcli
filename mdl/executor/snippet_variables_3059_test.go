// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3059 (mendixlabs/mxcli#2130): `create snippet … (Variables: (…))`
// reported "Created snippet" and stored an empty Variables list; describe
// printed no variables, so a describe → create or modify round trip of a
// snippet that has them dropped them; and a create or modify that stated them
// was "Unchanged". A snippet's variables are written, printed, and kept.
package executor

import (
	"context"
	"strings"
	"testing"
)

const snippet3059 = `mdl 1;
create snippet MyFirstModule.SNIP_Photos3059 (Variables: ( $PhotoCount: Integer = 0, $ViewPhotoID: Integer = 0 )) {
  container cPhotos (Visible: '$PhotoCount > 0') {
    dynamictext txtCount (Content: 'Photos')
  }
};`

// storedSnippetVariables returns the names of the snippet's stored variables.
func storedSnippetVariables(t *testing.T, exec *Executor, name string) []string {
	t.Helper()
	ctx := exec.newExecContext(context.Background())
	snippets, err := snippetsNamed(ctx.Backend, name)
	if err != nil || len(snippets) != 1 {
		t.Fatalf("snippet %s: %v (%d found)", name, err, len(snippets))
	}
	raw, err := ctx.Backend.GetRawUnit(snippets[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, v := range getBsonArrayMaps(raw["Variables"]) {
		if v["$Type"] != "Forms$LocalVariable" {
			t.Errorf("stored variable is a %v, want Forms$LocalVariable", v["$Type"])
		}
		n, _ := v["Name"].(string)
		names = append(names, n)
	}
	return names
}

func TestSnippetVariables(t *testing.T) {
	exec, out := openPedAppFixture(t)
	if err := agreeExec(t, exec, snippet3059); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	const want = "PhotoCount,ViewPhotoID"
	if got := strings.Join(storedSnippetVariables(t, exec, "SNIP_Photos3059"), ","); got != want {
		t.Fatalf("create stored variables %q, want %q", got, want)
	}

	d := describeOut(t, exec, "describe snippet MyFirstModule.SNIP_Photos3059;")
	if !strings.Contains(d, "Variables: ( $PhotoCount: Integer = 0, $ViewPhotoID: Integer = 0 )") {
		t.Fatalf("describe does not print the variables:\n%s", d)
	}

	// describe's output, executed, is the stored snippet: nothing changes.
	out.Reset()
	if err := agreeExec(t, exec, "mdl 1;\n"+d); err != nil {
		t.Fatalf("round trip: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Unchanged snippet") {
		t.Errorf("the round trip rewrote the snippet:\n%s", out.String())
	}
	if got := strings.Join(storedSnippetVariables(t, exec, "SNIP_Photos3059"), ","); got != want {
		t.Errorf("round trip left variables %q, want %q", got, want)
	}

	// A create or modify that states a different variable list is a change.
	out.Reset()
	changed := strings.Replace(snippet3059, "create snippet", "create or modify snippet", 1)
	changed = strings.Replace(changed, ", $ViewPhotoID: Integer = 0", ", $ViewPhotoID: Integer = 0, $Shown: Boolean = false", 1)
	if err := agreeExec(t, exec, changed); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if got := strings.Join(storedSnippetVariables(t, exec, "SNIP_Photos3059"), ","); got != want+",Shown" {
		t.Errorf("create or modify stored variables %q, want %q", got, want+",Shown")
	}
}
