// SPDX-License-Identifier: Apache-2.0

// Package authentications holds the BSON codec for authentication documents
// (Authentication$Authentication, Mendix 11.18 beta).
//
// It reads and writes raw BSON instead of going through modelsdk/gen, because
// the generated type is wrong about one property: it declares Scopes as a
// single string, while Studio Pro stores a list of strings. Decoding a
// Studio Pro document with the generated type yields Scopes == "" and no
// error, so it would drop every scope on a rewrite.
//
// Pinned against the two Studio Pro-authored documents of ako/TestApp
// (11.18.0), which serialize back byte for byte (codec_test.go).
package authentications

import (
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/bsonutil"
	"github.com/mendixlabs/mxcli/model"
)

// TypeName is the BSON storage name of the document.
const TypeName = "Authentication$Authentication"

// Storage names of the detail types.
const (
	BasicDetailsType             = "Authentication$BasicAuthenticationDetails"
	ClientCredentialsDetailsType = "Authentication$OAuth20ClientCredentialsDetails"
)

// clientCredentialsGrantType is what Studio Pro stores in GrantType on the
// client-credentials details: the grant the type already names.
const clientCredentialsGrantType = "ClientCredentials"

// Parse reads a stored document. A detail type the codec does not model is
// read as AuthenticationUnsupported, with DetailsType naming it.
func Parse(raw []byte, id, containerID model.ID) (*model.Authentication, error) {
	doc := bson.Raw(raw)
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("authentication document %s: %w", id, err)
	}
	a := &model.Authentication{ContainerID: containerID}
	a.ID = id
	a.TypeName = TypeName
	a.Name = str(doc, "Name")
	a.Documentation = str(doc, "Documentation")
	a.ExportLevel = str(doc, "ExportLevel")
	a.Excluded, _ = doc.Lookup("Excluded").BooleanOK()

	details, ok := doc.Lookup("AuthenticationDetails").DocumentOK()
	if !ok {
		a.Kind = model.AuthenticationUnsupported
		return a, nil
	}
	a.DetailsType = str(details, "$Type")
	if _, data, ok := details.Lookup("$ID").BinaryOK(); ok {
		a.DetailsID = model.ID(bsonutil.BsonBinaryToID(bson.Binary{Data: data}))
	}
	switch a.DetailsType {
	case BasicDetailsType:
		a.Kind = model.AuthenticationBasic
		a.Username = str(details, "Username")
		a.Password = str(details, "Password")
	case ClientCredentialsDetailsType:
		a.Kind = model.AuthenticationOAuthClientCredentials
		a.ClientID = str(details, "ClientId")
		a.ClientSecret = str(details, "ClientSecret")
		a.TenantID = str(details, "TenantId")
		a.TokenEndPoint = str(details, "TokenEndPoint")
		a.Audience = str(details, "Audience")
		a.ProviderName = str(details, "ProviderName")
		a.WellKnownEndPoint = str(details, "WellKnownEndPoint")
		a.GrantType = str(details, "GrantType")
		a.Scopes = scopes(details)
	default:
		a.Kind = model.AuthenticationUnsupported
	}
	return a, nil
}

// Serialize writes the document in the shape Studio Pro produces: its
// property sets, in its (alphabetical) key order. It refuses a detail type it
// does not model rather than replace what is stored.
func Serialize(a *model.Authentication) ([]byte, error) {
	details, err := serializeDetails(a)
	if err != nil {
		return nil, err
	}
	exportLevel := a.ExportLevel
	if exportLevel == "" {
		exportLevel = "Hidden"
	}
	doc := bson.D{
		{Key: "$ID", Value: bsonutil.IDToBsonBinary(string(a.ID))},
		{Key: "$Type", Value: TypeName},
		{Key: "AuthenticationDetails", Value: details},
		{Key: "Documentation", Value: a.Documentation},
		{Key: "Excluded", Value: a.Excluded},
		{Key: "ExportLevel", Value: exportLevel},
		{Key: "Name", Value: a.Name},
	}
	out, err := bson.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("serialize authentication %q: %w", a.Name, err)
	}
	return out, nil
}

func serializeDetails(a *model.Authentication) (bson.D, error) {
	id := bsonutil.NewIDBsonBinary()
	if a.DetailsID != "" {
		id = bsonutil.IDToBsonBinary(string(a.DetailsID))
	}
	switch a.Kind {
	case model.AuthenticationBasic:
		return bson.D{
			{Key: "$ID", Value: id},
			{Key: "$Type", Value: BasicDetailsType},
			{Key: "Password", Value: a.Password},
			{Key: "Username", Value: a.Username},
		}, nil
	case model.AuthenticationOAuthClientCredentials:
		list := bson.A{int32(1)}
		for _, s := range a.Scopes {
			list = append(list, s)
		}
		return bson.D{
			{Key: "$ID", Value: id},
			{Key: "$Type", Value: ClientCredentialsDetailsType},
			{Key: "Audience", Value: a.Audience},
			{Key: "ClientId", Value: a.ClientID},
			{Key: "ClientSecret", Value: a.ClientSecret},
			{Key: "GrantType", Value: clientCredentialsGrantType},
			{Key: "ProviderName", Value: a.ProviderName},
			{Key: "Scopes", Value: list},
			{Key: "TenantId", Value: a.TenantID},
			{Key: "TokenEndPoint", Value: a.TokenEndPoint},
			{Key: "WellKnownEndPoint", Value: a.WellKnownEndPoint},
		}, nil
	default:
		return nil, fmt.Errorf("authentication %q: detail type %q is not supported for writing", a.Name, a.DetailsType)
	}
}

// scopes reads the Scopes list: Mendix's list encoding, an int32 marker
// followed by the strings.
func scopes(details bson.Raw) []string {
	arr, ok := details.Lookup("Scopes").ArrayOK()
	if !ok {
		return nil
	}
	vals, err := arr.Values()
	if err != nil {
		return nil
	}
	var out []string
	for _, v := range vals {
		if s, ok := v.StringValueOK(); ok {
			out = append(out, s)
		}
	}
	return out
}

func str(doc bson.Raw, key string) string {
	s, _ := doc.Lookup(key).StringValueOK()
	return s
}
