// SPDX-License-Identifier: Apache-2.0

package authentications

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/bsonutil"
	"github.com/mendixlabs/mxcli/model"
)

// The fixtures are the two Studio Pro-authored documents of ako/TestApp
// (Mendix 11.18.0, commit 15f82a6), module AuthDoc, copied byte for byte.

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, raw []byte) *model.Authentication {
	t.Helper()
	a, err := Parse(raw, "unit-id", "container-id")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return a
}

func TestParseBasic(t *testing.T) {
	a := parse(t, load(t, "AuthDoc.AuthExample1.11_18.bson"))
	if a.Name != "AuthExample1" || a.Kind != model.AuthenticationBasic {
		t.Fatalf("got name %q kind %q", a.Name, a.Kind)
	}
	if a.Username != "AuthDoc.Auth1_User" || a.Password != "AuthDoc.Auth1_Pass" {
		t.Errorf("credentials: %q / %q", a.Username, a.Password)
	}
	if a.ExportLevel != "API" || a.DetailsID == "" {
		t.Errorf("ExportLevel %q, DetailsID %q", a.ExportLevel, a.DetailsID)
	}
}

// modelsdk/gen types Scopes as one string and reads the stored list as "",
// without an error. The codec must read the list.
func TestParseOAuthClientCredentialsReadsScopesAsAList(t *testing.T) {
	a := parse(t, load(t, "AuthDoc.AuthExample2.11_18.bson"))
	if a.Kind != model.AuthenticationOAuthClientCredentials {
		t.Fatalf("kind %q", a.Kind)
	}
	if !slices.Equal(a.Scopes, []string{"scope1", "scope2"}) {
		t.Errorf("Scopes = %q, want [scope1 scope2]", a.Scopes)
	}
	want := map[string]string{
		"ClientID": "AuthDoc.Auth2_ClientId", "ClientSecret": "AuthDoc.Auth2_ClientSecret",
		"TenantID": "AuthDoc.Auth2_TenantId", "TokenEndPoint": "AuthDoc.Auth2_AccessTokenUrl",
		"GrantType": "ClientCredentials",
	}
	got := map[string]string{
		"ClientID": a.ClientID, "ClientSecret": a.ClientSecret,
		"TenantID": a.TenantID, "TokenEndPoint": a.TokenEndPoint, "GrantType": a.GrantType,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

// Serializing what was parsed gives back Studio Pro's bytes: the property set,
// the key order, the details $ID and the list marker of Scopes.
func TestSerializeRoundTripsStudioProBytes(t *testing.T) {
	for _, name := range []string{"AuthDoc.AuthExample1.11_18.bson", "AuthDoc.AuthExample2.11_18.bson"} {
		raw := load(t, name)
		a := parse(t, raw)
		a.ID = unitID(t, raw)
		out, err := Serialize(a)
		if err != nil {
			t.Fatalf("%s: Serialize: %v", name, err)
		}
		if !bytes.Equal(out, raw) {
			t.Errorf("%s: round trip differs\n got %s\nwant %s", name, bson.Raw(out), bson.Raw(raw))
		}
	}
}

// A detail type the codec does not model is read, but never written back:
// writing it would replace what is stored.
func TestSerializeRefusesAnUnsupportedDetailType(t *testing.T) {
	raw, err := bson.Marshal(bson.D{
		{Key: "$ID", Value: bsonutil.NewIDBsonBinary()},
		{Key: "$Type", Value: TypeName},
		{Key: "AuthenticationDetails", Value: bson.D{
			{Key: "$ID", Value: bsonutil.NewIDBsonBinary()},
			{Key: "$Type", Value: "Authentication$OAuth20AuthCodeDetails"},
		}},
		{Key: "Name", Value: "AuthCode"},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := parse(t, raw)
	if a.Kind != model.AuthenticationUnsupported || a.DetailsType != "Authentication$OAuth20AuthCodeDetails" {
		t.Fatalf("kind %q, details type %q", a.Kind, a.DetailsType)
	}
	if _, err := Serialize(a); err == nil {
		t.Error("an unsupported detail type was serialized")
	}
}

// unitID is the document's own $ID, which is the unit's ID.
func unitID(t *testing.T, raw bson.Raw) model.ID {
	t.Helper()
	_, data := raw.Lookup("$ID").Binary()
	return model.ID(bsonutil.BsonBinaryToID(bson.Binary{Subtype: 0, Data: data}))
}
