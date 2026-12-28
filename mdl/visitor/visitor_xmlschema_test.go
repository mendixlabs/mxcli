// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// mendixlabs/mxcli#1537: `xml schema` is a statement now, no longer a reserved
// name.
func TestCreateXmlSchemaStatement(t *testing.T) {
	for _, c := range []struct {
		src                     string
		want                    ast.CreateXmlSchemaStmt
		wantFolder, wantContent string
	}{
		{
			src:  "create xml schema Shop.XSD_Order from file 'schemas/order.xsd';",
			want: ast.CreateXmlSchemaStmt{FilePath: "schemas/order.xsd"},
		},
		{
			src:  "/** Orders */ create or modify xml schema Shop.XSD_Order folder 'Integration' from file 'C:/x/order.xsd' content $$<xsd:schema/>$$;",
			want: ast.CreateXmlSchemaStmt{FilePath: "C:/x/order.xsd", Folder: "Integration", Content: "<xsd:schema/>", ContentSet: true, CreateOrModify: true, Documentation: "Orders", DocumentationSet: true},
		},
		{
			src:  "create xml schema Shop.XSD_Order from file 'order.xsd' content '<a b=''c''/>';",
			want: ast.CreateXmlSchemaStmt{FilePath: "order.xsd", Content: "<a b='c'/>", ContentSet: true},
		},
	} {
		t.Run(c.src, func(t *testing.T) {
			prog, errs := Build(c.src)
			if len(errs) > 0 {
				t.Fatal(errs)
			}
			got, ok := prog.Statements[0].(*ast.CreateXmlSchemaStmt)
			if !ok {
				t.Fatalf("statement = %T", prog.Statements[0])
			}
			if got.Name.String() != "Shop.XSD_Order" {
				t.Errorf("Name = %s", got.Name)
			}
			if got.FilePath != c.want.FilePath || got.Folder != c.want.Folder || got.Content != c.want.Content ||
				got.ContentSet != c.want.ContentSet || got.CreateOrModify != c.want.CreateOrModify ||
				got.Documentation != c.want.Documentation || got.DocumentationSet != c.want.DocumentationSet {
				t.Errorf("got %+v\nwant %+v", *got, c.want)
			}
		})
	}
}

func TestXmlSchemaDropShowDescribe(t *testing.T) {
	prog, errs := Build("drop xml schema if exists Shop.S; list xml schemas in Shop; show xml schemas; describe xml schema Shop.S;")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if len(prog.Statements) != 4 {
		t.Fatalf("statements = %d", len(prog.Statements))
	}
	if d, ok := prog.Statements[0].(*ast.DropXmlSchemaStmt); !ok || d.Name.String() != "Shop.S" || !d.IfExists {
		t.Errorf("drop = %#v", prog.Statements[0])
	}
	if s, ok := prog.Statements[1].(*ast.ShowXmlSchemasStmt); !ok || s.Module != "Shop" {
		t.Errorf("list = %#v", prog.Statements[1])
	}
	if _, ok := prog.Statements[2].(*ast.ShowXmlSchemasStmt); !ok {
		t.Errorf("show = %#v", prog.Statements[2])
	}
	if d, ok := prog.Statements[3].(*ast.DescribeXmlSchemaStmt); !ok || d.Name.String() != "Shop.S" {
		t.Errorf("describe = %#v", prog.Statements[3])
	}
	// `schemas` is a keyword now; it stays usable as a name.
	if _, errs := Build("create persistent entity M.Schemas (Schemas: String(20));"); len(errs) > 0 {
		t.Errorf("Schemas as a name: %v", errs)
	}
}
