// SPDX-License-Identifier: Apache-2.0

package visitor

import "testing"

// TestBuild_AnnotationBeforeImportIsASyntaxError is ako/mxcli#2957
// (mendixlabs/mxcli#2069): a layout annotation directly followed by the
// keyword `import` made the parser panic with `slice bounds out of range
// [-1:]` in statementHead, instead of reporting a syntax error. Error
// recovery conjures a missing token with no position in the input, and the
// statement head sliced the input with it. Every spelling must come back as
// syntax errors, with a line number; the control (`create`) already did.
func TestBuild_AnnotationBeforeImportIsASyntaxError(t *testing.T) {
	for _, src := range []string{
		"@position(1, 2) import",
		"@caption 'x' import",
		"@position(1,2) import module 'a.mpk';",
		"mdl 1;\ncreate microflow MyFirstModule.Sale_Check ()\nbegin\n  @annotation(text: 'See the 'import' step.', position: (100, 0), size: (200, 60))\n  @start(0, 200)\n  return;\nend;\n",
		// Control: another keyword was always a syntax error.
		"@position(1, 2) create",
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Build(%q) panicked: %v", src, r)
				}
			}()
			if _, errs := Build(src); len(errs) == 0 {
				t.Errorf("Build(%q): no syntax error", src)
			}
		}()
	}
}
