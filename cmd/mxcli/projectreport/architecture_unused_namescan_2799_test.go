// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// ako/mxcli#2799 (upstream mendixlabs/mxcli#2048): the unused list held
// documents that are in use through a reference the catalog has no refs row
// for — a menu document's item, a template grid's button, an import mapping's
// microflow, a disallow-concurrency error microflow, a published REST
// operation's mapping. On a 59-module project, 24 of 200 "unused" were in use,
// with "0 to verify". Cross-document references are stored by qualified name,
// so a document whose name occurs in another unit is not shown as unused.
func TestUnusedDocumentNamedInAnotherUnitIsVerify(t *testing.T) {
	f := archFixture(t)
	f.microflow("Billing.UnusedToo", false, "")
	units := func() ([]ModelUnit, error) {
		return []ModelUnit{
			// A menu document whose item calls Billing.Unused: no refs row.
			{Name: "Shell.MainMenu", Type: "Menus$MenuDocument", Contents: []byte("\x02Microflow\x00\x0f\x00\x00\x00Billing.Unused\x00")},
			// The document's own unit never counts.
			{Name: "Billing.UnusedToo", Type: "Microflows$Microflow", Contents: []byte("Billing.UnusedToo\x00")},
		}, nil
	}
	d, err := CollectArchitecture(f.cat, ArchitectureOptions{SettingsMicroflows: []string{"Billing.OnStartup"}, Units: units})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]UnusedDoc{}
	for _, u := range d.Unused {
		got[u.Name] = u
	}
	if u := got["Billing.Unused"]; u.Verdict != "verify" || !strings.Contains(u.Reason, "Shell.MainMenu") {
		t.Errorf("Billing.Unused = %+v, want verify naming Shell.MainMenu: its name occurs in the menu document", u)
	}
	// Control: a name that occurs only in its own unit, and only as a prefix of
	// another name nowhere, stays unused.
	if u := got["Billing.UnusedToo"]; u.Verdict != "unused" {
		t.Errorf("Billing.UnusedToo = %+v, want unused: no other unit names it", u)
	}
}

func TestFindNameOccurrencesRespectsNameBoundaries(t *testing.T) {
	units := []ModelUnit{
		{Name: "M.Caller", Type: "Microflows$Microflow", Contents: []byte("\x00M.SubTotal\x00 M.Order.Code \x00M.Customer\x00")},
	}
	got := findNameOccurrences(units, []string{"M.Sub", "M.SubTotal", "M.Order", "M.Cust", "M.Customer", "M.Caller"})
	want := map[string]string{"M.SubTotal": "M.Caller", "M.Order": "M.Caller", "M.Customer": "M.Caller"}
	if len(got) != len(want) {
		t.Errorf("occurrences = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s found in %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}
