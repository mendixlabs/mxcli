// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Dropping a microflow, nanoflow, page or enumeration that something still uses
// (ako/mxcli#2915). Measured on MxBuild 11.12.6, one project per case; every one
// passed `check --references` and was applied by exec:
//
//	drop microflow called by three flows             CE1613 at each call activity
//	drop page shown by microflows                    CE1613 at each show-page activity
//	drop nanoflow behind a page's action button      CE1613 at the button
//	drop enumeration typing an entity attribute      CE1613 at the attribute
//	drop enumeration a microflow declares and tests  CE1613 at the activities
//	drop microflow that is an entity event handler   CE1613 at the event handler
//	drop page that only the navigation shows         CE1613 at the menu item and profile
//	drop microflow nothing uses (control)            clean
func TestCheckDroppedDocumentReferences(t *testing.T) {
	edges := [][4]string{
		{"MICROFLOW", "Shop.ACT_NewEasy", "Shop.ACT_Deal", "call"},
		{"MICROFLOW", "Shop.ACT_NewHard", "Shop.ACT_Deal", "call"},
		{"ENTITY", "Shop.Order", "Shop.BCO_Order", "event"},
		{"PAGE", "Shop.Board", "Shop.NF_Toggle", "action"},
		{"NANOFLOW", "Shop.NF_Outer", "Shop.NF_Toggle", "call"},
		{"MICROFLOW", "Shop.ACT_Play", "Shop.Game_Play", "show_page"},
		{"NAVIGATION", "Navigation.Responsive", "Shop.Home", "home_page"},
		{"ENTITY", "Shop.Game", "Shop.Variant", "type"},
		{"MICROFLOW", "Shop.ACT_Pick", "Shop.Variant.Classic", "member"},
		{"MICROFLOW", "Shop.Untouched", "Shop.VariantOld", "call"},
		{"IMPORT_MAPPING", "Shop.IM", "Shop.ACT_Deal", "call"},
	}
	cases := []struct {
		name, script string
		want         []string // sources the violation names; nil = none
	}{
		{"microflow called by two flows", `drop microflow Shop.ACT_Deal;`,
			[]string{"microflow Shop.ACT_NewEasy", "microflow Shop.ACT_NewHard", "drop microflow Shop.ACT_Deal"}},
		{"microflow that is an event handler", `drop microflow Shop.BCO_Order;`, []string{"entity Shop.Order"}},
		{"nanoflow behind a button and called by a nanoflow", `drop nanoflow Shop.NF_Toggle;`,
			[]string{"page Shop.Board", "nanoflow Shop.NF_Outer"}},
		{"page shown by a microflow", `drop page Shop.Game_Play;`, []string{"microflow Shop.ACT_Play"}},
		{"page only the navigation shows", `drop page Shop.Home;`, []string{"navigation Navigation.Responsive"}},
		{"enumeration typing an attribute and its value used in a flow", `drop enumeration Shop.Variant;`,
			[]string{"entity Shop.Game", "microflow Shop.ACT_Pick"}},
		{"microflow nothing uses (control)", `drop microflow Shop.ACT_Unused;`, nil},
		{"every caller dropped too (control)",
			"drop microflow Shop.ACT_NewEasy;\ndrop microflow Shop.ACT_NewHard;\ndrop microflow Shop.ACT_Deal;", nil},
		{"one caller dropped, the other still reported",
			"drop microflow Shop.ACT_NewEasy;\ndrop microflow Shop.ACT_Deal;", []string{"Shop.ACT_NewHard"}},
		{"microflow dropped and created again (control)",
			"drop microflow Shop.ACT_Deal;\ncreate microflow Shop.ACT_Deal () begin end;", nil},
		{"enumeration dropped and created again (control)",
			"drop enumeration Shop.Variant;\ncreate enumeration Shop.Variant (Classic 'Classic');", nil},
		{"the entity that holds the handler dropped too (control)",
			"drop entity Shop.Order;\ndrop microflow Shop.BCO_Order;", nil},
		{"a page dropped and a microflow of the same name recreated",
			"drop page Shop.Game_Play;\ncreate microflow Shop.Game_Play () begin end;", []string{"microflow Shop.ACT_Play"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := droppedRefsCtx(t, edges...)
			got := CheckDroppedMemberReferences(ctx, mustBuild(t, "mdl 1;\n"+c.script))
			if len(c.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("want none, got %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want one violation, got %+v", got)
			}
			v := got[0]
			if v.RuleID != droppedMemberRefRule || !strings.Contains(v.Message, "CE1613") {
				t.Errorf("rule %s, message %s", v.RuleID, v.Message)
			}
			for _, src := range c.want {
				if !strings.Contains(v.Message, src) {
					t.Errorf("message does not name %q: %s", src, v.Message)
				}
			}
			for _, not := range []string{"Shop.Untouched", "Shop.IM", "CE0161"} {
				if strings.Contains(v.Message, not) {
					t.Errorf("message names %s: %s", not, v.Message)
				}
			}
		})
	}
}
