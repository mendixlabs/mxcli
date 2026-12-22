// SPDX-License-Identifier: Apache-2.0

package repl

import (
	"bytes"
	"strings"
	"testing"
)

// ako/mxcli#3258: input the parser cannot begin reading builds to zero
// statements and zero errors, and the REPL ran that empty program in silence —
// while check, exec, diff and -c refuse it with the line that did not parse
// (#618, #3239). Piped, "no output" reads as "no rows". `catalog.microflow` is
// a keyword the catalogTableName rule does not list.
func TestREPLReportsUnparsableInput(t *testing.T) {
	run := func(input string) string {
		var out bytes.Buffer
		r := New(strings.NewReader(input), &out)
		if err := r.Run(); err != nil {
			t.Fatalf("Run: %v", err)
		}
		return out.String()
	}

	const bad = "select Name from catalog.microflow;"
	out := run(bad + "\n")
	if !strings.Contains(out, "produced no statements") || !strings.Contains(out, bad) {
		t.Errorf("unparsable input printed %q; want the no-statements message naming the line", out)
	}

	// CONTROLS: an ordinary parse error is still reported as one, and a
	// comment or a lone language header is an empty program, not an
	// unparsable one.
	if out := run("select Name frm catalog.modules;\n"); !strings.Contains(out, "Parse error") {
		t.Errorf("an ordinary parse error printed %q; want Parse error", out)
	}
	for _, quiet := range []string{"-- nothing to do\n", "mdl 1;\n"} {
		if out := run(quiet); strings.Contains(out, "produced no statements") {
			t.Errorf("%q is an empty program, but the REPL refused it: %q", quiet, out)
		}
	}
}
