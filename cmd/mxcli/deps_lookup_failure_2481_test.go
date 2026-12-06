// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
	mp "github.com/mendixlabs/mxcli/internal/marketplace"
)

// failingVersions answers Catalog, and fails Versions for the contents in fail.
type failingVersions struct {
	fakeMarketplace
	fail map[int]error
}

func (f *failingVersions) Versions(ctx context.Context, id int) ([]mp.Version, error) {
	if err, ok := f.fail[id]; ok {
		return nil, err
	}
	return f.fakeMarketplace.Versions(ctx, id)
}

// ako/mxcli#2481: a failed version lookup was skipped, so every module whose
// lookup failed fell through to "no catalog item publishes the version the
// module records" — a verdict nothing had checked — and the Marketplace still
// counted as checked, so readiness trusted it. A module whose lookup failed is
// now "not checked" with the error, and checkMarketplace says the check was
// partial.
func TestCheckMarketplaceReportsAFailedVersionLookup(t *testing.T) {
	src := &failingVersions{
		fakeMarketplace: fakeMarketplace{
			catalog: []mp.Content{
				content(117187, "Module", "Atlas Core", "4.7.1", "id-atlas-471"),
				content(23513, "Module", "Administration module", "4.5.0", "id-admin-450"),
			},
			versions: map[int][]mp.Version{
				23513: {{VersionNumber: "4.5.0", VersionID: "id-admin-450"}, {VersionNumber: "4.3.2", VersionID: "id-admin-432"}},
			},
		},
		fail: map[int]error{117187: errors.New("HTTP 429 Too Many Requests")},
	}
	mods := []projectreport.DepModule{
		{Name: "Atlas_Core", Installed: "4.1.3", VersionID: "id-atlas-413"},
		{Name: "Administration", Installed: "4.3.2", VersionID: "id-admin-432"},
	}
	// The fake's name match: "Atlas_Core" must find "Atlas Core".
	err := checkMarketplace(context.Background(), src, "11.12.0", mods, nil)
	var partial *marketplaceLookupError
	if !errors.As(err, &partial) || partial.Failed != 1 || !strings.Contains(err.Error(), "429") {
		t.Fatalf("want a partial-check error naming the one failed lookup and its cause, got %v", err)
	}
	if a := mods[0]; a.Status != projectreport.DepNotChecked || !strings.Contains(a.Note, "429") {
		t.Errorf("Atlas_Core's lookup failed, so it is not checked, with the cause: %+v", a)
	}
	if a := mods[1]; a.Status != projectreport.DepNewer {
		t.Errorf("Administration's lookup worked and stands: %+v", a)
	}
}
