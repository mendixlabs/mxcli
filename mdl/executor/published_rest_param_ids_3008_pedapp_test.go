// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3008, second detail: after `drop operation`, "each operation's
// parameter gets the $ID of the parameter before it". A parameter's $ID is
// carried by its binding, so dropping one operation must leave the others'
// parameters with their own $IDs.
func TestAlterPublishedRestDropOperation_KeepsParameterIDs_3008(t *testing.T) {
	exec, out := openPedAppFixture(t)
	if err := afRun(t, exec, `create module Bug3008;
create microflow Bug3008.GetA ($id: String) returns String begin return $id; end;
create microflow Bug3008.GetB ($id: String) returns String begin return $id; end;
create microflow Bug3008.GetC ($id: String) returns String begin return $id; end;
create published rest service Bug3008.Svc (Path: 'rest/svc/v1') {
  resource 'r' {
    get 'a/{id}' microflow Bug3008.GetA;
    get 'b/{id}' microflow Bug3008.GetB;
    get 'c/{id}' microflow Bug3008.GetC;
  }
};`); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	before := paramIDsByMicroflow(t, exec)
	if len(before) != 3 {
		t.Fatalf("parameters before: %v", before)
	}
	if err := afRun(t, exec, `alter published rest service Bug3008.Svc drop operation get 'a/{id}' in resource 'r';`); err != nil {
		t.Fatalf("alter: %v\n%s", err, out.String())
	}
	after := paramIDsByMicroflow(t, exec)
	for _, mf := range []string{"Bug3008.GetB.id", "Bug3008.GetC.id"} {
		if after[mf] != before[mf] {
			t.Errorf("%s: $ID %s became %s", mf, before[mf], after[mf])
		}
	}
	if _, ok := after["Bug3008.GetA.id"]; ok {
		t.Error("the dropped operation's parameter is still there")
	}
}

// paramIDsByMicroflow maps each operation parameter of Bug3008.Svc to its $ID,
// by the microflow parameter it binds.
func paramIDsByMicroflow(t *testing.T, exec *Executor) map[string]string {
	t.Helper()
	ctx := exec.newExecContext(context.Background())
	all, err := ctx.Backend.ListPublishedRestServices()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, svc := range all {
		if svc.Name != "Svc" {
			continue
		}
		raw, err := ctx.Backend.GetRawUnitBytes(svc.ID)
		if err != nil {
			t.Fatal(err)
		}
		var d bson.D
		if err := bson.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		walkStoredDocs(d, func(el bson.D) {
			if afGet(el, "$Type") == "Rest$RestOperationParameter" {
				mf, _ := afGet(el, "MicroflowParameter").(string)
				out[mf] = afIDOf(afGet(el, "$ID"))
			}
		})
	}
	return out
}
