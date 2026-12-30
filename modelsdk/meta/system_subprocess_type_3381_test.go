// SPDX-License-Identifier: Apache-2.0

package meta

import "testing"

// ako/mxcli#3381 (mendixlabs/mxcli#2281): a data grid column on
// System.WorkflowSubProcess.SubProcessType was refused by check as CE1613,
// though mx check 11.18.0 accepts it at 0 errors and WorkflowCommons 4.13.0
// binds it. The attribute is an enumeration on System.WorkflowSubProcessType
// (Event, Adhoc), read from the System domain model in the 11.18.0
// deployment/model/model.mdp.
//
// It is newer than its entity: "SubProcessType" is in the modeler assembly
// (Mendix.Modeler.Core.dll) of 11.18.0 and absent from 11.8.0, 11.14.0 and
// 11.17.0, which all carry the WorkflowSubProcessState control. A 11.17 model
// naming it would be the CE1613 the check reported.
func TestWorkflowSubProcessType_3381(t *testing.T) {
	attr := func(atLeast func(int, int) bool) (SystemAttrDef, bool) {
		for _, e := range ModelerSystemEntitiesIn(atLeast) {
			if e.Name != "WorkflowSubProcess" {
				continue
			}
			for _, a := range e.Attributes {
				if a.Name == "SubProcessType" {
					return a, true
				}
			}
		}
		return SystemAttrDef{}, false
	}
	enumIn := func(atLeast func(int, int) bool) bool {
		for _, e := range SystemEnumerationsIn(atLeast) {
			if e.Name == "System.WorkflowSubProcessType" {
				return len(e.Values) == 2 && e.Values[0] == "Event" && e.Values[1] == "Adhoc"
			}
		}
		return false
	}

	for name, atLeast := range map[string]func(int, int) bool{"11.18": atLeastVersion(11, 18), "current platform": nil} {
		a, ok := attr(atLeast)
		if !ok {
			t.Errorf("%s: System.WorkflowSubProcess has no SubProcessType", name)
		} else if a.Type != "Enumeration" || a.EnumQN != "System.WorkflowSubProcessType" {
			t.Errorf("%s: SubProcessType is %s %s, measured Enumeration System.WorkflowSubProcessType", name, a.Type, a.EnumQN)
		}
		if !enumIn(atLeast) {
			t.Errorf("%s: System.WorkflowSubProcessType {Event, Adhoc} is not listed", name)
		}
	}

	before := atLeastVersion(11, 17)
	if _, ok := attr(before); ok {
		t.Error("11.17 has no WorkflowSubProcess.SubProcessType")
	}
	if enumIn(before) {
		t.Error("11.17 has no System.WorkflowSubProcessType")
	}
	// Control: the entity and its older attributes stay in 11.17.
	found := false
	for _, e := range ModelerSystemEntitiesIn(before) {
		if e.Name == "WorkflowSubProcess" {
			for _, a := range e.Attributes {
				found = found || a.Name == "State"
			}
		}
	}
	if !found {
		t.Error("control: 11.17 must keep WorkflowSubProcess.State")
	}
}

// The same probe found two more modeler-visible members the table lacked:
// WorkflowActivityRecord.SubProcessKey (in the assembly from 11.8.0) and
// OwnedSubProcessKey (11.18.0 only), both String(200) in the 11.18.0 model.mdp.
func TestWorkflowActivityRecordSubProcessKeys_3381(t *testing.T) {
	has := func(atLeast func(int, int) bool, name string) bool {
		for _, e := range ModelerSystemEntitiesIn(atLeast) {
			if e.Name == "WorkflowActivityRecord" {
				for _, a := range e.Attributes {
					if a.Name == name {
						return a.Type == "String" && a.Length == 200
					}
				}
			}
		}
		return false
	}
	for _, tc := range []struct {
		version func(int, int) bool
		label   string
		key     string
		want    bool
	}{
		{atLeastVersion(11, 18), "11.18", "SubProcessKey", true},
		{atLeastVersion(11, 18), "11.18", "OwnedSubProcessKey", true},
		{atLeastVersion(11, 8), "11.8", "SubProcessKey", true},
		{atLeastVersion(11, 17), "11.17", "OwnedSubProcessKey", false},
		{atLeastVersion(11, 7), "11.7", "SubProcessKey", false},
	} {
		if got := has(tc.version, tc.key); got != tc.want {
			t.Errorf("%s: WorkflowActivityRecord.%s String(200) present = %v, want %v", tc.label, tc.key, got, tc.want)
		}
	}
}
