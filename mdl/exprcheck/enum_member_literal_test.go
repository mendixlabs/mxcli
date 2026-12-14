// SPDX-License-Identifier: Apache-2.0

package exprcheck

import (
	"strings"
	"testing"
)

// A bare string literal as the whole value of a CREATE/CHANGE member whose
// attribute is an enumeration is not a mistake: exec rewrites it to the
// qualified value (memberExpressionToString), so `change $T (Status = 'Open')`
// is stored as `MyFirstModule.OrderStatus.Open`. Measured with mx check on a
// blank `mx create-project` app, Mendix 11.14.0, written by exec --no-check:
//
//	create … (Status = 'Open') / change $T (Status = 'Closed')   clean
//	create … (Status = 'Opne') / change $U (Status = 'Clsoed')   CE1613 "The selected
//	                                                             enumeration value
//	                                                             'M.OrderStatus.Opne'
//	                                                             no longer exists."
//
// So the slot-form E001 refused a form that builds (follow-up to ako/mxcli#3092,
// mendixlabs/mxcli#2154), and must still refuse a literal that is not one of the
// enumeration's values — exec writes that one as a dangling reference.

func memberLiteralCtx(slot string) Context {
	return Context{
		SlotPath: slot,
		Slots:    DefaultSlotResolver(),
		Catalog: lookupCatalog{
			kinds: map[string]TypeKind{"M.Ticket|Status": KindEnumeration},
			enums: map[string]string{"M.Ticket|Status": "M.OrderStatus"},
			cases: map[string][]string{"M.OrderStatus": {"Open", "Closed"}},
		},
	}
}

func TestBareEnumLiteralMemberIsAccepted(t *testing.T) {
	for _, slot := range []string{"ChangeItem.Value:M.Ticket.Status", "CreateItem.Value:M.Ticket.Status"} {
		for _, src := range []string{"'Open'", "'Closed'"} {
			_, hs := NewParser().Parse(src, memberLiteralCtx(slot))
			if len(hs) != 0 {
				t.Errorf("%s = %s: measured clean, got %+v", slot, src, hs)
			}
		}
	}
}

func TestBareNonMemberLiteralIsRefusedNamingTheValues(t *testing.T) {
	for _, slot := range []string{"ChangeItem.Value:M.Ticket.Status", "CreateItem.Value:M.Ticket.Status"} {
		for _, src := range []string{"'Opne'", "'open'", "''"} {
			_, hs := NewParser().Parse(src, memberLiteralCtx(slot))
			if countCode(hs, "E001") != 1 {
				t.Fatalf("%s = %s: want one E001 (CE1613 at build), got %+v", slot, src, hs)
			}
			h := hs[0]
			if !strings.Contains(h.Problem, "Open") || !strings.Contains(h.Problem, "Closed") {
				t.Errorf("%s = %s: problem does not name the valid values: %q", slot, src, h.Problem)
			}
			if h.Reference == nil || len(h.Reference.EnumValues) != 2 {
				t.Errorf("%s = %s: reference does not carry the values: %+v", slot, src, h.Reference)
			}
		}
	}
	// A case-only slip is offered the value it most likely meant.
	_, hs := NewParser().Parse("'open'", memberLiteralCtx("ChangeItem.Value:M.Ticket.Status"))
	if len(hs) == 1 && hs[0].Fix != "M.OrderStatus.Open" {
		t.Errorf("fix for 'open' = %q, want M.OrderStatus.Open", hs[0].Fix)
	}
}

// Only the bare literal is rewritten by exec; anything around it is written
// as is. Measured, same app: `change $U (Status = if $B then 'Open' else
// M.OrderStatus.Closed)` is CE0117, so the refusal stays.
func TestEnumLiteralNotBareStillRefused(t *testing.T) {
	ctx := memberLiteralCtx("ChangeItem.Value:M.Ticket.Status")
	for _, src := range []string{
		"if $B then 'Open' else M.OrderStatus.Closed",
		"if $B then 'Opne' else M.OrderStatus.Closed",
	} {
		_, hs := NewParser().Parse(src, ctx)
		if countCode(hs, "E001") != 1 {
			t.Errorf("%s: want E001, got %+v", src, hs)
		}
	}
}
