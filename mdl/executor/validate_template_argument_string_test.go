// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

func templateArgViolations(t *testing.T, src string) []string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateProgram(prog, "") {
		if v.RuleID == templateArgumentStringRule {
			out = append(out, v.Message)
		}
	}
	return out
}

// TestNonStringTemplateArgumentIsRefused is the last open case of ako/mxcli#1397
// (upstream mendixlabs/mxcli#1515): a show message, log or validation feedback
// template argument that is not a String passed check, and mx check refused it
// with CE0117 "Error(s) in expression" at the activity — measured on 11.12.8
// for all three with `{1} = $amount`, $amount an Integer. toString($amount)
// builds.
func TestNonStringTemplateArgumentIsRefused(t *testing.T) {
	const head = "mdl 1;\ncreate microflow M.F ($Acc: Administration.Account)\nbegin\n  declare $amount Integer = 3;\n  declare $price Decimal = 1.5;\n  declare $s String = 'x';\n"
	const tail = "  return;\nend;\n"
	refused := map[string]string{
		"show message":        "  show message 'Count: {1}' type Information with ({1} = $amount);\n",
		"log":                 "  log info node 'M' 'Count: {1}' with ({1} = $amount);\n",
		"validation feedback": "  validation feedback $Acc/FullName message 'Count: {1}' with ({1} = $amount);\n",
		"decimal":             "  show message 'Price: {1}' type Information with ({1} = $price);\n",
		"literal":             "  log info node 'M' 'Count: {1}' with ({1} = 3);\n",
		"boolean":             "  log info node 'M' 'Flag: {1}' with ({1} = $amount > 2);\n",
	}
	for name, stmt := range refused {
		got := templateArgViolations(t, head+stmt+tail)
		if len(got) != 1 || !strings.Contains(got[0], "{1}") || !strings.Contains(got[0], "toString") {
			t.Errorf("%s: got %q, want one violation naming {1} and toString", name, got)
		}
	}
	accepted := map[string]string{
		"toString":       "  show message 'Count: {1}' type Information with ({1} = toString($amount));\n",
		"string var":     "  log info node 'M' 'Name: {1}' with ({1} = $s);\n",
		"string literal": "  validation feedback $Acc/FullName message 'X {1}' with ({1} = 'y');\n",
		"attribute path": "  log info node 'M' 'Name: {1}' with ({1} = $Acc/FullName);\n",
		"formatDecimal":  "  show message 'Price: {1}' type Information with ({1} = formatDecimal($price, '#.00'));\n",
		"concatenation":  "  log info node 'M' 'N: {1}' with ({1} = 'n=' + toString($amount));\n",
	}
	for name, stmt := range accepted {
		if got := templateArgViolations(t, head+stmt+tail); len(got) != 0 {
			t.Errorf("%s: unexpected violation %q", name, got)
		}
	}
}
