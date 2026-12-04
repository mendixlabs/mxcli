// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/executor"
)

func TestWriteJSON(t *testing.T) {
	r := &Report{
		Units: []UnitChange{{ID: "u1", Kind: Modified, Type: "Forms$Page", Name: "M.P", Rewritten: true}},
		Results: []executor.DiffResult{{
			ObjectType: "Page", ObjectName: ast.QualifiedName{Module: "M", Name: "P"},
			Current: "a", Proposed: "b",
		}},
		Files: []FileChange{{Path: "x.txt", Kind: Added}},
	}
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Refused   string `json:"refused"`
		Documents []struct {
			ObjectType string `json:"objectType"`
			ObjectName string `json:"objectName"`
			Kind       string `json:"kind"`
		} `json:"documents"`
		Files   []struct{ Path, Kind string } `json:"files"`
		Summary struct {
			Modified      int  `json:"modified"`
			Units         int  `json:"units"`
			WritesNothing bool `json:"writesNothing"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, buf.String())
	}
	if len(got.Documents) != 1 || got.Documents[0].ObjectName != "M.P" || got.Documents[0].Kind != "modified" {
		t.Errorf("documents: %+v", got.Documents)
	}
	if got.Summary.Modified != 1 || got.Summary.Units != 1 || got.Summary.WritesNothing {
		t.Errorf("summary: %+v", got.Summary)
	}
	if len(got.Files) != 1 || got.Files[0].Path != "x.txt" {
		t.Errorf("files: %+v", got.Files)
	}
}

func TestWriteJSONRefusedWritesNothing(t *testing.T) {
	r := &Report{Refused: "unresolved reference"}
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Refused string `json:"refused"`
		Summary struct {
			WritesNothing bool `json:"writesNothing"`
		} `json:"summary"`
		Units []any `json:"units"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Refused == "" || !got.Summary.WritesNothing || got.Units == nil {
		t.Errorf("refused report: %+v", got)
	}
}
