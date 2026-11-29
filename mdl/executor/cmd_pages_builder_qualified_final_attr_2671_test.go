// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// ako/mxcli#2671 (mendixlabs/mxcli#1983): `sort by Mod.Card_Task/Mod.Task.LastActivityAt`
// was stored as the attribute `Mod.Task.Mod.Task.LastActivityAt`. The path
// resolver qualified the final segment with the hop's destination whether or not
// it was qualified already. check and exec passed, mxbuild crashed loading the
// project (ArgumentNullException, no CE to point at the page), and `fix widgets`
// crashed on it too. The resolver is shared, so a DataGrid 2 column, a dynamic
// text parameter and an input binding wrote the same doubled name.
func TestResolveAssociationAttributePath_QualifiedFinalAttribute_2671(t *testing.T) {
	tests := []struct {
		name, path, wantFinal, wantDest string
	}{
		{"fully qualified (the report)", "System.Session_User/System.User.Name", "System.User.Name", "System.User"},
		{"entity-qualified, read in the destination's module", "System.Session_User/User.Name", "System.User.Name", "System.User"},
		{"qualified with the specialization stepped to", "System.Session_User/MyFirstModule.Account/MyFirstModule.Account.FullName", "MyFirstModule.Account.FullName", "MyFirstModule.Account"},
		{"inherited, qualified with the declaring generalization", "System.Session_User/MyFirstModule.Account/System.User.Name", "System.User.Name", "MyFirstModule.Account"},
		{"inherited, qualified with the specialization", "System.Session_User/MyFirstModule.Account/MyFirstModule.Account.Name", "System.User.Name", "MyFirstModule.Account"},
		{"bare (control)", "System.Session_User/Name", "System.User.Name", "System.User"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			finalQN, steps, ok := specializationStepPB("System.Session").resolveAssociationAttributePath(tc.path)
			if !ok {
				t.Fatalf("path %q unresolved", tc.path)
			}
			if finalQN != tc.wantFinal {
				t.Errorf("finalQN = %q, want %q", finalQN, tc.wantFinal)
			}
			if len(steps) != 1 || steps[0].Association != "System.Session_User" || steps[0].DestinationEntity != tc.wantDest {
				t.Errorf("steps = %+v, want one {System.Session_User → %s}", steps, tc.wantDest)
			}
		})
	}

	// An attribute qualified with an entity the path does not arrive at is not
	// one the runtime can read there. Unresolved, rather than written as an
	// attribute of the wrong entity.
	for _, path := range []string{
		"System.Session_User/MyFirstModule.Other.FullName",
		"System.Session_User/MyFirstModule.Account.FullName", // a specialization, not stepped to
	} {
		if final, _, ok := specializationStepPB("System.Session").resolveAssociationAttributePath(path); ok {
			t.Errorf("%q resolved to %q; the path does not reach that entity", path, final)
		}
	}
}
