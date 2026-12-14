// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"strings"
	"testing"
)

// ako/mxcli#3076 (mendixlabs/mxcli#2138): the navigation document has no
// name, so diff described it by its type label, which DESCRIBE NAVIGATION read
// as a profile name: "navigation profile not found: NavigationDocument".
func TestDiffDescribesTheNavigationDocument(t *testing.T) {
	mpr := pedAppCopy(t)
	rep, err := Run(mpr, parse(t, "mdl 1;\ncreate or modify navigation Responsive\n  app title 'ProbeTitle';\n"), Options{NewBackend: fileEngine})
	if err != nil {
		t.Fatal(err)
	}
	got := render(rep)
	if strings.Contains(got, "could not be described") || strings.Contains(got, "NavigationDocument") {
		t.Errorf("navigation is not described:\n%s", got)
	}
	if !strings.Contains(got, "ProbeTitle") {
		t.Errorf("new app title not shown:\n%s", got)
	}
	if !strings.Contains(got, "Summary: 0 new, 1 modified, 0 removed") {
		t.Errorf("summary:\n%s", got)
	}
}
