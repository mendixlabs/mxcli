// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// ako/mxcli#3086 (mendixlabs/mxcli#2148): a page's `Layout:` was never
// resolved by check, so a misspelt layout name or layout module passed
// "All references valid" while exec refused the page ("references layout …
// which was not found") after writing what came before it. A layout's own
// outer layout was already resolved (mendixlabs/mxcli#1411); the page header
// is the same reference.
func TestCheckPageLayout_UnknownLayoutIsRefused(t *testing.T) {
	exec, _, dir := openPedAppCopy(t)
	for _, c := range []struct{ name, layout string }{
		{"misspelt layout", "Atlas_Core.Atlas_TopBarz"},
		{"misspelt module", "Atlas_Corez.Atlas_TopBar"},
	} {
		t.Run(c.name, func(t *testing.T) {
			assertAgree(t, exec, dir,
				"mdl 1;\ncreate or modify page MyFirstModule.ZzLP (Title: 'P', Layout: "+c.layout+") {\n  dynamictext txtA (Content: 'x')\n};",
				c.layout)
		})
	}
}

// The controls: a stored layout, and a layout created earlier in the script.
func TestCheckPageLayout_ResolvableLayoutPasses(t *testing.T) {
	exec, _, dir := openPedAppCopy(t)
	assertAgree(t, exec, dir,
		"mdl 1;\ncreate or modify page MyFirstModule.ZzLP (Title: 'P', Layout: Atlas_Core.Atlas_TopBar) {\n  dynamictext txtA (Content: 'x')\n};", "")
	if got := agreeCheck(t, exec, dir, `mdl 1;
create layout MyFirstModule.ZzL (layouttype: 'Responsive', Layout: Atlas_Core.Atlas_TopBar) {
  placeholder Main {
    container c1 { placeholder Main }
  }
};
create page MyFirstModule.ZzLP2 (Title: 'P', Layout: MyFirstModule.ZzL) {
  dynamictext txtA (Content: 'x')
};`); len(got) != 0 {
		t.Fatalf("a layout created in the same script must resolve, check reported: %v", got)
	}
}
