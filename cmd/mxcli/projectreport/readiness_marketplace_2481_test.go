// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// ako/mxcli#2481: a dependencies report whose Marketplace version lookups
// failed for some modules is not assessed in full; one where the Marketplace
// was simply not asked (no token, --offline) stays as it was.
func TestReadinessMarketplaceLookupFailedIsNotAssessedInFull(t *testing.T) {
	// Control: not asked at all is not a failure.
	in := everythingGiven()
	in.Dependencies.MarketplaceNote = "--offline."
	if d := ComputeReadiness(in); d.Verdict != VerdictReady {
		t.Fatalf("control: an unasked Marketplace changed the verdict to %q", d.Verdict)
	}
	in = everythingGiven()
	in.Dependencies.MarketplaceLookupFailed = 2
	d := ComputeReadiness(in)
	if d.Verdict != VerdictIncomplete {
		t.Errorf("verdict %q, want %q", d.Verdict, VerdictIncomplete)
	}
	for _, s := range d.Sources {
		if s.Kind == "dependencies" && (s.Assessed || !strings.Contains(s.Note, "2 module(s)")) {
			t.Errorf("dependencies source: %+v", s)
		}
	}
}
