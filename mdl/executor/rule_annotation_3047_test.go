// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3047 (mendixlabs/mxcli#2120): a rule's free canvas note was
// written by `create rule` but not printed by `describe rule` — the rule
// describer never called prependFreeAnnotationLines, which the microflow
// describer does — so a rule rebuilt from its description lost every note.
package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const rule3047 = `mdl 1;
create or modify rule MyFirstModule.RUL_text_is_json (
  $Text: String
)
returns Boolean
begin
  @annotation(text: '@PURPOSE: true when the text starts with {.', position: (300, 20), size: (360, 60))
  @start(100, 200)
  @position(240, 200)
  @caption 'Starts with {?'
  if startsWith($Text, '{') then
    return true;
  else
    return false;
  end if;
end;`

// storedRuleNotes returns the captions of a rule's stored annotations.
func storedRuleNotes(t *testing.T, exec *Executor, name string) []string {
	t.Helper()
	rules, err := exec.backend.ListRules()
	if err != nil {
		t.Fatal(err)
	}
	var notes []string
	for _, r := range rules {
		if r.Name != name {
			continue
		}
		raw, err := exec.backend.GetRawUnitBytes(r.ID)
		if err != nil {
			t.Fatal(err)
		}
		var d bson.D
		if err := bson.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		walkStoredDocs(d, func(x bson.D) {
			if afGet(x, "$Type") == "Microflows$Annotation" {
				notes = append(notes, afGet(x, "Caption").(string))
			}
		})
	}
	return notes
}

func TestRuleFreeAnnotationRoundTrips(t *testing.T) {
	exec, out := openPedAppFixture(t)
	if err := agreeExec(t, exec, rule3047); err != nil {
		t.Fatal(err)
	}
	if got := storedRuleNotes(t, exec, "RUL_text_is_json"); len(got) != 1 {
		t.Fatalf("stored notes = %q, want the one the script declares", got)
	}

	out.Reset()
	if err := afRun(t, exec, "describe rule MyFirstModule.RUL_text_is_json;"); err != nil {
		t.Fatal(err)
	}
	described := out.String()
	if !strings.Contains(described, "@annotation(text: '@PURPOSE: true when the text starts with {.', position: (300, 20), size: (360, 60)") {
		t.Fatalf("describe rule does not print the note:\n%s", described)
	}

	// The reported loss: a rule rebuilt from its description keeps the note.
	out.Reset()
	if err := agreeExec(t, exec, described); err != nil {
		t.Fatalf("re-exec of the description: %v", err)
	}
	if got := storedRuleNotes(t, exec, "RUL_text_is_json"); len(got) != 1 {
		t.Errorf("after re-executing the description, stored notes = %q, want one", got)
	}
}
