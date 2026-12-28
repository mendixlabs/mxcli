// SPDX-License-Identifier: Apache-2.0

package verify

import "strings"

// PageFindings turns a `playwright check` result into one error per page that
// failed: targets are the pages asked for (none is the app's root, "/"), fails
// what failed on each, in the same order, and user who they were loaded as. A
// page is keyed by what was asked for and by whom, never by why it failed, so a
// page that fails for another reason is still the same failing page.
func PageFindings(targets []string, fails [][]string, user string) []Finding {
	if len(targets) == 0 {
		targets = []string{"/"}
	}
	var out []Finding
	for i, t := range targets {
		if i >= len(fails) || len(fails[i]) == 0 {
			continue
		}
		out = append(out, Finding{
			Stage: StageSmoke, Code: "PAGE", Severity: "error", Document: t, Element: user,
			Message: strings.Join(fails[i], "; "), Key: "smoke\x00" + t + "\x00" + user, MxStage: -1,
		})
	}
	return out
}
