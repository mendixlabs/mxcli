// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"
	"testing"
)

// mendixlabs/mxcli#2241: `drop grid1 column(”)` dropped the whole Data grid 2.
// An empty caption left ColumnCaption empty, so the address read as the plain
// widget `grid1`. An empty quoted address names nothing; it is refused, with
// the positional form a column with no caption is reached by.
func TestAlterTarget_EmptyQuotedAddressIsRefused(t *testing.T) {
	for _, tc := range []struct{ name, target, want string }{
		{"column caption", `grid1 column('')`, "grid1.col"},
		{"column caption with ordinal", `grid1 column('')@1`, "grid1.col"},
		{"nav item text", `nav item('')`, "nav item@"},
		{"content address", `''`, "empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := Build("alter page M.P { drop " + tc.target + "; };")
			if len(errs) == 0 {
				t.Fatalf("drop %s: no error; an empty quoted address must not fall back to the widget", tc.target)
			}
			joined := ""
			for _, e := range errs {
				joined += e.Error() + "\n"
			}
			if !strings.Contains(joined, tc.want) {
				t.Errorf("drop %s: error %q does not mention %q", tc.target, joined, tc.want)
			}
		})
	}
}
