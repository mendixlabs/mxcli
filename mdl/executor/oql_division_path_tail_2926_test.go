// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2926 (upstream mendixlabs/mxcli#2067): an association path whose
// last step is an attribute starting with an underscore (or a lower-case
// letter) was read as a division — `…/MyFirstModule.Parent/_IsClean` — and
// refused as MDL030 by check and exec, --no-check included. The query is valid
// and Studio Pro builds it.
func TestValidateOQLSyntax_PathEndingInUnderscoreAttributeIsNoDivision_2926(t *testing.T) {
	divisionRefusals := func(oql string) []string {
		var out []string
		for _, v := range ValidateOQLSyntax(oql) {
			if strings.Contains(v.Message, "not division") {
				out = append(out, v.Message)
			}
		}
		return out
	}
	for _, oql := range []string{
		"select c.Name as Name from MyFirstModule.Child as c where c.Name != '' and c/MyFirstModule.Child_Parent/MyFirstModule.Parent/_IsClean = false",
		"select c.Name as Name from MyFirstModule.Child as c where c/MyFirstModule.Child_Parent/MyFirstModule.Parent/isClean = false",
		"select c/MyFirstModule.Child_Parent/MyFirstModule.Parent / _IsClean as Clean from MyFirstModule.Child as c",
	} {
		if got := divisionRefusals(oql); len(got) != 0 {
			t.Errorf("%s\n  refused as a division: %v", oql, got)
		}
	}
	// Control: a real division is still refused.
	for _, oql := range []string{
		"select c.Amount / 2 as Half from MyFirstModule.Child as c",
		"select c.Amount / c.Count as Avg from MyFirstModule.Child as c",
		"select (c.Amount) / 2 as Half from MyFirstModule.Child as c",
	} {
		if got := divisionRefusals(oql); len(got) == 0 {
			t.Errorf("%s\n  a division was not refused", oql)
		}
	}
}
