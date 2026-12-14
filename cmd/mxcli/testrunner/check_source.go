// SPDX-License-Identifier: Apache-2.0

// Rendering a .test.mdl file as something `mxcli check` and the LSP can check.
//
// A test file is not a sequence of top-level MDL statements. Each block is a
// MICROFLOW BODY — that is literally what the runner turns it into — so feeding
// one to the top-level grammar produces errors about the grammar rather than
// about the file. Measured on the block in mendixlabs/mxcli#1103: `DECLARE` is
// not a statement, the parser resyncs, `RETRIEVE` is swallowed as a non-reserved
// keyword, and the remaining `FROM …` starts an OQL query whose follow set is
// {GROUP_BY, SELECT, HAVING}. The reader is then told their RETRIEVE needs a
// SELECT — on a statement `mxcli syntax microflow.retrieve` prints as its own
// example.
//
// That is not a niche path. The VS Code extension binds the MDL language to
// `.mdl`, which `.test.mdl` matches, so every test file open in the editor was a
// wall of red squiggles; 9 of the 10 test files in this repository report errors
// this way, one of them 392.
//
// The rendering keeps every body on the line the author wrote it on, by padding
// with blank lines and putting the wrapper on the lines the doc comment and the
// '/' separator occupied. A diagnostic then needs no remapping — which is what
// makes this a translation of the source rather than a second parser for it.
package testrunner

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/langver"
)

// CheckedSource is a test file rendered for checking.
type CheckedSource struct {
	// MDL is one microflow per test block, laid out on the source's own lines.
	MDL string
	// Problems are the things the MDL cannot carry: annotations that claim to
	// assert something and cannot.
	Problems []SourceProblem
	// Verifies are the tests' @verify queries. The MDL cannot carry them — a
	// query is not a statement — so a caller with a project resolves their
	// names itself (executor.OQLQueryReferenceErrors).
	Verifies []VerifyQuery
}

// VerifyQuery is one @verify's query, with the line its tag is on.
type VerifyQuery struct {
	Line  int
	Test  string
	Query string
}

// SourceProblem is one problem found in a test file's annotations.
type SourceProblem struct {
	Line    int
	Test    string
	Message string
}

// IsTestFile reports whether a path is one of the test file formats.
func IsTestFile(name string) bool { return isTestFile(name) }

