// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3008: Studio Pro binds a path parameter to a microflow parameter
// of another name — `{id}` to `$AccountID`, or to `$ID` (case only). Any
// change to one operation re-derived the parameters of every operation in
// the service, and the derivation turned each such binding into a query
// parameter named after the microflow parameter: the routes clients call
// broke, and mx check reported CE0352 on the untouched operations.
func boundPathService() *model.PublishedRestService {
	return &model.PublishedRestService{
		BaseElement: model.BaseElement{ID: nextID("prs")},
		Name:        "Orders",
		Path:        "rest/orders/v1",
		Resources: []*model.PublishedRestResource{
			{
				Name: "accounts",
				Operations: []*model.PublishedRestOperation{{
					HTTPMethod: "Get", Path: "accounts/{id}", Microflow: "RestQ.GetAccount", Commit: "No",
					OperationParameters: []*model.PublishedRestOperationParameter{
						{ID: "p-acc", Name: "id", ParameterType: "Path",
							MicroflowParameter: "RestQ.GetAccount.AccountID", DataType: "Integer"},
					},
				}},
			},
			{
				Name: "files",
				Operations: []*model.PublishedRestOperation{
					{
						HTTPMethod: "Get", Path: "font/{id}", Microflow: "RestQ.GetFile", Commit: "No",
						OperationParameters: []*model.PublishedRestOperationParameter{
							{ID: "p-font", Name: "id", ParameterType: "Path",
								MicroflowParameter: "RestQ.GetFile.ID", DataType: "String"},
						},
					},
					{
						HTTPMethod: "Get", Path: "status", Microflow: "RestQ.GetStatus", Commit: "No",
					},
				},
			},
		},
	}
}

func assertBindingsKept(t *testing.T, svc *model.PublishedRestService) {
	t.Helper()
	if svc == nil {
		t.Fatal("nothing written")
	}
	want := map[string]string{
		"accounts/{id}": "Path id:Integer->RestQ.GetAccount.AccountID",
		"font/{id}":     "Path id:String->RestQ.GetFile.ID",
	}
	for _, res := range svc.Resources {
		for _, op := range res.Operations {
			if w, ok := want[op.Path]; ok {
				if got := paramsString(op); got != w {
					t.Errorf("%s: parameters\n got %s\nwant %s", op.Path, got, w)
				}
				delete(want, op.Path)
			}
		}
	}
	for path := range want {
		t.Errorf("%s is gone", path)
	}
}

func TestAlterPublishedRestDropOperation_KeepsOtherPathBindings_3008(t *testing.T) {
	f, ctx, _ := newPublishedRestFixture(t, boundPathService())
	assertNoError(t, execPublishedRest(t, ctx, `alter published rest service RestQ.Orders
  drop operation get 'status' in resource 'files';`))
	assertBindingsKept(t, f.updated)
}

func TestAlterPublishedRestAddResource_KeepsOtherPathBindings_3008(t *testing.T) {
	f, ctx, _ := newPublishedRestFixture(t, boundPathService())
	assertNoError(t, execPublishedRest(t, ctx, `alter published rest service RestQ.Orders
  add resource 'ztest' { get 'thing/{id}' microflow RestQ.GetById; };`))
	assertBindingsKept(t, f.updated)
	// Control: a new operation still derives its path parameter by name.
	added := f.updated.Resources[2].Operations[0]
	if got, want := paramsString(added), "Path id:Integer->RestQ.GetById.id; Query verbose:Boolean->RestQ.GetById.verbose"; got != want {
		t.Errorf("added operation parameters:\n got %s\nwant %s", got, want)
	}
}

func TestCreateOrModifyPublishedRest_KeepsPathBindings_3008(t *testing.T) {
	f, ctx, _ := newPublishedRestFixture(t, boundPathService())
	assertNoError(t, execPublishedRest(t, ctx, `create or modify published rest service RestQ.Orders (Path: 'rest/orders/v1') {
  resource 'accounts' { get 'accounts/{id}' microflow RestQ.GetAccount commit No; }
  resource 'files' { get 'font/{id}' microflow RestQ.GetFile commit No; }
};`))
	assertBindingsKept(t, f.updated)
}

// A stored path parameter whose placeholder the path no longer has follows
// the derivation, as before.
func TestAlterPublishedRest_PathBindingFollowsAChangedPath_3008(t *testing.T) {
	svc := boundPathService()
	f, ctx, _ := newPublishedRestFixture(t, svc)
	assertNoError(t, execPublishedRest(t, ctx, `create or modify published rest service RestQ.Orders (Path: 'rest/orders/v1') {
  resource 'accounts' { get 'accounts/{AccountID}' microflow RestQ.GetAccount commit No; }
  resource 'files' { get 'font/{id}' microflow RestQ.GetFile commit No; }
};`))
	op := f.updated.Resources[0].Operations[0]
	if got, want := paramsString(op), "Path AccountID:Integer->RestQ.GetAccount.AccountID"; got != want {
		t.Errorf("parameters\n got %s\nwant %s", got, want)
	}
}

// A microflow parameter that shares a placeholder's name does not become a
// second path parameter for it when a stored binding already takes it.
func TestAlterPublishedRest_ClaimedPlaceholderGetsNoSecondPathParameter_3008(t *testing.T) {
	svc := boundPathService()
	svc.Resources[0].Operations[0].Microflow = "RestQ.GetAccountBoth"
	svc.Resources[0].Operations[0].OperationParameters = []*model.PublishedRestOperationParameter{
		{ID: "p-acc", Name: "id", ParameterType: "Path", MicroflowParameter: "RestQ.GetAccountBoth.AccountID", DataType: "Integer"},
		{ID: "p-q", Name: "id", ParameterType: "Query", MicroflowParameter: "RestQ.GetAccountBoth.id", DataType: "String"},
	}
	f, ctx, _ := newPublishedRestFixture(t, svc)
	assertNoError(t, execPublishedRest(t, ctx, `alter published rest service RestQ.Orders
  drop operation get 'status' in resource 'files';`))
	op := f.updated.Resources[0].Operations[0]
	if got, want := paramsString(op), "Path id:Integer->RestQ.GetAccountBoth.AccountID; Query id:String->RestQ.GetAccountBoth.id"; got != want {
		t.Errorf("parameters\n got %s\nwant %s", got, want)
	}
}
