// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
)

// A tab container's behaviour — its default tab
// (Forms$TabControl.DefaultPagePointer), the attribute that holds the active
// tab (ActivePageAttributeRef) and the action run when the active tab changes
// (ActivePageOnChangeAction) — was stored but never printed by DESCRIBE, so a
// describe → exec rewrite of a Studio Pro page reset all three.
//
// Spelling, on the tabcontainer header, only when set:
//
//	tabcontainer tc (DefaultTab: tpTwo, ActiveTabAttribute: ActiveTab, OnActiveTabChange: close page) { … }
//
// DefaultTab names a tab page of this container; ActiveTabAttribute is an
// attribute of the enclosing data context's entity, spelled like a text box's
// Attribute; OnActiveTabChange is any client action, spelled like OnChange.

const tabBehaviorPage = `create or modify page MyFirstModule.Panel_TabBehavior (
  Title: 'Tabs',
  Layout: Atlas_Core.Atlas_Default,
  Params: ( $Panel: MyFirstModule.Panel )
) {
  dataview dvPanel (DataSource: $Panel) {
    textbox tbActive (Label: 'Active', Attribute: ActiveTab)
    actionbutton btnClose (Caption: 'Close', Action: close_page)
    tabcontainer tcMain {
      tabpage tpOne (Caption: 'One') { dynamictext txtOne (Content: 'one') }
      tabpage tpTwo (Caption: 'Two') { dynamictext txtTwo (Content: 'two') }
    }
  }
};`

func tabBehaviorExecutor(t *testing.T) (*Executor, *bytes.Buffer, string) {
	t.Helper()
	exec, out := pageFixtureExecutor(t)
	run(t, exec, `create non-persistent entity MyFirstModule.Panel (ActiveTab: String);`)
	run(t, exec, tabBehaviorPage)
	return exec, out, unitIDByName(t, exec, "page", "Panel_TabBehavior")
}

// seedTabBehavior sets the three keys the way Studio Pro stores them, copying
// the attribute ref from the text box and the action from the button.
func seedTabBehavior(t *testing.T, exec *Executor, id string) {
	t.Helper()
	doc := storedUnitDoc(t, exec, id)
	tc := namedDoc(t, doc, "tcMain")
	tpTwoID := bsonnav.DGet(namedDoc(t, doc, "tpTwo"), "$ID")
	attrRef := cloneBsonD(bsonDocField(namedDoc(t, doc, "tbActive"), "AttributeRef"))
	action := cloneBsonD(bsonDocField(namedDoc(t, doc, "btnClose"), "Action"))
	freshIDs(attrRef)
	freshIDs(action)
	for key, value := range map[string]any{
		"DefaultPagePointer":       tpTwoID,
		"ActivePageAttributeRef":   attrRef,
		"ActivePageOnChangeAction": action,
	} {
		if !bsonnav.DSet(tc, key, value) {
			t.Fatalf("the stored tab container has no %s key to set", key)
		}
	}
	writeUnitDoc(t, exec, id, doc)
}

func tabContainerHeader(t *testing.T, described string) string {
	t.Helper()
	for _, line := range strings.Split(described, "\n") {
		if strings.Contains(line, "tabcontainer tcMain") {
			return strings.TrimSpace(line)
		}
	}
	t.Fatalf("describe prints no tabcontainer tcMain:\n%s", described)
	return ""
}

func TestTabContainerBehavior_UnsetPrintsNothing(t *testing.T) {
	exec, out, _ := tabBehaviorExecutor(t)
	out.Reset()
	run(t, exec, "describe page MyFirstModule.Panel_TabBehavior")
	header := tabContainerHeader(t, out.String())
	for _, key := range []string{"DefaultTab", "ActiveTabAttribute", "OnActiveTabChange"} {
		if strings.Contains(header, key) {
			t.Errorf("an unset tab container prints %s: %s", key, header)
		}
	}
}

func TestTabContainerBehavior_DescribePrintsStoredBehavior(t *testing.T) {
	exec, out, id := tabBehaviorExecutor(t)
	seedTabBehavior(t, exec, id)
	out.Reset()
	run(t, exec, "describe page MyFirstModule.Panel_TabBehavior")
	header := tabContainerHeader(t, out.String())
	for _, want := range []string{"DefaultTab: tpTwo", "ActiveTabAttribute: ActiveTab", "OnActiveTabChange: close page"} {
		if !strings.Contains(header, want) {
			t.Errorf("describe header lacks %q: %s", want, header)
		}
	}
}

