// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// MDL091 is an ALLOW-list of the functions an XPath constraint has, not a
// deny-list of expression functions someone once mixed up. The report
// (RoosterV2 FINDINGS.md S6) wrote
//
//	retrieve $X from M.E where [Datum = subtractDaysUTC($Datum, 1)] first;
//
// which check and exec accepted and mxbuild 11.17.0 rejected with CE0161
// "Error(s) in XPath constraint." at the Retrieve object(s) activity.
//
// Measured on mx check 11.17.0, one microflow per constraint in a fresh app
// (E has Name String, Datum DateTime, N Integer, Flag Boolean; $S String,
// $D DateTime, $Dec Decimal):
//
//	clean   contains(Name, $S)  starts-with(Name, $S)  ends-with(Name, $S)
//	        not(contains(Name, $S))  Flag = true()  Flag = false()
//	        string-length(Name) > 3  length(Name) > 3  length($S) > 3
//	        count(Name) > 3  avg(N) > 3  sum(N) > 3  min(N) > 3  max(N) > 3
//	        year-/month-/day-/hours-/minutes-/seconds-/quarter-/day-of-year-/
//	        weekday-/week-from-dateTime(Datum) = 2
//	        year-from-dateTime(Datum, 'UTC') = 2024
//	        [App.E_Self[reversed()]/App.E/Name = $S]
//	CE0161  subtractDaysUTC  addDays  toLowerCase  round  dateTime  empty()
//	        concat  lower-case  upper-case  substring  floor  ceiling  abs
//	        string  number  boolean  normalize-space  matches  replace
//	        local-name  position  last  current-dateTime  exists  id  trim
//	        toString  isNew  dayName  contains/3  string-length()
//	        reversed() at top level (its argument-less form only means
//	        something as a path step — allowed here, no false positive)
//	CE0161  Contains(  STARTS-WITH(  True(  YEAR-FROM-DATETIME(
//	        week-from-datetime(  — the names are case-sensitive
//	CE0161  access rule [Name = toLowerCase('X')] (production security),
//	        list view database source [Datum < addDays('[%CurrentDateTime%]', 1)]
//	clean   access rule [string-length(Code) > 2], list view database source
//	        [year-from-dateTime(Datum) = 2024 and ends-with(Name, 'x')]
func xpathFnMDL091(t *testing.T, where string) []string {
	t.Helper()
	src := "create microflow M.F ($S: String, $Datum: DateTime, $Dec: Decimal)\nbegin\n  retrieve $X from M.E where " + where + " first;\nend;"
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse errors for %q: %v", where, errs)
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	var msgs []string
	for _, vi := range ValidateMicroflow(mf) {
		if vi.RuleID == "MDL091" {
			msgs = append(msgs, vi.Message+" | "+vi.Suggestion)
		}
	}
	return msgs
}

func TestXPathFunctionAllowList_ReportedExpression(t *testing.T) {
	msgs := xpathFnMDL091(t, "[Datum = subtractDaysUTC($Datum, 1)]")
	if len(msgs) != 1 {
		t.Fatalf("want one MDL091 for subtractDaysUTC(), got %v", msgs)
	}
	for _, want := range []string{"subtractDaysUTC()", "CE0161", "variable first"} {
		if !strings.Contains(msgs[0], want) {
			t.Errorf("message must contain %q: %s", want, msgs[0])
		}
	}
}

func TestXPathFunctionAllowList_MeasuredRejected(t *testing.T) {
	for _, where := range []string{
		"[Datum = addDays($Datum, 1)]",
		"[Name = toLowerCase($S)]",
		"[N = round($Dec)]",
		"[Name = concat($S, $S)]",
		"[Name = lower-case($S)]",
		"[Contains(Name, $S)]",
		"[Flag = True()]",
		"[YEAR-FROM-DATETIME(Datum) = 2024]",
		"[week-from-datetime(Datum) = 2]",
		"[Name != empty and Datum = subtractDaysUTC($Datum, 1)]",
	} {
		if msgs := xpathFnMDL091(t, where); len(msgs) != 1 {
			t.Errorf("%s: want one MDL091, got %v", where, msgs)
		}
	}
}

func TestXPathFunctionAllowList_CaseVariantNamesTheSpelling(t *testing.T) {
	msgs := xpathFnMDL091(t, "[Contains(Name, $S)]")
	if len(msgs) != 1 || !strings.Contains(msgs[0], "`contains()`") {
		t.Errorf("a case variant must name the XPath spelling: %v", msgs)
	}
}

