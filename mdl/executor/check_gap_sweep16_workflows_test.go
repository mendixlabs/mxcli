// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 16, f277-f280: a workflow call microflow passing the context
// object or a String attribute to an Integer parameter, a parallel split with
// one path, a timer delay that is a number, and a non-persistent context
// entity. Every case below, reported and control, was measured on MxBuild
// 11.18.0, one project per case.

const w16Head = `mdl 1;
create module W16;
create persistent entity W16.Ctx ( N: String(10), B: Boolean, Q: Integer );
create non-persistent entity W16.NP ( N: String(10) );
create microflow W16.H ($N: Integer) begin end;
create microflow W16.HO ($C: W16.Ctx) begin end;
`

func w16Wf(ctx, body string) string {
	return w16Head + "create workflow W16.WF parameter $WorkflowContext: " + ctx + " display 'W' begin " + body + " end workflow;\n"
}

func TestSweep16WorkflowGaps(t *testing.T) {
	const (
		callKind = "takes $N as an Integer, and the mapping passes"
		parallel = "MDL-WF25"
		timer    = "wait for timer T1: the delay"
		nonPers  = "is non-persistent"
	)
	reported := []struct{ name, src, want string }{
		// f277: CE0117, the context object and a String attribute.
		{"call microflow passing the context to an Integer", w16Wf("W16.Ctx", "call microflow W16.H(N = $WorkflowContext);"), callKind},
		{"call microflow passing a String attribute to an Integer", w16Wf("W16.Ctx", "call microflow W16.H(N = $WorkflowContext/N);"), callKind},
		// f278: CE1845 + CE1876.
		{"parallel split with one path", w16Wf("W16.Ctx", "parallel split P1 path 1 { };"), parallel},
		// f279: CE0117.
		{"timer set to a number", w16Wf("W16.Ctx", "wait for timer T1 5;"), timer},
		// f280: CE1860.
		{"non-persistent context", w16Wf("W16.NP", ""), nonPers},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"call microflow passing an Integer attribute", w16Wf("W16.Ctx", "call microflow W16.H(N = $WorkflowContext/Q);")},
		{"call microflow passing the context to an object parameter", w16Wf("W16.Ctx", "call microflow W16.HO(C = $WorkflowContext);")},
		{"parallel split with two paths", w16Wf("W16.Ctx", "parallel split P1 path 1 { } path 2 { };")},
		{"timer set to a DateTime", w16Wf("W16.Ctx", "wait for timer T1 addHours([%CurrentDateTime%], 1);")},
		{"persistent context", w16Wf("W16.Ctx", "")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := wfgCheck(t, c.src)
			for _, bad := range []string{callKind, parallel, timer, nonPers} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
