// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

// A Studio Pro-authored JSON request body (Rest$JsonBody) holds the JSON text
// itself, not a variable. Describe printed it after `json from` unquoted, so
// the output did not parse back: "unknown property 'ageMonths' on a REST
// client operation" (ako/mxcli#2974).
func TestDescribeRestClient_JSONBodyTextRoundTrips(t *testing.T) {
	body := "{\n  \"name\": \"Max\",\n  \"ageMonths\": 25,\n  \"note\": \"it's {id}\"\n}"
	for _, tc := range []struct {
		name, body string
	}{
		{"JSON text", body},
		// Control: a body that is a variable keeps the `json from $v` form.
		{"variable", "$Payload"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w bytes.Buffer
			outputRestOperation(&w, &model.RestClientOperation{
				Name: "createPet", HttpMethod: "POST", Path: "/pets", BodyType: "JSON", BodyVariable: tc.body,
			})
			src := "mdl 1;\ncreate rest client M.C (BaseUrl: 'https://x', Authentication: none)\n{\n" + w.String() + "};"
			prog, errs := visitor.Build(src)
			if len(errs) > 0 {
				t.Fatalf("describe output does not parse: %v\n%s", errs, src)
			}
			var stmt *ast.CreateRestClientStmt
			for _, s := range prog.Statements {
				if c, ok := s.(*ast.CreateRestClientStmt); ok {
					stmt = c
				}
			}
			if stmt == nil || len(stmt.Operations) != 1 {
				t.Fatalf("no operation parsed from:\n%s", src)
			}
			op := stmt.Operations[0]
			if op.BodyType != "json" || op.BodyVariable != tc.body {
				t.Errorf("body read back as %s %q, want json %q\n%s", op.BodyType, op.BodyVariable, tc.body, src)
			}
		})
	}
	var w bytes.Buffer
	outputRestOperation(&w, &model.RestClientOperation{Name: "a", HttpMethod: "POST", BodyType: "JSON", BodyVariable: "$Payload"})
	if !strings.Contains(w.String(), "Body: json from $Payload,") {
		t.Errorf("a variable body keeps its form:\n%s", w.String())
	}
}
