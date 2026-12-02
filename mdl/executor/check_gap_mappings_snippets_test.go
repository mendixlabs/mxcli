// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// Check-gap sweep 4, batch B (f75 f76 f77 f78 f88 f89): each passed check -p
// (f88: and was refused by exec), and MxBuild 11.16.1 rejected the project.
// Every case below was measured there, one project per case.

func mbViolations(t *testing.T, src, rule string) []string {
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

func importMappingSrc(sample, attrType string) string {
	return `mdl 1;
create module MB;
create enumeration MB.Color (Red 'Red', Blue 'Blue');
create json structure MB.J sample '{"v": ` + sample + `}';
create non-persistent entity MB.E (V: ` + attrType + `);
create import mapping MB.IM with json structure MB.J { create MB.E { V = v } };
`
}

func exportMappingSrc(sample, attrType string) string {
	return `mdl 1;
create module MB;
create enumeration MB.Color (Red 'Red', Blue 'Blue');
create json structure MB.J sample '{"v": ` + sample + `}';
create non-persistent entity MB.E (V: ` + attrType + `);
create export mapping MB.EM with json structure MB.J { MB.E { v = V } };
`
}

// f75 f77, re-measured for ako/mxcli#2714 on 11.12.6: a value builds when its
// JSON type and the attribute's align, or the mapping converts in a direction
// mxbuild allows; otherwise CE6099 (import) or CE0227 (export).
func TestMappingValueTypes(t *testing.T) {
	rejected := []struct{ name, src string }{
		{"import string to integer", importMappingSrc(`"three"`, "Integer")},
		{"import string to long", importMappingSrc(`"x"`, "Long")},
		{"import string to decimal", importMappingSrc(`"x"`, "Decimal")},
		{"import string to boolean", importMappingSrc(`"yes"`, "Boolean")},
		{"import decimal to integer", importMappingSrc(`5.5`, "Integer")},
		{"import decimal to long", importMappingSrc(`5.5`, "Long")},
		{"import boolean to integer", importMappingSrc(`true`, "Integer")},
		{"export integer to string value", exportMappingSrc(`"x"`, "Integer")},
		{"export decimal to integer value", exportMappingSrc(`5`, "Decimal")},
		{"export boolean to string value", exportMappingSrc(`"x"`, "Boolean")},
	}
	for _, c := range rejected {
		t.Run(c.name, func(t *testing.T) {
			got := mbViolations(t, c.src, "MDL127")
			code := "CE6099"
			if strings.HasPrefix(c.name, "export") {
				code = "CE0227"
			}
			if len(got) != 1 || !strings.Contains(got[0], code) {
				t.Errorf("want one MDL127 naming %s, got %q", code, got)
			}
		})
	}
	accepted := []struct{ name, src string }{
		{"import integer to integer", importMappingSrc(`5`, "Integer")},
		{"import integer to long", importMappingSrc(`5`, "Long")},
		{"import decimal to decimal", importMappingSrc(`5.5`, "Decimal")},
		{"import boolean to boolean", importMappingSrc(`true`, "Boolean")},
		{"import string to string", importMappingSrc(`"x"`, "String(20)")},
		{"import string to enumeration", importMappingSrc(`"Red"`, "enumeration(MB.Color)")},
		{"import string to datetime", importMappingSrc(`"2020-01-01T00:00:00"`, "DateTime")},
		{"export integer", exportMappingSrc(`5`, "Integer")},
		{"export long", exportMappingSrc(`5`, "Long")},
		{"export decimal", exportMappingSrc(`5.5`, "Decimal")},
		{"export string", exportMappingSrc(`"x"`, "String(20)")},
		{"export enumeration", exportMappingSrc(`"Red"`, "enumeration(MB.Color)")},
		{"export boolean", exportMappingSrc(`true`, "Boolean")},
		// The conversions mxbuild allows once the writer stores the member's
		// type for them (ako/mxcli#2714): into a String attribute and integer
		// into Decimal on import; out of a String attribute, and Integer into
		// a decimal, on export.
		{"import integer to string", importMappingSrc(`5`, "String(20)")},
		{"import integer to decimal", importMappingSrc(`5`, "Decimal")},
		{"import decimal to string", importMappingSrc(`5.5`, "String(20)")},
		{"import boolean to string", importMappingSrc(`true`, "String(20)")},
		{"export string to integer value", exportMappingSrc(`5`, "String(20)")},
		{"export integer to decimal value", exportMappingSrc(`5.5`, "Integer")},
		{"export string to boolean value", exportMappingSrc(`true`, "String(20)")},
	}
	for _, c := range accepted {
		t.Run(c.name, func(t *testing.T) {
			if got := mbViolations(t, c.src, "MDL127"); len(got) != 0 {
				t.Errorf("control reported %q", got)
			}
		})
	}
}

// f76: a mapping naming an attribute the entity does not have — CE1613.
func TestMappingUnknownAttribute(t *testing.T) {
	imp := strings.Replace(importMappingSrc(`"x"`, "String(20)"), "{ V = v }", "{ Nope = v }", 1)
	exp := strings.Replace(exportMappingSrc(`"x"`, "String(20)"), "{ v = V }", "{ v = Nope }", 1)
	for name, src := range map[string]string{"import": imp, "export": exp} {
		got := mbViolations(t, src, "MDL127")
		if len(got) != 1 || !strings.Contains(got[0], "CE1613") || !strings.Contains(got[0], "Nope") {
			t.Errorf("%s: want one MDL127 naming CE1613 and Nope, got %q", name, got)
		}
	}
}

func importFromSrc(param string) string {
	return `mdl 1;
create module MB;
create json structure MB.J sample '{"v": "x"}';
create non-persistent entity MB.E (V: String(20));
create persistent entity MB.Item (N: String(10));
create import mapping MB.IM with json structure MB.J { create MB.E { V = v } };
create microflow MB.F (` + param + `) begin $P = import from mapping MB.IM($X); end;
`
}

// f78: `import from mapping` takes a String or a file document — anything else
// is CE0239 "Variable should be a string or a specialization of type
// 'System.FileDocument' or 'System.HttpMessage'".
func TestImportFromMappingInput(t *testing.T) {
	for _, p := range []string{"$X: Integer", "$X: List of MB.Item", "$X: MB.Item"} {
		got := mbViolations(t, importFromSrc(p), "MDL128")
		if len(got) != 1 || !strings.Contains(got[0], "CE0239") {
			t.Errorf("%s: want one MDL128 naming CE0239, got %q", p, got)
		}
	}
	for _, p := range []string{"$X: String", "$X: System.FileDocument"} {
		if got := mbViolations(t, importFromSrc(p), "MDL128"); len(got) != 0 {
			t.Errorf("%s: control reported %q", p, got)
		}
	}
}

const snippetHead = `mdl 1;
create module SNP;
create persistent entity SNP.Base (C: String(10));
create persistent entity SNP.Item extends SNP.Base (N: String(10));
create persistent entity SNP.Sub extends SNP.Item (X: String(10));
create persistent entity SNP.Other (L: String(10));
create snippet SNP.S ( params: ( $I: SNP.Item ) ) { dynamictext t (content: 'x') };
`

func snippetPage(param, body string) string {
	return "create page SNP.P ( title: 'p', layout: Atlas_Core.Atlas_Default" + param + " ) { " + body + " };\n"
}

func snippetCheck(t *testing.T, src string) string {
	t.Helper()
	exec, _, dir := openPedAppCopy(t)
	return strings.Join(agreeCheck(t, exec, dir, src), "\n")
}

// f89: a snippet argument whose entity is not the parameter's or a
// specialization of it — CE0115. f88: a parameter left out with no data context
// to supply it — exec refuses it, so check must too.
func TestSnippetCallParameters(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"generalization argument", snippetPage(", params: ( $A: SNP.Base )", "snippetcall sc ( snippet: SNP.S, params: (I = $A) )"), "is a SNP.Base"},
		{"unrelated argument", snippetPage(", params: ( $A: SNP.Other )", "snippetcall sc ( snippet: SNP.S, params: (I = $A) )"), "is a SNP.Other"},
		{"left out, no context", snippetPage("", "snippetcall sc (snippet: SNP.S)"), "snippet SNP.S requires parameter $I"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := snippetCheck(t, snippetHead+c.src)
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	accepted := []string{
		snippetPage(", params: ( $A: SNP.Item )", "snippetcall sc ( snippet: SNP.S, params: (I = $A) )"),
		snippetPage(", params: ( $A: SNP.Sub )", "snippetcall sc ( snippet: SNP.S, params: (I = $A) )"),
		snippetPage(", params: ( $A: SNP.Item )", "dataview dv (datasource: $A) { snippetcall sc (snippet: SNP.S) }"),
	}
	for _, s := range accepted {
		t.Run(s, func(t *testing.T) {
			if got := snippetCheck(t, snippetHead+s); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
