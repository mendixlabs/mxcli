// SPDX-License-Identifier: Apache-2.0

// `dynamictext x (RenderMode: text)` stored the literal `text`. Forms$DynamicText
// RenderMode's members are Text, Paragraph and H1–H6; mx check accepts the
// lowercase value, but `mx convert` rewrites it to `Text`, so after any upgrade
// the stored page differs from what mxcli writes and every re-run replaces it.
// ALTER PAGE already canonicalized; CREATE PAGE passed the literal through.
package executor

import (
	"strings"
	"testing"
)

func TestBuildDynamicText_RenderModeIsCanonical(t *testing.T) {
	for _, tc := range []struct{ written, want string }{
		{"text", "Text"},
		{"TEXT", "Text"},
		{"paragraph", "Paragraph"},
		{"h3", "H3"},
		{"H1", "H1"},
	} {
		dt, err := buildDynamicTextFromMDL(t, "Content: 'x', RenderMode: "+tc.written)
		if err != nil {
			t.Fatalf("RenderMode: %s: %v", tc.written, err)
		}
		if string(dt.RenderMode) != tc.want {
			t.Errorf("RenderMode: %s built %q, want %q", tc.written, dt.RenderMode, tc.want)
		}
	}
	// Control: unwritten keeps the Text default.
	dt, err := buildDynamicTextFromMDL(t, "Content: 'x'")
	if err != nil {
		t.Fatal(err)
	}
	if dt.RenderMode != "Text" {
		t.Errorf("RenderMode = %q for a text that declared none, want Text", dt.RenderMode)
	}
}

// An unknown member is a document Studio Pro cannot open; refuse it.
func TestBuildDynamicText_RenderModeRejectsUnknown(t *testing.T) {
	_, err := buildDynamicTextFromMDL(t, "Content: 'x', RenderMode: Heading3")
	if err == nil || !strings.Contains(err.Error(), "Paragraph") {
		t.Errorf("RenderMode: Heading3 = %v, want an error listing the valid modes", err)
	}
}
