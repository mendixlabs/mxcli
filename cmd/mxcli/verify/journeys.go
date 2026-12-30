// SPDX-License-Identifier: Apache-2.0

package verify

import (
	"encoding/xml"
	"fmt"
	"strings"
)

type journeyCase struct {
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	File      string        `xml:"file,attr"`
	Failure   *junitOutcome `xml:"failure"`
	Error     *junitOutcome `xml:"error"`
}

type journeySuite struct {
	Cases  []journeyCase  `xml:"testcase"`
	Suites []journeySuite `xml:"testsuite"`
}

// JourneyFindings reads the JUnit report a journeys command wrote: one error per
// test that failed or threw. A journey is keyed by its file (the file attribute,
// else the classname, which is where Playwright puts the spec file) and its
// name, never by its message. The root may be <testsuites> or one <testsuite>.
func JourneyFindings(data []byte) (JUnitRun, error) {
	run := JUnitRun{Files: map[string]bool{}}
	var root struct {
		XMLName xml.Name
		journeySuite
	}
	if err := xml.Unmarshal(data, &root); err != nil {
		return run, fmt.Errorf("not a JUnit report: %w", err)
	}
	if root.XMLName.Local != "testsuites" && root.XMLName.Local != "testsuite" {
		return run, fmt.Errorf("not a JUnit report: the root is <%s>", root.XMLName.Local)
	}
	seen := map[string]int{}
	var walk func(s journeySuite)
	walk = func(s journeySuite) {
		for _, c := range s.Cases {
			run.Ran++
			file := c.File
			if file == "" {
				file = c.ClassName
			}
			run.Files[file] = true
			id := file + "\x00" + c.Name
			seen[id]++
			if n := seen[id]; n > 1 {
				id += fmt.Sprintf("\x00#%d", n)
			}
			code, out := "", (*junitOutcome)(nil)
			switch {
			case c.Failure != nil:
				code, out = "FAIL", c.Failure
			case c.Error != nil:
				code, out = "ERROR", c.Error
			default:
				continue
			}
			msg := strings.TrimSpace(out.Message)
			if msg == "" {
				msg = map[string]string{"FAIL": "failed", "ERROR": "threw"}[code]
			}
			run.Findings = append(run.Findings, Finding{Stage: StageJourneys, Code: code, Severity: "error",
				Document: file, Element: c.Name, Message: msg, Key: "journeys\x00" + id, MxStage: -1})
		}
		for _, sub := range s.Suites {
			walk(sub)
		}
	}
	walk(root.journeySuite)
	return run, nil
}
