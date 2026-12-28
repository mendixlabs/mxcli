// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

const testXsd = `<?xml version="1.0" encoding="UTF-8"?>
<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema" targetNamespace="http://www.example.com/">
  <xsd:element name="GetOrder">
    <xsd:complexType><xsd:sequence><xsd:element name="OrderId" type="xsd:long"/></xsd:sequence></xsd:complexType>
  </xsd:element>
</xsd:schema>`

func xmlSchemaMock(mod *model.Module, stored ...*types.XmlSchema) (*mock.MockBackend, *[]*types.XmlSchema, *[]*types.XmlSchema) {
	var created, updated []*types.XmlSchema
	mb := &mock.MockBackend{
		IsConnectedFunc:    func() bool { return true },
		ListModulesFunc:    func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListXmlSchemasFunc: func() ([]*types.XmlSchema, error) { return stored, nil },
		CreateXmlSchemaFunc: func(xs *types.XmlSchema) error {
			created = append(created, xs)
			return nil
		},
		UpdateXmlSchemaFunc: func(xs *types.XmlSchema) error {
			updated = append(updated, xs)
			return nil
		},
	}
	return mb, &created, &updated
}

// mendixlabs/mxcli#1537: FROM FILE reads the .xsd and stores its text, the
// target namespace read from it, and the file's absolute path — what Studio
// Pro records on import.
func TestCreateXmlSchema_FromFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "order.xsd"), []byte(testXsd), 0o644); err != nil {
		t.Fatal(err)
	}
	mod := mkModule("Shop")
	mb, created, _ := xmlSchemaMock(mod)
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	ctx.ScriptDir = dir

	assertNoError(t, execCreateXmlSchema(ctx, &ast.CreateXmlSchemaStmt{
		Name:     ast.QualifiedName{Module: "Shop", Name: "XSD_Order"},
		FilePath: "order.xsd",
	}))
	if len(*created) != 1 {
		t.Fatalf("CreateXmlSchema calls = %d", len(*created))
	}
	xs := (*created)[0]
	if xs.Name != "XSD_Order" || xs.ContainerID != mod.ID {
		t.Errorf("Name/Container = %q/%q", xs.Name, xs.ContainerID)
	}
	if want := filepath.Join(dir, "order.xsd"); xs.FilePath != want {
		t.Errorf("FilePath = %q, want the absolute path %q", xs.FilePath, want)
	}
	if len(xs.Entries) != 1 || xs.Entries[0].Contents != testXsd || xs.Entries[0].TargetNamespace != "http://www.example.com/" {
		t.Errorf("entries = %+v", xs.Entries)
	}
	assertContainsStr(t, buf.String(), "Created xml schema: Shop.XSD_Order")
}

// A file that is missing, or that is not a one-file XML schema, writes nothing.
func TestCreateXmlSchema_RefusesWhatIsNotAnXsd(t *testing.T) {
	for _, c := range []struct {
		name string
		stmt ast.CreateXmlSchemaStmt
		want string
	}{
		{"missing file", ast.CreateXmlSchemaStmt{FilePath: "nope.xsd"}, "nope.xsd"},
		{"no path", ast.CreateXmlSchemaStmt{Content: testXsd, ContentSet: true}, "from file"},
		{"json", ast.CreateXmlSchemaStmt{FilePath: "a.json", Content: `{"a":1}`, ContentSet: true}, "well-formed"},
		{"wsdl", ast.CreateXmlSchemaStmt{FilePath: "a.wsdl", Content: `<definitions xmlns="http://schemas.xmlsoap.org/wsdl/"/>`, ContentSet: true}, "not an XML Schema"},
		{"include", ast.CreateXmlSchemaStmt{FilePath: "a.xsd", Content: `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:include schemaLocation="b.xsd"/></xs:schema>`, ContentSet: true}, "several files"},
	} {
		t.Run(c.name, func(t *testing.T) {
			mod := mkModule("Shop")
			mb, created, _ := xmlSchemaMock(mod)
			ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
			ctx.ScriptDir = t.TempDir()
			c.stmt.Name = ast.QualifiedName{Module: "Shop", Name: "S"}
			err := execCreateXmlSchema(ctx, &c.stmt)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want one mentioning %q", err, c.want)
			}
			if len(*created) != 0 {
				t.Error("a refused schema was written")
			}
		})
	}
}

func TestCreateXmlSchema_ExistingIsRefusedWithoutOrModify(t *testing.T) {
	mod := mkModule("Shop")
	existing := &types.XmlSchema{ContainerID: mod.ID, Name: "S"}
	existing.ID = nextID("xsd")
	h := mkHierarchy(mod)
	withContainer(h, existing.ContainerID, mod.ID)
	mb, created, _ := xmlSchemaMock(mod, existing)
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	err := execCreateXmlSchema(ctx, &ast.CreateXmlSchemaStmt{
		Name: ast.QualifiedName{Module: "Shop", Name: "S"}, FilePath: "s.xsd", Content: testXsd, ContentSet: true,
	})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("err = %v", err)
	}
	if len(*created) != 0 {
		t.Error("written anyway")
	}
}

