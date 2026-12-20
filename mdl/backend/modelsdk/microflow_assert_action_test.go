// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// The Assert activity as Studio Pro 11.18.0 stores it (ako/TestApp f98da30,
// TestExample.Testflow_2): ActualExpression, ErrorHandlingType "Rollback", and
// a Microflows$StringTemplate whose parameters are Microflows$TemplateParameter.
func TestAssertActionWritesStudioProShape(t *testing.T) {
	a := &microflows.AssertAction{
		Expression:     "true",
		FailureMessage: microflows.EmailTemplate{Text: "doesnt work {1}", Parameters: []string{"'this ' + $currentUser/Name"}},
	}
	raw := encodeMeterAction(t, a)
	if got, want := assertRawKeys(raw), "$ID,$Type,ActualExpression,ErrorHandlingType,FailureMessageTemplate"; got != want {
		t.Errorf("keys = %s, want Studio Pro's %s", got, want)
	}
	if got := raw.Lookup("$Type").StringValue(); got != "Microflows$AssertAction" {
		t.Errorf("$Type = %q", got)
	}
	if got := raw.Lookup("ErrorHandlingType").StringValue(); got != "Rollback" {
		t.Errorf("ErrorHandlingType = %q, want Rollback", got)
	}
	if got := raw.Lookup("ActualExpression").StringValue(); got != "true" {
		t.Errorf("ActualExpression = %q", got)
	}
	tmpl := raw.Lookup("FailureMessageTemplate").Document()
	if got, want := assertRawKeys(bson.Raw(tmpl)), "$ID,$Type,Parameters,Text"; got != want {
		t.Errorf("template keys = %s, want %s", got, want)
	}
	if got := tmpl.Lookup("$Type").StringValue(); got != "Microflows$StringTemplate" {
		t.Errorf("template $Type = %q", got)
	}
	vals, _ := tmpl.Lookup("Parameters").Array().Values()
	if len(vals) != 2 || vals[0].AsInt64() != 2 {
		t.Fatalf("Parameters = %v, want [2, {TemplateParameter}]", vals)
	}
	p := vals[1].Document()
	if got := p.Lookup("$Type").StringValue(); got != "Microflows$TemplateParameter" {
		t.Errorf("parameter $Type = %q", got)
	}
	if got := p.Lookup("Expression").StringValue(); got != "'this ' + $currentUser/Name" {
		t.Errorf("parameter Expression = %q", got)
	}

	// Read back: the same action.
	el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	back, ok := actionFromGen(el).(*microflows.AssertAction)
	if !ok {
		t.Fatalf("read back %T, want *AssertAction (an unsupported action loses the assert)", actionFromGen(el))
	}
	if back.Expression != a.Expression || !reflect.DeepEqual(back.FailureMessage, a.FailureMessage) || back.ErrorHandlingType != "Rollback" {
		t.Errorf("read back %+v, want %+v", back, a)
	}
}

// An assert with no message still stores the template: Studio Pro writes one
// with empty Text and the bare Parameters marker.
func TestAssertActionWithoutMessageKeepsTemplate(t *testing.T) {
	raw := encodeMeterAction(t, &microflows.AssertAction{Expression: "false"})
	tmpl, ok := raw.Lookup("FailureMessageTemplate").DocumentOK()
	if !ok {
		t.Fatal("FailureMessageTemplate missing")
	}
	vals, _ := tmpl.Lookup("Parameters").Array().Values()
	if len(vals) != 1 || vals[0].AsInt64() != 2 {
		t.Errorf("Parameters = %v, want the bare marker [2]", vals)
	}
	if got := tmpl.Lookup("Text").StringValue(); got != "" {
		t.Errorf("Text = %q, want empty", got)
	}
}

func assertRawKeys(raw bson.Raw) string {
	elems, _ := raw.Elements()
	keys := make([]string, 0, len(elems))
	for _, e := range elems {
		keys = append(keys, e.Key())
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}
