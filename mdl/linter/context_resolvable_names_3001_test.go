// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#3001 (mendixlabs/mxcli#2101): MPR018 resolved a literal against
// the names the rule iterators return, which leave out platform modules — the
// System module and every Marketplace module — so 'Administration.Account'
// (a Marketplace module's entity, which describe finds) was reported as
// resolving to nothing. ResolvableNames is every module's names. The control
// is that the iterators still leave the platform modules out.
func TestResolvableNamesIncludePlatformModules_3001(t *testing.T) {
	ctx := linter.NewLintContext(systemLeakFixture(t), nil)
	names := map[string]bool{}
	for n := range ctx.ResolvableNames() {
		names[n] = true
	}
	for _, mod := range []string{"Racing", "System", "CommunityCommons"} {
		for _, qn := range []string{mod + ".Entity" + mod, mod + ".MF" + mod, mod + ".Page" + mod,
			mod + ".Enum" + mod, mod + ".Const" + mod, mod + ".Snip" + mod} {
			if !names[qn] {
				t.Errorf("ResolvableNames lacks %s", qn)
			}
		}
	}
	for e := range ctx.Entities() {
		if e.ModuleName != "Racing" {
			t.Errorf("control: Entities() returned %s, a platform module's entity", e.QualifiedName)
		}
	}
}
