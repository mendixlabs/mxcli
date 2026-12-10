// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
)

// qualifiedMemberHint is appended to an "entity has no member(s)" refusal when a
// member the script names is qualified: the qualified form is for associations
// only, so the likeliest mistake is an attribute written Module.Attribute.
const qualifiedMemberHint = " (a qualified member names an association, Module.Association; an attribute is named bare)"

// resolveQualifiedAccessMembers rewrites each `Module.Association` in a GRANT or
// REVOKE member list to the bare association name the rule is built from.
//
// The member list took only a bare name, while everywhere else MDL names an
// association qualified (RoosterV2 FINDINGS S1). The qualification is checked,
// not stripped: assocRef maps each association the entity's rule carries to the
// name Mendix stores for it — the module that holds it, which for an inherited
// or both-owned cross-module association is not the entity's own module — and a
// qualifier that disagrees is refused, since dropping it would grant whatever
// association happens to share the bare name.
//
// A qualified name that matches no association is left as written, so the
// caller's own unknown-member refusal reports it with the spelling the script
// used. A name of three or more parts (`Module.Entity.Attribute`) is refused
// here: a member list names a member of the rule's own entity, never a path.
func resolveQualifiedAccessMembers(rights []ast.EntityAccessRight, entityQN string, assocRef map[string]string) ([]ast.EntityAccessRight, error) {
	out := make([]ast.EntityAccessRight, len(rights))
	for i, r := range rights {
		out[i] = r
		if r.Type != ast.EntityAccessReadMembers && r.Type != ast.EntityAccessWriteMembers {
			continue
		}
		members, err := resolveQualifiedMemberList(r.Members, entityQN, assocRef)
		if err != nil {
			return nil, err
		}
		out[i].Members = members
	}
	return out, nil
}

// resolveQualifiedMemberList is resolveQualifiedAccessMember over one list.
func resolveQualifiedMemberList(members []string, entityQN string, assocRef map[string]string) ([]string, error) {
	out := make([]string, len(members))
	for i, m := range members {
		r, err := resolveQualifiedAccessMember(m, entityQN, assocRef)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return out, nil
}

func resolveQualifiedAccessMember(m, entityQN string, assocRef map[string]string) (string, error) {
	if !strings.Contains(m, ".") {
		return m, nil
	}
	if p := qualifiedMemberShapeProblem(m); p != "" {
		return "", mdlerrors.NewValidationf("%s", p)
	}
	bare := m[strings.LastIndex(m, ".")+1:]
	ref, ok := assocRef[bare]
	if !ok {
		return m, nil
	}
	if !strings.EqualFold(ref, m) {
		return "", mdlerrors.NewValidationf(
			"%s is not an association of %s: its association %s is %s — an association is qualified by the module "+
				"that holds it (the FROM entity's); write %s, or %s bare",
			m, entityQN, bare, ref, ref, bare)
	}
	return bare, nil
}

// qualifiedMemberShapeProblem reports a member name that cannot name a member
// of any entity, whatever the project holds: one of three or more parts. "" when
// the shape is fine. Shared with the no-project check (MDL-SEC02).
func qualifiedMemberShapeProblem(m string) string {
	parts := strings.Split(m, ".")
	if len(parts) < 3 {
		return ""
	}
	last := parts[len(parts)-1]
	return fmt.Sprintf("member %s is a path, not a member name: an attribute is named bare (%s) and an association "+
		"as Module.Association", m, last)
}

// withQualifiedMemberHint appends qualifiedMemberHint when any unknown member
// is qualified.
func withQualifiedMemberHint(unknown []string) string {
	for _, u := range unknown {
		if strings.Contains(u, ".") {
			return qualifiedMemberHint
		}
	}
	return ""
}

// ruleAssociationRefs maps each association an entity's rule carries to its
// stored qualified name; an association of the entity's own shadows an
// inherited one of the same name, as accessRuleAssociations' callers do.
func ruleAssociationRefs(assocs []ruleAssociation) map[string]string {
	refs := map[string]string{}
	for _, a := range assocs {
		if _, taken := refs[a.Name]; taken && a.inherited {
			continue
		}
		refs[a.Name] = a.Ref
	}
	return refs
}
