// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#2670: `link:` names the start event or another note's id. The
// grammar accepts any parameter name, so a missing visitor arm would record
// `link:` as invalid and drop the whole note (MDL079).
func TestAnnotationLink_ReachesTheAST(t *testing.T) {
	stmt := firstStatement(t, "@annotation(id: n2, text: 'a', link: start, link: n1)\n@position(260, 200)\nlog info node 'App' 'hi';")
	log, ok := stmt.(*ast.LogStmt)
	if !ok || log.Annotations == nil {
		t.Fatalf("no annotations on %T", stmt)
	}
	if bad := log.Annotations.InvalidNotes; len(bad) > 0 {
		t.Fatalf("link: recorded as invalid: %v", bad)
	}
	notes := append(append([]ast.MicroflowAnnotation{}, log.Annotations.FreeNotes...), log.Annotations.Notes...)
	if len(notes) != 1 {
		t.Fatalf("got %d notes, want 1", len(notes))
	}
	if got := notes[0].Links; !reflect.DeepEqual(got, []string{"start", "n1"}) {
		t.Errorf("Links = %v, want [start n1]", got)
	}
}