// The three names the deny-list knew keep their specific advice.
func TestXPathFunctionAllowList_KeepsSpecificFixes(t *testing.T) {
	if msgs := xpathFnMDL091(t, "[startsWith(Name, $S)]"); len(msgs) != 1 || !strings.Contains(msgs[0], "`starts-with()`") {
		t.Errorf("startsWith: %v", msgs)
	}
	if msgs := xpathFnMDL091(t, "[endsWith(Name, $S)]"); len(msgs) != 1 || !strings.Contains(msgs[0], "`ends-with()`") {
		t.Errorf("endsWith: %v", msgs)
	}
	if msgs := xpathFnMDL091(t, "[Name = getKey($S)]"); len(msgs) != 1 || !strings.Contains(msgs[0], "drop the getKey()") {
		t.Errorf("getKey: %v", msgs)
	}
}

func TestXPathFunctionAllowList_MeasuredAccepted(t *testing.T) {
	for _, where := range []string{
		"[contains(Name, $S)]",
		"[starts-with(Name, $S)]",
		"[ends-with(Name, $S)]",
		"[not(contains(Name, $S))]",
		"[Flag = true()]",
		"[Flag = false()]",
		"[string-length(Name) > 3]",
		"[length(Name) > 3]",
		"[count(Name) > 3]",
		"[avg(N) > 3]",
		"[sum(N) > 3]",
		"[min(N) > 3]",
		"[max(N) > 3]",
		"[year-from-dateTime(Datum) = 2024]",
		"[month-from-dateTime(Datum) = 2]",
		"[day-from-dateTime(Datum) = 2]",
		"[hours-from-dateTime(Datum) = 2]",
		"[minutes-from-dateTime(Datum) = 2]",
		"[seconds-from-dateTime(Datum) = 2]",
		"[quarter-from-dateTime(Datum) = 2]",
		"[day-of-year-from-dateTime(Datum) = 2]",
		"[weekday-from-dateTime(Datum) = 2]",
		"[week-from-dateTime(Datum) = 2]",
		"[M.E_Self[reversed()]/M.E/Name = $S]",
		// Grouping after an operator word is not a call.
		"[Name = $S and (N > 1 or N < 0)]",
		"[Name = $S or (N > 1)]",
		// A function name inside a string literal is text.
		"[Name = 'subtractDaysUTC($Datum, 1)']",
		"[Name = 'it''s toLowerCase(x)']",
	} {
		if msgs := xpathFnMDL091(t, where); len(msgs) != 0 {
			t.Errorf("%s: want no MDL091, got %v", where, msgs)
		}
	}
}

// The other XPath slots go through the same check at program level.
func TestXPathFunctionAllowList_OtherSlots(t *testing.T) {
	bad := map[string]string{
		"data source": `create page M.P (title: 'Items', layout: Atlas_Core.Atlas_Default) {
				listview lv (datasource: database from M.E where [Datum < addDays('[%CurrentDateTime%]', 1)]) {
					dynamictext t (Content: 'x')
				}
			};`,
		"access rule": `grant read * on entity M.E to M.User where [Name = toLowerCase('X')];`,
	}
	for slot, src := range bad {
		var got []linter.Violation
		for _, v := range validateXPathFunctionNames(parseMDL(t, src)) {
			if v.RuleID == "MDL091" && v.Severity == linter.SeverityError {
				got = append(got, v)
			}
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, slot) {
			t.Errorf("%s: want one MDL091 error naming the slot, got %v", slot, got)
		}
	}
	good := []string{
		`create page M.P (title: 'Items', layout: Atlas_Core.Atlas_Default) {
				listview lv (datasource: database from M.E where [year-from-dateTime(Datum) = 2024 and ends-with(Name, 'x')]) {
					dynamictext t (Content: 'x')
				}
			};`,
		`grant read * on entity M.E to M.User where [string-length(Code) > 2];`,
		// A retrieve is the microflow validator's: not reported twice.
		"create microflow M.F ($D: DateTime)\nbegin\n  retrieve $X from M.E where [Datum = addDays($D, 1)] first;\nend;",
	}
	for _, src := range good {
		if vs := validateXPathFunctionNames(parseMDL(t, src)); len(vs) != 0 {
			t.Errorf("want no violation, got %v\n%s", vs, src)
		}
	}
}
