// SPDX-License-Identifier: Apache-2.0

package xmlschemas

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/bsonutil"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// testdata/order_xsd.bson is an unedited Studio Pro 11.18 XML schema document
// (a one-file .xsd imported in Studio Pro), except that FilePath — the
// absolute path on the author's machine — is replaced by a neutral one.
func loadReference(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/order_xsd.bson")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestParseStudioProDocument(t *testing.T) {
	xs, err := Parse(loadReference(t), "id-1", "mod-1")
	if err != nil {
		t.Fatal(err)
	}
	if xs.Name != "OrderXSD" || xs.FilePath != "C:/schemas/OrdersWS.xsd" || xs.ExportLevel != "API" {
		t.Errorf("Name/FilePath/ExportLevel = %q/%q/%q", xs.Name, xs.FilePath, xs.ExportLevel)
	}
	if len(xs.Entries) != 1 {
		t.Fatalf("entries = %d, want 1 — the contents list is under %q, not gen's Entries", len(xs.Entries), ContentsKey)
	}
	e := xs.Entries[0]
	if e.TargetNamespace != "http://www.example.com/" || e.Location != "" || e.ID == "" {
		t.Errorf("entry = %+v", e)
	}
	if !strings.Contains(e.Contents, `<xsd:element name="GetOrderResponse">`) {
		t.Errorf("contents not read: %.80q", e.Contents)
	}
}

// Parse → Serialize reproduces the Studio Pro document byte for byte: the same
// property set, key order, list marker and value types on both levels.
func TestSerializeReproducesStudioProBytes(t *testing.T) {
	ref := loadReference(t)
	xs, err := Parse(ref, "", "mod-1")
	if err != nil {
		t.Fatal(err)
	}
	var d bson.D
	if err := bson.Unmarshal(ref, &d); err != nil {
		t.Fatal(err)
	}
	xs.ID = idOf(t, d)
	got, err := Serialize(xs)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, ref) {
		var g bson.D
		_ = bson.Unmarshal(got, &g)
		t.Errorf("serialized document differs from Studio Pro's\n got: %v\nwant: %v", g, d)
	}
}

// A schema mxcli creates has the same shape: one entry, no Location, the
// target namespace read from the file, and Hidden when no level is stated.
func TestSerializeNewSchema(t *testing.T) {
	xs := newSchema(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:x"><xs:element name="A" type="xs:string"/></xs:schema>`)
	raw, err := Serialize(xs)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(raw, xs.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if back.ExportLevel != "Hidden" || len(back.Entries) != 1 || back.Entries[0].TargetNamespace != "urn:x" || back.Entries[0].ID == "" {
		t.Errorf("round trip = %+v", back)
	}
	var d bson.D
	_ = bson.Unmarshal(raw, &d)
	var keys []string
	for _, kv := range d {
		keys = append(keys, kv.Key)
	}
	if strings.Join(keys, ",") != "$ID,$Type,Documentation,Excluded,ExportLevel,FilePath,Name,SchemaContentss" {
		t.Errorf("keys = %v", keys)
	}
}

func TestAnalyze(t *testing.T) {
	const ns = `xmlns:xsd="http://www.w3.org/2001/XMLSchema"`
	for _, c := range []struct {
		name, src, wantNS, wantErr string
	}{
		{"reference", "", "http://www.example.com/", ""},
		{"no namespace", `<xsd:schema ` + ns + `><xsd:element name="A"/></xsd:schema>`, "", ""},
		{"import by namespace only", `<xsd:schema ` + ns + `><xsd:import namespace="urn:o"/></xsd:schema>`, "", ""},
		{"empty", "  ", "", "empty"},
		{"not xml", "{\"a\": 1}", "", "well-formed"},
		{"truncated", `<xsd:schema ` + ns + `><xsd:element name="A">`, "", "well-formed"},
		{"wsdl", `<definitions xmlns="http://schemas.xmlsoap.org/wsdl/"/>`, "", "not an XML Schema"},
		{"unqualified schema", `<schema/>`, "", "not an XML Schema"},
		{"include", `<xsd:schema ` + ns + `><xsd:include schemaLocation="common.xsd"/></xsd:schema>`, "", "several files"},
		{"import file", `<xsd:schema ` + ns + `><xsd:import namespace="urn:o" schemaLocation="o.xsd"/></xsd:schema>`, "", "several files"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := c.src
			if c.name == "reference" {
				xs, err := Parse(loadReference(t), "", "")
				if err != nil {
					t.Fatal(err)
				}
				src = xs.Entries[0].Contents
			}
			got, err := Analyze(src)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want one containing %q", err, c.wantErr)
				}
				return
			}
			if err != nil || got != c.wantNS {
				t.Errorf("Analyze = %q, %v; want %q", got, err, c.wantNS)
			}
		})
	}
}

func idOf(t *testing.T, d bson.D) model.ID {
	t.Helper()
	for _, kv := range d {
		if kv.Key == "$ID" {
			return model.ID(bsonutil.BsonBinaryToID(kv.Value.(bson.Binary)))
		}
	}
	t.Fatal("no $ID")
	return ""
}

func newSchema(t *testing.T, contents string) *types.XmlSchema {
	t.Helper()
	e, err := NewEntry(contents)
	if err != nil {
		t.Fatal(err)
	}
	xs := &types.XmlSchema{Name: "S", FilePath: "s.xsd", Entries: []types.XmlSchemaEntry{e}}
	xs.ID = model.ID(types.GenerateID())
	return xs
}
