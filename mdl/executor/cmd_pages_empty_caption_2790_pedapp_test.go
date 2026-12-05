// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2790 (upstream mendixlabs/mxcli#2039): `create or modify snippet`
// changing a link button's caption from 'Abmelden' to empty kept 'Abmelden' and
// reported "Unchanged". An empty caption was built as a text with no
// translation at all, and the write path's translation carry, which never
// overwrites a language the rebuild wrote but fills the ones it did not,
// copied the stored en_US text back. A stated empty caption is now written the
// way Studio Pro stores one: the language with an empty text.
func TestCreateOrModify_EmptyButtonCaptionReplacesStored_Issue2790(t *testing.T) {
	exec, out := openPedAppFixture(t)
	if err := afRun(t, exec, `mdl 1;
create or modify snippet PedApp.Snip2790 {
  linkbutton lnk (Caption: 'Abmelden', Action: sign out)
  actionbutton btn (Caption: 'Keep', Action: sign out)
};`); err != nil {
		t.Fatalf("setup: %v", err)
	}
	out.Reset()
	if err := afRun(t, exec, `mdl 1;
create or modify snippet PedApp.Snip2790 {
  linkbutton lnk (Caption: '', Action: sign out)
  actionbutton btn (Caption: 'Keep', Action: sign out)
};`); err != nil {
		t.Fatalf("modify: %v", err)
	}
	if strings.Contains(out.String(), "Unchanged") {
		t.Errorf("the caption change was reported as no change: %s", out.String())
	}
	out.Reset()
	if err := afRun(t, exec, "describe snippet PedApp.Snip2790;"); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if strings.Contains(got, "Abmelden") {
		t.Errorf("the stored caption came back:\n%s", got)
	}
	// Control: the button whose caption the script restates keeps it.
	if !strings.Contains(got, "Caption: 'Keep'") {
		t.Errorf("control: the other button lost its caption:\n%s", got)
	}

	// Leaving the caption out is not stating it empty: describe prints no
	// caption for the now-empty one, and re-executing that is unchanged.
	out.Reset()
	if err := afRun(t, exec, `mdl 1;
create or modify snippet PedApp.Snip2790 {
  linkbutton lnk (Action: sign out)
  actionbutton btn (Caption: 'Keep', Action: sign out)
};`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Unchanged") {
		t.Errorf("re-executing the description changed the snippet: %s", out.String())
	}
}
