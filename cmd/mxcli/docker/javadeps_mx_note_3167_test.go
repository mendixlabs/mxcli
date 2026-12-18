// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"strings"
	"testing"
)

// ako/mxcli#3167 (mendixlabs/mxcli#2202): sync-java-deps noted "no mx for
// Mendix 11.12.8; using …/Studio Pro 11.12.8…/mx. Run 'mxcli setup mxbuild
// --version 11.12.8' if this misbehaves" — about Studio Pro's own mx of the
// exact version, and setup mxbuild then kept that mx and cached nothing, so
// the advice looped. On Windows/macOS its --force offered a Linux binary.
func TestMxFallbackNote_3167(t *testing.T) {
	// The mx of the exact version (Studio Pro's or the cache's) is the right
	// one: no note.
	if got := mxFallbackNote("darwin", "11.12.8", "/sp/mx", "/sp/mx"); got != "" {
		t.Errorf("exact-version mx: got note %q, want none", got)
	}
	// Another version on Linux: setup mxbuild downloads the right one.
	if got := mxFallbackNote("linux", "11.12.8", "/c/11.10.0/mx", ""); !strings.Contains(got, "mxcli setup mxbuild --version 11.12.8") {
		t.Errorf("linux mismatch: %q", got)
	}
	// Another version on macOS/Windows: setup mxbuild cannot fetch a native
	// mx; installing Studio Pro of that version is what changes the outcome.
	for _, goos := range []string{"darwin", "windows"} {
		got := mxFallbackNote(goos, "11.12.8", "/sp/11.10.0/mx", "")
		if strings.Contains(got, "setup mxbuild") || !strings.Contains(got, "Studio Pro 11.12.8") {
			t.Errorf("%s mismatch: %q", goos, got)
		}
	}
}

// setup mxbuild on Windows/macOS with Studio Pro present must not offer the
// Linux binary as an alternative for this machine.
func TestStudioProSetupForceHint_3167(t *testing.T) {
	if !strings.Contains(StudioProSetupForceHint, "cannot run natively") {
		t.Errorf("hint %q must say the Linux binary does not run on this machine", StudioProSetupForceHint)
	}
}
