// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3399 (a show page argument of the wrong type) and #3403 (a drop of
// something the same script started using). Every case below, reported and
// control, was measured on MxBuild 11.18.0, one project per case.

const spdHead = `mdl 1;
create module SPD;
create enumeration SPD.St ( Open 'Open', Done 'Done' );
create persistent entity SPD.Ord ( Nr: Integer, Total: Decimal, Paid: Boolean default false, Status: Enumeration(SPD.St), Note: String(200) );
create page SPD.OrdPage ( title: 'o', layout: Atlas_Core.Atlas_Default, params: ( $Ord: SPD.Ord, $Tab: String ) ) { dynamictext t (content: 'x') };
create page SPD.IP ( title: 'o', layout: Atlas_Core.Atlas_Default, params: ( $N: Integer, $D: Decimal, $B: Boolean, $E: Enumeration(SPD.St) ) ) { dynamictext t (content: 'x') };
`

func spdShow(args string) string {
	return spdHead + "create microflow SPD.M ($O: SPD.Ord) begin show page " + args + "; end;\n"
}

func spdIP(n, d, b, e string) string {
	return spdShow("SPD.IP(N = " + n + ", D = " + d + ", B = " + b + ", E = " + e + ")")
}

func TestShowPageArgumentKinds3399(t *testing.T) {
	reported := []struct{ name, src, want string }{
		// CE0117 each.
		{"an Integer for a String", spdShow("SPD.OrdPage(Ord = $O, Tab = $O/Nr)"), "Parameter $Tab of page SPD.OrdPage is a String"},
		{"an enumeration for a String", spdShow("SPD.OrdPage(Ord = $O, Tab = $O/Status)"), "Parameter $Tab of page SPD.OrdPage is a String"},
		{"a String for an Integer", spdIP("$O/Note", "1.5", "true", "SPD.St.Open"), "Parameter $N of page SPD.IP is an Integer"},
		{"a Decimal for an Integer", spdIP("$O/Total", "1.5", "true", "SPD.St.Open"), "Parameter $N of page SPD.IP is an Integer"},
		{"a String for a Boolean", spdIP("1", "1.5", "$O/Note", "SPD.St.Open"), "Parameter $B of page SPD.IP is a Boolean"},
		{"a String for an enumeration", spdIP("1", "1.5", "true", "$O/Note"), "Parameter $E of page SPD.IP is an Enumeration"},
		{"a String for an Integer in a nanoflow", spdHead +
			"create nanoflow SPD.N ($O: SPD.Ord) begin show page SPD.IP(N = $O/Note, D = 1.5, B = true, E = SPD.St.Open); end;\n",
			"Parameter $N of page SPD.IP is an Integer"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"converted to text first", spdShow("SPD.OrdPage(Ord = $O, Tab = toString($O/Nr))")},
		{"a String attribute", spdShow("SPD.OrdPage(Ord = $O, Tab = $O/Note)")},
		{"an Integer for a Decimal", spdIP("1", "$O/Nr", "true", "SPD.St.Open")},
		{"every parameter its own type", spdIP("$O/Nr", "$O/Total", "$O/Paid", "$O/Status")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}

// dropCheck runs MDL108 (which reads the catalog, so dmCheck does not reach
// it) on src, after setup has been executed into a copy of the project.
func dropCheck(t *testing.T, setup, src string) string {
	t.Helper()
	exec, _, _ := openPedAppCopy(t)
	if setup != "" {
		if err := agreeExec(t, exec, setup); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	var lines []string
	for _, v := range exec.CheckDroppedMemberReferences(mustBuild(t, src)) {
		lines = append(lines, v.RuleID+": "+v.Message)
	}
	return strings.Join(lines, "\n")
}

func TestDropOfScriptUse3403(t *testing.T) {
	const flows = "create microflow SPD.U8 () begin log info 'x'; end;\ncreate microflow SPD.C8 () begin call microflow SPD.U8(); end;\n"
	const dvPage = "create page SPD.P ( title: 'p', layout: Atlas_Core.Atlas_Default, params: ( $Ord: SPD.Ord ) ) " +
		"{ dataview dv (datasource: $Ord) { textbox x (label: 'a', attribute: Note) } };\n"
	reported := []struct{ name, src, want string }{
		// CE1613 each.
		{"both microflows new", spdHead + flows + "drop microflow SPD.U8;\n", "leaves microflow SPD.C8 still using it"},
		{"a stored microflow, a new caller", "mdl 1;\ncreate microflow SPD.C9 () begin call microflow SPD.Free(); end;\ndrop microflow SPD.Free;\n",
			"leaves microflow SPD.C9 still using it"},
		{"a new page's button", spdHead + "create microflow SPD.U8 () begin log info 'x'; end;\n" +
			"create page SPD.P ( title: 'p', layout: Atlas_Core.Atlas_Default ) { actionbutton b (caption: 'x', action: call microflow SPD.U8()) };\n" +
			"drop microflow SPD.U8;\n", "leaves page SPD.P still using it"},
		{"both nanoflows new", spdHead + "create nanoflow SPD.U9 () begin log info 'x'; end;\ncreate nanoflow SPD.C9 () begin call nanoflow SPD.U9(); end;\n" +
			"drop nanoflow SPD.U9;\n", "leaves nanoflow SPD.C9 still using it"},
		{"an attribute a new page shows", spdHead + dvPage + "alter entity SPD.Ord drop attribute Note;\n", "leaves page SPD.P still using it"},
		{"an attribute a new microflow changes", spdHead + "create microflow SPD.C ($O: SPD.Ord) begin change $O (Note = 'x'); end;\n" +
			"alter entity SPD.Ord drop attribute Note;\n", "leaves microflow SPD.C still using it"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			setup := ""
			if strings.Contains(c.src, "SPD.Free") {
				setup = spdHead + "create microflow SPD.Free () begin log info 'x'; end;\n"
			}
			if got := dropCheck(t, setup, c.src); !strings.Contains(got, "MDL108") || !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q (MDL108), reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"the microflow created again", spdHead + flows + "drop microflow SPD.U8;\ncreate microflow SPD.U8 () begin log info 'y'; end;\n"},
		{"the caller dropped first", spdHead + flows + "drop microflow SPD.C8;\ndrop microflow SPD.U8;\n"},
		{"the caller replaced without the call", spdHead + flows + "create or replace microflow SPD.C8 () begin log info 'y'; end;\ndrop microflow SPD.U8;\n"},
		{"the attribute added back", spdHead + dvPage + "alter entity SPD.Ord drop attribute Note;\nalter entity SPD.Ord add attribute Note: String(200);\n"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dropCheck(t, "", c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
