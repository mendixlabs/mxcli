// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// The leading-slash rule flips with the Mendix version (ako/mxcli#2932).
// Measured: MxBuild 9.24.46 builds `/tasks` clean and reports CE0560 "The URL
// of the page must start with a slash." for `tasks`; MxBuild 11.x reports
// CE0899 "The URL not must start with a slash." for `/tasks`.
func pageURLViolationsOn(t *testing.T, version string, major, minor int, src string) []string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var open func() backend.FullBackend
	if version != "" {
		mb := &mock.MockBackend{
			IsConnectedFunc: func() bool { return true },
			ProjectVersionFunc: func() *types.ProjectVersion {
				return &types.ProjectVersion{ProductVersion: version, MajorVersion: major, MinorVersion: minor}
			},
		}
		open = func() backend.FullBackend { return mb }
	}
	var out []string
	for _, v := range ValidatePageURLs(prog, open) {
		out = append(out, v.Message+" | "+v.Suggestion)
	}
	return out
}

func TestPageURL_LeadingSlashFollowsVersion(t *testing.T) {
	slash := urlBase + urlPage("A", "/tasks")
	bare := urlBase + urlPage("A", "tasks")

	// Mendix 9: the slash is required.
	if got := pageURLViolationsOn(t, "9.24.46", 9, 24, slash); len(got) != 0 {
		t.Errorf("9.24 '/tasks' builds clean, got %q", got)
	}
	if got := pageURLViolationsOn(t, "9.24.46", 9, 24, bare); len(got) != 1 ||
		!strings.Contains(got[0], "CE0560") || !strings.Contains(got[0], "url: '/tasks'") {
		t.Errorf("9.24 'tasks': want one MDL122 naming CE0560 and suggesting '/tasks', got %q", got)
	}

	// Mendix 10 and later: the slash is refused.
	for _, v := range []struct {
		version      string
		major, minor int
	}{{"10.24.0", 10, 24}, {"11.17.0", 11, 17}} {
		if got := pageURLViolationsOn(t, v.version, v.major, v.minor, slash); len(got) != 1 ||
			!strings.Contains(got[0], "CE0899") || !strings.Contains(got[0], "url: 'tasks'") {
			t.Errorf("%s '/tasks': want one MDL122 naming CE0899, got %q", v.version, got)
		}
		if got := pageURLViolationsOn(t, v.version, v.major, v.minor, bare); len(got) != 0 {
			t.Errorf("%s 'tasks' builds clean, got %q", v.version, got)
		}
	}

	// No project: the version is unknown, so the 10+ rule stands.
	if got := pageURLViolationsOn(t, "", 0, 0, slash); len(got) != 1 || !strings.Contains(got[0], "CE0899") {
		t.Errorf("no project '/tasks': want CE0899, got %q", got)
	}
}
