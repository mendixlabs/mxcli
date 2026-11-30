// SPDX-License-Identifier: Apache-2.0

package linter

import "testing"

// ako/mxcli#2685: the three conditions from the report wrap inside the diamond;
// short single tests read as a caption and are left alone.
func TestConditionTooVerboseForCaption(t *testing.T) {
	for _, tc := range []struct {
		expr string
		want bool
	}{
		{"$Tick = empty or $Row = empty", true},
		{"$Pos != empty and length($Pos/json) >= 2", true},
		{"$Stints != empty and length($Stints/json) >= 2", true},
		{"not($Order/IsPaid) AND $Order/Total > 1000", true},
		{"length($Customer/Shop.Customer_Address/Shop.Address/Street) > 0", true}, // long
		// controls: one short test each
		{"$Ok", false},
		{"$Count > 0", false},
		{"$Order/Status = Shop.Status.Open", false},
		{"length($Pos/json) >= 2", false},
		{"$Name = 'Fish and Chips'", false},    // "and" inside a literal
		{"$Brand = 'Ben ''or'' Jerry'", false}, // doubled quote inside a literal
		{"$Mandatory or_not", false},           // only whole words count
		{"", false},
	} {
		if got := ConditionTooVerboseForCaption(tc.expr); got != tc.want {
			t.Errorf("ConditionTooVerboseForCaption(%q) = %v, want %v", tc.expr, got, tc.want)
		}
	}
}

func TestSameCaptionText(t *testing.T) {
	if !SameCaptionText("$A = 1  and\n $B = 2", "$A = 1 and $B = 2") {
		t.Error("whitespace differences should not matter")
	}
	if SameCaptionText("A and B valid?", "$A = 1 and $B = 2") {
		t.Error("a phrase is not the expression")
	}
}
