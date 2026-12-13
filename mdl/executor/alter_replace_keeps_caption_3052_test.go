// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3052 (mendixlabs/mxcli#2123): `alter microflow … replace $Open
// with begin $Open = filter … end;` edits the stored filter in place — it
// keeps its $ID and position — but cleared its caption and set it back to
// generated, because the rebuilt activity states no caption. A replacement
// that does not mention @caption keeps the stored one; one that states a
// caption writes it.
package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const flow3052 = `mdl 1;
create persistent entity MyFirstModule.Order3052 (Number: String(50), Amount: Decimal, Paid: Boolean);
create or modify microflow MyFirstModule.ACT_E3 ($Orders: list of MyFirstModule.Order3052)
returns integer
begin
  @caption 'Open orders'
  $Open = filter $Orders where $currentObject/Paid = false
    and $currentObject/Amount > 0;
  $Count = count $Open;
  return $Count;
end;`

// storedFilterCaption returns the Caption and AutoGenerateCaption of the
// activity holding the microflow's filter.
func storedFilterCaption(t *testing.T, exec *Executor) (string, bool) {
	t.Helper()
	_, raw := mfUnitByName(t, exec, "MyFirstModule", "ACT_E3")
	var d bson.D
	if err := bson.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	var caption string
	var auto, found bool
	walkStoredDocs(d, func(x bson.D) {
		if afGet(x, "$Type") != "Microflows$ActionActivity" {
			return
		}
		if a, ok := afGet(x, "Action").(bson.D); ok && afGet(a, "$Type") == "Microflows$ListOperationsAction" {
			caption, _ = afGet(x, "Caption").(string)
			auto, _ = afGet(x, "AutoGenerateCaption").(bool)
			found = true
		}
	})
	if !found {
		t.Fatal("no filter activity stored")
	}
	return caption, auto
}

func TestAlterReplaceKeepsTheStoredCaption(t *testing.T) {
	for _, tc := range []struct {
		name, caption, want string
		auto                bool
	}{
		{"no @caption keeps the stored one", "", "Open orders", false},
		{"a stated @caption is written", "    @caption 'Big open orders'\n", "Big open orders", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, out := openPedAppFixture(t)
			if err := agreeExec(t, exec, flow3052); err != nil {
				t.Fatal(err)
			}
			out.Reset()
			if err := agreeExec(t, exec, `mdl 1;
alter microflow MyFirstModule.ACT_E3 {
  replace $Open with begin
`+tc.caption+`    $Open = filter $Orders where $currentObject/Paid = false
      and $currentObject/Amount > 10;
  end;
};`); err != nil {
				t.Fatal(err)
			}
			caption, auto := storedFilterCaption(t, exec)
			if caption != tc.want || auto != tc.auto {
				t.Errorf("Caption = %q, AutoGenerateCaption = %v; want %q, %v", caption, auto, tc.want, tc.auto)
			}
		})
	}
}

// A create or modify restates the whole flow, and describe prints @caption:
// leaving it out there takes the caption away. The carry is alter's alone.
func TestCreateOrModifyWithoutCaptionClearsIt(t *testing.T) {
	exec, out := openPedAppFixture(t)
	if err := agreeExec(t, exec, flow3052); err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(flow3052, "create persistent entity", "create or modify persistent entity", 1)
	src = strings.Replace(src, "  @caption 'Open orders'\n", "", 1)
	src = strings.Replace(src, "Amount > 0", "Amount > 5", 1)
	out.Reset()
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatal(err)
	}
	if caption, auto := storedFilterCaption(t, exec); caption != "" || !auto {
		t.Errorf("Caption = %q, AutoGenerateCaption = %v; want the caption cleared", caption, auto)
	}
}
