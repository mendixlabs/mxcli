// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2579 (upstream mendixlabs/mxcli#1941): `create building block`
// and `drop building block`, and a describe that re-executes.
func TestBuildingBlock_CreateDescribeDrop_2579(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)

	const create = `mdl 1;
/** A card with a title. */
create building block MyFirstModule.BB_Card (DisplayName: 'Card with title', Category: 'Design system', CategoryWeight: 5) {
  container card (Class: 'card') {
    dynamictext title (Content: 'Card title', RenderMode: H4)
  }
};`
	if err := agreeExec(t, exec, create); err != nil {
		t.Fatalf("create: %v\n%s", err, out.String())
	}
	d := describeOut(t, exec, "describe building block MyFirstModule.BB_Card;")
	for _, want := range []string{
		"create or modify building block MyFirstModule.BB_Card (DisplayName: 'Card with title', Platform: Web, Category: 'Design system', CategoryWeight: 5)",
		"A card with a title.",
		"Card title",
	} {
		if !strings.Contains(d, want) {
			t.Errorf("describe lacks %q:\n%s", want, d)
		}
	}

	// A second create without `or modify` is refused; the describe output
	// re-executes to an unchanged block.
	if err := agreeExec(t, exec, create); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("a second create was not refused: %v", err)
	}
	out.Reset()
	if err := agreeExec(t, exec, "mdl 1;\n"+d); err != nil {
		t.Fatalf("describe → exec: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Unchanged building block MyFirstModule.BB_Card") {
		t.Errorf("describe → exec changed the block:\n%s", out.String())
	}

	// A Studio Pro-authored block: describe → exec leaves it as stored,
	// thumbnail and documentation URL included.
	atlas := describeOut(t, exec, "describe building block Atlas_Web_Content.Card_Action;")
	out.Reset()
	if err := agreeExec(t, exec, "mdl 1;\n"+atlas); err != nil {
		t.Fatalf("Atlas describe → exec: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Unchanged building block Atlas_Web_Content.Card_Action") {
		t.Errorf("describe → exec of a Studio Pro block rewrote it:\n%s", out.String())
	}

	if err := agreeExec(t, exec, "mdl 1;\ndrop building block MyFirstModule.BB_Card;"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := agreeExec(t, exec, "mdl 1;\ndrop building block MyFirstModule.BB_Card;"); err == nil {
		t.Error("a second drop was not refused")
	}
}
