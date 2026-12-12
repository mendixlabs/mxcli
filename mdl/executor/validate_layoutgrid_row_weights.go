// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// layoutGridRowWeightsRule warns about a layout-grid row whose desktop widths
// do not add up to 12 in a project where mxbuild requires it.
const layoutGridRowWeightsRule = "MDL-GRID01"

// ValidateLayoutGridRowWeights warns (MDL-GRID01) about a layout-grid row
// whose desktop widths, as the builder writes them, do not add up to 12, in a
// project below Mendix 11.12. Measured: mx on an 11.6.6 project reports CE0535
// "The weights of the columns in a row must add up to 12" for 6 + 4, for a
// lone AutoFill (counted as -1) and for AutoFit (-2); an 11.12.6 and an 11.14.0
// project accept all of them. The version the rule was relaxed in lies between
// the two and is not measured, which is why this is a warning: an 11.6.6
// project fails, an 11.12 one does not.
//
// Bare columns are counted as the builder shares them (shareBareColumnWeights),
// so a row of bare columns that divides into twelfths passes.
func ValidateLayoutGridRowWeights(prog *ast.Program, project func() backend.FullBackend) []linter.Violation {
	if prog == nil || project == nil || !programHasLayoutGridRow(prog) {
		return nil
	}
	// The version is read only once the script has a row to check: asking
	// for it opens the project, which a script without one must not pay for
	// (ako/mxcli#2984).
	b := project()
	if b == nil || !b.IsConnected() {
		return nil
	}
	pv := b.ProjectVersion()
	if pv == nil || pv.MajorVersion == 0 || pv.IsAtLeast(11, 12) {
		return nil
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		forEachWidget(stmt, func(w *ast.WidgetV3, where string) {
			if !strings.EqualFold(w.Type, "row") {
				return
			}
			var cols []*pages.LayoutGridColumn
			var spelled []string
			for _, c := range w.Children {
				if c == nil || !strings.EqualFold(c.Type, "column") {
					continue
				}
				col := &pages.LayoutGridColumn{}
				if dw := c.GetDesktopWidth(); dw != nil {
					col.Weight = layoutGridWeight(dw, 0)
				}
				cols = append(cols, col)
			}
			if len(cols) == 0 {
				return
			}
			shareBareColumnWeights(cols)
			sum, auto := 0, false
			for _, c := range cols {
				spelled = append(spelled, layoutGridWidthMDL(c.Weight))
				if c.Weight <= 0 {
					auto = true
					continue
				}
				sum += c.Weight
			}
			if !auto && sum == 12 {
				return
			}
			out = append(out, linter.Violation{
				RuleID:   layoutGridRowWeightsRule,
				Severity: linter.SeverityWarning,
				Message: fmt.Sprintf("%s: a layout-grid row's desktop widths (%s) do not add up to 12; this project is Mendix %s, "+
					"where mxbuild reports CE0535 \"The weights of the columns in a row must add up to 12\" "+
					"(measured on 11.6.6; 11.12 accepts it)",
					where, strings.Join(spelled, ", "), pv.ProductVersion),
				Suggestion: "give the columns DesktopWidth values that add up to 12 (AutoFill and AutoFit are not counted as twelfths there)",
			})
		})
	}
	return out
}

// programHasLayoutGridRow reports whether any statement authors a layout-grid
// row, the only widget MDL-GRID01 looks at.
func programHasLayoutGridRow(prog *ast.Program) bool {
	found := false
	for _, stmt := range prog.Statements {
		forEachWidget(stmt, func(w *ast.WidgetV3, _ string) {
			if strings.EqualFold(w.Type, "row") {
				found = true
			}
		})
		if found {
			return true
		}
	}
	return false
}
