// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// A published OData service MxBuild 11.16.1 rejects (check-gap sweep 7, f151
// f152 f153). Measured there, one service per case:
//
//	a non-persistent entity, ReadMode source or left out   CE6603 "Action 'Read from database' is not
//	                                                       supported, because the entity is non-persistable."
//	the same, ReadMode microflow …                         clean
//	a non-persistent entity, Insert/Update/DeleteMode source
//	                                                       CE6589 "Action 'Write to database' is not supported …"
//	one entity published twice (any set names)             CE0304 "Entity '…' is already published in this
//	                                                       service." (+ CE7035 the same exposed name)
//	two published entities with one set name               CE7036 "A published entity with the same exposed set
//	                                                       name already exists."
//	an exposed member the entity does not have             CE1613; an inherited attribute or an association
//	                                                       of it is clean, from either end and across modules
//	                                                       (bug-tests/1335)
//
// Run in the reference pass: persistability and members need the script and the
// project. Anything neither can establish is silence.
func odataPublishErrors(ctx *ExecContext, sc *scriptContext, s *ast.CreateODataServiceStmt) []string {
	var errs []string
	refs := newFlowMemberRefs(ctx, sc)
	// The script's associations, which a flow walk would declare as it passes
	// them: an exposed association the script creates is a member.
	if sc != nil {
		for k, v := range sc.associationShapes {
			refs.declared[k] = v
		}
		refs.merged = nil
	}
	entities := map[string]bool{}
	sets := map[string]string{}
	for _, e := range s.Entities {
		if e == nil || e.Entity.Name == "" {
			continue
		}
		qn := e.Entity.String()
		where := fmt.Sprintf("publish entity %s as '%s'", qn, e.ExposedName)
		if entities[strings.ToLower(qn)] {
			errs = append(errs, fmt.Sprintf("%s: %s is already published in this service — mxbuild reports CE0304 \"Entity '%s' "+
				"is already published in this service.\" (publish it once, with every member it needs)", where, qn, qn))
		}
		entities[strings.ToLower(qn)] = true
		if set := e.ExposedName; set != "" {
			if other, dup := sets[set]; dup && !strings.EqualFold(other, qn) {
				errs = append(errs, fmt.Sprintf("%s: the set name '%s' is also %s's — mxbuild reports CE7036 \"A published "+
					"entity with the same exposed set name already exists.\" (give each published entity its own set name)",
					where, set, other))
			}
			if _, dup := sets[set]; !dup {
				sets[set] = qn
			}
		}
		if nonPersistentEntity(ctx, sc, qn) {
			if mode := strings.ToLower(strings.TrimSpace(e.ReadMode)); mode == "" || mode == "source" {
				errs = append(errs, fmt.Sprintf("%s: %s is non-persistent, so it cannot be read from the database — mxbuild reports "+
					"CE6603 \"Action 'Read from database' is not supported, because the entity is non-persistable.\" "+
					"(back it with a read microflow: `ReadMode: microflow Module.Read…`)", where, qn))
			}
			for _, m := range []struct{ name, mode string }{{"InsertMode", e.InsertMode}, {"UpdateMode", e.UpdateMode}, {"DeleteMode", e.DeleteMode}} {
				if strings.EqualFold(strings.TrimSpace(m.mode), "source") {
					errs = append(errs, fmt.Sprintf("%s: %s is non-persistent, so %s source cannot write it to the database — "+
						"mxbuild reports CE6589 \"Action 'Write to database' is not supported, because this is a non-persistable "+
						"entity.\" (use a microflow or not_supported)", where, qn, m.name))
				}
			}
		}
		for _, m := range e.Members {
			if m == nil || m.Name == "" || strings.Contains(m.Name, ".") {
				continue
			}
			if res, _ := refs.member(qn, m.Name, true); res == memberMissing && !associationNamedAnywhere(refs, m.Name) {
				errs = append(errs, missingMemberRefusal(where+" expose "+m.Name, qn, m.Name, refs.nearMembers(qn)))
			}
		}
	}
	return errs
}

// associationNamedAnywhere reports an association of this short name in any
// module, the script's or the project's. An exposed association can sit at
// either end and in another module than the entity (bug-tests/1335, which
// builds clean), so a name the resolver cannot place in the entity's own module
// is only reported when no association of that name exists at all.
func associationNamedAnywhere(refs *flowMemberRefs, name string) bool {
	suffix := "." + strings.ToLower(name)
	for qn := range refs.catalog().shapes {
		if strings.HasSuffix(qn, suffix) {
			return true
		}
	}
	return false
}
