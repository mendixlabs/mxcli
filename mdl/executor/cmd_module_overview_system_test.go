// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

func TestIsSystemModule(t *testing.T) {
	if !isSystemModule("System") {
		t.Error("System should be a system module")
	}
	for _, n := range []string{"MyModule", "Sales"} {
		if isSystemModule(n) {
			t.Errorf("%s should not be a system module", n)
		}
	}
}
