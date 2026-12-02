// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/executor"
)

// jsonReport is the machine-readable form of a Report (mxcli diff --format
// json): what a tool needs to decide, without reading the text of the diff.
type jsonReport struct {
	// Refused is why exec's pre-flight would refuse the script; "" when it runs.
	Refused string `json:"refused"`
	// Preflight is what exec's pre-flight printed (warnings and errors).
	Preflight string `json:"preflight,omitempty"`
	// ExecError is the error exec would stop on; "" when it would not.
	ExecError string `json:"execError"`
	// Failures are the statement failures a --continue-on-error run reports.
	Failures string `json:"failures,omitempty"`
	// Units are the units exec would add, rewrite, move or remove.
	Units []jsonUnit `json:"units"`
	// Documents render Units as MDL, an entry per document (per entity and
	// association for a domain model).
	Documents []jsonDocument `json:"documents"`
	// Files are the files next to the model exec would write or delete.
	Files   []jsonFile  `json:"files"`
	Summary jsonSummary `json:"summary"`
}

type jsonUnit struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Moved       string `json:"moved,omitempty"`
	Rewritten   bool   `json:"rewritten"`
	IDChurnOnly bool   `json:"idChurnOnly,omitempty"`
}

type jsonDocument struct {
	ObjectType string `json:"objectType"`
	ObjectName string `json:"objectName"`
	Kind       string `json:"kind"` // added, modified or removed
	// Writes is what is written that the MDL does not show (a move, a property
	// describe does not print); "" otherwise.
	Writes   string `json:"writes,omitempty"`
	Current  string `json:"current,omitempty"`
	Proposed string `json:"proposed,omitempty"`
}

type jsonFile struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

type jsonSummary struct {
	Added         int  `json:"added"`
	Modified      int  `json:"modified"`
	Removed       int  `json:"removed"`
	Units         int  `json:"units"`
	Files         int  `json:"files"`
	WritesNothing bool `json:"writesNothing"`
}

// WriteJSON prints the report as one JSON document.
func (r *Report) WriteJSON(w io.Writer) error {
	out := jsonReport{Refused: r.Refused, Preflight: r.PreflightOutput, Failures: r.Failures, Units: []jsonUnit{}, Documents: []jsonDocument{}, Files: []jsonFile{}}
	if r.ExecErr != nil {
		out.ExecError = strings.TrimSpace(r.ExecErr.Error())
	}
	for _, u := range r.Units {
		out.Units = append(out.Units, jsonUnit{ID: u.ID, Kind: string(u.Kind), Type: u.Type, Name: u.Name, Moved: u.Moved, Rewritten: u.Rewritten, IDChurnOnly: u.IDChurnOnly})
	}
	for _, res := range r.Results {
		kind := "modified"
		switch {
		case res.IsNew:
			kind = "added"
		case res.IsDeleted:
			kind = "removed"
		}
		out.Documents = append(out.Documents, jsonDocument{ObjectType: res.ObjectType, ObjectName: res.ObjectName.String(), Kind: kind, Writes: res.Writes, Current: res.Current, Proposed: res.Proposed})
	}
	for _, f := range r.Files {
		out.Files = append(out.Files, jsonFile{Path: f.Path, Kind: string(f.Kind)})
	}
	added, modified, removed := r.Counts()
	out.Summary = jsonSummary{Added: added, Modified: modified, Removed: removed, Units: len(r.Units), Files: len(r.Files), WritesNothing: r.Refused != "" || (len(r.Units) == 0 && len(r.Files) == 0)}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// Counts are the documents a report changes: entities and associations count
// one each, as does every other document.
func (r *Report) Counts() (added, modified, removed int) {
	for _, res := range r.Results {
		switch {
		case res.IsNew:
			added++
		case res.IsDeleted:
			removed++
		default:
			modified++
		}
	}
	return added, modified, removed
}

// Write prints the report: the changes as MDL, the files, how exec ends and a
// summary.
func (r *Report) Write(w io.Writer, opts executor.DiffOptions, showExecOutput bool) {
	if r.PreflightOutput != "" {
		fmt.Fprint(w, r.PreflightOutput)
	}
	if r.Refused != "" {
		fmt.Fprintf(w, "Refused: exec would refuse to run this script, and write nothing.\n%s", r.Refused)
		fmt.Fprintln(w, "\nSummary: 0 new, 0 modified, 0 removed — exec would write nothing")
		return
	}
	if showExecOutput && r.Output != "" {
		fmt.Fprintf(w, "-- exec output --\n%s-- end of exec output --\n\n", r.Output)
	}
	executor.WriteDiffResults(w, r.Results, opts)
	for _, f := range r.Files {
		verdict := map[ChangeKind]string{Added: "New file", Modified: "Modified file", Removed: "Removed file"}[f.Kind]
		fmt.Fprintf(w, "%s: %s\n", verdict, f.Path)
	}
	if r.Failures != "" {
		fmt.Fprintf(w, "\nexec would report these failures and carry on:\n%s", r.Failures)
	}
	if r.ExecErr != nil {
		what := "writing only what is listed above"
		if len(r.Units) == 0 && len(r.Files) == 0 {
			what = "having written nothing"
		}
		fmt.Fprintf(w, "\nRefused: exec would stop at this error, %s: %v\n", what, strings.TrimSpace(r.ExecErr.Error()))
	}
	added, modified, removed := r.Counts()
	summary := fmt.Sprintf("\nSummary: %d new, %d modified, %d removed", added, modified, removed)
	switch {
	case len(r.Units) == 0 && len(r.Files) == 0:
		summary += " — exec would write nothing"
	default:
		summary += fmt.Sprintf(" — exec would write %d unit(s)", len(r.Units))
		if len(r.Files) > 0 {
			summary += fmt.Sprintf(" and %d file(s)", len(r.Files))
		}
	}
	fmt.Fprintln(w, summary)
}
