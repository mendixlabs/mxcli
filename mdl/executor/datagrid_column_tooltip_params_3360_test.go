// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#3360 (upstream mendixlabs/mxcli#2276): `alter page … replace` and
// `insert … column` stored a Data grid 2 column's `Tooltip: '{1}'` without its
// TooltipParams (CE0720), while the CaptionParams of the same column were kept.
// The reporter's statements, verbatim, reach the column spec with the tooltip's
// parameter resolved like the caption's.
func TestAlterPageColumnSpecKeepsTooltipParams_3360(t *testing.T) {
	const script = `alter page MyFirstModule.Sale_Overview {
  replace dgSales column('Replaced') with {
    column (Attribute: Title, Caption: 'Replaced', Tooltip: '{1}', TooltipParams: ({1} = Title))
  };
  insert after dgSales column('Replaced') {
    column (Attribute: Title, Caption: 'V{1}', CaptionParams: ({1} = Title), Tooltip: '{1}', tooltipparams: ({1} = Title))
  };
};`
	prog, errs := visitor.Build(script)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	alter := prog.Statements[0].(*ast.AlterPageStmt)
	var cols []*ast.WidgetV3
	for _, op := range alter.Operations {
		switch o := op.(type) {
		case *ast.ReplaceWidgetOp:
			cols = append(cols, o.NewWidgets...)
		case *ast.InsertWidgetOp:
			cols = append(cols, o.Widgets...)
		}
	}
	if len(cols) != 2 {
		t.Fatalf("got %d columns, want 2", len(cols))
	}
	for i, c := range cols {
		pb := templateBindingPB(false)
		pb.entityContext = "MyFirstModule.Sale"
		spec, err := pb.buildColumnSpecFromAST(c)
		if err != nil {
			t.Fatalf("column %d: %v", i, err)
		}
		if len(spec.TooltipParams) != 1 || spec.TooltipParams[0].AttributeRef != "MyFirstModule.Sale.Title" {
			t.Errorf("column %d: TooltipParams = %+v, want one parameter on MyFirstModule.Sale.Title", i, spec.TooltipParams)
		}
	}
	// Control: the caption parameters of the inserted column were always kept.
	pb := templateBindingPB(false)
	pb.entityContext = "MyFirstModule.Sale"
	spec, _ := pb.buildColumnSpecFromAST(cols[1])
	if len(spec.CaptionParams) != 1 {
		t.Errorf("control: CaptionParams = %+v, want one", spec.CaptionParams)
	}
}