func TestTabContainerBehavior_DescribeRoundTripKeepsIt(t *testing.T) {
	exec, out, id := tabBehaviorExecutor(t)
	seedTabBehavior(t, exec, id)
	out.Reset()
	run(t, exec, "describe page MyFirstModule.Panel_TabBehavior")
	described := strings.Replace(out.String(), "Title: 'Tabs'", "Title: 'Tabs (changed)'", 1) // force the write
	run(t, exec, described)
	if !storedHas(t, exec, id, "Tabs (changed)") {
		t.Fatal("the rewrite did not land, so it shows nothing about the tab container")
	}

	doc := storedUnitDoc(t, exec, id)
	tc := namedDoc(t, doc, "tcMain")
	tpTwoID := bsonnav.DGet(namedDoc(t, doc, "tpTwo"), "$ID")
	if got := bsonnav.DGet(tc, "DefaultPagePointer"); !sameBinary(got, tpTwoID) {
		t.Errorf("after describe → exec DefaultPagePointer is %v, want tpTwo's id %v", got, tpTwoID)
	}
	if got := bsonnav.DGetString(bsonDocField(tc, "ActivePageAttributeRef"), "Attribute"); got != "MyFirstModule.Panel.ActiveTab" {
		t.Errorf("after describe → exec ActivePageAttributeRef.Attribute is %q", got)
	}
	if got := bsonnav.DGetString(bsonDocField(tc, "ActivePageOnChangeAction"), "$Type"); got == "" || got == "Forms$NoAction" {
		t.Errorf("after describe → exec ActivePageOnChangeAction is %q, want the close-page action", got)
	}
}

func TestTabContainerBehavior_CheckAcceptsTheKeys(t *testing.T) {
	src := strings.Replace(tabBehaviorPage, "tabcontainer tcMain {",
		"tabcontainer tcMain (DefaultTab: tpTwo, ActiveTabAttribute: ActiveTab, OnActiveTabChange: close page) {", 1)
	if v := issue1653Violations(t, src); len(v) > 0 {
		t.Errorf("check refuses the tab container behaviour keys: %v", v)
	}
	bad := strings.Replace(src, "DefaultTab: tpTwo", "DefaultTab: tpMissing", 1)
	if v := issue1653Violations(t, bad); len(v) == 0 {
		t.Error("check accepts a DefaultTab that names no tab page of the container")
	}
}

func sameBinary(a, b any) bool {
	ab, aok := a.(bson.Binary)
	bb, bok := b.(bson.Binary)
	return aok && bok && bytes.Equal(ab.Data, bb.Data)
}

// `DefaultTab: <first tab page>` on a container whose stored default is another
// tab must move it back to the first. The writer also points the default at the
// first tab page when none is given, and the stored-default carry used to read
// every first-tab write as "none given", so the explicit choice was replaced by
// the stored tab and there was no way to set the default back to the first.
func TestTabContainerBehavior_ExplicitFirstTabReplacesAStoredOther(t *testing.T) {
	exec, _, id := tabBehaviorExecutor(t)
	seedTabBehavior(t, exec, id) // stored default: tpTwo

	src := strings.Replace(tabBehaviorPage, "tabcontainer tcMain {", "tabcontainer tcMain (DefaultTab: tpOne) {", 1)
	run(t, exec, src)

	doc := storedUnitDoc(t, exec, id)
	tc := namedDoc(t, doc, "tcMain")
	tpOneID := bsonnav.DGet(namedDoc(t, doc, "tpOne"), "$ID")
	if got := bsonnav.DGet(tc, "DefaultPagePointer"); !sameBinary(got, tpOneID) {
		t.Errorf("DefaultTab: tpOne left DefaultPagePointer at %v, want tpOne's id %v", got, tpOneID)
	}
}

// Control for the test above: a statement that gives no DefaultTab still keeps
// the stored default (ako/mxcli#1897), so the fix does not reset Studio Pro's
// choice on scripts written before DefaultTab existed.
func TestTabContainerBehavior_NoDefaultTabKeepsTheStoredOne(t *testing.T) {
	exec, _, id := tabBehaviorExecutor(t)
	seedTabBehavior(t, exec, id) // stored default: tpTwo

	src := strings.Replace(tabBehaviorPage, "Title: 'Tabs'", "Title: 'Tabs (changed)'", 1) // force the write
	run(t, exec, src)
	if !storedHas(t, exec, id, "Tabs (changed)") {
		t.Fatal("the rewrite did not land")
	}

	doc := storedUnitDoc(t, exec, id)
	tc := namedDoc(t, doc, "tcMain")
	tpTwoID := bsonnav.DGet(namedDoc(t, doc, "tpTwo"), "$ID")
	if got := bsonnav.DGet(tc, "DefaultPagePointer"); !sameBinary(got, tpTwoID) {
		t.Errorf("a statement without DefaultTab moved DefaultPagePointer to %v, want the stored tpTwo %v", got, tpTwoID)
	}
}
