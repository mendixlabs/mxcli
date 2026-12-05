// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2783: a microflow that commits and only afterwards, on the same
// path, calls a VAL_ microflow or shows validation feedback has stored the
// object before validating it.

func feedback(id, attr string) *microflows.ActionActivity {
	return activityWithID(id, &microflows.ValidationFeedbackAction{ObjectVariable: "Order", AttributeName: attr})
}

func scanValidation(r *CommitBeforeValidationRule, objs []microflows.MicroflowObject, flows ...*microflows.SequenceFlow) []linter.Violation {
	oc := &microflows.MicroflowObjectCollection{Objects: objs, Flows: flows}
	return r.scan(testMicroflow(), oc, map[string]string{"commit": "S.Order"},
		func(mf string) []string {
			if mf == "S.SUB_Save" {
				return []string{"S.Order"}
			}
			return nil
		})
}

func TestCommitBeforeValidation(t *testing.T) {
	r := NewCommitBeforeValidationRule()
	for _, tc := range []struct {
		name  string
		objs  []microflows.MicroflowObject
		flows []*microflows.SequenceFlow
		want  string
	}{
		{"commit then VAL_ call",
			[]microflows.MicroflowObject{commitVar("commit", "Order", true), callSub("val", "S.VAL_Order", "")},
			[]*microflows.SequenceFlow{flow("commit", "val")},
			"commits S.Order and only then calls S.VAL_Order"},
		{"commit then feedback",
			[]microflows.MicroflowObject{commitVar("commit", "Order", true), feedback("fb", "S.Order.Name")},
			[]*microflows.SequenceFlow{flow("commit", "fb")},
			"commits S.Order and only then shows validation feedback on S.Order.Name"},
		{"committing call then VAL_",
			[]microflows.MicroflowObject{callSub("save", "S.SUB_Save", ""), callSub("val", "S.VAL_Order", "")},
			[]*microflows.SequenceFlow{flow("save", "val")},
			"calls S.SUB_Save, which commits S.Order and only then calls S.VAL_Order"},
		{"VAL_ then commit (the right order)",
			[]microflows.MicroflowObject{callSub("val", "S.VAL_Order", ""), commitVar("commit", "Order", true)},
			[]*microflows.SequenceFlow{flow("val", "commit")}, ""},
		{"commit then other call",
			[]microflows.MicroflowObject{commitVar("commit", "Order", true), callSub("sub", "S.SUB_Notify", "")},
			[]*microflows.SequenceFlow{flow("commit", "sub")}, ""},
		{"delete then VAL_",
			[]microflows.MicroflowObject{activityWithID("del", &microflows.DeleteObjectAction{DeleteVariable: "Order"}),
				callSub("val", "S.VAL_Order", "")},
			[]*microflows.SequenceFlow{flow("del", "val")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := scanValidation(r, tc.objs, tc.flows...)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no finding, got %q", got[0].Message)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want 1 finding, got %d", len(got))
			}
			if got[0].RuleID != "CONV024" || got[0].Severity != linter.SeverityInfo {
				t.Errorf("got %s/%v, want CONV024/info", got[0].RuleID, got[0].Severity)
			}
			if !strings.Contains(got[0].Message, tc.want) {
				t.Errorf("message %q lacks %q", got[0].Message, tc.want)
			}
		})
	}
}

func TestCommitBeforeValidation_PrefixOption(t *testing.T) {
	r := NewCommitBeforeValidationRule()
	r.Configure(map[string]any{"validation_prefixes": "Check_, VAL_"})
	got := scanValidation(r, []microflows.MicroflowObject{commitVar("commit", "Order", true), callSub("val", "S.Check_Order", "")},
		flow("commit", "val"))
	if len(got) != 1 {
		t.Fatalf("Check_ prefix: want 1 finding, got %d", len(got))
	}
}

func TestCommitBeforeValidation_RequiresFullCatalog(t *testing.T) {
	if NewCommitBeforeValidationRule().RequiredCatalogMode() != linter.CatalogFull {
		t.Error("RequiredCatalogMode should be CatalogFull")
	}
}
