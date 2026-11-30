// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Four gaps the check-gap parity sweep found (mdl-examples/check-gap, f14, f18, f24,
// f30): each passed `check -p` and was rejected by MxBuild 11.16.1. The matrices
// are in the rule files' header comments; one project per case.

func TestConstantDefaults(t *testing.T) {
	cases := []struct {
		typ, value string
		bad        bool
	}{
		{"integer", "'12'", false}, {"integer", "'-5'", false}, {"integer", "'+3'", false},
		{"integer", "' 12'", false}, {"integer", "'12345678901'", false}, {"integer", "3", false},
		{"integer", "'abc'", true}, {"integer", "'1.5'", true}, {"integer", "'1e3'", true}, {"integer", "''", true},
		{"integer", "1.5", true},
		{"long", "'x'", true}, {"long", "'12345678901'", false},
		{"decimal", "'1.5'", false}, {"decimal", "'.5'", false}, {"decimal", "'-0.25'", false}, {"decimal", "2", false},
		{"decimal", "'x'", true}, {"decimal", "'1,5'", true}, {"decimal", "'1e3'", true}, {"decimal", "''", true},
		{"boolean", "'true'", false}, {"boolean", "'True'", false}, {"boolean", "'TRUE'", false}, {"boolean", "false", false},
		{"boolean", "'yes'", true}, {"boolean", "'1'", true}, {"boolean", "''", true},
		{"datetime", "'2020-01-01T00:00:00'", false},
		{"datetime", "'abc'", true}, {"datetime", "'2020-01-01'", true}, {"datetime", "'2020-01-01T10:00:00Z'", true},
		{"datetime", "'2020-01-01 10:00'", true}, {"datetime", "'2020-01-01T10:00:00.000'", true},
		{"datetime", "'2020-01-01T10:00'", true}, {"datetime", "''", true},
		// A token is not a value: mdl-examples/doctype-tests/09-constant-examples.mdl used
		// one and MxBuild refuses it (measured: [%BeginOfCurrentDay%] and [%CurrentDateTime%]).
		{"datetime", "'[%BeginOfCurrentDay%]'", true}, {"datetime", "'[%CurrentDateTime%]'", true},
		{"string", "'anything'", false}, {"string", "''", false},
	}
	for _, c := range cases {
		src := "mdl 1;\ncreate constant Sp.C ( Type: " + c.typ + ", DefaultValue: " + c.value + " );\n"
		got := ValidateConstantDefaults(mustBuild(t, src))
		if c.bad != (len(got) == 1) {
			t.Errorf("%s default %s: want bad=%v, got %+v", c.typ, c.value, c.bad, got)
			continue
		}
		if c.bad && !strings.Contains(got[0].Message, "CE0047") {
			t.Errorf("%s default %s: message lacks CE0047: %s", c.typ, c.value, got[0].Message)
		}
	}
}

func TestIndexAttributeTypes(t *testing.T) {
	ent := "create persistent entity Sp.Ix ( Body: String(unlimited), Bare: String, Code: String(20), H: HashedString, B: Binary, N: Integer );\n"
	cases := []struct {
		name, stmt, want string
	}{
		{"an unlimited string", "alter entity Sp.Ix add index (Body);", "CE0085"},
		{"a bare String (unlimited)", "alter entity Sp.Ix add index (Bare);", "CE0085"},
		{"inside a composite index", "alter entity Sp.Ix add index (Code, Body);", "CE0085"},
		{"a HashedString", "alter entity Sp.Ix add index (H);", "CE0084"},
		{"a Binary", "alter entity Sp.Ix add index (B);", "CE0084"},
		{"a bounded string (control)", "alter entity Sp.Ix add index (Code);", ""},
		{"an integer (control)", "alter entity Sp.Ix add index (N, Code);", ""},
	}
	for _, c := range cases {
		got := ValidateIndexAttributeTypes(mustBuild(t, "mdl 1;\n"+ent+c.stmt+"\n"), nil)
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: want none, got %+v", c.name, got)
			}
			continue
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, c.want) {
			t.Errorf("%s: want one %s, got %+v", c.name, c.want, got)
		}
	}
	inline := "mdl 1;\ncreate persistent entity Sp.Ix2 ( Body: String(unlimited), Code: String(20) ) index (Body);\n"
	if got := ValidateIndexAttributeTypes(mustBuild(t, inline), nil); len(got) != 1 {
		t.Errorf("an index declared with the entity: want one, got %+v", got)
	}
}

func TestAutoNumberAssignment(t *testing.T) {
	ent := "create persistent entity Sp.An ( Num: AutoNumber default 1, N: String(5) );\n"
	cases := []struct {
		name, body string
		bad        bool
	}{
		{"change sets it", "change $A (Num = 5);", true},
		{"create sets it", "$B = create Sp.An (Num = 5);", true},
		{"another attribute (control)", "change $A (N = 'x');", false},
	}
	for _, c := range cases {
		src := "mdl 1;\n" + ent + "create microflow Sp.F ($A: Sp.An) returns Boolean as $R begin " + c.body + " return true; end;\n"
		got := ValidateAutoNumberAssignments(mustBuild(t, src), nil)
		if c.bad != (len(got) == 1) {
			t.Errorf("%s: want bad=%v, got %+v", c.name, c.bad, got)
		}
		if c.bad && len(got) == 1 && !strings.Contains(got[0].Message, "CE0852") {
			t.Errorf("%s: message lacks CE0852: %s", c.name, got[0].Message)
		}
	}
}

func TestReservedDocumentNames(t *testing.T) {
	cases := []struct {
		name, stmt string
		bad        bool
	}{
		{"microflow class", "create microflow Sp.class () returns Boolean as $R begin return true; end;", true},
		{"microflow Object", "create microflow Sp.Object () returns Boolean as $R begin return true; end;", true},
		{"microflow Owner", "create microflow Sp.Owner () returns Boolean as $R begin return true; end;", true},
		{"nanoflow new", "create nanoflow Sp.new () returns Boolean as $R begin return true; end;", true},
		{"enumeration public", "create enumeration Sp.public ( A 'A' );", true},
		{"constant int", "create constant Sp.int ( Type: string, DefaultValue: 'x' );", true},
		{"page this", "create page Sp.this ( title: 'p', layout: Atlas_Core.Atlas_Default ) { dynamictext t (content: 'x') };", true},
		{"snippet class", "create snippet Sp.class { dynamictext t (content: 'x') };", true},
		{"microflow String (control)", "create microflow Sp.String () returns Boolean as $R begin return true; end;", false},
		{"rename a microflow to Type", "rename microflow Sp.Helper to Type;", true},
		{"rename a microflow to an ordinary name (control)", "rename microflow Sp.Helper to Helper2;", false},
	}
	for _, c := range cases {
		got := ValidateReservedDocumentNames(mustBuild(t, "mdl 1;\n"+c.stmt+"\n"))
		if c.bad != (len(got) == 1) {
			t.Errorf("%s: want bad=%v, got %+v", c.name, c.bad, got)
		}
		if c.bad && len(got) == 1 && !strings.Contains(got[0].Message, "CE7247") {
			t.Errorf("%s: message lacks CE7247: %s", c.name, got[0].Message)
		}
	}
}
