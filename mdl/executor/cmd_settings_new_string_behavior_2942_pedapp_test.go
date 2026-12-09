// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/settingsoverlay"
)

// ako/mxcli#2942: Mendix 11 deprecates the old string behaviour — `mx check -d`
// on 11.17.0 reports CW0700 "The old string behavior is deprecated and will be
// removed in Mendix 12" while the Web UI part stores EnableNewStringBehavior
// false, and nothing once it is true (measured on a fresh 11.17.0 project, the
// flag flipped in the stored unit). A new 11.17 project stores true; a project
// converted from 10.x stores false. mxcli had no statement for it, so a
// converted project could not clear CW0700 without Studio Pro.

// storedNewStringBehavior is the EnableNewStringBehavior the project's Web UI
// part stores, and whether it stores one.
func storedNewStringBehavior(t *testing.T, exec *Executor) (value, stored bool) {
	t.Helper()
	ps, err := exec.newExecContext(context.Background()).Backend.GetProjectSettings()
	if err != nil {
		t.Fatal(err)
	}
	part := storedWebUISettings(ps)
	if part == nil || !settingsoverlay.Has(part, "EnableNewStringBehavior") {
		return false, false
	}
	v, _ := part["EnableNewStringBehavior"].(bool)
	return v, true
}

func TestAlterSettingsWebUI_EnableNewStringBehavior(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if _, stored := storedNewStringBehavior(t, exec); !stored {
		t.Fatal("PedApp (11.13) stores no EnableNewStringBehavior; the test proves nothing")
	}

	// A converted project's state (PedApp stores it), then the fix for CW0700:
	// the second statement is the write, and the stored value is the check.
	for _, want := range []bool{false, true} {
		wrote := want // PedApp stores false: the first is unchanged, the second a write
		src := "mdl 1;\nalter settings webui ( EnableNewStringBehavior: " + map[bool]string{false: "false", true: "true"}[want] + " );"
		out.Reset()
		if err := agreeExec(t, exec, src); err != nil {
			t.Fatalf("%s: %v\n%s", src, err, out.String())
		}
		if strings.Contains(out.String(), "Updated webui settings") != wrote {
			t.Errorf("%s: output %q, want a write: %v", src, out.String(), wrote)
		}
		if got, _ := storedNewStringBehavior(t, exec); got != want {
			t.Fatalf("after %q the part stores EnableNewStringBehavior %v", src, got)
		}
	}

	// describe prints it, and its output replays without a write.
	out.Reset()
	if err := exec.Execute(&ast.DescribeStmt{ObjectType: ast.DescribeSettings}); err != nil {
		t.Fatal(err)
	}
	desc := out.String()
	if !strings.Contains(desc, "EnableNewStringBehavior: true") {
		t.Fatalf("describe settings does not print EnableNewStringBehavior:\n%s", desc)
	}
	out.Reset()
	if err := agreeExec(t, exec, desc); err != nil {
		t.Fatalf("re-exec describe: %v\n%s", err, out.String())
	}
	// A write prints "Updated webui settings" (as the true statement above
	// does); an unchanged settings statement is folded into the in-sync count.
	if strings.Contains(out.String(), "Updated") {
		t.Errorf("re-running describe's text wrote the settings:\n%s", out.String())
	}
	if got, _ := storedNewStringBehavior(t, exec); !got {
		t.Error("re-running describe's text changed EnableNewStringBehavior")
	}
}

// A project whose Mendix version does not store the property (it arrived in
// 11.6) is refused rather than told it was updated: the overlay will not
// introduce a property the version does not define.
func TestAlterSettingsWebUI_EnableNewStringBehaviorNotStored(t *testing.T) {
	ctx, _, written := webUICtx(t, "Yes", true) // stores UseOptimizedClient only
	err := alterSettings(ctx, &ast.AlterSettingsStmt{
		Section: "webui", Properties: map[string]any{"EnableNewStringBehavior": true},
	})
	if err == nil || !strings.Contains(err.Error(), "does not store") || !strings.Contains(err.Error(), "11.6") {
		t.Fatalf("expected a refusal naming the version that added it, got %v", err)
	}
	if *written != nil {
		t.Error("a refused statement still wrote the settings")
	}
}
