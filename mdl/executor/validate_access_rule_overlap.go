// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// accessRuleOverlapRule is MDL-GRANT03 (ako/mxcli#2320): a role holds a rule
// with no XPath constraint on an entity and another one with a constraint.
//
// Access rules add up. A GRANT with a WHERE writes a rule of its own beside the
// role's existing rules — a rule is keyed by its roles and its constraint
// (#936) — so a constrained grant meant to narrow an unconstrained one leaves
// the unconstrained rule in place, and the role still reads every row. exec
// reported success, check passed and lint said nothing; only a diff showed it.
// The same holds the other way round: an unconstrained grant makes the role's
// constrained rules restrict nothing.
//
// It is a warning, not an error: a rule with a constraint beside one without is
// a valid model, and a role may hold both on purpose (a constraint granting
// write on its own rows beside a read on every row). The defect was saying
// nothing.
const accessRuleOverlapRule = "MDL-GRANT03"

// accessRuleOrigin says where a role's rule on an entity comes from, so the
// check without a project reports what the script does to itself and the check
// with one only what it does to the project's rules — each finding once.
type accessRuleOrigin int

const (
	ruleNone accessRuleOrigin = iota
	ruleStored
	ruleScript
)

// roleRules is what one role holds on one entity: an unconstrained rule and a
// constrained one, each by where it came from and with the rights it grants.
type roleRules struct {
	open, constrained             accessRuleOrigin
	openRights, constrainedRights accessRights
}

// accessRights is what a rule, or the rules of one kind, grant (ako/mxcli#2792):
// a constraint narrows only the rights the role does not also hold without it,
// so the overlap is reported only when the unconstrained rights cover the
// constrained ones. Member names are lower-cased, unqualified.
type accessRights struct {
	create, delete, readAll, writeAll bool
	read, write                       map[string]bool
}

func (a *accessRights) add(b accessRights) {
	a.create = a.create || b.create
	a.delete = a.delete || b.delete
	a.readAll = a.readAll || b.readAll
	a.writeAll = a.writeAll || b.writeAll
	for m := range b.read {
		a.addMember(&a.read, m)
	}
	for m := range b.write {
		a.addMember(&a.write, m)
	}
}

func (a *accessRights) addMember(set *map[string]bool, m string) {
	if *set == nil {
		*set = map[string]bool{}
	}
	(*set)[m] = true
}

// covers reports whether a grants everything b does. Write on a member implies
// read on it, as Mendix's ReadWrite does.
func (a accessRights) covers(b accessRights) bool {
	if (b.create && !a.create) || (b.delete && !a.delete) || (b.writeAll && !a.writeAll) {
		return false
	}
	if b.readAll && !a.readAll && !a.writeAll {
		return false
	}
	for m := range b.write {
		if !a.writeAll && !a.write[m] {
			return false
		}
	}
	for m := range b.read {
		if !a.readAll && !a.writeAll && !a.read[m] && !a.write[m] {
			return false
		}
	}
	return true
}

func accessMemberKey(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return strings.ToLower(strings.TrimSpace(name))
}

// grantRights is what a GRANT's rights list grants.
func grantRights(rights []ast.EntityAccessRight) accessRights {
	var r accessRights
	for _, x := range rights {
		switch x.Type {
		case ast.EntityAccessCreate:
			r.create = true
		case ast.EntityAccessDelete:
			r.delete = true
		case ast.EntityAccessReadAll:
			r.readAll = true
		case ast.EntityAccessWriteAll:
			r.writeAll = true
		case ast.EntityAccessReadMembers:
			for _, m := range x.Members {
				r.addMember(&r.read, accessMemberKey(m))
			}
		case ast.EntityAccessWriteMembers:
			for _, m := range x.Members {
				r.addMember(&r.write, accessMemberKey(m))
			}
		}
	}
	return r
}

// storedRuleRights is what a stored rule grants. A rule listing no members
// grants its default member rights on all of them; one that lists them grants
// "all" only when every listed member has that right.
func storedRuleRights(rule *domainmodel.AccessRule) accessRights {
	r := accessRights{create: rule.AllowCreate, delete: rule.AllowDelete}
	if len(rule.MemberAccesses) == 0 {
		switch rule.DefaultMemberAccessRights {
		case domainmodel.MemberAccessRightsReadWrite:
			r.readAll, r.writeAll = true, true
		case domainmodel.MemberAccessRightsReadOnly:
			r.readAll = true
		}
		return r
	}
	allRead, allWrite := true, true
	for _, ma := range rule.MemberAccesses {
		name := ma.AttributeName
		if name == "" {
			name = ma.AssociationName
		}
		switch ma.AccessRights {
		case domainmodel.MemberAccessRightsReadWrite:
			r.addMember(&r.write, accessMemberKey(name))
		case domainmodel.MemberAccessRightsReadOnly:
			r.addMember(&r.read, accessMemberKey(name))
			allWrite = false
		default:
			allRead, allWrite = false, false
		}
	}
	r.readAll, r.writeAll = allRead, allWrite
	return r
}

// storedAccessRules answers, for an entity, what each role holds in rules with
// no constraint and in rules with one; ok is false where the project cannot say
// (no project, or no such entity).
type storedAccessRules func(entity string) (open, constrained map[string]accessRights, ok bool)

// ValidateAccessRuleOverlap reports MDL-GRANT03 for the overlaps the script
// makes with itself. It needs no project.
func ValidateAccessRuleOverlap(prog *ast.Program) []linter.Violation {
	return accessRuleOverlaps(prog, nil)
}

