// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"strings"
	"testing"
)

// An unknown tag is a misspelt annotation, and a misspelt @expect left the test
// with no assertion at all — check passed it and a run reported it as a smoke
// test (ako/mxcli#3090, mendixlabs/mxcli#2152). It has to reach check as a
// problem naming the tag and the one that was meant.
func TestCheckSourceRefusesAnUnknownTag(t *testing.T) {
	src := `mdl 1;
/**
 * @test probe one
 * @expekt $result = true
 */
declare $result Boolean = true;
/
`
	got, err := CheckSource(src, "probe.test.mdl")
	if err != nil {
		t.Fatalf("CheckSource: %v", err)
	}
	if len(got.Problems) != 1 {
		t.Fatalf("Problems = %+v, want one for @expekt", got.Problems)
	}
	for _, want := range []string{"@expekt", "did you mean @expect"} {
		if !strings.Contains(got.Problems[0].Message, want) {
			t.Errorf("message %q does not mention %q", got.Problems[0].Message, want)
		}
	}
}

// The run must refuse it too: a test whose only assertion was misspelt is not a
// smoke test that passed.
func TestUnknownTagMakesTheTestAnError(t *testing.T) {
	tests, err := parseMDLTests(`/**
 * @test probe one
 * @teardown MyModule.Cleanup
 */
declare $result Boolean = true;
/
`, "probe.test.mdl")
	if err != nil {
		t.Fatalf("parseMDLTests: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("got %d tests, want 1", len(tests))
	}
	if _, ok := assertionErrorResult(tests[0]); !ok {
		t.Fatalf("a test with an unknown tag would run: AssertionErrors = %v", tests[0].AssertionErrors)
	}
}

// Every known tag is accepted, and prose that merely quotes a tag mid-line is
// still not a tag.
func TestKnownTagsAreNotUnknown(t *testing.T) {
	a := parseAnnotations(`/**
 * A description that mentions @nothing in the middle of a line.
 * @test all of them
 * @setup M.Seed
 * @cleanup none
 * @expect $x = 1
 * @verify select count(*) as n from M.E = 1
 */`)
	if len(a.UnknownTags) != 0 {
		t.Errorf("UnknownTags = %v, want none", a.UnknownTags)
	}
	b := parseAnnotations(`/**
 * @test throws
 * @throws
 */`)
	if len(b.UnknownTags) != 0 {
		t.Errorf("UnknownTags = %v, want none", b.UnknownTags)
	}
}

// A file header carries @setup only; an unknown tag there is refused rather than
// ignored, like an @expect is.
func TestHeaderRefusesAnUnknownTag(t *testing.T) {
	_, err := parseMDLTests(`/**
 * @stup M.Seed
 */
/
/**
 * @test one
 */
declare $x Boolean = true;
/
`, "probe.test.mdl")
	if err == nil || !strings.Contains(err.Error(), "@stup") {
		t.Fatalf("err = %v, want one naming @stup", err)
	}
}