// CheckSource renders a test file's blocks as microflows.
//
// It returns an error when the file cannot be parsed as a test file at all — two
// @test comments with no separator between them, say. That is a real problem
// with the file and is reported as itself, rather than as whatever the MDL
// grammar makes of the result.
func CheckSource(content, path string) (CheckedSource, error) {
	var tests []TestCase
	var err error
	if strings.EqualFold(filepath.Ext(path), ".md") {
		tests, err = parseMarkdownTests(content, path)
	} else {
		tests, err = parseMDLTests(content, path)
	}
	if err != nil {
		return CheckedSource{}, err
	}

	version, err := fileLanguageVersion(tests, path)
	if err != nil {
		return CheckedSource{}, err
	}

	lines := strings.Split(content, "\n")
	// One slot per source line, blank unless something is placed on it. A
	// rendered line is only ever the body verbatim or a wrapper fragment, so
	// columns survive too. The spare slot is for a closing fragment on a file
	// whose last test runs to EOF with no '/' after it; appending past the end
	// shifts nothing.
	out := make([]string, len(lines)+1)

	// The header goes on the line the author wrote it on, ahead of the first
	// wrapper: without it the bodies were checked as mdl 0 whatever the file
	// said (ako/mxcli#847). A markdown file has one per block, all alike, and
	// the first one stands for them.
	if version > langver.V0 {
		for _, tc := range tests {
			if tc.HeaderLine > 0 && tc.HeaderLine <= len(lines) {
				out[tc.HeaderLine-1] = langver.HeaderFor(version)
				break
			}
		}
	}

	var problems []SourceProblem
	var verifies []VerifyQuery
	for i, tc := range tests {
		for _, msg := range tc.AssertionErrors {
			problems = append(problems, SourceProblem{Line: tc.Line, Test: tc.Name, Message: msg})
		}
		for j, line := range verifyLines(lines, tc) {
			verifies = append(verifies, VerifyQuery{Line: line, Test: tc.Name, Query: tc.Verify[j].Query})
		}
		body := strings.Split(tc.MDL, "\n")
		if tc.MDL == "" || tc.BodyLine <= 0 {
			continue
		}
		first := tc.BodyLine - 1 // 0-based
		if first >= len(out) {
			continue
		}
		for j := range body {
			if k := first + j; k < len(out) && k < len(lines) {
				out[k] = lines[k]
			}
		}
		// A void microflow needs no RETURN, so the wrapper is two fragments and
		// the body between them is exactly what the author typed. The closing
		// fragment has no `/`: `;` ends the statement under every version, a
		// `/` is refused under mdl 1, and under mdl 0 it drew an MDL-V1-SLASH
		// warning for a separator that is the test format's, not a terminator
		// the author wrote.
		// The wrapper applies entity access as the run's caller does, on the
		// same line so no body line moves; see callerAppliesEntityAccess.
		wrapper := fmt.Sprintf("CREATE OR MODIFY MICROFLOW %s.%s () BEGIN", mxTestModule, checkFlowName(tc, i))
		if callerAppliesEntityAccess(tc) {
			wrapper = applyEntityAccessAnnotation + " " + wrapper
		}
		// The run calls each @setup microflow — the header's, then the test's
		// own — before the body (writeSetupBlock, writeSetupCalls), so check
		// resolves them as the calls they are: a misspelt setup flow passed
		// check and failed only the run (ako/mxcli#3089). They go on the
		// wrapper's line, so no body line moves.
		for _, flow := range tc.Setups {
			wrapper += fmt.Sprintf(" CALL MICROFLOW %s();", flow)
		}
		place(out, first-1, wrapper)
		place(out, first+len(body), expectChecks(tc)+"END;")
	}

	return CheckedSource{MDL: strings.Join(out, "\n"), Problems: problems, Verifies: verifies}, nil
}

// verifyTagPattern is a @verify tag opening its comment line.
var verifyTagPattern = regexp.MustCompile(`^\s*(?:/\*\*)?\s*\*?\s*@verify\b(.*)$`)

// verifyLines returns the source line of each of tc's @verify annotations, in
// the order of tc.Verify. The annotation is found in the doc comment ahead of
// the body by the text it starts with; one that cannot be placed is given the
// test's own line rather than another annotation's.
func verifyLines(lines []string, tc TestCase) []int {
	out := make([]int, len(tc.Verify))
	used := map[int]bool{}
	end := tc.BodyLine - 1
	if end <= 0 || end > len(lines) {
		end = len(lines)
	}
	start := tc.Line - 1
	if start < 0 {
		start = 0
	}
	for j, v := range tc.Verify {
		out[j] = tc.Line
		for k := start; k < end; k++ {
			m := verifyTagPattern.FindStringSubmatch(lines[k])
			if m == nil || used[k] {
				continue
			}
			first := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "*/"))
			if strings.HasPrefix(v.Raw, first) {
				out[j] = k + 1
				used[k] = true
				break
			}
		}
	}
	return out
}

