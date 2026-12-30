// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"
	"testing"
)

// ako/mxcli#3380 (mendixlabs/mxcli#2280): a text parameter bound to
// `System.owner/Administration.Account/FullName` is stored with the
// specialization as the step's DestinationEntity, but DESCRIBE printed
// `System.owner/FullName`. Re-executed, that path resolved against System.User
// and mxbuild 11.18.0 failed CE1613 "The selected attribute
// 'System.User.FullName' no longer exists".
//
// describe keeps a step's DestinationEntity only when it is not an end of the
// association, and asked associationEndpoints, which searches the domain
// models. No domain model lists System.owner or System.changedBy (an entity
// carries them as flags), so the answer was "unknown" and the step was dropped.
func TestAssociationPathMDL_SystemOwnerSpecialization_3380(t *testing.T) {
	pb := specializationStepPB("MyFirstModule.Other")
	attrRef := func(attr, assoc, dest string) map[string]any {
		return map[string]any{
			"$Type":     "DomainModels$AttributeRef",
			"Attribute": attr,
			"EntityRef": map[string]any{
				"$Type": "DomainModels$IndirectEntityRef",
				"Steps": []any{map[string]any{
					"$Type":             "DomainModels$EntityRefStep",
					"Association":       assoc,
					"DestinationEntity": dest,
				}},
			},
		}
	}
	tests := []struct {
		name, attr, assoc, dest, want string
	}{
		{"owner cast to a specialization (the report)", "MyFirstModule.Account.FullName", "System.owner", "MyFirstModule.Account", "System.owner/MyFirstModule.Account/FullName"},
		{"changedBy cast to a specialization", "MyFirstModule.Account.FullName", "System.changedBy", "MyFirstModule.Account", "System.changedBy/MyFirstModule.Account/FullName"},
		{"owner arriving at System.User (control)", "System.User.Name", "System.owner", "System.User", "System.owner/Name"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := associationPathMDL(attrRef(tc.attr, tc.assoc, tc.dest), false, pb.associationHasEnd); got != tc.want {
				t.Errorf("associationPathMDL = %q, want %q", got, tc.want)
			}
		})
	}
}

// The check half of #3380: `System.owner/FullName` names an attribute
// System.User does not have, and mxbuild reports CE1613 for it. The path walk
// could not follow System.owner (no domain model lists it), so the binding
// went unjudged and check passed.
func TestCheckTemplateParamThroughSystemOwner_3380(t *testing.T) {
	const tmpl = `mdl 1;
create persistent entity MyFirstModule.Doc3380 (Title: String(100), Owner: AutoOwner);
create page MyFirstModule.Doc3380_Overview (Title: 'Docs', Layout: Atlas_Core.Atlas_Default) {
  gallery galDocs (DataSource: DATABASE MyFirstModule.Doc3380) {
    dynamictext textOwner (Content: 'By {1}', ContentParams: ({1} = %s))
  }
};`
	for _, tc := range []struct{ name, path, want string }{
		{"missing attribute (the report)", "System.owner/FullName", "System.User has no attribute FullName"},
		{"existing attribute (control)", "System.owner/Name", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			got := strings.Join(agreeCheck(t, exec, dir, fmt.Sprintf(tmpl, tc.path)), "\n")
			if tc.want == "" {
				if strings.Contains(got, "has no attribute") {
					t.Errorf("must not report a missing attribute for %s:\n%s", tc.path, got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("check must refuse %s with %q, reported:\n%s", tc.path, tc.want, got)
			}
		})
	}
}
