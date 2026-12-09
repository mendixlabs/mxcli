// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// Studio Pro's Dynamic base URL (ako/mxcli#2971), measured on a Studio
// Pro-authored service in TestApp (11.17): the service keeps the literal in
// BaseUrl and gets
//
//	BaseUrlParameter: Rest$RestParameter{Name: "baseUrl",
//	    DataType: DataTypes$StringType, TestValue: Rest$StringValue{Value: <BaseUrl>}}
//
// and each Send REST request activity sets it with
//
//	BaseUrlParameterMapping: Microflows$RestParameterMapping{
//	    Parameter: "<Module>.<Service>.baseUrl", Value: <expression>}
//
// mxcli wrote both as null, so rewriting a dynamic service left every call's
// mapping pointing at a parameter that no longer exists (CE1613).
func TestConsumedRestService_WritesDynamicBaseURL_2971(t *testing.T) {
	enc := func(dynamic bool) bson.Raw {
		raw, err := (&codec.Encoder{}).Encode(consumedRestServiceToGen(&model.ConsumedRestService{
			Name: "Pets", BaseUrl: "https://api.petstoreapi.com/v1", BaseUrlDynamic: dynamic,
		}, restBodyForms{jsonBody: true, valueTemplate: true}))
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		return raw
	}
	p, ok := enc(true).Lookup("BaseUrlParameter").DocumentOK()
	if !ok {
		t.Fatal("a dynamic base URL writes a BaseUrlParameter")
	}
	if got, _ := p.Lookup("$Type").StringValueOK(); got != "Rest$RestParameter" {
		t.Errorf("$Type = %q", got)
	}
	if got, _ := p.Lookup("Name").StringValueOK(); got != "baseUrl" {
		t.Errorf("Name = %q, want baseUrl", got)
	}
	if got, _ := p.Lookup("DataType", "$Type").StringValueOK(); got != "DataTypes$StringType" {
		t.Errorf("DataType = %q", got)
	}
	if got, _ := p.Lookup("TestValue", "$Type").StringValueOK(); got != "Rest$StringValue" {
		t.Errorf("TestValue type = %q", got)
	}
	if got, _ := p.Lookup("TestValue", "Value").StringValueOK(); got != "https://api.petstoreapi.com/v1" {
		t.Errorf("TestValue = %q, want the base URL", got)
	}
	// Control: a fixed base URL keeps the null it always had.
	if v := enc(false).Lookup("BaseUrlParameter"); v.Type != bson.TypeNull {
		t.Errorf("a fixed base URL writes BaseUrlParameter %v, want null", v.Type)
	}
}

func TestRestOperationCallAction_BaseURLMappingRoundTrips_2971(t *testing.T) {
	for _, m := range []*microflows.RestParameterMapping{
		{Parameter: "ConsumedRest.PetstoreClient_2.baseUrl", Value: "@ConsumedRest.PETSTORE_URL"},
		nil, // control: no mapping stays null
	} {
		raw, err := (&codec.Encoder{}).Encode(restOperationCallActionToGen(&microflows.RestOperationCallAction{
			Operation: "ConsumedRest.PetstoreClient_2.createPet", BaseUrlParameterMapping: m,
		}))
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		v := bson.Raw(raw).Lookup("BaseUrlParameterMapping")
		if m == nil {
			if v.Type != bson.TypeNull {
				t.Errorf("no mapping writes %v, want null", v.Type)
			}
			continue
		}
		if got, _ := v.Document().Lookup("$Type").StringValueOK(); got != "Microflows$RestParameterMapping" {
			t.Errorf("$Type = %q", got)
		}
		el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(bson.Raw(raw))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		back, _ := actionFromGen(el).(*microflows.RestOperationCallAction)
		if back == nil || back.BaseUrlParameterMapping == nil ||
			back.BaseUrlParameterMapping.Parameter != m.Parameter || back.BaseUrlParameterMapping.Value != m.Value {
			t.Errorf("read back %+v, want %+v", back, m)
		}
	}
}
