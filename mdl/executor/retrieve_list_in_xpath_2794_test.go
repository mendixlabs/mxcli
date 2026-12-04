// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2794 (upstream mendixlabs/mxcli#2043): under `mdl 1;`
// `retrieve … limit 1` binds a list of one, and a later retrieve that compares
// an association to it in its XPath — `[Lm.Doc_User = $AppUser]` — passed check
// while mx check reported CE0161 "Error(s) in XPath constraint." once per
// retrieve naming the variable. A member path through it ($AppUser/Name) was
// already MDL-RETRIEVE03; the whole variable as an XPath operand was not.

func xpathListFlow(rng, where string) string {
	return `mdl 1;
create microflow Lm.MF_X () begin
  retrieve $AppUser from Lm.AppUser where Name = 'a' ` + rng + `;
  retrieve $Docs from Lm.Doc where [` + where + `];
end;`
}

func TestRetrieveListInXPath_Issue2794(t *testing.T) {
	for name, where := range map[string]string{
		"association":    "Lm.Doc_User = $AppUser",
		"reversed":       "$AppUser = Lm.Doc_User",
		"nested in path": "Lm.Doc_Org/Lm.Org[Lm.Org_User = $AppUser]",
		"inside not()":   "not(Lm.Doc_User = $AppUser)",
	} {
		v := findViolation(violationsForMicroflowSource(t, xpathListFlow("limit 1", where)), retrieveListAsObjectRule)
		if v == nil {
			t.Errorf("%s: comparing a `limit 1` list in an XPath is not reported", name)
			continue
		}
		for _, want := range []string{"$AppUser", "list", "first", "CE0161"} {
			if !strings.Contains(v.Message+v.Suggestion, want) {
				t.Errorf("%s: violation lacks %q: %s / %s", name, want, v.Message, v.Suggestion)
			}
		}
	}
}

// CONTROL: the object range compared in the XPath is what mxbuild accepts.
func TestRetrieveListInXPath_Control_Issue2794(t *testing.T) {
	if v := findViolation(violationsForMicroflowSource(t, xpathListFlow("first", "Lm.Doc_User = $AppUser")), retrieveListAsObjectRule); v != nil {
		t.Errorf("unexpected %s: %s", v.RuleID, v.Message)
	}
}
