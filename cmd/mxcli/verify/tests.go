// SPDX-License-Identifier: Apache-2.0

package verify

import (
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"
)

// TestflowsDocument is the file a native testflow's finding is filed under: the
// report names a testflow by its qualified name and gives it no file.
const TestflowsDocument = "(testflows)"

// The JUnit XML `mxcli test --junit` writes: only what the test stage reads.
type junitReport struct {
	XMLName xml.Name     `xml:"testsuites"`
	Suites  []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Cases []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name    string        `xml:"name,attr"`
	File    string        `xml:"file,attr"`
	Failure *junitOutcome `xml:"failure"`
	Error   *junitOutcome `xml:"error"`
	Skipped *junitOutcome `xml:"skipped"`
}

type junitOutcome struct {
	Message string `xml:"message,attr"`
}

// JUnitRun is what one `mxcli test` report says.
type JUnitRun struct {
	Findings []Finding       // one error per test that failed or threw
	Ran      int             // tests in the report
	Files    map[string]bool // test files the report covers, as Findings name them
}

// JUnitFindings reads `mxcli test --junit` output into test-stage findings: one
// error per test that failed or threw, none for a pass or a skip, with the tests
// and files the report covers.
//
// A test is identified by its file, relative to projectDir so the baseline matches
// on any checkout, and its @test name; two tests of one name in a file are told
// apart by their order. The message is not part of the key: it carries values
// that change from run to run. Renaming a test makes it another test, so a
// renamed failing test reads as one new failure and one resolved.
func JUnitFindings(data []byte, projectDir string) (JUnitRun, error) {
	run := JUnitRun{Files: map[string]bool{}}
	var r junitReport
	if err := xml.Unmarshal(data, &r); err != nil {
		return run, fmt.Errorf("not a JUnit report: %w", err)
	}
	if len(r.Suites) == 0 {
		return run, fmt.Errorf("the JUnit report holds no test suite")
	}
	seen := map[string]int{}
	for _, s := range r.Suites {
		for _, c := range s.Cases {
			run.Ran++
			file := testFileName(c.File, projectDir)
			if file == "" {
				file = TestflowsDocument // a native testflow: named by Module.Name, no file
			}
			run.Files[file] = true
			id := file + "\x00" + c.Name
			seen[id]++
			if n := seen[id]; n > 1 {
				id += fmt.Sprintf("\x00#%d", n)
			}
			var code string
			var out *junitOutcome
			switch {
			case c.Failure != nil:
				code, out = "FAIL", c.Failure
			case c.Error != nil:
				code, out = "ERROR", c.Error
			default:
				continue
			}
			// The name is the finding's Element and is printed beside it.
			msg := strings.TrimSpace(out.Message)
			if msg == "" {
				msg = map[string]string{"FAIL": "failed", "ERROR": "threw"}[code]
			}
			run.Findings = append(run.Findings, Finding{
				Stage: StageTest, Code: code, Severity: "error", Document: file,
				Element: c.Name, Message: msg, Key: "test\x00" + id, MxStage: -1,
			})
		}
	}
	return run, nil
}

// testFileName is file relative to projectDir, in slash form.
func testFileName(file, projectDir string) string {
	if projectDir != "" && filepath.IsAbs(filepath.FromSlash(file)) {
		if rel, err := filepath.Rel(projectDir, filepath.FromSlash(file)); err == nil && !strings.HasPrefix(rel, "..") {
			file = rel
		}
	}
	return filepath.ToSlash(file)
}