// CheckAccessRuleOverlap reports MDL-GRANT03 for the overlaps the script makes
// with the rules the project already holds.
func (e *Executor) CheckAccessRuleOverlap(prog *ast.Program) []linter.Violation {
	if e == nil {
		return nil
	}
	ctx := e.newExecContext(context.Background())
	defer ctx.releaseCatalog()
	if !ctx.Connected() {
		return nil
	}
	return accessRuleOverlaps(prog, func(entity string) (map[string]accessRights, map[string]accessRights, bool) {
		e := lookupEntityForAccess(ctx, entity)
		if e == nil {
			return nil, nil, false
		}
		open, constrained := storedRightsByRole(e.AccessRules)
		return open, constrained, true
	})
}

// storedRightsByRole sums an entity's stored rules per role, unconstrained and
// constrained apart.
func storedRightsByRole(rules []*domainmodel.AccessRule) (open, constrained map[string]accessRights) {
	open, constrained = map[string]accessRights{}, map[string]accessRights{}
	for _, r := range rules {
		target := constrained
		if strings.TrimSpace(r.XPathConstraint) == "" {
			target = open
		}
		rights := storedRuleRights(r)
		for _, role := range r.ModuleRoleNames {
			cur := target[role]
			cur.add(rights)
			target[role] = cur
		}
	}
	return open, constrained
}

// accessRuleOverlaps walks the program in order, tracking per entity and role
// which rules are held and where they came from. stored is nil for the check
// without a project, which then reports script-made overlaps only; with it,
// only the overlaps a stored rule takes part in are reported.
func accessRuleOverlaps(prog *ast.Program, stored storedAccessRules) []linter.Violation {
	if prog == nil {
		return nil
	}
	state := map[string]map[string]*roleRules{}
	entityState := func(entity string) map[string]*roleRules {
		if m, ok := state[entity]; ok {
			return m
		}
		m := map[string]*roleRules{}
		if stored != nil {
			if open, constrained, ok := stored(entity); ok {
				for role, rights := range open {
					rr := m[role]
					if rr == nil {
						rr = &roleRules{}
						m[role] = rr
					}
					rr.open, rr.openRights = ruleStored, rights
				}
				for role, rights := range constrained {
					rr := m[role]
					if rr == nil {
						rr = &roleRules{}
						m[role] = rr
					}
					rr.constrained, rr.constrainedRights = ruleStored, rights
				}
			}
		}
		state[entity] = m
		return m
	}
	report := func(a, b accessRuleOrigin) bool {
		if stored == nil {
			return a == ruleScript && b == ruleScript
		}
		return a == ruleStored || b == ruleStored
	}

	var out []linter.Violation
	for i, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.GrantEntityAccessStmt:
			entity := s.Entity.String()
			m := entityState(entity)
			constrained := strings.TrimSpace(s.XPathConstraint) != ""
			rights := grantRights(s.Rights)
			var hit []string
			for _, r := range s.Roles {
				role := r.String()
				rr := m[role]
				if rr == nil {
					rr = &roleRules{}
					m[role] = rr
				}
				if constrained {
					if rr.open != ruleNone && report(rr.open, ruleScript) && rr.openRights.covers(rights) {
						hit = append(hit, role)
					}
					rr.constrained = ruleScript
					rr.constrainedRights.add(rights)
				} else {
					rr.openRights.add(rights)
					if rr.constrained != ruleNone && report(rr.constrained, ruleScript) && rr.openRights.covers(rr.constrainedRights) {
						hit = append(hit, role)
					}
					rr.open = ruleScript
				}
			}
			if len(hit) > 0 {
				out = append(out, accessRuleOverlapViolation(i+1, entity, hit, constrained))
			}
		case *ast.RevokeEntityAccessStmt:
			if len(s.Rights) > 0 {
				continue // a partial revoke changes rights, not which rules there are
			}
			m := entityState(s.Entity.String())
			for _, r := range s.Roles {
				delete(m, r.String())
			}
		case *ast.DropEntityStmt:
			state[s.Name.String()] = map[string]*roleRules{}
		}
	}
	return out
}

func accessRuleOverlapViolation(stmt int, entity string, roles []string, constrained bool) linter.Violation {
	sort.Strings(roles)
	who := strings.Join(roles, ", ")
	if constrained {
		return linter.Violation{
			RuleID:   accessRuleOverlapRule,
			Severity: linter.SeverityWarning,
			Message: fmt.Sprintf("statement %d: %s already has an access rule on %s with no constraint; access rules add up, "+
				"so this grant's where clause narrows nothing — the role still reaches every %s", stmt, who, entity, entity),
			Suggestion: fmt.Sprintf("To narrow the access, remove the unconstrained rule first: "+
				"`revoke all on entity %s from %s;` before this grant.", entity, who),
		}
	}
	return linter.Violation{
		RuleID:   accessRuleOverlapRule,
		Severity: linter.SeverityWarning,
		Message: fmt.Sprintf("statement %d: %s also has an access rule on %s with a constraint; access rules add up, "+
			"so with this unconstrained grant that constraint restricts nothing", stmt, who, entity),
		Suggestion: fmt.Sprintf("If the constraint is meant to limit the role, grant with the where clause instead, "+
			"after `revoke all on entity %s from %s;`.", entity, who),
	}
}

// lookupEntityForAccess is the stored entity Module.Name, or nil where the
// project has no such module or entity.
func lookupEntityForAccess(ctx *ExecContext, qn string) *domainmodel.Entity {
	mod, name, ok := strings.Cut(qn, ".")
	if !ok {
		return nil
	}
	module, err := findModule(ctx, mod)
	if err != nil || module == nil {
		return nil
	}
	dm, err := ctx.Backend.GetDomainModel(module.ID)
	if err != nil || dm == nil {
		return nil
	}
	return dm.FindEntityByName(name)
}
