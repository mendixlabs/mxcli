// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/model"
)

// TestCreatePublishedRestService_DefaultsServiceName is ako/mxcli#3070: a
// service created without ServiceName was written with an empty one, which
// mx check refuses as CE0339 (measured on 11.12.8). Studio Pro names a new
// service's ServiceName after the document, so an unstated one defaults to it;
// a stated one is written as given.
func TestCreatePublishedRestService_DefaultsServiceName(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"unstated", `create published rest service RestQ.PingApi (Path: 'rest/ping/v1', Version: '1.0.0') {
  resource 'ping' { get '' microflow RestQ.GetById; }
};`, "PingApi"},
		{"stated", `create published rest service RestQ.PingApi (Path: 'rest/ping/v1', ServiceName: 'Ping') {
  resource 'ping' { get '' microflow RestQ.GetById; }
};`, "Ping"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ctx, out := newPublishedRestFixture(t)
			assertNoError(t, execPublishedRest(t, ctx, tc.src))
			if f.created == nil {
				t.Fatalf("nothing created; output:\n%s", out)
			}
			if f.created.ServiceName != tc.want {
				t.Errorf("ServiceName = %q, want %q", f.created.ServiceName, tc.want)
			}
		})
	}
}

// TestCreateOrModifyPublishedRestService_KeepsServiceName is ako/mxcli#3070:
// create or modify without ServiceName cleared the stored one (CE0339), while
// every other unstated service property is carried. A stated one replaces it.
func TestCreateOrModifyPublishedRestService_KeepsServiceName(t *testing.T) {
	for _, tc := range []struct{ name, props, want string }{
		{"unstated", `Path: 'rest/orders/v1'`, "OrdersService"},
		{"stated", `Path: 'rest/orders/v1', ServiceName: 'Renamed'`, "Renamed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stored := &model.PublishedRestService{
				BaseElement: model.BaseElement{ID: nextID("prs")},
				Name:        "Orders",
				Path:        "rest/orders/v1",
				ServiceName: "OrdersService",
			}
			f, ctx, out := newPublishedRestFixture(t, stored)
			assertNoError(t, execPublishedRest(t, ctx, `create or modify published rest service RestQ.Orders (`+tc.props+`) {
  resource 'orders' { get '' microflow RestQ.GetById; }
};`))
			if f.updated == nil {
				t.Fatalf("nothing updated; output:\n%s", out)
			}
			if f.updated.ServiceName != tc.want {
				t.Errorf("ServiceName = %q, want %q", f.updated.ServiceName, tc.want)
			}
		})
	}
}
