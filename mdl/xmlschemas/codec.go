// SPDX-License-Identifier: Apache-2.0

// Package xmlschemas holds the BSON codec for XML schema documents
// (XmlSchemas$XmlSchema), and the reading of an .xsd that writing one needs.
//
// It is raw BSON rather than modelsdk/gen because gen's type does not match
// what Studio Pro stores: gen names the list of files `Entries` with items of
// type XmlSchemas$XmlSchemaEntry, while a Studio Pro 11.18 document stores
// them under `SchemaContentss` (sic, doubled s) as XmlSchemas$XmlSchemaContents
// — and gen's registry even decodes that type as an XmlElement. Writing gen's
// shape would put a property on the node the type does not carry.
//
// The document holds the .xsd text and nothing derived from it: no element
// tree. Studio Pro reads the schema when a mapping is built over it, which is
// why a script can author one (mendixlabs/mxcli#1537).
package xmlschemas

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/bsonutil"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// TypeName is the BSON storage name for an XML schema document.
const TypeName = "XmlSchemas$XmlSchema"

// ContentsTypeName is the storage name of one file of the schema.
const ContentsTypeName = "XmlSchemas$XmlSchemaContents"

// ContentsKey is the BSON key of the list of files. The doubled "s" is
// Studio Pro's, not a typo here; named so the trap is greppable.
const ContentsKey = "SchemaContentss"

// xsdNamespace is the namespace of the XML Schema language itself.
const xsdNamespace = "http://www.w3.org/2001/XMLSchema"

// Serialize writes the document in the shape Studio Pro produces.
//
// Pinned against a Studio Pro 11.18-authored document (testdata/order_xsd.bson,
// a one-file schema): the property set, the alphabetical key order and the
// typed-array marker 2 on the contents list.
func Serialize(xs *types.XmlSchema) ([]byte, error) {
	exportLevel := xs.ExportLevel
	if exportLevel == "" {
		// The writer stores API in an 11.18 app module whatever this says
		// (ako/mxcli#3222); Hidden is the default everywhere else.
		exportLevel = "Hidden"
	}
	entries := bson.A{int32(2)}
	for _, e := range xs.Entries {
		id := string(e.ID)
		if id == "" {
			id = types.GenerateID()
		}
		entries = append(entries, bson.D{
			{Key: "$ID", Value: bsonutil.IDToBsonBinary(id)},
			{Key: "$Type", Value: ContentsTypeName},
			{Key: "Contents", Value: e.Contents},
			{Key: "LocalizedContentsFormat", Value: e.LocalizedContentsFormat},
			{Key: "LocalizedLocationFormat", Value: e.LocalizedLocationFormat},
			{Key: "Location", Value: e.Location},
			{Key: "TargetNamespace", Value: e.TargetNamespace},
		})
	}
	doc := bson.D{
		{Key: "$ID", Value: bsonutil.IDToBsonBinary(string(xs.ID))},
		{Key: "$Type", Value: TypeName},
		{Key: "Documentation", Value: xs.Documentation},
		{Key: "Excluded", Value: xs.Excluded},
		{Key: "ExportLevel", Value: exportLevel},
		{Key: "FilePath", Value: xs.FilePath},
		{Key: "Name", Value: xs.Name},
		{Key: ContentsKey, Value: entries},
	}
	out, err := bson.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("serialize xml schema %q: %w", xs.Name, err)
	}
	return out, nil
}

// Parse converts a stored document to the semantic type. Module is left for
// the caller, which owns the container hierarchy.
func Parse(raw []byte, id, containerID model.ID) (*types.XmlSchema, error) {
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("unmarshal xml schema %s: %w", id, err)
	}
	xs := &types.XmlSchema{ContainerID: containerID}
	xs.ID = id
	xs.TypeName = TypeName
	for _, kv := range doc {
		switch kv.Key {
		case "Name":
			xs.Name, _ = kv.Value.(string)
		case "Documentation":
			xs.Documentation, _ = kv.Value.(string)
		case "FilePath":
			xs.FilePath, _ = kv.Value.(string)
		case "Excluded":
			xs.Excluded, _ = kv.Value.(bool)
		case "ExportLevel":
			xs.ExportLevel, _ = kv.Value.(string)
		case ContentsKey:
			arr, _ := kv.Value.(bson.A)
			for _, item := range arr {
				d, ok := item.(bson.D)
				if !ok {
					continue // the typed-array marker
				}
				xs.Entries = append(xs.Entries, parseEntry(d))
			}
		}
	}
	return xs, nil
}

func parseEntry(d bson.D) types.XmlSchemaEntry {
	var e types.XmlSchemaEntry
	for _, kv := range d {
		switch kv.Key {
		case "$ID":
			if bin, ok := kv.Value.(bson.Binary); ok {
				e.ID = model.ID(bsonutil.BsonBinaryToID(bin))
			}
		case "Contents":
			e.Contents, _ = kv.Value.(string)
		case "Location":
			e.Location, _ = kv.Value.(string)
		case "TargetNamespace":
			e.TargetNamespace, _ = kv.Value.(string)
		case "LocalizedLocationFormat":
			e.LocalizedLocationFormat, _ = kv.Value.(string)
		case "LocalizedContentsFormat":
			e.LocalizedContentsFormat, _ = kv.Value.(string)
		}
	}
	return e
}

// Analyze checks that contents is a one-file XML schema and returns its target
// namespace ("" when it has none).
//
// It refuses what Studio Pro would not import (text that is not XML, or whose
// root is not xsd:schema) and what this writer cannot store faithfully: a
// schema that includes, imports or redefines another file by schemaLocation.
// Studio Pro stores each such file as an extra entry with its Location and
// rewritten references; writing only the first file would leave a schema whose
// types do not resolve. An import by namespace alone (no schemaLocation) names
// no file and is accepted.
func Analyze(contents string) (targetNamespace string, err error) {
	if strings.TrimSpace(contents) == "" {
		return "", errors.New("the schema is empty")
	}
	dec := xml.NewDecoder(strings.NewReader(contents))
	depth := 0
	sawRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("not well-formed XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if sawRoot {
					return "", errors.New("not well-formed XML: more than one root element")
				}
				sawRoot = true
				if t.Name.Local != "schema" || t.Name.Space != xsdNamespace {
					return "", fmt.Errorf("the root element is <%s>, not an XML Schema <xsd:schema> in namespace %s",
						t.Name.Local, xsdNamespace)
				}
				targetNamespace = attr(t, "targetNamespace")
			}
			if depth == 1 && t.Name.Space == xsdNamespace {
				switch t.Name.Local {
				case "include", "import", "redefine", "override":
					if loc := attr(t, "schemaLocation"); loc != "" {
						return "", fmt.Errorf("the schema %ss another file (schemaLocation %q); "+
							"a schema made of several files is not supported yet — inline it into one file",
							t.Name.Local, loc)
					}
				}
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if !sawRoot {
		return "", errors.New("not well-formed XML: no root element")
	}
	return targetNamespace, nil
}

func attr(t xml.StartElement, local string) string {
	for _, a := range t.Attr {
		if a.Name.Space == "" && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// NewEntry builds the one entry of a schema imported from a single file, after
// Analyze has accepted its text.
func NewEntry(contents string) (types.XmlSchemaEntry, error) {
	ns, err := Analyze(contents)
	if err != nil {
		return types.XmlSchemaEntry{}, err
	}
	return types.XmlSchemaEntry{Contents: contents, TargetNamespace: ns}, nil
}