// CREATE OR MODIFY rewrites in place: same document $ID, the file's element
// $ID kept, Excluded and documentation carried when the statement is silent.
func TestCreateXmlSchema_OrModifyCarriesIdentity(t *testing.T) {
	mod := mkModule("Shop")
	existing := &types.XmlSchema{
		ContainerID: mod.ID, Name: "S", Documentation: "keep me", Excluded: true, ExportLevel: "API",
		Entries: []types.XmlSchemaEntry{{ID: "entry-1", Contents: "<old/>"}},
	}
	existing.ID = nextID("xsd")
	h := mkHierarchy(mod)
	withContainer(h, existing.ContainerID, mod.ID)
	mb, created, updated := xmlSchemaMock(mod, existing)
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))

	assertNoError(t, execCreateXmlSchema(ctx, &ast.CreateXmlSchemaStmt{
		Name: ast.QualifiedName{Module: "Shop", Name: "S"}, FilePath: "s.xsd", Content: testXsd, ContentSet: true,
		CreateOrModify: true,
	}))
	if len(*created) != 0 || len(*updated) != 1 {
		t.Fatalf("created %d, updated %d", len(*created), len(*updated))
	}
	got := (*updated)[0]
	if got.ID != existing.ID || got.Entries[0].ID != "entry-1" {
		t.Errorf("IDs not carried: doc %q, entry %q", got.ID, got.Entries[0].ID)
	}
	if !got.Excluded || got.Documentation != "keep me" || got.ExportLevel != "API" {
		t.Errorf("model state not carried: %+v", got)
	}
	if got.Entries[0].Contents != testXsd || got.FilePath != "s.xsd" {
		t.Errorf("new text/path not written: %+v", got)
	}
}

// DESCRIBE prints a statement that re-creates the same document: parsing its
// output gives back the stored text verbatim and the stored path.
func TestDescribeXmlSchema_RoundTrips(t *testing.T) {
	mod := mkModule("Shop")
	xs := &types.XmlSchema{
		ContainerID: mod.ID, Name: "XSD_Order", Documentation: "Orders service", FilePath: `C:\it's\order.xsd`,
		Entries: []types.XmlSchemaEntry{{Contents: testXsd, TargetNamespace: "http://www.example.com/"}},
	}
	xs.ID = nextID("xsd")
	h := mkHierarchy(mod)
	withContainer(h, xs.ContainerID, mod.ID)
	mb, _, _ := xmlSchemaMock(mod, xs)
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))

	assertNoError(t, execDescribeXmlSchema(ctx, &ast.DescribeXmlSchemaStmt{Name: ast.QualifiedName{Module: "Shop", Name: "XSD_Order"}}))
	out := buf.String()
	prog, errs := visitor.Build(out)
	if len(errs) > 0 {
		t.Fatalf("describe output does not parse: %v\n%s", errs, out)
	}
	s, ok := prog.Statements[0].(*ast.CreateXmlSchemaStmt)
	if !ok {
		t.Fatalf("statement = %T\n%s", prog.Statements[0], out)
	}
	if !s.CreateOrModify || !s.ContentSet || s.Content != testXsd || s.FilePath != xs.FilePath ||
		s.Documentation != "Orders service" || s.Name.String() != "Shop.XSD_Order" {
		t.Errorf("round trip lost something: %+v\n%s", s, out)
	}
}

// A schema Studio Pro stored as several files is not described as one.
func TestDescribeXmlSchema_MultiFileIsNotStatedAsOne(t *testing.T) {
	mod := mkModule("Shop")
	xs := &types.XmlSchema{ContainerID: mod.ID, Name: "S", Entries: []types.XmlSchemaEntry{{Contents: "<a/>"}, {Location: "b.xsd", Contents: "<b/>"}}}
	xs.ID = nextID("xsd")
	h := mkHierarchy(mod)
	withContainer(h, xs.ContainerID, mod.ID)
	mb, _, _ := xmlSchemaMock(mod, xs)
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	assertNoError(t, execDescribeXmlSchema(ctx, &ast.DescribeXmlSchemaStmt{Name: ast.QualifiedName{Module: "Shop", Name: "S"}}))
	out := buf.String()
	assertContainsStr(t, out, "2 files")
	assertNotContainsStr(t, out, "create or modify")
}

func TestShowAndDropXmlSchema(t *testing.T) {
	mod := mkModule("Shop")
	xs := &types.XmlSchema{ContainerID: mod.ID, Name: "XSD_Order", FilePath: "order.xsd",
		Entries: []types.XmlSchemaEntry{{Contents: testXsd, TargetNamespace: "urn:orders"}}}
	xs.ID = nextID("xsd")
	h := mkHierarchy(mod)
	withContainer(h, xs.ContainerID, mod.ID)
	mb, _, _ := xmlSchemaMock(mod, xs)
	var dropped string
	mb.DeleteXmlSchemaFunc = func(id string) error { dropped = id; return nil }
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))

	assertNoError(t, execShowXmlSchemas(ctx, &ast.ShowXmlSchemasStmt{}))
	assertContainsStr(t, buf.String(), "Shop.XSD_Order")
	assertContainsStr(t, buf.String(), "urn:orders")

	assertNoError(t, execDropXmlSchema(ctx, &ast.DropXmlSchemaStmt{Name: ast.QualifiedName{Module: "Shop", Name: "XSD_Order"}}))
	if dropped != string(xs.ID) {
		t.Errorf("dropped %q, want %q", dropped, xs.ID)
	}
	if err := execDropXmlSchema(ctx, &ast.DropXmlSchemaStmt{Name: ast.QualifiedName{Module: "Shop", Name: "Nope"}}); err == nil {
		t.Error("dropping a missing schema should fail")
	}
}
