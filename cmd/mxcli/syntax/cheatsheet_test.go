// SPDX-License-Identifier: Apache-2.0

package syntax_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/syntax"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// Every statement on the cheat sheet comes from a topic that exists, and shows
// MDL that parses. The example is the topic's own, so TestExamplesParse already
// holds it to the parser; this catches a topic renamed or emptied under the
// page, which would otherwise drop off it without a word (ako/mxcli#3367).
func TestCheatsheetTopicsExist(t *testing.T) {
	entries := syntax.Cheatsheet()
	if len(entries) < 15 {
		t.Fatalf("cheat sheet has %d statements; a registered topic is missing", len(entries))
	}
	for _, e := range entries {
		if e.Example == "" {
			t.Errorf("%s [%s]: no example block", e.Label, e.Path)
			continue
		}
		if !strings.Contains(e.Example, ";") {
			t.Errorf("%s [%s]: example is not a statement:\n%s", e.Label, e.Path, e.Example)
		}
		if _, ok := parsesInSomeContext(e.Example); !ok {
			t.Errorf("%s [%s]: example does not parse:\n%s", e.Label, e.Path, e.Example)
		}
	}
}

// Each mistake is measured both ways: the wrong form draws the code it names
// (or a parse error, when it names none), and the right form passes. A row whose
// wrong form stopped failing teaches a mistake that no longer exists; one whose
// right form fails teaches a new one.
func TestCheatsheetMistakes(t *testing.T) {
	for _, m := range syntax.CheatsheetMistakes() {
		t.Run(m.Title, func(t *testing.T) {
			right := syntax.CheatsheetMistakeHost(m, m.Right)
			prog, errs := visitor.Build(right)
			if len(errs) > 0 {
				t.Fatalf("right form does not parse: %v\n%s", errs, right)
			}
			for _, v := range executor.ValidateProgram(prog, "") {
				if v.Severity == linter.SeverityError {
					t.Errorf("right form fails check: %s %s\n%s", v.RuleID, v.Message, right)
				}
			}
			if m.Wrong == "" {
				if !syntax.CheatsheetMistakeProjectOnly(m) {
					t.Errorf("no wrong form, and the code is not project-only")
				}
				return
			}
			wrong := syntax.CheatsheetMistakeHost(m, m.Wrong)
			prog, errs = visitor.Build(wrong)
			if m.Code == "" {
				if len(errs) == 0 {
					t.Errorf("wrong form parses; the row names no check code, so it must be a parse error\n%s", wrong)
				}
				return
			}
			if len(errs) > 0 {
				t.Fatalf("wrong form is a parse error, not %s: %v", m.Code, errs)
			}
			for _, v := range executor.ValidateProgram(prog, "") {
				if v.RuleID == m.Code {
					return
				}
			}
			t.Errorf("wrong form does not draw %s\n%s", m.Code, wrong)
		})
	}
}

// The page is meant to be read in one go: about 6,000 characters in the issue.
// A budget keeps it a cheat sheet as topics are added.
func TestCheatsheetFitsOnePage(t *testing.T) {
	var buf bytes.Buffer
	syntax.WriteCheatsheet(&buf)
	if n := buf.Len(); n > 9000 {
		t.Errorf("cheat sheet is %d characters; keep it under 9000 (one page)", n)
	}
	var js bytes.Buffer
	if err := syntax.WriteCheatsheetJSON(&js); err != nil || !strings.Contains(js.String(), `"mistakes"`) {
		t.Errorf("JSON form: %v", err)
	}
}

func TestIsCheatsheet(t *testing.T) {
	for _, args := range [][]string{{"cheatsheet"}, {"cheat", "sheet"}, {"Cheat-Sheet"}} {
		if !syntax.IsCheatsheet(args) {
			t.Errorf("%q is not read as the cheat sheet", args)
		}
	}
	for _, args := range [][]string{{"page"}, {}, {"cheatsheet", "page", "x"}} {
		if syntax.IsCheatsheet(args) {
			t.Errorf("%q is read as the cheat sheet", args)
		}
	}
}

// Every topic a parser error points at is a page `mxcli syntax` has, so the
// pointer never ends in "Unknown topic" (ako/mxcli#3367).
func TestSyntaxHintTopicsResolve(t *testing.T) {
	for _, topic := range visitor.SyntaxHintTopics() {
		if syntax.ByPath(topic) == nil {
			t.Errorf("parser errors point at %q, which is not a syntax topic", topic)
		}
	}
}
