// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2951: a validation microflow that shows one feedback and returns
// straight away tells the user about one invalid field per submit. The
// collect-all form (set $IsValid false, carry on, return it at the end) is the
// one the validation-microflows skill teaches.

func decision(id, expr string) *microflows.ExclusiveSplit {
	d := &microflows.ExclusiveSplit{SplitCondition: &microflows.ExpressionSplitCondition{Expression: expr}}
	d.ID = model.ID(id)
	return d
}

func endEvent(id, ret string) *microflows.EndEvent {
	e := &microflows.EndEvent{ReturnValue: ret}
	e.ID = model.ID(id)
	return e
}

func mergeNode(id string) *microflows.ExclusiveMerge {
	m := &microflows.ExclusiveMerge{}
	m.ID = model.ID(id)
	return m
}

func setInvalid(id string) *microflows.ActionActivity {
	return activityWithID(id, &microflows.ChangeVariableAction{VariableName: "IsValid", Value: "false"})
}

// firstFailureReturns is two checks, each of which shows its feedback and ends.
func firstFailureReturns(firstCheck, secondCheck string) ([]microflows.MicroflowObject, []*microflows.SequenceFlow) {
	return []microflows.MicroflowObject{
			decision("d1", firstCheck), feedback("fb1", "S.Order.Name"), endEvent("e1", "false"),
			decision("d2", secondCheck), feedback("fb2", "S.Order.Total"), endEvent("e2", "false"),
			endEvent("ok", "true"),
		}, []*microflows.SequenceFlow{
			flow("d1", "fb1"), flow("fb1", "e1"), flow("d1", "d2"),
			flow("d2", "fb2"), flow("fb2", "e2"), flow("d2", "ok"),
		}
}

func scanFirstFailure(objs []microflows.MicroflowObject, flows []*microflows.SequenceFlow) []linter.Violation {
	return NewValidationStopsAtFirstFailureRule().scan(testMicroflow(),
		&microflows.MicroflowObjectCollection{Objects: objs, Flows: flows})
}

func TestValidationStopsAtFirstFailure(t *testing.T) {
	collectObjs := []microflows.MicroflowObject{
		decision("d1", "trim($Order/Name) = ''"), feedback("fb1", "S.Order.Name"), setInvalid("s1"), mergeNode("m1"),
		decision("d2", "$Order/Total <= 0"), feedback("fb2", "S.Order.Total"), setInvalid("s2"), mergeNode("m2"),
		endEvent("end", "$IsValid"),
	}
	collectFlows := []*microflows.SequenceFlow{
		flow("d1", "fb1"), flow("fb1", "s1"), flow("s1", "m1"), flow("d1", "m1"), flow("m1", "d2"),
		flow("d2", "fb2"), flow("fb2", "s2"), flow("s2", "m2"), flow("d2", "m2"), flow("m2", "end"),
	}

	for _, tc := range []struct {
		name  string
		objs  []microflows.MicroflowObject
		flows []*microflows.SequenceFlow
		want  string
	}{
		{"each check returns after its feedback", nil, nil, "returns after the first failed check"},
		{"collect all, return at the end (control)", collectObjs, collectFlows, ""},
		{"one check only", []microflows.MicroflowObject{
			decision("d1", "trim($Order/Name) = ''"), feedback("fb1", "S.Order.Name"), endEvent("e1", "false"), endEvent("ok", "true"),
		}, []*microflows.SequenceFlow{flow("d1", "fb1"), flow("fb1", "e1"), flow("d1", "ok")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs, flows := tc.objs, tc.flows
			if objs == nil {
				objs, flows = firstFailureReturns("trim($Order/Name) = ''", "$Order/Total <= 0")
			}
			got := scanFirstFailure(objs, flows)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no finding, got %q", got[0].Message)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want 1 finding, got %d", len(got))
			}
			if got[0].RuleID != "CONV026" || got[0].Severity != linter.SeverityWarning {
				t.Errorf("got %s/%v, want CONV026/warning", got[0].RuleID, got[0].Severity)
			}
			if !strings.Contains(got[0].Message, tc.want) {
				t.Errorf("message %q lacks %q", got[0].Message, tc.want)
			}
		})
	}
}

// A guard the later checks depend on must stop early: once $Order/Customer is
// empty, reading $Order/Customer/Name would fail. Comparing an attribute to
// empty is an ordinary check and still counts.
func TestValidationStopsAtFirstFailure_DependentGuard(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second string
		want          int
	}{
		{"object empty, later checks read it", "$Order = empty", "$Order/Total <= 0", 0},
		{"association empty, later checks read through it", "$Order/Customer = empty", "$Order/Customer/Name = ''", 0},
		{"attribute empty, later checks read another attribute", "$Order/Name = empty", "$Order/Total <= 0", 1},
		{"association empty, later checks do not read through it", "$Order/Customer = empty", "$Order/Total <= 0", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs, flows := firstFailureReturns(tc.first, tc.second)
			if got := scanFirstFailure(objs, flows); len(got) != tc.want {
				t.Fatalf("got %d findings, want %d", len(got), tc.want)
			}
		})
	}
}

// Mutually exclusive cases of one decision (an enumeration) each ending with
// their own feedback are not "later checks": no other decision guards them.
func TestValidationStopsAtFirstFailure_ExclusiveCases(t *testing.T) {
	objs := []microflows.MicroflowObject{
		decision("d1", "$Order/Kind"),
		feedback("fbA", "S.Order.Name"), endEvent("eA", "false"),
		feedback("fbB", "S.Order.Total"), endEvent("eB", "false"),
		endEvent("ok", "true"),
	}
	flows := []*microflows.SequenceFlow{
		flow("d1", "fbA"), flow("fbA", "eA"), flow("d1", "fbB"), flow("fbB", "eB"), flow("d1", "ok"),
	}
	if got := scanFirstFailure(objs, flows); len(got) != 0 {
		t.Fatalf("want no finding, got %q", got[0].Message)
	}
}
