// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#1407 (mendixlabs/mxcli#1525): a message attribute named `id` — the
// CloudEvent member the reporter collided with — passed check and exec, and mx
// check 11.17.0 (BusinessEvents 3.12.1) reported "The Business Events attribute
// 'id' is not present on the entity." The entity cannot declare it: `id` is a
// platform-reserved attribute name (CE7247, MDL021), so the message can never be
// satisfied. The other CloudEvent member names (source, specversion, time, data,
// datacontenttype, dataschema, …) and `EventId` measured clean there.
func TestBusinessEventReservedAttributeNames_1407(t *testing.T) {
	cases := []struct {
		name, attrs, want string
	}{
		{"id, the CloudEvent member", `id: Long`, "attribute 'id'"},
		{"any case, quoted", `"ID": Long`, "attribute 'ID'"},
		{"Type", `Ref: Long, Type: String(200)`, "attribute 'Type'"},
		{"GUID", `GUID: String`, "attribute 'GUID'"},
		// Controls: measured clean on mx 11.17.0.
		{"EventId", `EventId: Long`, ""},
		{"other CloudEvent members", `source: String, specversion: String, time: DateTime, data: String, datacontenttype: String`, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "mdl 1;\ncreate business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {\n" +
				"  message Msg (" + c.attrs + ") { publish (Entity: M.PBE_Msg); };\n};"
			prog, errs := visitor.Build(src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs[0])
			}
			var got []linter.Violation
			for _, v := range ValidateProgram(prog, "") {
				if v.RuleID == "MDL-BE08" {
					got = append(got, v)
				}
			}
			if c.want == "" {
				if len(got) != 0 {
					t.Errorf("control must pass, got %v", got[0].Message)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want one MDL-BE08, got %d: %v", len(got), got)
			}
			if got[0].Severity != linter.SeverityError || !strings.Contains(got[0].Message, c.want) ||
				!strings.Contains(got[0].Message, "not present on the entity") {
				t.Errorf("want an error naming %q and mxbuild's wording, got %s: %s", c.want, got[0].Severity, got[0].Message)
			}
			if !strings.Contains(got[0].Suggestion, "rename") {
				t.Errorf("want a rename suggestion, got %q", got[0].Suggestion)
			}
		})
	}
}

// exec refuses it too, so --no-check cannot write a service that never builds.
func TestBusinessEventReservedAttributeExecRefuses_1407(t *testing.T) {
	stmt := parseBusinessEventService2490(t, `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message Msg (id: Long) { publish (Entity: M.PBE_Msg); };
};`)
	mod := mkModule("M")
	h := mkHierarchy(mod)
	written := false
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		CreateBusinessEventServiceFunc: func(*model.BusinessEventService) error {
			written = true
			return nil
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	err := createBusinessEventService(ctx, stmt)
	if err == nil || !strings.Contains(err.Error(), "attribute 'id'") {
		t.Fatalf("want exec to refuse attribute 'id', got %v", err)
	}
	if written {
		t.Error("the service was written")
	}
}
