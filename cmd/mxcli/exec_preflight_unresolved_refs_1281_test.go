// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	modelsdkbackend "github.com/mendixlabs/mxcli/mdl/backend/modelsdk"
	"github.com/mendixlabs/mxcli/mdl/deprecation"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#1281 (mendixlabs/mxcli#1061): `check --references` refused an
// image entry the collection does not hold and a `show page` target that does
// not exist, while `exec` wrote both ("Created page" / "Created microflow",
// exit 0) and mxbuild then reported CE1613 twice. A page button's microflow
// target was the control: exec already refused that one. The follow-up in the
// same issue: a task queue created earlier in the script was reported as "task
// queue not found" by both check and exec, refusing a valid script.
//
// The contract pinned here is the one the check-script skill promises: exec
// refuses exactly what `check --references` refuses, before writing anything.
// Each case asserts both halves — the refusal (or its absence) AND that the
// check-side resolver agrees — so a resolver that drifts on either side fails.
func TestExecPreflightRefusesWhatCheckReferencesRefuses(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "pedapp")
	if _, err := os.Stat(filepath.Join(src, "PedApp.mpr")); err != nil {
		t.Skipf("PedApp fixture not found: %v", err)
	}
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(src, "PedApp.mpr"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "PedApp.mpr"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(dir, "mprcontents"), os.DirFS(filepath.Join(src, "mprcontents"))); err != nil {
		t.Fatal(err)
	}
	mpr := filepath.Join(dir, "PedApp.mpr")
	exec := executor.New(io.Discard)
	exec.SetBackendFactory(func() backend.FullBackend { return modelsdkbackend.New() })
	if err := exec.Execute(&ast.ConnectStmt{Path: mpr}); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = exec.Execute(&ast.DisconnectStmt{}) })

	cases := []struct {
		name   string
		script string
		// want is what the pre-flight output must name; empty means the
		// script must run (no refusal, and check reports nothing).
		want []string
	}{
		{
			name: "image entry the collection does not hold",
			script: `mdl 1;
create page MyFirstModule.P1281Img (Title: 'Img', Layout: Atlas_Core.Atlas_Default) {
  placeholder Main {
    image imgBad (Image: 'MyFirstModule.Images.NoSuchImage')
  }
};
`,
			want: []string{"image not found: NoSuchImage in image collection MyFirstModule.Images"},
		},
		{
			name: "show page target that does not exist",
			script: `mdl 1;
create microflow MyFirstModule.ACT_1281Show ()
begin
  show page MyFirstModule.NoSuchPage;
end;
`,
			want: []string{"page not found: MyFirstModule.NoSuchPage (referenced by show page)"},
		},
		{
			// The issue's control: exec refused this one even before the fix.
			name: "control: button microflow target that does not exist",
			script: `mdl 1;
create page MyFirstModule.P1281Btn (Title: 'Btn', Layout: Atlas_Core.Atlas_Default) {
  placeholder Main {
    actionbutton b1 (Caption: 'Go', Action: call microflow MyFirstModule.ACT_NoSuchFlow)
  }
};
`,
			want: []string{"microflow not found: MyFirstModule.ACT_NoSuchFlow"},
		},
		{
			// The positive control for the two rows above: the same constructs
			// naming a stored image and a stored page run.
			name: "stored image entry and stored page",
			script: `mdl 1;
create page MyFirstModule.P1281ImgOk (Title: 'Img', Layout: Atlas_Core.Atlas_Default) {
  placeholder Main {
    image imgOk (Image: 'MyFirstModule.Images._1')
  }
};
create microflow MyFirstModule.ACT_1281ShowOk ()
begin
  show page MyFirstModule.Home_Web;
end;
`,
		},
		{
			// The follow-up: a queue the script creates before binding a call
			// to it is not "not found".
			name: "task queue created earlier in the script",
			script: `mdl 1;
create task queue MyFirstModule.Work1281 (Parallelism: 1);
create microflow MyFirstModule.SUB_Work1281 ()
begin
  log info 'work';
end;
create microflow MyFirstModule.ACT_Enqueue1281 ()
begin
  call microflow MyFirstModule.SUB_Work1281() in queue MyFirstModule.Work1281;
end;
`,
		},
		{
			// ...and a queue nobody creates still is.
			name: "task queue that does not exist",
			script: `mdl 1;
create microflow MyFirstModule.SUB_Work1281b ()
begin
  log info 'work';
end;
create microflow MyFirstModule.ACT_Enqueue1281b ()
begin
  call microflow MyFirstModule.SUB_Work1281b() in queue MyFirstModule.NoSuchQueue;
end;
`,
			want: []string{"task queue not found: MyFirstModule.NoSuchQueue"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, errs := visitor.Build(tc.script)
			if len(errs) > 0 {
				t.Fatal(errs[0])
			}
			var out bytes.Buffer
			refusal := execPreflight(exec, prog, mpr, "s.mdl", false, false, false, deprecation.Warn, &out, false)

			// The check side: `check --references` runs this resolver.
			checkErrs, _ := exec.ValidateProgramWithWarnings(prog)

			if len(tc.want) == 0 {
				if refusal != "" {
					t.Fatalf("a valid script was refused: %s\n%s", refusal, out.String())
				}
				if len(checkErrs) > 0 {
					t.Fatalf("check --references reports a valid script: %v", checkErrs)
				}
				return
			}
			if !strings.Contains(refusal, "Nothing was written") {
				t.Fatalf("exec must refuse what check refuses; got refusal %q\n%s", refusal, out.String())
			}
			if len(checkErrs) == 0 {
				t.Fatalf("check --references no longer reports this script; exec refused it:\n%s", out.String())
			}
			for _, w := range tc.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("pre-flight output must name %q:\n%s", w, out.String())
				}
			}
		})
	}
}
