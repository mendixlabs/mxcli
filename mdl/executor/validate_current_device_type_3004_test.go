// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// #3004: Mendix provides $currentDeviceType in a microflow (mx check: 0 errors on
// 11.12.8) and not in a nanoflow (CE0109). MDL098 refused it in both.
func TestUndefinedVariable_CurrentDeviceType_3004(t *testing.T) {
	mf := `create microflow Mr.SUB_IsPhone () returns Boolean
begin
  return $currentDeviceType = System.DeviceType.Phone;
end;`
	if got := undefinedVarViolations(t, mf); len(got) != 0 {
		t.Errorf("microflow: $currentDeviceType reported: %v", got[0].Message)
	}
	nf := `create nanoflow Mr.NF_IsPhone () returns Boolean
begin
  return $currentDeviceType = System.DeviceType.Phone;
end;`
	if got := undefinedVarViolations(t, nf); len(got) != 1 {
		t.Errorf("nanoflow: want one MDL098 (CE0109), got %d", len(got))
	}
}
