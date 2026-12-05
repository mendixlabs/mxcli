// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2781, measured on Mendix 11.12.6: a microflow commits an object and
// then calls a sub-microflow that commits its own and throws. With the call's
// error handling custom without rollback, or continue, the caller's commit
// stays and the sub-microflow's is undone — the set is stored partly. With
// rollback both are undone.

func callSub(id, microflow string, eh microflows.ErrorHandlingType) *microflows.ActionActivity {
	a := activityWithID(id, &microflows.MicroflowCallAction{
		MicroflowCall:     &microflows.MicroflowCall{Microflow: microflow},
		ErrorHandlingType: eh,
	})
	return a
}

func scanPartial(entities map[string]string, oc *microflows.MicroflowObjectCollection) []linter.Violation {
	s := partialCommitScan{mf: testMicroflow(), rule: NewPartialCommitOnErrorRule(), entities: entities,
		calleeCommits: func(mf string) []string {
			switch mf {
			case "S.SUB_SaveLines":
				return []string{"S.Line"}
			}
			return nil
		}}
	s.walk(oc, "")
	return s.out
}

func TestPartialCommitOnError(t *testing.T) {
	for _, tc := range []struct {
		name string
		eh   microflows.ErrorHandlingType
		sub  string
		want string // "" = no finding
	}{
		{"without rollback", microflows.ErrorHandlingTypeCustomWithoutRollback, "S.SUB_SaveLines",
			"commits S.Order, then calls S.SUB_SaveLines, which commits S.Line, with error handling 'custom without rollback'"},
		{"continue", microflows.ErrorHandlingTypeContinue, "S.SUB_SaveLines",
			"with error handling 'continue'"},
		{"with rollback", microflows.ErrorHandlingTypeCustom, "S.SUB_SaveLines", ""},
		{"default", "", "S.SUB_SaveLines", ""},
		{"callee stores nothing", microflows.ErrorHandlingTypeCustomWithoutRollback, "S.SUB_Log", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oc := &microflows.MicroflowObjectCollection{
				Objects: []microflows.MicroflowObject{commitVar("commit", "Order", true), callSub("call", tc.sub, tc.eh)},
				Flows:   []*microflows.SequenceFlow{flow("commit", "call")},
			}
			got := scanPartial(map[string]string{"commit": "S.Order"}, oc)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no finding, got %v", got[0].Message)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want 1 finding, got %d", len(got))
			}
			if got[0].RuleID != "CONV023" || got[0].Severity != linter.SeverityWarning {
				t.Errorf("got %s/%v", got[0].RuleID, got[0].Severity)
			}
			if !strings.Contains(got[0].Message, tc.want) {
				t.Errorf("message %q lacks %q", got[0].Message, tc.want)
			}
		})
	}
}

// Order matters: the same step BEFORE the commit stores nothing partly.
func TestPartialCommitOnError_StepBeforeCommit(t *testing.T) {
	oc := &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{
			callSub("call", "S.SUB_SaveLines", microflows.ErrorHandlingTypeCustomWithoutRollback),
			commitVar("commit", "Order", true),
		},
		Flows: []*microflows.SequenceFlow{flow("call", "commit")},
	}
	if got := scanPartial(map[string]string{"commit": "S.Order"}, oc); len(got) != 0 {
		t.Fatalf("want no finding, got %v", got[0].Message)
	}
}

// A commit before a loop reaches a step inside it; a commit inside a loop
// reaches a step after it.
func TestPartialCommitOnError_Loops(t *testing.T) {
	body := &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{callSub("inner", "S.SUB_SaveLines", microflows.ErrorHandlingTypeContinue)},
	}
	loop := &microflows.LoopedActivity{ObjectCollection: body}
	loop.ID = "loop"
	oc := &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{commitVar("commit", "Order", true), loop},
		Flows:   []*microflows.SequenceFlow{flow("commit", "loop")},
	}
	if got := scanPartial(map[string]string{"commit": "S.Order"}, oc); len(got) != 1 {
		t.Fatalf("commit before loop: want 1 finding, got %d", len(got))
	}

	body2 := &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{commitVar("c2", "Order", true)},
	}
	loop2 := &microflows.LoopedActivity{ObjectCollection: body2}
	loop2.ID = "loop2"
	oc2 := &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{loop2,
			callSub("after", "S.SUB_SaveLines", microflows.ErrorHandlingTypeCustomWithoutRollback)},
		Flows: []*microflows.SequenceFlow{flow("loop2", "after")},
	}
	got := scanPartial(map[string]string{"c2": "S.Order"}, oc2)
	if len(got) != 1 || !strings.Contains(got[0].Message, "commits S.Order, then calls") {
		t.Fatalf("commit inside loop: got %v", got)
	}
}

func TestPartialCommitOnError_RequiresFullCatalog(t *testing.T) {
	if NewPartialCommitOnErrorRule().RequiredCatalogMode() != linter.CatalogFull {
		t.Error("RequiredCatalogMode should be CatalogFull")
	}
}
