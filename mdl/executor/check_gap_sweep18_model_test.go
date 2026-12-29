// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 18, f289 f294 f295 f298: gallery desktop columns outside
// 1–12, an entity extending itself, an access rule XPath on a non-persistent
// entity, and a user task due date that is a bare name. Every case below,
// reported and control, was measured on MxBuild 11.18.0, one project per case.

const x18dHead = `mdl 1;
create module X18D;
create persistent entity X18D.Item ( Name: String(100) );
`

func x18dGallery(cols string) string {
	return x18dHead + "create page X18D.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default ) { gallery g (DataSource: database X18D.Item, " +
		"DesktopColumns: " + cols + ") { dynamictext t (Content: 'x') } };\n"
}

func x18dGrant(where string) string {
	return x18dHead + "create non-persistent entity X18D.NP ( N: String(10) );\ncreate module role X18D.User;\n" +
		"grant read * on entity X18D.NP to X18D.User" + where + ";\n"
}

func x18dDueDate(expr string) string {
	return x18dHead + "create persistent entity X18D.Ctx ( B: Boolean );\n" +
		"create page X18D.TP ( Title: 'T', Layout: Atlas_Core.Atlas_Default, Params: ( $UserTask: System.WorkflowUserTask ) ) { dynamictext t (Content: 'x') };\n" +
		"create workflow X18D.WF parameter $WorkflowContext: X18D.Ctx display 'W' begin user task T1 'Do' page X18D.TP due date " +
		expr + " outcomes 'Done' { }; end workflow;\n"
}

func TestSweep18ModelGaps(t *testing.T) {
	const (
		cols    = "desktop columns — mxbuild reports"
		self    = "extends itself"
		xpath   = "cannot have an XPath constraint"
		dueDate = "is a bare name"
	)
	reported := []struct{ name, src, want string }{
		// f289: "Desktop items must be a number between 1 and 12".
		{"gallery with 0 desktop columns", x18dGallery("0"), cols},
		{"gallery with 13 desktop columns", x18dGallery("13"), cols},
		// f294: CE0082.
		{"entity extending itself", x18dHead + "create persistent entity X18D.Loop extends X18D.Loop ( X: String(10) );\n", self},
		// f295: CE0006.
		{"access rule XPath on a non-persistent entity", x18dGrant(" where [N = 'a']"), xpath},
		// f298: CE0117.
		{"due date that is a bare name", x18dDueDate("tomorrow"), dueDate},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"gallery with 12 desktop columns", x18dGallery("12")},
		{"entity extending another", x18dHead + "create persistent entity X18D.Sub extends X18D.Item ( Y: String(10) );\n"},
		{"access rule without XPath on a non-persistent entity", x18dGrant("")},
		{"due date computed by addDays", x18dDueDate("addDays([%CurrentDateTime%], 1)")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{cols, self, xpath, dueDate} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
