// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#2757: `diff --format json` printed nothing for a script refused
// because a statement acts outside the scratch copy: Run returned a plain error
// and the command fell back to a text error on stderr, so a tool reading the
// JSON could not tell a refused script from a crash. The refusal is typed now.
func TestOutsideRefusalIsAnOutsideError(t *testing.T) {
	mpr := pedAppCopy(t)
	other := pedAppCopy(t)
	for name, prog := range map[string]*ast.Program{
		"connect elsewhere": parse(t, "connect local '"+other+"';\n"),
		"sql query":         {Statements: []ast.Statement{&ast.SQLQueryStmt{Alias: "db", Query: "select 1"}}},
	} {
		_, err := Run(mpr, prog, Options{NewBackend: fileEngine})
		var outside *OutsideError
		if !errors.As(err, &outside) {
			t.Errorf("%s: err = %v (%T), want an *OutsideError", name, err, err)
		}
	}
	// Control: a script diff runs is no refusal.
	if _, err := Run(mpr, parse(t, "create persistent entity MyFirstModule.Typed2757 (Name: String(50));\n"),
		Options{NewBackend: fileEngine}); err != nil {
		t.Fatalf("a plain script: %v", err)
	}
}

// A refused report says so in JSON and writes nothing.
func TestRefusedReportJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := (&Report{Refused: "the script runs a SQL query"}).WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Refused string `json:"refused"`
		Summary struct {
			WritesNothing bool `json:"writesNothing"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, buf.String())
	}
	if got.Refused == "" || !got.Summary.WritesNothing {
		t.Errorf("refused report = %+v, want refused set and writesNothing true\n%s", got, buf.String())
	}
}
