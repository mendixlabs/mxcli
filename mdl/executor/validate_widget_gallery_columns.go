// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// galleryColumnsRule: a gallery's desktop column count outside 1–12.
const galleryColumnsRule = "MDL-WIDGET61"

// validateGalleryDesktopColumns reports a gallery whose desktop columns
// (`DesktopColumns:`, or the widget's own key `desktopItems:`) is a number
// outside 1–12. Measured on MxBuild 11.18.0 (check-gap f289): 0 and 13 each
// fail with "Desktop items must be a number between 1 and 12"; 12 builds. The
// tablet and phone counts are unmeasured and left alone.
func validateGalleryDesktopColumns(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil || !strings.EqualFold(w.Type, "gallery") {
		return nil
	}
	v, ok := lookupProperty(w.Properties, "DesktopColumns")
	if !ok {
		v, ok = lookupProperty(w.Properties, "desktopItems")
	}
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(stringifyAny(v)))
	if err != nil || (n >= 1 && n <= 12) {
		return nil
	}
	return []linter.Violation{{
		RuleID:   galleryColumnsRule,
		Severity: linter.SeverityError,
		Message: fmt.Sprintf("%s: %s has %d desktop columns — mxbuild reports \"Desktop items must be a number "+
			"between 1 and 12\"", locationPrefix, widgetLabel(w.Name, "gallery"), n),
		Suggestion: "Give it 1 to 12 desktop columns.",
	}}
}