// expectChecks renders a test's @expect conditions as the run evaluates them:
// after the body, the list aggregates first (as writeExpectAggregates), then each
// condition. ParseExpect only reads an assertion's shape; the names and types in
// it were resolved by nothing before the build, so a misspelt variable, a
// misspelt enumeration value or a Boolean compared with a number passed check
// (ako/mxcli#3088). As a Boolean declare each condition is checked by the same
// rules as the body — MDL098 for an undefined variable, E018 for a mismatched
// comparison, the reference pass for an enumeration value. It shares the line
// of the closing END, the separator's, so the body keeps its lines.
//
// The variables are named for what they are, since a diagnostic quotes the
// declare: "declare '$MxTestExpect1'" points at the first @expect.
func expectChecks(tc TestCase) string {
	if len(tc.Expects) == 0 {
		return ""
	}
	var b strings.Builder
	seen := map[string]bool{}
	for _, exp := range tc.Expects {
		for _, agg := range exp.Aggregates {
			if !seen[agg.Var] {
				seen[agg.Var] = true
				// The statement form, which is canonical under every language
				// version: the call form writeExpectAggregates emits is
				// MDL-DEPR004, and this text is checked as the author's.
				fmt.Fprintf(&b, "%s = %s %s; ", agg.Var, agg.Op, agg.List)
			}
		}
	}
	for i, exp := range tc.Expects {
		fmt.Fprintf(&b, "DECLARE $MxTestExpect%d Boolean = (%s); ", i+1, exp.Condition)
	}
	return b.String()
}

// checkFlowName names the wrapper after the test, because that name is what a
// semantic violation is reported against — linter locations carry a document,
// not a line. "at MxTest.Check_retrieve_with_a_limit" is the author's own words;
// "at MxTest.Check_1" is a number they never wrote and cannot search for.
func checkFlowName(tc TestCase, index int) string {
	var b strings.Builder
	b.WriteString("Check_")
	for _, r := range tc.Name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if tc.Name == "" {
		fmt.Fprintf(&b, "%d", index+1)
	}
	return b.String()
}

// place writes a wrapper fragment onto a line, appending when the line is
// already taken.
//
// Two tests separated by a single-line doc comment want the same line — one for
// its END, the next for its header — and both fragments are complete statements,
// so sharing the line costs nothing and keeps every later line where it was.
// A fragment with no slot left is dropped rather than shifting every line after
// it: the point of this rendering is that a diagnostic's line number is the
// author's, and a missing END is reported on the line it is missing from.
func place(out []string, idx int, fragment string) {
	if idx < 0 || idx >= len(out) {
		return
	}
	if strings.TrimSpace(out[idx]) == "" {
		out[idx] = fragment
		return
	}
	out[idx] += " " + fragment
}

// fileLanguageVersion is the language version a test file is checked under.
// A .test.mdl file has one header for all its tests; a markdown file has one
// per ```mdl-test block, and check renders the file as one script, so blocks
// that disagree are refused rather than checked under a version some of them
// were not written in.
func fileLanguageVersion(tests []TestCase, path string) (langver.Version, error) {
	if len(tests) == 0 {
		return langver.V0, nil
	}
	first := tests[0]
	for _, tc := range tests[1:] {
		if tc.Version != first.Version {
			return langver.V0, fmt.Errorf("%s: the test at line %d is written in %s and the one at line %d in %s; "+
				"a test file is checked and run as one script, so give every block the same `mdl <n>;` header",
				filepath.Base(path), first.Line, first.Version, tc.Line, tc.Version)
		}
	}
	return first.Version, nil
}

// WithRunnerModule returns prog with the runner's own module declared, for the
// reference pass of `check -p` on a test file (ako/mxcli#677).
//
// Every microflow CheckSource renders lives in MxTest, the module every script
// the runner generates creates before anything else (GenerateTestRunner,
// GenerateTestFlows) and removes again afterwards — so a project almost never
// has it, and the reference pass reported "module not found: MxTest" once per
// test: a test file could never pass check. Declaring it here is the runner's
// own first statement, not an exemption: every reference inside a test body is
// still resolved against the project.
//
// The declaration is appended rather than prepended, so the reference errors
// keep numbering the tests from 1; definitions are collected from the whole
// program, so its position does not matter to them. `if not exists` keeps a
// project that does have an MxTest module of its own from reading as a
// conflict.
func WithRunnerModule(prog *ast.Program) *ast.Program {
	if prog == nil {
		return nil
	}
	seeded := *prog
	mod := &ast.CreateModuleStmt{Name: mxTestModule}
	mod.IfNotExists = true
	seeded.Statements = append(append([]ast.Statement{}, prog.Statements...), mod)
	return &seeded
}
