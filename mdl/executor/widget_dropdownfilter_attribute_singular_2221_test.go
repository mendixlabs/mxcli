// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3192 (mendixlabs/mxcli#2221): `dropdownfilter ddState (Attribute: State)`
// — the singular spelling every other widget takes — was dropped without a word.
// The definition mapped only the `Attributes:` list onto `attr`, so the filter
// stayed attrChoice "auto"; in a gallery's filter bar there is no column to
// inherit from, and the running page showed "Unable to get filter store".
func TestDropdownFilter2221_SingularAttributeIsStoredOnAttr(t *testing.T) {
	cw, err := buildDropdownFilter(t, `dropdownfilter ddState (Attribute: Status)`)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := storedAttribute(t, cw, "attr"); got != "Tmp.Item.Status" {
		t.Errorf("attr = %q, want Tmp.Item.Status — the filter has lost its attribute", got)
	}
	if got := storedPrimitive(t, cw, "attrChoice"); got != "linked" {
		t.Errorf("attrChoice = %q, want linked — under \"auto\" the editorConfig hides `attr`", got)
	}
}

// CONTROL: the list spelling #1519 fixed still lands in the same place.
func TestDropdownFilter2221_ListSpellingUnchanged(t *testing.T) {
	cw, err := buildDropdownFilter(t, `dropdownfilter ddState (Attributes: [Status])`)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := storedAttribute(t, cw, "attr"); got != "Tmp.Item.Status" {
		t.Errorf("attr = %q, want Tmp.Item.Status", got)
	}
}

// End to end, the reported shape: a gallery's filter bar on the Studio
// Pro-authored PedApp fixture. describe reads `attr` back as `Attributes: [A]`.
func TestGalleryDropdownFilter2221_SingularAttributeRoundTrips(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	if err := afRun(t, exec, `create page MyFirstModule.Gal2221 (Title: 'Accounts', Layout: Atlas_Core.Atlas_Default) {
  gallery galAccounts (DataSource: database from Administration.Account) {
    filter f1 { dropdownfilter ddActive (Attribute: Active) }
    dynamictext textG (Content: 'item')
  }
};`); err != nil {
		t.Fatalf("create page: %v", err)
	}
	described := describeOn(t, exec, out, "MyFirstModule.Gal2221")
	if !strings.Contains(described, "dropdownfilter ddActive (Attributes: [Active])") {
		t.Errorf("the gallery's drop-down filter lost its attribute:\n%s", described)
	}
}

// The sibling filters had the same gap: `textfilter tf (Attribute: A)` — the
// spelling `mxcli syntax page` itself shows — matched only their `Attributes:`
// list mode, so in a gallery the filter was stored with no attribute.
func TestGalleryFilters2221_SingularAttributeRoundTrips(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	if err := afRun(t, exec, `create page MyFirstModule.GalF2221 (Title: 'Accounts', Layout: Atlas_Core.Atlas_Default) {
  gallery galAccounts (DataSource: database from Administration.Account) {
    filter f1 {
      textfilter tfName (Attribute: Name)
      datefilter dfLogin (Attribute: LastLogin)
    }
    dynamictext textG (Content: 'item')
  }
};`); err != nil {
		t.Fatalf("create page: %v", err)
	}
	described := describeOn(t, exec, out, "MyFirstModule.GalF2221")
	for _, want := range []string{"textfilter tfName (Attributes: [Name]", "datefilter dfLogin (Attributes: [LastLogin]"} {
		if !strings.Contains(described, want) {
			t.Errorf("missing %q — the filter lost its attribute:\n%s", want, described)
		}
	}
}
