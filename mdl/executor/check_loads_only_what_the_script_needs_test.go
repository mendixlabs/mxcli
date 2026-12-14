// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// A check loads the catalog for the type check, and the widget registry for
// the widget rules, only when the script has something they judge. Both used
// to load for every script: on a cold project the catalog build was about a
// fifth of `check`'s time for `create module Zz;`, and the registry load, which
// reads the installed .mpk files, about a third. Neither can report anything
// for such a script, so both were pure cost. This is the class of
// ako/mxcli#2984, whose fix removed the project opens and left these two.
//
// Counts, not time. Each case that loads also asserts the rule still reports,
// so the gate cannot pass by silencing it. The control is the code before the
// fix, which loaded once in every case.

func TestTypeCheckLoadsTheCatalogOnlyForAFlow(t *testing.T) {
	exec := typeCheckFixture(t)

	for _, c := range []struct {
		name  string
		src   string
		loads int64
		rule  string
	}{
		// Nothing the type check judges: it reports only on flows.
		{"no flow", `create module Zz;
create persistent entity MyFirstModule.Other (Name: String(50));`, 0, ""},
		// The reported case of TestTypeCheckProgramCatchesEnumStringLiteral:
		// with a flow the catalog is loaded and the finding is unchanged.
		{"microflow", `CREATE OR REPLACE MICROFLOW MyFirstModule.ACT_Bug ()
BEGIN
  $T = CREATE MyFirstModule.Ticket (Title = 'x', Status = 'open');
END;`, 1, "E001"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := typeCheckCatalogLoads.Load()
			got := typeCheck(t, exec, c.src)
			if loads := typeCheckCatalogLoads.Load() - before; loads != c.loads {
				t.Fatalf("type check loaded the catalog %d times, want %d", loads, c.loads)
			}
			if c.rule == "" && len(got) != 0 || c.rule != "" && !hasRulePrefix(got, c.rule) {
				t.Fatalf("type check reported %+v, want rule %q", got, c.rule)
			}
		})
	}
}

func TestWidgetRulesLoadTheRegistryOnlyForAWidgetDocument(t *testing.T) {
	p := projectFixture(t)

	for _, c := range []struct {
		name  string
		src   string
		loads int64
		rule  string
	}{
		// No page, snippet, layout or alter page: nothing the widget rules read.
		{"no widget document", `create module Zz;
create microflow MyFirstModule.ACT_X () begin log info 'x'; end;`, 0, ""},
		// A property the widget does not take is reported, as before. A page
		// with a layout is judged by the property rules and by the platform rule
		// (MDL-WIDGET55), which each load their own registry, as they did before
		// the gate: sharing one is a separate change.
		{"page", `create page MyFirstModule.P (title: 'P', layout: Atlas_Core.Atlas_Default) {
  textbox tb (label: 'L', attribute: Name, noSuchProperty: 'x')
}`, 2, "MDL-WIDGET"},
	} {
		t.Run(c.name, func(t *testing.T) {
			prog, errs := visitor.Build(c.src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs)
			}
			before := widgetRegistryLoads.Load()
			got := ValidateProgram(prog, p)
			if loads := widgetRegistryLoads.Load() - before; loads != c.loads {
				t.Fatalf("check loaded the widget registry %d times, want %d", loads, c.loads)
			}
			if hasRulePrefix(got, "MDL-WIDGET") != (c.rule != "") {
				var ids []string
				for _, v := range got {
					ids = append(ids, v.RuleID)
				}
				t.Fatalf("check reported [%s], want MDL-WIDGET reported = %v", strings.Join(ids, ", "), c.rule != "")
			}
		})
	}
}

// check --references resolves the icons a script names, and asked for the
// executor's widget registry first, for every script; it is the load that was
// left once the two above were gated. It needs the registry only to except a
// widget's own `icon:` property, and the icon index only when there is an icon
// at all. The page case is the equivalence: an icon nobody created is still
// refused, after a registry load.
func TestIconRefsLoadTheRegistryOnlyForAnIconOnAWidget(t *testing.T) {
	exec := typeCheckFixture(t)

	for _, c := range []struct {
		name    string
		src     string
		loads   int64
		refused bool
	}{
		{"no icon", `create module Zz;
create persistent entity MyFirstModule.Other (Name: String(50));`, 0, false},
		{"icon on a widget", `create page MyFirstModule.P (title: 'P', layout: Atlas_Core.Atlas_Default) {
  actionbutton btnA (caption: 'A', icon: image 'MyFirstModule.NoSuchCollection.x')
}`, 1, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			prog, errs := visitor.Build(c.src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs)
			}
			before := widgetRegistryLoads.Load()
			got, _ := exec.ValidateProgramWithWarnings(prog)
			if loads := widgetRegistryLoads.Load() - before; loads != c.loads {
				t.Fatalf("check --references loaded the widget registry %d times, want %d", loads, c.loads)
			}
			refused := false
			for _, err := range got {
				if strings.Contains(err.Error(), "NoSuchCollection") {
					refused = true
				}
			}
			if refused != c.refused {
				t.Fatalf("icon refused = %v, want %v; errors: %v", refused, c.refused, got)
			}
		})
	}
}

// hasRulePrefix reports whether any violation's rule starts with prefix.
func hasRulePrefix(vs []linter.Violation, prefix string) bool {
	for _, v := range vs {
		if strings.HasPrefix(v.RuleID, prefix) {
			return true
		}
	}
	return false
}
