// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

func domainEventsViolations(t *testing.T, src, rule string) []string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateProgram(prog, "") {
		if v.RuleID == rule {
			out = append(out, v.Message)
		}
	}
	return out
}

const eventBase = `mdl 1;
create module Ev;
create persistent entity Ev.Base (Code: String(50));
create persistent entity Ev.Item extends Ev.Base (Name: String(100));
create persistent entity Ev.Sub extends Ev.Item (Extra: String(10));
create persistent entity Ev.Other (Label: String(50));
`

// MDL120: an entity event handler whose microflow the build rejects (CE7247).
// Measured on MxBuild 11.16.1, one project per case, handlers on Ev.Item.
func TestEventHandlerSignature_Reported(t *testing.T) {
	cases := []struct{ name, mf, handler, want string }{
		{"primitive parameter", `create microflow Ev.H ($T: String) returns Boolean as $R begin return true; end;`,
			"on before commit call Ev.H($currentObject) raise error", "parameter $T is a String"},
		{"unrelated entity", `create microflow Ev.H ($O: Ev.Other) returns Boolean as $R begin return true; end;`,
			"on before commit call Ev.H($currentObject) raise error", "parameter $O is Ev.Other"},
		{"specialization", `create microflow Ev.H ($S: Ev.Sub) returns Boolean as $R begin return true; end;`,
			"on before commit call Ev.H($currentObject) raise error", "parameter $S is Ev.Sub"},
		{"list", `create microflow Ev.H ($L: List of Ev.Item) returns Boolean as $R begin return true; end;`,
			"on before commit call Ev.H($currentObject) raise error", "parameter $L is a list"},
		{"no parameter", `create microflow Ev.H () returns Boolean as $R begin return true; end;`,
			"on before commit call Ev.H($currentObject) raise error", "takes 0 parameters"},
		{"two parameters", `create microflow Ev.H ($I: Ev.Item, $X: String) begin log info node 'x' 'y'; end;`,
			"on after delete call Ev.H($currentObject)", "takes 2 parameters"},
		{"void before commit with raise", `create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`,
			"on before commit call Ev.H($currentObject) raise error", "returns nothing"},
		{"void before commit without raise", `create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`,
			"on before commit call Ev.H($currentObject)", "returns nothing"},
		{"string before commit", `create microflow Ev.H ($I: Ev.Item) returns String as $R begin return 'x'; end;`,
			"on before commit call Ev.H($currentObject)", "returns String"},
		{"void before delete", `create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`,
			"on before delete call Ev.H($currentObject)", "returns nothing"},
		{"void before rollback", `create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`,
			"on before rollback call Ev.H($currentObject)", "returns nothing"},
		{"void before create", `create microflow Ev.H () begin log info node 'x' 'y'; end;`,
			"on before create call Ev.H", "returns nothing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := eventBase + c.mf + "\nalter entity Ev.Item add event handler " + c.handler + ";\n"
			got := strings.Join(domainEventsViolations(t, src, "MDL120"), "\n")
			if !strings.Contains(got, c.want) || !strings.Contains(got, "CE7247") {
				t.Errorf("want MDL120 containing %q and CE7247, got:\n%s", c.want, got)
			}
		})
	}
	// Declared on the entity itself, not through alter.
	t.Run("create entity", func(t *testing.T) {
		src := eventBase + `create microflow Ev.H2 ($T: String) returns Boolean as $R begin return true; end;
create persistent entity Ev.Own (N: String(10)) on before commit call Ev.H2($currentObject) raise error;
`
		if got := domainEventsViolations(t, src, "MDL120"); len(got) != 1 {
			t.Errorf("want one MDL120, got %q", got)
		}
	})
}

// The handlers that build clean on 11.16.1.
func TestEventHandlerSignature_ControlsAccepted(t *testing.T) {
	cases := []struct{ mf, handler string }{
		{`create microflow Ev.H ($I: Ev.Item) returns Boolean as $R begin return true; end;`, "on before commit call Ev.H($currentObject) raise error"},
		{`create microflow Ev.H ($B: Ev.Base) returns Boolean as $R begin return true; end;`, "on before commit call Ev.H($currentObject) raise error"},
		{`create microflow Ev.H ($I: Ev.Item) returns Boolean as $R begin return true; end;`, "on before commit call Ev.H($currentObject)"},
		{`create microflow Ev.H ($I: Ev.Item) returns Boolean as $R begin return true; end;`, "on after commit call Ev.H($currentObject) raise error"},
		{`create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`, "on after commit call Ev.H($currentObject)"},
		{`create microflow Ev.H ($I: Ev.Item) returns String as $R begin return 'x'; end;`, "on after commit call Ev.H($currentObject)"},
		{`create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`, "on after create call Ev.H($currentObject)"},
		{`create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`, "on after delete call Ev.H($currentObject)"},
		{`create microflow Ev.H ($I: Ev.Item) begin log info node 'x' 'y'; end;`, "on after rollback call Ev.H($currentObject)"},
		{`create microflow Ev.H () returns Boolean as $R begin return true; end;`, "on before create call Ev.H raise error"},
		{`create microflow Ev.H ($I: Ev.Item) returns Boolean as $R begin return true; end;`, "on before delete call Ev.H($currentObject) raise error"},
	}
	for _, c := range cases {
		t.Run(c.handler, func(t *testing.T) {
			src := eventBase + c.mf + "\nalter entity Ev.Item add event handler " + c.handler + ";\n"
			if got := domainEventsViolations(t, src, "MDL120"); len(got) != 0 {
				t.Errorf("control reported:\n%s", strings.Join(got, "\n"))
			}
		})
	}
	// A microflow neither the script nor a project declares is not judged.
	t.Run("unknown microflow", func(t *testing.T) {
		src := eventBase + "alter entity Ev.Item add event handler on before commit call Other.Mf($currentObject);\n"
		if got := domainEventsViolations(t, src, "MDL120"); len(got) != 0 {
			t.Errorf("unknown microflow reported:\n%s", strings.Join(got, "\n"))
		}
	})
}

