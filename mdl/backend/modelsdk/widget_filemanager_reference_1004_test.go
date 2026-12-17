// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// fileManagerReferenceFixture is a Studio Pro-authored Forms$FileManager:
// fileManager2 on ExcelImporter.Template_New_FromDocument (Marketplace Excel
// Importer 11.2.3, saved by Studio Pro 10.24.11), as `mx module-import`
// 11.17.0 stores it. The writer (mendixlabs/mxcli#151) was built from the
// Model SDK because no Studio Pro-authored file manager was at hand; this
// pins it to one (ako/mxcli#1004).
const fileManagerReferenceFixture = "testdata/ExcelImporter.Template_New_FromDocument.fileManager2.11_17.bson"

// fmComparable renders a BSON value ignoring key order and $ID values, but
// keeping every key, value and BSON type — an integer's width included.
func fmComparable(v bson.RawValue) string {
	switch v.Type {
	case bson.TypeEmbeddedDocument:
		els, _ := v.Document().Elements()
		parts := make([]string, 0, len(els))
		for _, e := range els {
			val := fmComparable(e.Value())
			if e.Key() == "$ID" {
				val = "<id:" + e.Value().Type.String() + ">"
			}
			parts = append(parts, e.Key()+"="+val)
		}
		sort.Strings(parts)
		return "{" + strings.Join(parts, ", ") + "}"
	case bson.TypeArray:
		vals, _ := v.Array().Values()
		parts := make([]string, 0, len(vals))
		for _, x := range vals {
			parts = append(parts, fmComparable(x))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return fmt.Sprintf("%s(%s)", v.Type, v.String())
	}
}

func encodeFileManagerForReference(t *testing.T, fm *pages.FileManager) string {
	t.Helper()
	g, err := widgetToGen(fm)
	if err != nil {
		t.Fatalf("widgetToGen: %v", err)
	}
	raw, err := (&codec.Encoder{}).Encode(g)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return fmComparable(bson.RawValue{Type: bson.TypeEmbeddedDocument, Value: raw})
}

// The file manager MDL writes is Studio Pro's, key for key and type for type,
// the label's client template included.
func TestFileManagerToGen_MatchesStudioProReference(t *testing.T) {
	ref, err := os.ReadFile(fileManagerReferenceFixture)
	if err != nil {
		t.Fatal(err)
	}
	want := fmComparable(bson.RawValue{Type: bson.TypeEmbeddedDocument, Value: ref})
	got := encodeFileManagerForReference(t, &pages.FileManager{
		BaseWidget:  pages.BaseWidget{Name: "fileManager2"},
		Label:       "Excel file",
		Type:        pages.FileManagerTypeUpload,
		MaxFileSize: 1000,
	})
	if got != want {
		t.Errorf("written file manager differs from Studio Pro's:\nwant %s\n got %s", want, got)
	}

	// Control: the comparison sees a value the reference does not have.
	other := encodeFileManagerForReference(t, &pages.FileManager{
		BaseWidget:  pages.BaseWidget{Name: "fileManager2"},
		Label:       "Excel file",
		Type:        pages.FileManagerTypeUpload,
		MaxFileSize: 999,
	})
	if other == want {
		t.Error("a different MaxFileSize compared equal to the reference")
	}
}
