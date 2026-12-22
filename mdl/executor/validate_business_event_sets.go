// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
)

// validateBusinessEventModule is MDL-BE05 for a PUBLISHED business event
// service (check-gap f189): the consumer half lives in
// businessEventsModuleErrors. Unlike a consumer, mxbuild refuses this one —
// measured on 11.16.1, a published service in a project without the module
// reports "We couldn't find the Mendix Business Events module in your app."
// MxBuild finds the module by name: an empty module named BusinessEvents gets a
// different error instead. A project whose modules cannot be listed is not
// judged.
func validateBusinessEventModule(ctx *ExecContext, prog *ast.Program, sc *scriptContext) []error {
	if prog == nil || ctx == nil || !ctx.Connected() {
		return nil
	}
	if sc != nil && sc.modules[businessEventsModule] {
		return nil
	}
	var errs []error
	for i, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateBusinessEventServiceStmt)
		if !ok || s.IsConsumer() || len(s.Messages) == 0 {
			continue
		}
		if errs == nil {
			mods, err := ctx.Backend.ListModules()
			if err != nil || len(mods) == 0 {
				return nil // cannot tell
			}
			for _, m := range mods {
				if m != nil && strings.EqualFold(m.Name, businessEventsModule) {
					return nil
				}
			}
		}
		errs = append(errs, mdlerrors.NewValidationf(
			"statement %d: business event service %s: %s: the %s module is not in this project, and mxbuild refuses a "+
				"published service without it (\"We couldn't find the Mendix Business Events module in your app.\"). "+
				"Import Business Events from the Mendix Marketplace",
			i+1, s.Name.String(), beModulePresentRule, businessEventsModule))
	}
	return errs
}

// validateBusinessEventAttributeSets reports a message whose attributes and its
// entity's own attributes differ (check-gap f190). Measured on MxBuild
// 11.16.1, for a publishing entity, a subscribing entity, and both entities of
// a message the service publishes and subscribes to:
//
//	message attribute the entity does not declare   "The Business Events attribute 'Note' is not present on the entity."
//	entity attribute the message does not have      "The attribute 'Extra' is not defined in the Business Event."
//	the same name in another letter case            both of the above — the match is exact
//
// Inherited attributes are not the entity's own and take no part; a message
// attribute named like one is MDL's inherited-member rule's to report. An
// entity the script also alters is not judged, since an added attribute may
// close the difference.
func validateBusinessEventAttributeSets(ctx *ExecContext, prog *ast.Program, sc *scriptContext) []error {
	if prog == nil || ctx == nil || !ctx.Connected() {
		return nil
	}
	b, _ := ctx.Backend.(entityLookupBackend)
	altered := map[string]bool{}
	for _, stmt := range prog.Statements {
		if a, ok := stmt.(*ast.AlterEntityStmt); ok {
			altered[strings.ToLower(a.Name.String())] = true
		}
	}
	var errs []error
	for i, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateBusinessEventServiceStmt)
		if !ok || s.IsConsumer() {
			continue
		}
		for _, msg := range s.Messages {
			entities := []string{msg.Entity}
			if msg.PublishAndSubscribe && msg.SubscribeEntity != "" {
				entities = append(entities, msg.SubscribeEntity)
			}
			for _, entity := range entities {
				if entity == "" || altered[strings.ToLower(entity)] {
					continue
				}
				own, found := entityOwnAttributeNames(b, sc, entity)
				if !found {
					continue
				}
				inherited := inheritedAttributeOwners(b, sc, entity)
				ownSet := map[string]bool{}
				for _, n := range own {
					ownSet[n] = true
				}
				msgSet := map[string]bool{}
				var missing, extra []string
				for _, a := range msg.Attributes {
					msgSet[a.Name] = true
					if _, inh := inherited[strings.ToLower(a.Name)]; inh {
						continue
					}
					if !ownSet[a.Name] {
						missing = append(missing, a.Name)
					}
				}
				for _, n := range own {
					if !msgSet[n] {
						extra = append(extra, n)
					}
				}
				sort.Strings(extra)
				if len(missing) == 0 && len(extra) == 0 {
					continue
				}
				var parts []string
				if len(missing) > 0 {
					parts = append(parts, "the message has '"+strings.Join(missing, "', '")+"', which "+entity+
						" does not declare (\"The Business Events attribute '"+missing[0]+"' is not present on the entity.\")")
				}
				if len(extra) > 0 {
					parts = append(parts, entity+" declares '"+strings.Join(extra, "', '")+"', which the message does not have "+
						"(\"The attribute '"+extra[0]+"' is not defined in the Business Event.\")")
				}
				errs = append(errs, mdlerrors.NewValidationf(
					"statement %d: business event service %s, message %s: %s — mxbuild refuses the service; the entity's own "+
						"attributes and the message's must be the same names, letter case included",
					i+1, s.Name.String(), msg.MessageName, strings.Join(parts, ", and ")))
			}
		}
	}
	return errs
}
