// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/modelsdk/bsoncompat"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	genMf "github.com/mendixlabs/mxcli/modelsdk/gen/microflows"
)

// ako/mxcli#3384: SEC014 reported attributes that do have a writer.

// A change item as the model stores it, encoded by the same codec that writes
// flows: its $Type is the storage name (ChangeActionItem), not the qualified
// name (MemberChange) the first fixture used by hand.
func TestRawMemberChanges_StoredChangeItem_3384(t *testing.T) {
	item := genMf.NewMemberChange()
	item.SetAssociationQualifiedName("")
	item.SetAttributeQualifiedName("M.View.IsOpen")
	item.SetType("Set")
	item.SetValue("not($View/IsOpen)")
	b, err := (&codec.Encoder{}).Encode(item)
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := bsoncompat.UnmarshalDocMap(b, &stored); err != nil {
		t.Fatal(err)
	}
	nf := map[string]any{"$Type": "Microflows$Nanoflow", "ObjectCollection": map[string]any{"Objects": []any{
		map[string]any{"$Type": "Microflows$ActionActivity", "Action": map[string]any{"$Type": "Microflows$ChangeAction",
			"Items": []any{stored}}},
	}}}
	if got := sortedKeys(rawMemberChanges(nf)); !reflect.DeepEqual(got, []string{"M.View.IsOpen"}) {
		t.Fatalf("changes = %v (stored item $Type %v)", got, stored["$Type"])
	}
}

// A page reaches its layout through FormCall.Form, and a layout its master
// layout through Content.LayoutCall.Form (the shapes Studio Pro and mxcli
// store); a snippet placed anywhere along that chain is part of the page.
func TestEditedAttributes_ThroughLayoutChain_3384(t *testing.T) {
	textBox := func(attr string) map[string]any {
		return map[string]any{"$Type": "Forms$TextBox", "Name": "txt",
			"AttributeRef": map[string]any{"$Type": "DomainModels$AttributeRef", "Attribute": attr}}
	}
	snippetCall := func(qn string) map[string]any {
		return map[string]any{"$Type": "Forms$SnippetCallWidget", "Name": "snip", "FormCall": map[string]any{"Form": qn}}
	}
	formCall := func(layout string) map[string]any {
		return map[string]any{"$Type": "Forms$LayoutCall", "Form": layout, "Arguments": []any{}}
	}
	layout := func(master string, widgets ...any) map[string]any {
		return map[string]any{"$Type": "Forms$Layout", "Content": map[string]any{
			"$Type": "Forms$WebLayoutContent", "LayoutCall": formCall(master), "Widgets": widgets}}
	}
	docs := map[string]map[string]any{
		// The layout the page uses, based on a master layout and placing a snippet.
		"M.Inner": layout("M.Master", snippetCall("M.Header")),
		// The master layout, placing another snippet, and pointing back at the
		// inner one to prove the walk stops on a cycle.
		"M.Master": layout("M.Inner", snippetCall("M.Search")),
		"M.Header": {"$Type": "Forms$Snippet", "Widgets": []any{textBox("M.View.Title")}},
		"M.Search": {"$Type": "Forms$Snippet", "Widgets": []any{textBox("M.View.Query")}},
	}
	page := map[string]any{"$Type": "Forms$Page", "FormCall": formCall("M.Inner")}
	got := sortedKeys(editedAttributes(page, func(qn string) map[string]any { return docs[qn] }))
	want := []string{"M.View.Query", "M.View.Title"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("edited = %v, want %v", got, want)
	}
}
