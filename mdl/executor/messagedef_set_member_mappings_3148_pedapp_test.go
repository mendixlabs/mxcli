// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3148 (mendixlabs/mxcli#2183): `alter message definition … set
// member X as 'New'` changed the definition and left every mapping built on it
// at the old names — CE5015 "There is no child mapping matching schema element"
// at build, with nothing named by check or exec, and writing a mapping back
// from its own describe was refused. The mappings now follow the member: each
// element's XmlPath, JsonPath and exposed name are recomputed the way the
// mapping builder derives them (messageDefPaths). A mapping on another
// definition is left alone.
const msgDef3148 = `mdl 1;
create module R3148;
create persistent entity R3148.Order (Name: String(200));
create persistent entity R3148.OrderLine (Code: String(200), Sequence: Integer);
create association R3148.OrderLine_Order from R3148.OrderLine to R3148.Order;
create message definition collection R3148.MD_Orders
{
  definition OrderMessage for R3148.Order as 'Order' { Name, R3148.OrderLine_Order/R3148.OrderLine as 'OrderLine' { Code, Sequence } },
  definition OtherMessage for R3148.Order as 'Order' { Name, R3148.OrderLine_Order/R3148.OrderLine as 'OrderLine' { Code, Sequence } }
};
create export mapping R3148.EXM_Order with message definition R3148.MD_Orders.OrderMessage
{
  R3148.Order {
    Name = Name,
    R3148.OrderLine_Order/R3148.OrderLine as OrderLine { Code = Code, Sequence = Sequence }
  }
};
create import mapping R3148.IMM_Order with message definition R3148.MD_Orders.OrderMessage
{
  create R3148.Order {
    Name = Name,
    create R3148.OrderLine_Order/R3148.OrderLine = OrderLine { Code = Code, Sequence = Sequence }
  }
};
create export mapping R3148.EXM_Other with message definition R3148.MD_Orders.OtherMessage
{
  R3148.Order {
    Name = Name,
    R3148.OrderLine_Order/R3148.OrderLine as OrderLine { Code = Code, Sequence = Sequence }
  }
};
`

func TestSetMessageMemberMovesMappingPaths_3148(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := afRun(t, exec, msgDef3148); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := afRun(t, exec, `alter message definition R3148.MD_Orders.OrderMessage set member Sequence in OrderLine as 'Position';
alter message definition R3148.MD_Orders.OrderMessage set member OrderLine as 'Lines';`); err != nil {
		t.Fatalf("alter: %v\n%s", err, out.String())
	}
	for _, want := range []string{"export mapping R3148.EXM_Order", "import mapping R3148.IMM_Order"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the alter does not name %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "EXM_Other") {
		t.Errorf("a mapping on another definition was touched:\n%s", out.String())
	}

	exm := describeOut(t, exec, "describe export mapping R3148.EXM_Order")
	if !strings.Contains(exm, "as Lines {") || !strings.Contains(exm, "Position = Sequence") {
		t.Errorf("export mapping still on the old member names:\n%s", exm)
	}
	imm := describeOut(t, exec, "describe import mapping R3148.IMM_Order")
	if !strings.Contains(imm, "= Lines {") || !strings.Contains(imm, "Sequence = Position") {
		t.Errorf("import mapping still on the old member names:\n%s", imm)
	}
	other := describeOut(t, exec, "describe export mapping R3148.EXM_Other")
	if !strings.Contains(other, "as OrderLine {") {
		t.Errorf("the other definition's mapping changed:\n%s", other)
	}

	// The describe of a followed mapping writes back as it stands.
	out.Reset()
	if err := afRun(t, exec, exm); err != nil {
		t.Errorf("writing the export mapping back from its describe: %v\n%s", err, out.String())
	}
}
