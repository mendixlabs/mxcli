// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

// The DESCRIBE text of a published REST service must parse, whatever Studio
// Pro stored in it, or the service cannot be changed through create or modify.
//
//   - ako/mxcli#3054 (mendixlabs/mxcli#2125): a parameter description typed
//     with a line break in it. DESCRIBE prints it in a `--` comment and folded
//     only LF (now every break folds to ⏎, as #2166 does for flow notes), so a
//     bare CR ended the comment and the rest parsed as MDL —
//     "line 46:174 extraneous input 'An'". The operation summary was not
//     folded at all.
//   - ako/mxcli#3061 (mendixlabs/mxcli#2132): a HEAD operation, which DESCRIBE
//     prints as `head 'ping' microflow …;` and the grammar refused.
func describePRS(t *testing.T, svc *model.PublishedRestService) string {
	t.Helper()
	mod := mkModule("M")
	h := mkHierarchy(mod)
	svc.ID = nextID("prs")
	svc.ContainerID = mod.ID
	withContainer(h, svc.ContainerID, mod.ID)
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListPublishedRestServicesFunc: func() ([]*model.PublishedRestService, error) {
			return []*model.PublishedRestService{svc}, nil
		},
	}
	ctx, out := newMockCtx(t, withBackend(mb), withHierarchy(h))
	if err := describePublishedRestService(ctx, ast.QualifiedName{Module: "M", Name: svc.Name}); err != nil {
		t.Fatalf("describe: %v", err)
	}
	return out.String()
}

func TestDescribePublishedRestParses(t *testing.T) {
	cases := []struct {
		name string
		op   *model.PublishedRestOperation
		want string
	}{
		{"ParameterDescriptionWithCR", &model.PublishedRestOperation{
			HTTPMethod: "GET", Path: "{id}", Microflow: "M.PRS_Get",
			OperationParameters: []*model.PublishedRestOperationParameter{{
				Name: "id", ParameterType: "Path", MicroflowParameter: "M.PRS_Get.Id",
				Description: "The booking.\rAn id from the list call.\r\nRequired.\nAlways.",
			}},
		}, "description 'The booking.⏎An id from the list call.⏎Required.⏎Always.'"},
		{"SummaryWithLineBreaks", &model.PublishedRestOperation{
			HTTPMethod: "GET", Path: "", Microflow: "M.PRS_List", Summary: "Lists bookings.\r\nPaged.\rNewest first.",
		}, "-- Lists bookings.⏎Paged.⏎Newest first."},
		{"HeadOperation", &model.PublishedRestOperation{
			HTTPMethod: "HEAD", Path: "ping", Microflow: "M.PRS_Ping_Head",
		}, "head 'ping' microflow M.PRS_Ping_Head;"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &model.PublishedRestService{Name: "BookingApi", Path: "rest/booking/v1", Version: "1.0.0",
				Resources: []*model.PublishedRestResource{{Name: "bookings", Operations: []*model.PublishedRestOperation{c.op}}}}
			out := describePRS(t, svc)
			if !strings.Contains(out, c.want) {
				t.Errorf("describe lacks %q:\n%s", c.want, out)
			}
			prog, errs := visitor.Build(out)
			if len(errs) > 0 {
				t.Fatalf("describe output does not parse: %v\n%s", errs[0], out)
			}
			if c.op.HTTPMethod == "HEAD" {
				stmt := prog.Statements[0].(*ast.CreatePublishedRestServiceStmt)
				if got := stmt.Resources[0].Operations[0].HTTPMethod; got != "HEAD" {
					t.Errorf("parsed method = %q, want HEAD", got)
				}
			}
		})
	}
}
