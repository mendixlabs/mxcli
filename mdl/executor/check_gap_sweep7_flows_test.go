// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 7, f157 f158 f159 f160: each passed check -p, and MxBuild
// 11.16.1 rejected the project. Every case below, reported and control, was
// measured there.

const fsHead = `mdl 1;
create module FS;
create persistent entity FS.Item ( Name: String(100) );
create java action FS.JObj ( I: FS.Item ) returns Boolean as $$ return true; $$;
create java action FS.JList ( L: List of FS.Item ) returns Boolean as $$ return true; $$;
`

func fsFlow(params, body string) string {
	return fsHead + "create microflow FS.F (" + params + ") returns Boolean as $R begin\n" + body + "\nreturn true;\nend;\n"
}

func fsNano(params, body string) string {
	return fsHead + "create nanoflow FS.N (" + params + ") begin\n" + body + "\nend;\n"
}

func TestSweep7FlowGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"synchronize an Integer", fsNano("$X: Integer", "synchronize $X;"), "CE6789"},
		{"synchronize a String", fsNano("$S: String", "synchronize $S;"), "CE6789"},
		{"log node an Integer", fsFlow("$N: Integer", "log info node $N 'x';"), "CE0117"},
		{"log node a Decimal", fsFlow("$D: Decimal", "log info node $D 'x';"), "CE0117"},
		{"java object parameter given a list", fsFlow("$L: List of FS.Item", "$b = call java action FS.JObj (I = $L);"), "CE0117"},
		{"java list parameter given an object", fsFlow("$I: FS.Item", "$b = call java action FS.JList (L = $I);"), "CE0117"},
		{"snippet calls itself", fsHead + "create snippet FS.S { dynamictext t (content: 'x') };\n" +
			"alter snippet FS.S { insert after t { snippetcall sc (snippet: FS.S) } };\n", "CE0534"},
		{"snippets call each other", fsHead + "create snippet FS.B { dynamictext t (content: 'b') };\n" +
			"create snippet FS.A { snippetcall sb (snippet: FS.B) };\n" +
			"alter snippet FS.B { insert after t { snippetcall sa (snippet: FS.A) } };\n", "CE0534"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %s, reported:\n%s", c.want, got)
			}
		})
	}
	for name, src := range map[string]string{
		"synchronize an object":            fsNano("$I: FS.Item", "synchronize $I;"),
		"synchronize a list":               fsNano("$L: List of FS.Item", "synchronize $L;"),
		"log node a String variable":       fsFlow("$S: String", "log info node $S 'x';"),
		"log node toString":                fsFlow("$N: Integer", "log info node toString($N) 'x';"),
		"java object parameter, an object": fsFlow("$I: FS.Item", "$b = call java action FS.JObj (I = $I);"),
		"java list parameter, a list":      fsFlow("$L: List of FS.Item", "$b = call java action FS.JList (L = $L);"),
		"snippet chain": fsHead + "create snippet FS.B { dynamictext t (content: 'b') };\n" +
			"create snippet FS.A { snippetcall sb (snippet: FS.B) };\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got := wfgCheck(t, src); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