const defaultBase = `mdl 1;
create module Df;
create enumeration Df.Color (Red 'Red', Blue 'Blue');
`

// MDL121: an attribute default the build rejects. Measured on MxBuild 11.16.1,
// one project per value.
func TestAttributeDefault_Reported(t *testing.T) {
	cases := []struct{ attr, want string }{
		{"Integer default 'abc'", "CE7247"},
		{"Integer default 1.5", "CE7247"},
		{"Integer default 3000000000", "out of range"},
		{"Long default 1.5", "CE7247"},
		{"Long default 99999999999999999999", "CE7247"},
		{"Decimal default 'abc'", "CE7247"},
		{"Decimal default '.5'", "CE7247"},
		{"Decimal default '1,5'", "CE7247"},
		{"Decimal default '1e3'", "CE7247"},
		{"Boolean default 'maybe'", "CE7247"},
		{"Boolean default 'True'", "CE7247"},
		{"DateTime default 'yesterday'", "CE7247"},
		{"DateTime default '2025-01-01T00:00:00'", "CE7247"},
		{"DateTime default '2025-13-45'", "CE7247"},
		{"DateTime default '[%BeginOfCurrentDay%]'", "CE7247"},
		{"String(3) default 'abcdef'", "longer than"},
		{"enumeration(Df.Color) default Df.Color.Green", "CE1613"},
		{"enumeration(Df.Color) default Green", "CE1613"},
		{"enumeration(Df.Color) default red", "CE1613"},
	}
	for _, c := range cases {
		t.Run(c.attr, func(t *testing.T) {
			src := defaultBase + "create persistent entity Df.E (V: " + c.attr + ");\n"
			got := strings.Join(domainEventsViolations(t, src, "MDL121"), "\n")
			if !strings.Contains(got, c.want) {
				t.Errorf("want MDL121 containing %q, got:\n%s", c.want, got)
			}
		})
	}
	t.Run("alter add attribute", func(t *testing.T) {
		src := defaultBase + "create persistent entity Df.E (N: String(10));\nalter entity Df.E add attribute V: Integer default 'abc';\n"
		if got := domainEventsViolations(t, src, "MDL121"); len(got) != 1 {
			t.Errorf("want one MDL121, got %q", got)
		}
	})
}

func TestAttributeDefault_ControlsAccepted(t *testing.T) {
	attrs := []string{
		"Integer default 5", "Integer default -5", "Integer default '+3'", "Integer default ' 12'",
		"Long default 3000000000",
		"Decimal default 1.5", "Decimal default -2", "Decimal default 0.00",
		"Boolean default true", "Boolean default false", "Boolean default True",
		"DateTime default '2025-01-01'", "DateTime default '2025-01-01 10:00'",
		"DateTime default '2025-01-01 10:00:00'", "DateTime default '[%CurrentDateTime%]'",
		"String(3) default 'abc'", "String(unlimited) default 'abcdef'", "String(10) default ''",
		"enumeration(Df.Color) default Df.Color.Red", "enumeration(Df.Color) default Red",
	}
	for _, a := range attrs {
		t.Run(a, func(t *testing.T) {
			src := defaultBase + "create persistent entity Df.E (V: " + a + ");\n"
			if got := domainEventsViolations(t, src, "MDL121"); len(got) != 0 {
				t.Errorf("control reported:\n%s", strings.Join(got, "\n"))
			}
		})
	}
	// An enumeration neither the script nor a project declares is not judged.
	t.Run("unknown enumeration", func(t *testing.T) {
		src := defaultBase + "create persistent entity Df.E (V: enumeration(Other.Enum) default Anything);\n"
		if got := domainEventsViolations(t, src, "MDL121"); len(got) != 0 {
			t.Errorf("unknown enumeration reported:\n%s", strings.Join(got, "\n"))
		}
	})
}
