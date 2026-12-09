// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// Studio Pro's Dynamic base URL (ako/mxcli#2971): the service has a baseUrl
// parameter and each Send REST request sets it. Describe printed neither, so
// a re-executed describe made the base URL fixed and every call's mapping
// named a parameter that no longer exists (CE1613).
func TestDescribeRestClient_DynamicBaseURLRoundTrips_2971(t *testing.T) {
	for _, dynamic := range []bool{true, false} { // false: the control
		svc := &model.ConsumedRestService{Name: "Pets", BaseUrl: "https://api.petstoreapi.com/v1", BaseUrlDynamic: dynamic}
		ctx, buf := newMockCtx(t)
		assertNoError(t, outputConsumedRestServiceMDL(ctx, svc, "ConsumedRest"))
		out := buf.String()
		if dynamic && !strings.Contains(out, "BaseUrl: dynamic 'https://api.petstoreapi.com/v1',") {
			t.Errorf("dynamic base URL not described:\n%s", out)
		}
		stmt := findStmt[*ast.CreateRestClientStmt](t, reparse(t, out), out)
		if stmt.BaseUrl != svc.BaseUrl || stmt.BaseUrlDynamic != dynamic {
			t.Errorf("dynamic=%v: re-exec reads BaseUrl %q dynamic %v\n%s", dynamic, stmt.BaseUrl, stmt.BaseUrlDynamic, out)
		}
	}
}

func TestDescribeSendRestRequest_BaseURLMapping_2971(t *testing.T) {
	got := formatRestOperationCallAction(nil, &microflows.RestOperationCallAction{
		Operation: "ConsumedRest.PetstoreClient_2.getPet",
		BaseUrlParameterMapping: &microflows.RestParameterMapping{
			Parameter: "ConsumedRest.PetstoreClient_2.baseUrl", Value: "@ConsumedRest.PETSTORE_URL"},
		ParameterMappings: []*microflows.RestParameterMapping{
			{Parameter: "ConsumedRest.PetstoreClient_2.getPet._id", Value: "'7'"}},
	})
	if !strings.Contains(got, "with (baseUrl = @ConsumedRest.PETSTORE_URL, _id = '7')") {
		t.Errorf("base URL value not described:\n%s", got)
	}
}

func TestSendRestRequest_BaseURLParameter_2971(t *testing.T) {
	op := &model.RestClientOperation{Name: "getPet", Parameters: []*model.RestClientParameter{{Name: "_id"}}}
	params := []ast.SendRestParamDef{{Name: "baseUrl", Expression: "@ConsumedRest.PETSTORE_URL"}, {Name: "_id", Expression: "'7'"}}

	dyn := &model.ConsumedRestService{Name: "PetstoreClient_2", BaseUrlDynamic: true, Operations: []*model.RestClientOperation{op}}
	rest, m := splitBaseURLParameter(params, dyn, op, "ConsumedRest")
	if m == nil || m.Parameter != "ConsumedRest.PetstoreClient_2.baseUrl" || m.Value != "@ConsumedRest.PETSTORE_URL" {
		t.Errorf("dynamic service: mapping %+v", m)
	}
	if len(rest) != 1 || rest[0].Name != "_id" {
		t.Errorf("the other parameters stay: %+v", rest)
	}

	// Controls: a fixed service and an operation parameter named baseUrl
	// keep the parameter as an operation parameter, as before.
	fixed := &model.ConsumedRestService{Name: "PetstoreClient", Operations: []*model.RestClientOperation{op}}
	if rest, m := splitBaseURLParameter(params, fixed, op, "ConsumedRest"); m != nil || len(rest) != 2 {
		t.Errorf("fixed service: mapping %+v, params %+v", m, rest)
	}
	own := &model.RestClientOperation{Name: "x", QueryParameters: []*model.RestClientParameter{{Name: "baseUrl"}}}
	if rest, m := splitBaseURLParameter(params, dyn, own, "ConsumedRest"); m != nil || len(rest) != 2 {
		t.Errorf("operation's own baseUrl parameter: mapping %+v, params %+v", m, rest)
	}
}
