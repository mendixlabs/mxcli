// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3168 (mendixlabs/mxcli#2203): `TabIndex:` was refused on a
// container both in `create` (MDL-V1-WIDGETPROP) and in `alter … set`, though
// every Forms$ widget stores one, and describe never printed it. Create, alter
// and describe now carry it.
func TestWidgetTabIndex_CreateAlterDescribe_Issue3168(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	src := `mdl 1;
create module T3168;
create snippet T3168.A { container c1 (TabIndex: 2) { dynamictext t1 (Content: 'a') } };
create snippet T3168.B { container c2 { dynamictext t2 (Content: 'b') } };
alter snippet T3168.B { set (TabIndex: 5) on c2; };`
	if err := afRun(t, exec, src); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}
	if a := describeOut(t, exec, "describe snippet T3168.A"); !strings.Contains(a, "container c1 (TabIndex: 2)") {
		t.Errorf("create did not store TabIndex 2:\n%s", a)
	}
	b := describeOut(t, exec, "describe snippet T3168.B")
	if !strings.Contains(b, "container c2 (TabIndex: 5)") {
		t.Errorf("alter set did not store TabIndex 5:\n%s", b)
	}
	if strings.Contains(b, "TabIndex: 0") || strings.Contains(b, "dynamictext t2 (Content: 'b', TabIndex") {
		t.Errorf("describe printed a default tab index:\n%s", b)
	}
	// Setting it back to the default stores 0, which describe leaves out.
	if err := afRun(t, exec, "alter snippet T3168.B { set (TabIndex: 0) on c2; };"); err != nil {
		t.Fatalf("alter to 0: %v", err)
	}
	if b := describeOut(t, exec, "describe snippet T3168.B"); strings.Contains(b, "TabIndex") {
		t.Errorf("TabIndex 0 should not be printed:\n%s", b)
	}
}
