// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// validateBusinessEventInheritedMembers reports a business event message
// attribute named like a member the message's entity inherits — from
// BusinessEvents.PublishedBusinessEvent or anything else up its generalization
// chain (mendixlabs/mxcli#1525, the reporter's `EventId`). The entity must
// declare one attribute per message attribute, an inherited attribute does not
// count, and it cannot redeclare one it inherits — so such a message can never be
// satisfied. Measured on mx 11.6.6 and 11.15.0 (blank apps, a stub
// PublishedBusinessEvent declaring EventId): mxbuild reports "The Business Events
// attribute 'EventId' is not present on the entity." on the service, after exec
// has written it; the same service with the attribute dropped is clean of it.
//
// The inherited members are read from the project (and from entities the script
// itself creates), never from a list kept here: the installed marketplace
// module decides what PublishedBusinessEvent declares. Where the chain cannot be
// read — the BusinessEvents module is not in the project, an ancestor does not
// resolve — nothing is reported for the part that could not be read.
//
// Matching ignores case: two members differing only in case are one member to
// Mendix.
func validateBusinessEventInheritedMembers(ctx *ExecContext, prog *ast.Program, sc *scriptContext) []error {
	if prog == nil || !ctx.Connected() {
		return nil
	}
	b, _ := ctx.Backend.(entityLookupBackend)

	var errs []error
	for i, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateBusinessEventServiceStmt)
		if !ok {
			continue
		}
		for _, msg := range s.Messages {
			if msg.Entity == "" || len(msg.Attributes) == 0 {
				continue
			}
			inherited := inheritedAttributeOwners(b, sc, msg.Entity)
			if len(inherited) == 0 {
				continue
			}
			for _, a := range msg.Attributes {
				owner, clash := inherited[strings.ToLower(a.Name)]
				if !clash {
					continue
				}
				errs = append(errs, mdlerrors.NewValidationf(
					"statement %d: business event service %s, message %s: attribute '%s' collides with "+
						"the member %s.%s that %s inherits — an inherited attribute does not count as the "+
						"entity's own, so mxbuild reports \"The Business Events attribute '%[4]s' is not present "+
						"on the entity\". Rename the message attribute and add it to the entity under that name",
					i+1, s.Name.String(), msg.MessageName, a.Name, owner, a.Name, msg.Entity))
			}
		}
	}
	return errs
}

// inheritedAttributeOwners maps each attribute an entity inherits (lower-cased)
// to the qualified name of the ancestor declaring it. The entity's own
// attributes are not included. Each ancestor is read from the script when the
// script creates it, otherwise from the project; the walk stops at the first
// one that resolves in neither.
func inheritedAttributeOwners(b entityLookupBackend, sc *scriptContext, entityQN string) map[string]string {
	out := map[string]string{}
	seen := map[string]bool{strings.ToLower(entityQN): true}
	parent, ok := entityParent(b, sc, entityQN)
	for ok && parent != "" && !seen[strings.ToLower(parent)] {
		seen[strings.ToLower(parent)] = true
		attrs, found := entityOwnAttributeNames(b, sc, parent)
		if !found {
			break
		}
		for _, name := range attrs {
			if _, dup := out[strings.ToLower(name)]; !dup {
				out[strings.ToLower(name)] = parent
			}
		}
		parent, ok = entityParent(b, sc, parent)
	}
	return out
}

// entityParent is the generalization of entityQN ("" for none); ok is false
// when the entity resolves in neither the script nor the project.
func entityParent(b entityLookupBackend, sc *scriptContext, entityQN string) (string, bool) {
	if sc != nil {
		if gen, declared := sc.entityGeneralizations[strings.ToLower(entityQN)]; declared {
			return gen, true
		}
	}
	if e, found := findEntityByQN(b, entityQN); found {
		return e.GeneralizationRef, true
	}
	return "", false
}

// entityOwnAttributeNames lists the attributes entityQN itself declares.
func entityOwnAttributeNames(b entityLookupBackend, sc *scriptContext, entityQN string) ([]string, bool) {
	if sc != nil {
		for qn, decl := range sc.entityDecls {
			if strings.EqualFold(qn, entityQN) {
				names := make([]string, 0, len(decl.Attributes))
				for _, a := range decl.Attributes {
					names = append(names, a.Name)
				}
				return names, true
			}
		}
	}
	e, found := findEntityByQN(b, entityQN)
	if !found {
		return nil, false
	}
	names := make([]string, 0, len(e.Attributes))
	for _, a := range e.Attributes {
		names = append(names, a.Name)
	}
	return names, true
}

// businessEventReservedAttributeRule names a message attribute the platform
// reserves for an entity member.
const businessEventReservedAttributeRule = "MDL-BE08"

// validateBusinessEventReservedAttributes (MDL-BE08) refuses a business event
// message attribute named with a word the Mendix platform reserves for an entity
// member (ako/mxcli#1407, mendixlabs/mxcli#1525). The message is satisfied only
// by an attribute of the same name on the publishing or consuming entity, and
// the entity cannot declare one with a reserved name (CE7247, MDL021) — so the
// service can never build. Measured on mx 11.17.0 with BusinessEvents 3.12.1: a
// message attribute `id` (the CloudEvent member the reporter collided with)
// passed check and exec, and mx check reported "The Business Events attribute
// 'id' is not present on the entity." The other CloudEvent member names
// (`source`, `specversion`, `datacontenttype`, `dataschema`, `time`, `data`),
// and `service`, `Event`, `EventType`, `EventId`, built clean as message and
// entity attributes, so they are not on any list here.
//
// The list is types.PlatformReservedWords, the one attributes (MDL021) and
// parameters (MDL-PARAM01) are held to. Case is ignored and quoting buys
// nothing: the platform checks the bare name.
func validateBusinessEventReservedAttributes(stmt ast.Statement) []linter.Violation {
	s, ok := stmt.(*ast.CreateBusinessEventServiceStmt)
	if !ok {
		return nil
	}
	var out []linter.Violation
	for _, msg := range s.Messages {
		for _, a := range msg.Attributes {
			name := strings.Trim(strings.TrimSpace(a.Name), `"`)
			if !types.IsPlatformReserved(name) {
				continue
			}
			out = append(out, linter.Violation{
				RuleID:   businessEventReservedAttributeRule,
				Severity: linter.SeverityError,
				Location: linter.Location{Module: s.Name.Module, DocumentType: "business event service", DocumentName: s.Name.Name},
				Message: fmt.Sprintf("business event service %s, message %s: attribute '%s' is a reserved word, "+
					"so no entity can declare it (CE7247) and mxbuild reports \"The Business Events attribute "+
					"'%[3]s' is not present on the entity.\"", s.Name.String(), msg.MessageName, name),
				Suggestion: fmt.Sprintf("rename the message attribute, e.g. %sValue, and give the entity an "+
					"attribute of that name. Quoting does not help: the platform checks the bare name.", name),
			})
		}
	}
	return out
}

// refuseBusinessEventReservedAttributes is the same verdict in the exec
// handler, so a script run with --no-check cannot write it.
func refuseBusinessEventReservedAttributes(stmt ast.Statement) error {
	if v := firstBlockingViolation(validateBusinessEventReservedAttributes(stmt)); v != nil {
		return mdlerrors.NewValidationf("%s — %s", v.Message, v.Suggestion)
	}
	return nil
}
