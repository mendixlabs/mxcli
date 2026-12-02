// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/modelsdk/meta"
)

// viewSourceEntityErrors reports the entities a view entity's OQL reads from —
// FROM, JOIN and the end of an association-path join — that neither the
// project nor the script has (mendixlabs/mxcli#1472). Before, an unknown
// source only made its columns infer no type, and an untyped column is
// skipped, so `from Administration.NoSuchEntity as a` passed check, exec wrote
// it, and mxbuild (11.13.0) answered CE0174 "Error(s) in OQL query: Cannot
// resolve object name 'Administration.NoSuchEntity'".
//
// The sources are read by extractAliasMap, the same reading the type inference
// uses. Could-not-establish is silence: a module the script creates, a module a
// bulk external-entity import fills, a backend that lists no entities, and a
// System entity the metadata does not list.
func viewSourceEntityErrors(ctx *ExecContext, oql string, sc *scriptContext) []string {
	sources := map[string]bool{}
	for _, qn := range extractAliasMap(oql) {
		sources[qn] = true
	}
	if len(sources) == 0 {
		return nil
	}
	var known map[string]bool
	lowerKnown := map[string]bool{}
	var missing []string
	for qn := range sources {
		mod, name, ok := strings.Cut(qn, ".")
		if !ok || mod == "" || name == "" {
			continue
		}
		if sc.modules[mod] || sc.externalEntityModules[mod] || sc.entities[qn] || sc.indirectEntities[qn] {
			continue
		}
		if strings.EqualFold(mod, systemModuleName) {
			if len(meta.SystemEntities) == 0 {
				continue
			}
			if !isSystemEntityName(name) {
				missing = append(missing, qn)
			}
			continue
		}
		if known == nil {
			known = buildEntityQualifiedNames(ctx)
			for k := range known {
				lowerKnown[strings.ToLower(k)] = true
			}
		}
		if len(known) == 0 {
			return nil // a backend that lists none cannot say one is missing
		}
		if !lowerKnown[strings.ToLower(qn)] {
			missing = append(missing, qn)
		}
	}
	sort.Strings(missing)
	var out []string
	for _, qn := range missing {
		out = append(out, fmt.Sprintf("the query reads from %s, which does not exist — mxbuild reports "+
			"CE0174 \"Error(s) in OQL query: Cannot resolve object name '%s'\"", qn, qn))
	}
	return out
}

// isSystemEntityName reports whether System declares an entity of that name
// (runtime-only rows included: this only decides whether to stay silent).
func isSystemEntityName(name string) bool {
	for _, e := range meta.SystemEntities {
		if strings.EqualFold(e.Name, name) {
			return true
		}
	}
	return false
}

// oqlAliasMember is `alias.Member` outside quotes: a member read through a
// source alias, not followed by another step.
var oqlAliasMember = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)\b`)

// viewSourceAttributeErrors reports a member read through a source alias that
// the source entity does not have (check-gap f117). Measured on MxBuild
// 11.16.1: `select i.Nope as N from Sp.Item as i` is CE0174 "Error(s) in OQL
// query: The path 'i.Nope' does not resolve to a column or association. -
// Cannot resolve attribute 'Nope' in entity 'Sp.Item'." Only `alias.Name` is
// judged: a qualified step, a path through an association, ID and a member the
// resolver cannot establish are silence.
func viewSourceAttributeErrors(ctx *ExecContext, oql string, sc *scriptContext) []string {
	aliases := extractAliasMap(oql)
	if len(aliases) == 0 {
		return nil
	}
	masked := maskOQLQuotedText(oql)
	refs := newFlowMemberRefs(ctx, sc)
	seen := map[string]bool{}
	var out []string
	for _, m := range oqlAliasMember.FindAllStringSubmatchIndex(masked, -1) {
		alias, name := masked[m[2]:m[3]], masked[m[4]:m[5]]
		entityQN, ok := aliases[alias]
		if !ok || strings.EqualFold(name, "ID") {
			continue
		}
		if m[2] > 0 && (masked[m[2]-1] == '.' || masked[m[2]-1] == '/') {
			continue // not the first step
		}
		if m[5] < len(masked) && (masked[m[5]] == '.' || masked[m[5]] == '/') {
			continue // a qualified or longer path
		}
		if res, _ := refs.member(entityQN, name, true); res != memberMissing {
			continue
		}
		if key := alias + "." + name; !seen[key] {
			seen[key] = true
			out = append(out, fmt.Sprintf("the query reads %s.%s, but %s has no attribute %s — mxbuild reports CE0174 "+
				"\"Error(s) in OQL query: The path '%s.%s' does not resolve to a column or association.\"",
				alias, name, entityQN, name, alias, name))
		}
	}
	return out
}

// maskOQLQuotedText blanks the text inside quotes, keeping offsets, so a
// string literal is not read as a path.
func maskOQLQuotedText(s string) string {
	b := []byte(s)
	for i := 0; i < len(b); i++ {
		if c := b[i]; c == '\'' || c == '"' {
			for i++; i < len(b) && b[i] != c; i++ {
				b[i] = ' '
			}
		}
	}
	return string(b)
}
