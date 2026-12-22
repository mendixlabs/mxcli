// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/langver"
)

// Every caller of Build / BuildSession that runs what it parsed must refuse
// non-blank input that built to nothing — check, exec, diff, -c and the REPL.
// The guard lives here, beside the parser, so a new entry point does not have
// to rediscover it (ako/mxcli#3239, #3258).

// UnparsableInput reports input that has content but produced no statements.
//
// Build and BuildSession return zero statements AND zero errors for text the grammar
// cannot begin to parse, so it is indistinguishable from an empty file — which
// is why `check` said "Check passed!" and `exec` applied nothing, both at exit 0
// (ako/mxcli#618). A malformed statement that *starts* with a keyword is caught
// normally; this is only for input the parser never got into.
//
// It returns the first line that is neither blank nor a comment, so the message
// can name where reading went wrong rather than just asserting that it did.
//
// src must be the text that was PARSED, not the file as read. For a .test.mdl
// the two differ — check parses testrunner's rendering — and quoting a line the
// parser was never given is how this message starts lying. See
// noTestsDeclaredError (cmd/mxcli) for the case that difference creates.
func UnparsableInput(src string, statements int) (string, bool) {
	if statements > 0 {
		return "", false
	}
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		// A file of nothing but comments is a legitimately empty script, and so
		// is a blank one; neither should be refused.
		if line == "" || strings.HasPrefix(line, "--") || strings.HasPrefix(line, "//") {
			continue
		}
		// A language header declares the version and contributes no
		// statement, so a script of only a header is empty too (ADR-0011).
		if langver.IsHeaderLine(line) {
			continue
		}
		return line, true
	}
	return "", false
}

// UnparsableInputError is the shared message, naming where the input came
// from (a file path, "-c", "input"). Every entry point says the same thing,
// because a reader who hits it at one of them will try the other.
func UnparsableInputError(path, line string) string {
	return "Error: " + path + " produced no statements, but it is not empty.\n" +
		"  The parser could not begin reading it, so there is nothing to " +
		"check or apply.\n" +
		"  First line that did not parse: " + clipLine(line) + "\n" +
		"  A truncated file, a lost heredoc, or the wrong path looks exactly " +
		"like this."
}

func clipLine(s string) string {
	const max = 80
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
