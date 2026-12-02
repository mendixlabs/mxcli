// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#2768: `title t (Content: 'X')` passed check and exec, and the
// title still showed the page's Title — Forms$Title stores no text of its
// own, and the writer drops it (mendixlabs/mxcli#1373). check now says so,
// where the text belongs, and describe no longer prints a Content a stored
// title still carries, which Studio Pro ignores.
func TestCheckTitleContent_IsRefusedWithHint_2768(t *testing.T) {
	w := &ast.WidgetV3{Name: "t", Type: "title", Properties: map[string]any{"Content": "X"}}
	vs := validateNativeWidgetProps("title", w, "page M.P")
	if len(vs) != 1 || !strings.Contains(vs[0].Message, "`Content`") || !strings.Contains(vs[0].Message, "dynamictext") {
		t.Fatalf("want one refusal of Content naming dynamictext, got %+v", vs)
	}
	// Control: a title with only appearance properties is accepted.
	w = &ast.WidgetV3{Name: "t", Type: "title", Properties: map[string]any{"Class": "x"}}
	if vs := validateNativeWidgetProps("title", w, "page M.P"); len(vs) != 0 {
		t.Errorf("a plain title was refused: %+v", vs)
	}
}

func TestDescribeTitle_PrintsNoContent_2768(t *testing.T) {
	ctx, buf := newMockCtx(t)
	for _, rw := range parseRawWidget(ctx, map[string]any{
		"$Type": "Forms$Title", "Name": "pageTitle1",
		"Caption": map[string]any{"Items": []any{map[string]any{"LanguageCode": "en_US", "Text": "Old"}}},
	}) {
		outputWidgetMDLV3(ctx, rw, 0)
	}
	if out := buf.String(); strings.Contains(out, "Content") || !strings.Contains(out, "title pageTitle1") {
		t.Errorf("describe of a title: %q", out)
	}
}
