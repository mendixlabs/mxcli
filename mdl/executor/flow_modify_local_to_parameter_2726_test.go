// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#2726 (upstream mendixlabs/mxcli#2002): moving a local list to the
// caller — a parameter $SaleList of the list's type, and the `create list`
// that declared it removed — was refused by `create or modify microflow`
// (MDL-V1-REBUILD): "drop $SaleList: $SaleList is still used by: add $NewSale
// to $SaleList". The splice counted the stored producer's readers without
// seeing that the flow it writes has a parameter of that name, which is what
// those readers read. Any other parameter name spliced.
// runV1 executes src as a program, so its `mdl 1;` header applies: under mdl 0
// a refused splice falls back to rebuilding the flow and nothing is refused.
func runV1(t *testing.T, exec *Executor, src string) error {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	return exec.ExecuteProgram(prog)
}

func TestCreateOrModify_LocalVariableBecomesAParameter_2726(t *testing.T) {
	exec, _ := openPedAppFixture(t)
	if err := runV1(t, exec, `mdl 1;
create persistent entity FeedbackModule.Sale2726 (Code: String(200));
create microflow FeedbackModule.Sale2726_Create ()
begin
  $SaleList = create list of FeedbackModule.Sale2726;
  $NewSale = create FeedbackModule.Sale2726 (Code = 'A');
  add $NewSale to $SaleList;
  commit $SaleList;
end;`); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := runV1(t, exec, `mdl 1;
create or modify microflow FeedbackModule.Sale2726_Create (
  $SaleList: List of FeedbackModule.Sale2726
)
begin
  $NewSale = create FeedbackModule.Sale2726 (Code = 'A');
  add $NewSale to $SaleList;
end;`); err != nil {
		t.Fatalf("the local list moved to a parameter of the same name was refused: %v", err)
	}
	var buf bytes.Buffer
	exec.output = &buf
	if err := afRun(t, exec, "describe microflow FeedbackModule.Sale2726_Create;"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "$SaleList: List of FeedbackModule.Sale2726") || strings.Contains(out, "create list") {
		t.Errorf("the stored flow is not the declared one:\n%s", out)
	}

	// Control: renaming the parameter leaves the reader with no $SaleList,
	// and that is still refused.
	if err := runV1(t, exec, `mdl 1;
create or modify microflow FeedbackModule.Sale2726_Create (
  $Other: List of FeedbackModule.Sale2726
)
begin
  $NewSale = create FeedbackModule.Sale2726 (Code = 'A');
  add $NewSale to $SaleList;
end;`); err == nil {
		t.Error("a reader left without its variable was accepted")
	}
}
