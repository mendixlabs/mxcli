// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"strings"
	"testing"
)

// ako/mxcli#2930: `--version 9.24` names a release line, not a release. It
// resolves to the newest published patch, which is the LTS build someone
// asking for "a 9.24 project" wants. Keys excerpted from the CDN listings of
// runtime/mxbuild-9.24. and runtime/mxbuild-11.12.: listed as text, 9.24.9
// comes last, and Mendix 11 publishes release candidates beside the releases.
var keys9_24 = []string{
	"runtime/mxbuild-9.24.0.2965.tar.gz",
	"runtime/mxbuild-9.24.0.2965.tar.gz.sha256",
	"runtime/mxbuild-9.24.45.134513.tar.gz",
	"runtime/mxbuild-9.24.45.134586.tar.gz",
	"runtime/mxbuild-9.24.46.136519.tar.gz",
	"runtime/mxbuild-9.24.46.136519.tar.gz.sha256",
	"runtime/mxbuild-9.24.5.12650.tar.gz",
	"runtime/mxbuild-9.24.9.16451.tar.gz",
}

var keys11_12 = []string{
	"runtime/mxbuild-11.12.0.tar.gz",
	"runtime/mxbuild-11.12.10.tar.gz",
	"runtime/mxbuild-11.12.8.tar.gz",
	"runtime/mxbuild-11.12.9-rc.3.tar.gz",
	"runtime/mxbuild-11.12.9.tar.gz",
	"runtime/mxbuild-11.12.11-rc.1.tar.gz",
}

func stubCDNListing(t *testing.T, keys []string) *[]string {
	t.Helper()
	var asked []string
	orig := listCDNKeysFn
	t.Cleanup(func() { listCDNKeysFn = orig })
	listCDNKeysFn = func(prefix string) ([]string, error) {
		asked = append(asked, prefix)
		var out []string
		for _, k := range keys {
			if strings.HasPrefix(k, prefix) {
				out = append(out, k)
			}
		}
		return out, nil
	}
	return &asked
}

func TestResolveCDNVersion_MajorMinorPicksNewestPatch(t *testing.T) {
	for _, tc := range []struct {
		version string
		keys    []string
		want    string
	}{
		{"9.24", keys9_24, "9.24.46.136519"},
		{"11.12", keys11_12, "11.12.10"},
	} {
		stubCDNListing(t, tc.keys)
		got, err := ResolveCDNVersion(tc.version, "amd64")
		if err != nil {
			t.Errorf("%s: %v", tc.version, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s resolved to %s, want the newest published patch %s", tc.version, got, tc.want)
		}
	}
}

func TestResolveCDNVersion_MajorMinorWithNothingPublished(t *testing.T) {
	stubCDNListing(t, keys9_24)
	if got, err := ResolveCDNVersion("9.99", "amd64"); err == nil {
		t.Errorf("9.99 resolved to %q; want an error naming the version", got)
	} else if !strings.Contains(err.Error(), "9.99") {
		t.Errorf("error does not name the version: %v", err)
	}
}

func TestNewestRelease_IgnoresSidecarsAndCandidates(t *testing.T) {
	if got := newestRelease(keys11_12, "mxbuild-", "11.12"); got != "11.12.10" {
		t.Errorf("newestRelease = %q, want 11.12.10 (no -rc build, numeric order)", got)
	}
	// "9.2" must not match the 9.24 line.
	if got := newestRelease(keys9_24, "mxbuild-", "9.2"); got != "" {
		t.Errorf("9.2 matched %q from the 9.24 line", got)
	}
}

// `--version 9.24.0` quietly resolves to the original 9.24.0 release, easy to
// pick when the newest LTS patch was meant: say that a newer one exists.
func TestNewerPatchNote(t *testing.T) {
	stubCDNListing(t, keys9_24)
	note := NewerPatchNote("9.24.0", "9.24.0.2965", "amd64")
	if !strings.Contains(note, "9.24.46.136519") || !strings.Contains(note, "--version 9.24") {
		t.Errorf("note for 9.24.0 = %q, want it to name 9.24.46.136519 and --version 9.24", note)
	}
	for _, tc := range [][2]string{
		{"9.24.46", "9.24.46.136519"},  // already the newest
		{"9.24", "9.24.46.136519"},     // a line resolves to the newest anyway
		{"9.24.0.2965", "9.24.0.2965"}, // an exact build is deliberate
	} {
		if note := NewerPatchNote(tc[0], tc[1], "amd64"); note != "" {
			t.Errorf("NewerPatchNote(%s) = %q, want none", tc[0], note)
		}
	}
}
