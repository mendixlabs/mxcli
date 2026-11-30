// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

func TestFindEmptySplitCaptions_EmptyCaption(t *testing.T) {
	objects := []microflows.MicroflowObject{
		&microflows.ExclusiveSplit{Caption: ""},
	}

	var violations []linter.Violation
	r := NewExclusiveSplitCaptionRule()
	findEmptySplitCaptions(objects, testMicroflow(), r, &violations)

	if len(violations) != 1 {
		t.Fatalf("expected 1 violation, got %d", len(violations))
	}
	if violations[0].RuleID != "CONV012" {
		t.Errorf("expected CONV012, got %s", violations[0].RuleID)
	}
}

func TestFindEmptySplitCaptions_WithCaption(t *testing.T) {
	objects := []microflows.MicroflowObject{
		&microflows.ExclusiveSplit{Caption: "Is order valid?"},
	}

	var violations []linter.Violation
	r := NewExclusiveSplitCaptionRule()
	findEmptySplitCaptions(objects, testMicroflow(), r, &violations)

	if len(violations) != 0 {
		t.Errorf("expected 0 violations, got %d", len(violations))
	}
}

func TestFindEmptySplitCaptions_WhitespaceOnly(t *testing.T) {
	objects := []microflows.MicroflowObject{
		&microflows.ExclusiveSplit{Caption: "   "},
	}

	var violations []linter.Violation
	r := NewExclusiveSplitCaptionRule()
	findEmptySplitCaptions(objects, testMicroflow(), r, &violations)

	if len(violations) != 1 {
		t.Errorf("expected 1 violation for whitespace caption, got %d", len(violations))
	}
}

func TestFindEmptySplitCaptions_InsideLoop(t *testing.T) {
	loopBody := &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{
			&microflows.ExclusiveSplit{Caption: ""},
		},
	}
	objects := []microflows.MicroflowObject{
		&microflows.LoopedActivity{
			ObjectCollection: loopBody,
		},
	}

	var violations []linter.Violation
	r := NewExclusiveSplitCaptionRule()
	findEmptySplitCaptions(objects, testMicroflow(), r, &violations)

	if len(violations) != 1 {
		t.Errorf("expected 1 violation inside loop, got %d", len(violations))
	}
}

func TestExclusiveSplitCaptionRule_Metadata(t *testing.T) {
	r := NewExclusiveSplitCaptionRule()
	if r.ID() != "CONV012" {
		t.Errorf("ID = %q, want CONV012", r.ID())
	}
	if r.Category() != "quality" {
		t.Errorf("Category = %q, want quality", r.Category())
	}
}

// ako/mxcli#2685: a decision captioned with its own compound condition is
// reported; one with a phrase, or with a short condition, is not.
func TestFindEmptySplitCaptions_CaptionIsVerboseCondition(t *testing.T) {
	split := func(caption, expr string) *microflows.ExclusiveSplit {
		return &microflows.ExclusiveSplit{
			Caption:        caption,
			SplitCondition: &microflows.ExpressionSplitCondition{Expression: expr},
		}
	}
	const cond = "$Stints != empty and length($Stints/json) >= 2"
	for _, tc := range []struct {
		name  string
		split *microflows.ExclusiveSplit
		want  int
	}{
		{"caption is the compound condition", split(cond, cond), 1},
		{"caption differs only in whitespace", split("$Stints != empty and\n  length($Stints/json) >= 2", cond), 1},
		{"caption is a phrase", split("Has stints?", cond), 0},
		{"caption is a short condition", split("$Count > 0", "$Count > 0"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var violations []linter.Violation
			findEmptySplitCaptions([]microflows.MicroflowObject{tc.split}, testMicroflow(), NewExclusiveSplitCaptionRule(), &violations)
			if len(violations) != tc.want {
				t.Fatalf("got %d violations, want %d: %+v", len(violations), tc.want, violations)
			}
		})
	}
}
