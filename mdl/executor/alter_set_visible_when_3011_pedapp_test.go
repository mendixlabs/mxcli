// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"strings"
	"testing"
)

// ako/mxcli#3011: `alter page … set (Visible: Status in (Running)) on w` — the
// line DESCRIBE prints for Studio Pro's "based on attribute value" — parsed as an
// expression and was stored as `Status in (Running)`: CE0117. It must store the
// attribute condition, resolved against the data container the widget sits in,
// and describe must print the same line back.
func TestAlterPageSet_VisibleWhen_3011(t *testing.T) {
	exec, out, dir := openPedAppCopy(t)
	const setup = `mdl 1;
create enumeration MyFirstModule.State3011 (Open 'Open', Done 'Done');
create persistent entity MyFirstModule.Task3011 (Title: String(100), State: MyFirstModule.State3011, Urgent: Boolean);
create page MyFirstModule.Page3011 (Title: 'T', Layout: Atlas_Core.PopupLayout, Params: ($Task: MyFirstModule.Task3011)) {
  dataview dvT (DataSource: $Task) {
    dynamictext txtOpen (Content: 'Open')
    textbox tbTitle (Label: 'Title', Attribute: Title)
  }
};`
	if err := agreeExec(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	assertAgree(t, exec, dir, "mdl 1;\nalter page MyFirstModule.Page3011 { set (Visible: State in (Open, empty)) on txtOpen };", "")
	assertAgree(t, exec, dir, "mdl 1;\nalter page MyFirstModule.Page3011 { set (Editable: Urgent in (true)) on tbTitle };", "")

	var buf bytes.Buffer
	saved := exec.output
	exec.output = &buf
	err := afRun(t, exec, "describe page MyFirstModule.Page3011;")
	exec.output = saved
	if err != nil {
		t.Fatal(err)
	}
	d := buf.String()
	for _, want := range []string{`Visible: State in ("Open", empty)`, "Editable: Urgent in (true)"} {
		if !strings.Contains(d, want) {
			t.Errorf("describe does not show %q:\n%s", want, d)
		}
	}
	if strings.Contains(d, "Visible: [") {
		t.Errorf("stored as an expression:\n%s", d)
	}

	// Control: a value the attribute does not have is refused, in both.
	assertAgree(t, exec, dir, "mdl 1;\nalter page MyFirstModule.Page3011 { set (Visible: State in (Closed)) on txtOpen };",
		"is not a value of")
}
