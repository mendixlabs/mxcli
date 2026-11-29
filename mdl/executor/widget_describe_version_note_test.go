// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// The example and properties are read from ONE version of the widget: the
// installed package with -p, mxcli's embedded template without. Shown with no
// note, an example from Maps 3.2.2 (`advanced: false`) read as valid for the
// 5.0.0 about to be installed, which has no such property (ako/mxcli#2586).
func TestDescribeWidget_SaysWhichVersionTheExampleHoldsFor(t *testing.T) {
	desc, err := DescribeWidget("com.mendix.widget.custom.Maps.Maps", "../../testdata/expr-checker/minimal.mpr")
	if err != nil {
		t.Fatalf("DescribeWidget maps: %v", err)
	}
	if desc.Source != "project .mpk" || desc.Version == "" {
		t.Fatalf("want the fixture's installed Maps.mpk with a version, got source %q version %q", desc.Source, desc.Version)
	}
	for _, want := range []string{desc.Version, "Maps.mpk", "describe again"} {
		if !strings.Contains(desc.VersionNote, want) {
			t.Errorf("version note %q does not mention %q", desc.VersionNote, want)
		}
	}
	var sb strings.Builder
	PrintWidgetDescription(&sb, *desc)
	if !strings.Contains(sb.String(), desc.VersionNote) {
		t.Errorf("the note is not printed:\n%s", sb.String())
	}
}

// Without a project the answer is the embedded template, which need not be the
// version the project has: the note says so and how to get the installed one.
func TestDescribeWidget_EmbeddedTemplateNoteNamesTheProjectFlag(t *testing.T) {
	desc, err := DescribeWidget("combobox", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"embedded", "-p"} {
		if !strings.Contains(desc.VersionNote, want) {
			t.Errorf("version note %q does not mention %q", desc.VersionNote, want)
		}
	}
}
