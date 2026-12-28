// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// mendixlabs/mxcli#1691: `alter entity` had `set documentation` for the entity
// and no spelling for one attribute; six guesses were all parse errors.
func TestRerun1691_AttributeDocumentation(t *testing.T) {
	exec, dir := openRerunApp(t)
	const set = "mdl 1;\nalter entity RR.Sale set documentation 'New text' on attribute Status;"
	runTwice(t, exec, dir, set)
	got := describeOut(t, exec, "describe entity RR.Sale")
	if !strings.Contains(got, "New text") || strings.Contains(got, "Old text") {
		t.Errorf("the attribute's documentation was not replaced:\n%s", got)
	}
	// An attribute that is not there is refused. (check -p does not resolve
	// the attribute of any attribute-level alter yet, so only exec is asked.)
	if err := agreeExec(t, exec, "mdl 1;\nalter entity RR.Sale set documentation 'x' on attribute Nope;"); err == nil ||
		!strings.Contains(err.Error(), "Nope") {
		t.Errorf("a missing attribute must be refused, naming it: %v", err)
	}
}
