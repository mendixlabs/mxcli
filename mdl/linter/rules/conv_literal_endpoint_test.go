// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2953: a REST location written into the model as a literal cannot
// be changed per environment. `report configuration` lists it; CONV027 puts
// it in the lint gate.

func restCall(id, template string, params ...string) *microflows.ActionActivity {
	return activityWithID(id, &microflows.RestCallAction{HttpConfiguration: &microflows.HttpConfiguration{
		LocationTemplate: template, LocationParams: params,
	}})
}

func TestLiteralEndpoint_RestCallActions(t *testing.T) {
	r := NewLiteralEndpointRule()
	for _, tc := range []struct {
		name     string
		call     *microflows.ActionActivity
		severity linter.Severity
		want     string
	}{
		{"localhost", restCall("c", "http://localhost:8080/orders"), linter.SeverityWarning, "localhost"},
		{"test host", restCall("c", "https://staging.partner.com/api/{1}", "$Id"), linter.SeverityWarning, "a test host"},
		{"literal in the placeholder", restCall("c", "{1}", "'http://192.168.1.4/api'"), linter.SeverityWarning, "a private address"},
		{"external host", restCall("c", "https://api.partner.com/v1"), linter.SeverityInfo, "an external host"},
		{"constant (control)", restCall("c", "{1}", "@Sales.ApiBaseUrl + '/orders'"), 0, ""},
		{"variable (control)", restCall("c", "{1}", "$Url"), 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := r.scanMicroflow(testMicroflow(), &microflows.MicroflowObjectCollection{
				Objects: []microflows.MicroflowObject{tc.call}})
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no finding, got %q", got[0].Message)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want 1 finding, got %d", len(got))
			}
			if got[0].RuleID != "CONV027" || got[0].Severity != tc.severity {
				t.Errorf("got %s/%v, want CONV027/%v", got[0].RuleID, got[0].Severity, tc.severity)
			}
			if !strings.Contains(got[0].Message, tc.want) {
				t.Errorf("message %q lacks %q", got[0].Message, tc.want)
			}
		})
	}
}

// A REST call inside a loop is found too.
func TestLiteralEndpoint_InLoop(t *testing.T) {
	loop := &microflows.LoopedActivity{ObjectCollection: &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{restCall("c", "http://localhost/x")}}}
	got := NewLiteralEndpointRule().scanMicroflow(testMicroflow(), &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{loop}})
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d", len(got))
	}
}

func TestLiteralEndpoint_RestClients(t *testing.T) {
	r := NewLiteralEndpointRule()
	if got := r.client(linter.RestClient{QualifiedName: "Sales.PartnerApi", ModuleName: "Sales", BaseUrl: "http://localhost:8080"}); got == nil ||
		got.Severity != linter.SeverityWarning || !strings.Contains(got.Message, "Sales.PartnerApi") {
		t.Errorf("literal localhost base URL: %+v", got)
	}
	if got := r.client(linter.RestClient{QualifiedName: "Sales.PartnerApi", BaseUrl: "https://api.partner.com", BaseUrlConstant: "Sales.ApiBaseUrl"}); got != nil {
		t.Errorf("base URL from a constant was reported: %q", got.Message)
	}
	// Dynamic in Studio Pro's Base URL dialog: each call sets the base URL,
	// so the literal is not what runs (ako/mxcli#2971).
	if got := r.client(linter.RestClient{QualifiedName: "Sales.PartnerApi", BaseUrl: "https://api.partner.com", BaseUrlDynamic: true}); got != nil {
		t.Errorf("a dynamic base URL is configurable per call, got %+v", got)
	}
}
