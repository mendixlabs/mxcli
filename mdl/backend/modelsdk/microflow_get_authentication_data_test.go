// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"bytes"
	"testing"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Get Authentication Data (Authentication$GetAuthenticationDataAction, Mendix
// 11.18, ako/mxcli#3230) is in no generated type: the vendored metamodel
// predates it. The bytes below are the action Studio Pro wrote in ako/TestApp's
// AuthDoc.Microflow, key for key.
func studioProGetAuthenticationData(t *testing.T) bson.Raw {
	t.Helper()
	id := bson.Binary{Subtype: 0, Data: []byte{0x39, 0xf9, 0xdf, 0xf7, 0x4d, 0x20, 0xaa, 0x46, 0xa4, 0x40, 0x30, 0x61, 0x8e, 0x56, 0x59, 0x93}}
	return mustMarshalFlow(bson.D{
		{Key: "$ID", Value: id},
		{Key: "$Type", Value: "Authentication$GetAuthenticationDataAction"},
		{Key: "Authentication", Value: "AuthDoc.AuthExample2"},
		{Key: "ErrorHandlingType", Value: "Rollback"},
		{Key: "OutputVariableName", Value: "AuthenticationData"},
	})
}

func TestGetAuthenticationDataReads(t *testing.T) {
	el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(studioProGetAuthenticationData(t))
	if err != nil {
		t.Fatal(err)
	}
	a, ok := actionFromGen(el).(*microflows.GetAuthenticationDataAction)
	if !ok {
		t.Fatalf("actionFromGen = %T, want *microflows.GetAuthenticationDataAction", actionFromGen(el))
	}
	if a.Authentication != "AuthDoc.AuthExample2" || a.OutputVariable != "AuthenticationData" || a.ErrorHandlingType != "Rollback" {
		t.Errorf("read %+v", a)
	}
	if a.ID == "" {
		t.Error("the action's $ID was not carried")
	}
}

// Writing the action back reproduces Studio Pro's bytes.
func TestGetAuthenticationDataRoundTripsStudioProBytes(t *testing.T) {
	stored := studioProGetAuthenticationData(t)
	el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(stored)
	if err != nil {
		t.Fatal(err)
	}
	g := microflowActionToGen(actionFromGen(el))
	if g == nil {
		t.Fatal("microflowActionToGen returned nil")
	}
	got, err := (&codec.Encoder{}).Encode(g)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, stored) {
		t.Errorf("written:\n%v\nStudio Pro:\n%v", bson.Raw(got), stored)
	}
}
