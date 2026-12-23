// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/modelsdk/meta"
)

// OQLQueryReferenceErrors resolves the entities and attributes a standalone OQL
// query names — a test's @verify — against the connected project and the
// entities prog declares. It is the view entity's resolution
// (viewSourceEntityErrors, viewSourceAttributeErrors) applied to a query that
// is not a view's, plus the bare attribute names a single-source query may use:
// `from Sudoku.Cell where Value = 0`. A @verify is sent to the running app
// as written, and an unknown name there is reported as an ERROR at run time,
// so check reports it while it is still a typo (follow-up to ako/mxcli#3088).
//
// Could-not-establish is silence, as for the view: a module the script
// creates, a backend that lists no entities, a member whose entity cannot be
// read, and any bare name in a query with more than one source.
func (e *Executor) OQLQueryReferenceErrors(prog *ast.Program, oql string) []string {
	defer e.CacheUnitReads()()
	ctx := e.newExecContext(context.Background())
	defer ctx.releaseCatalog()
	if !ctx.Connected() {
		return nil
	}
	sc := newScriptContext()
	if prog != nil {
		sc.collectDefinitions(prog)
		sc.collectBulkImportEntities(ctx, prog)
	}
	return oqlQueryReferenceErrors(ctx, oql, sc)
}

// oqlQueryReferenceErrors is OQLQueryReferenceErrors over a script context.
func oqlQueryReferenceErrors(ctx *ExecContext, oql string, sc *scriptContext) []string {
	oql = stripOQLComments(oql)
	masked := maskOQLStringsAndTokens(oql)
	sources := oqlQuerySources(oql, masked)
	if len(sources.qns) == 0 {
		return nil
	}

	var out []string
	missing := missingSourceEntities(ctx, sources.qns, sc)
	for _, qn := range missing {
		out = append(out, fmt.Sprintf("the query reads from %s, which does not exist", qn))
	}
	if len(missing) > 0 {
		// A member of a missing entity is not a second finding.
		return out
	}

	refs := newFlowMemberRefs(ctx, sc)
	model := systemAwareMemberModel{scriptMemberModel{refs}}
	missingMember := func(entityQN, name string) bool {
		if isOQLSystemMemberName(name) {
			return false
		}
		res, _ := memberVerdictOver(model, entityQN, name, true)
		return res == memberMissing
	}

	for _, m := range oqlAliasMemberMisses(oql, sources.aliases, missingMember) {
		out = append(out, fmt.Sprintf("the query reads %s.%s, but %s has no attribute or association %s",
			m.alias, m.name, m.entity, m.name))
	}

	// A bare name belongs to the one source there is. With a JOIN or a
	// subquery it could belong to either, and which one is the runtime's
	// call, not a guess to refuse on.
	if sources.keywords == 1 && len(sources.qns) == 1 {
		entity := sources.qns[0]
		seen := map[string]bool{}
		for _, name := range oqlBareNames(masked, sources.aliases) {
			if seen[name] || !missingMember(entity, name) {
				continue
			}
			seen[name] = true
			out = append(out, fmt.Sprintf("the query reads %s, but %s has no attribute or association %s",
				name, entity, name))
		}
	}
	return out
}

// oqlSources is what a query reads from.
type oqlSources struct {
	qns      []string          // the entities, sorted, each once
	aliases  map[string]string // alias -> entity
	keywords int               // FROM and JOIN keywords, subqueries' included
}

var (
	oqlSourceRe  = regexp.MustCompile(`(?i)\b(?:from|join)\s+(` + oqlIdent + `\.` + oqlIdent + `)(?:\s+(?:as\s+)?([A-Za-z_]\w*))?`)
	oqlSourceKwR = regexp.MustCompile(`(?i)\b(?:from|join)\b`)
)

// oqlQuerySources reads a query's sources: every `from`/`join` entity,
// aliased or not (extractAliasMap reads only aliased ones, which a view's
// always are and a @verify's mostly are not), and the end of an
// association-path join. The keyword count is read from masked, the query
// with its string literals blanked.
func oqlQuerySources(oql, masked string) oqlSources {
	s := oqlSources{aliases: extractAliasMap(oql)}
	set := map[string]bool{}
	for _, qn := range s.aliases {
		set[qn] = true
	}
	for _, m := range oqlSourceRe.FindAllStringSubmatchIndex(masked, -1) {
		// Read the name from the original: masking blanks a quoted identifier.
		qn := unquoteQualifiedOQLName(oql[m[2]:m[3]])
		set[qn] = true
		if m[4] >= 0 {
			if alias := masked[m[4]:m[5]]; !oqlKeywords[strings.ToLower(alias)] {
				s.aliases[alias] = qn
			}
		}
	}
	// extractAliasMap reads `from Mod.E where` as an alias "where"; it names
	// nothing, and a bare name must never be taken for it.
	for alias := range s.aliases {
		if oqlKeywords[strings.ToLower(alias)] {
			delete(s.aliases, alias)
		}
	}
	for qn := range set {
		s.qns = append(s.qns, qn)
	}
	sort.Strings(s.qns)
	s.keywords = len(oqlSourceKwR.FindAllStringIndex(masked, -1))
	return s
}

// missingSourceEntities returns the entities among qns that neither the project
// nor the script has. viewSourceEntityErrors' resolution, and its silences.
func missingSourceEntities(ctx *ExecContext, qns []string, sc *scriptContext) []string {
	var known map[string]bool
	lowerKnown := map[string]bool{}
	var missing []string
	for _, qn := range qns {
		mod, name, ok := strings.Cut(qn, ".")
		if !ok || mod == "" || name == "" {
			continue
		}
		// A module the script creates holds the entities the script declares in
		// it, and the project's if it already existed — both answered below. A
		// renamed module, or a script that runs another, could hold others
		// (check-gap sweep 10 f213: before, any script-created module was
		// silence, so the common one-script case was never checked).
		if sc.opaqueScript || sc.renamedModules[mod] || sc.externalEntityModules[mod] || sc.entities[qn] || sc.indirectEntities[qn] {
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
	return missing
}

// oqlMemberMiss is a member read through an alias that its entity lacks.
type oqlMemberMiss struct{ alias, name, entity string }

// oqlAliasMemberMisses finds `alias.Member` reads whose member missing says
// the alias's entity does not have. Only `alias.Name` is judged: a qualified
// step, a path through an association and ID are silence.
func oqlAliasMemberMisses(oql string, aliases map[string]string, missing func(entityQN, name string) bool) []oqlMemberMiss {
	if len(aliases) == 0 {
		return nil
	}
	masked := maskOQLQuotedText(oql)
	seen := map[string]bool{}
	var out []oqlMemberMiss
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
		if !missing(entityQN, name) {
			continue
		}
		if key := alias + "." + name; !seen[key] {
			seen[key] = true
			out = append(out, oqlMemberMiss{alias: alias, name: name, entity: entityQN})
		}
	}
	return out
}

// oqlBareNames returns the bare identifiers a single-source query reads as
// members of its source: those in its WHERE clause, and a select column that is
// a lone name. A name that is a step of a path, a function, a keyword, an alias
// or a parameter is not one.
func oqlBareNames(masked string, aliases map[string]string) []string {
	var names []string
	selectAliases := map[string]bool{}
	for _, item := range splitOQLTopLevel(oqlTopLevelClause(masked, "select", "from"), ',') {
		fields := strings.Fields(item)
		if len(fields) > 0 && strings.EqualFold(fields[0], "distinct") {
			fields = fields[1:]
		}
		switch {
		case len(fields) == 3 && strings.EqualFold(fields[1], "as"):
			selectAliases[strings.ToLower(fields[2])] = true
		case len(fields) == 2:
			selectAliases[strings.ToLower(fields[1])] = true
		}
		if len(fields) >= 1 && isBareOQLName(fields[0]) {
			names = append(names, fields[0])
		}
	}
	where := oqlTopLevelClause(masked, "where", "group", "order", "having", "limit", "offset", "union")
	for i := 0; i < len(where); {
		c := where[i]
		if !isOQLNameStart(c) {
			i++
			continue
		}
		j := i
		for j < len(where) && isOQLNameByte(where[j]) {
			j++
		}
		name := where[i:j]
		prev := prevNonSpace(where, i)
		next := nextNonSpace(where, j)
		i = j
		if prev == '.' || prev == '/' || prev == '$' || prev == '%' || prev == '[' {
			continue
		}
		if next == '(' || next == '.' || next == '/' {
			continue
		}
		lower := strings.ToLower(name)
		if oqlKeywords[lower] || selectAliases[lower] {
			continue
		}
		if _, isAlias := aliases[name]; isAlias {
			continue
		}
		names = append(names, name)
	}
	var out []string
	for _, n := range names {
		lower := strings.ToLower(n)
		if oqlKeywords[lower] || strings.EqualFold(n, "ID") {
			continue
		}
		if _, isAlias := aliases[n]; isAlias {
			continue
		}
		out = append(out, n)
	}
	return out
}

func isBareOQLName(s string) bool {
	if s == "" || !isOQLNameStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isOQLNameByte(s[i]) {
			return false
		}
	}
	return true
}

func isOQLNameStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isOQLNameByte(c byte) bool { return isOQLNameStart(c) || c >= '0' && c <= '9' }

func prevNonSpace(s string, i int) byte {
	for i--; i >= 0; i-- {
		if !isOQLSpace(s[i]) {
			return s[i]
		}
	}
	return 0
}

func nextNonSpace(s string, i int) byte {
	for ; i < len(s); i++ {
		if !isOQLSpace(s[i]) {
			return s[i]
		}
	}
	return 0
}

// oqlTopLevelClause returns the text after the first top-level keyword start up
// to the first top-level keyword of ends after it, or "" without start.
// Parentheses are skipped, so a subquery's clauses are not the query's.
func oqlTopLevelClause(masked, start string, ends ...string) string {
	from := -1
	depth := 0
	for i := 0; i < len(masked); i++ {
		switch c := masked[i]; {
		case c == '(':
			depth++
			continue
		case c == ')':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 || !isOQLNameStart(masked[i]) || (i > 0 && isOQLNameByte(masked[i-1])) {
			continue
		}
		j := i
		for j < len(masked) && isOQLNameByte(masked[j]) {
			j++
		}
		word := masked[i:j]
		if from < 0 {
			if strings.EqualFold(word, start) {
				from = j
			}
		} else {
			for _, end := range ends {
				if strings.EqualFold(word, end) {
					return masked[from:i]
				}
			}
		}
		i = j - 1
	}
	if from < 0 {
		return ""
	}
	return masked[from:]
}

// splitOQLTopLevel splits s at sep outside parentheses (s is masked).
func splitOQLTopLevel(s string, sep byte) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

// maskOQLStringsAndTokens blanks the inside of string literals, quoted
// identifiers and `[%Token%]` tokens, keeping offsets, so none of them is read
// as a name.
func maskOQLStringsAndTokens(s string) string {
	b := []byte(maskOQLQuotedText(s))
	for i := 0; i < len(b); i++ {
		if b[i] == '[' {
			for i++; i < len(b) && b[i] != ']'; i++ {
				b[i] = ' '
			}
		}
	}
	return string(b)
}

// isOQLSystemMemberName is a system member an OQL query may read by name on
// an entity that stores it; whether this one does is not judged.
func isOQLSystemMemberName(name string) bool {
	switch strings.ToLower(name) {
	case "id", "createddate", "changeddate", "owner", "changedby":
		return true
	}
	return false
}

// oqlKeywords are the words of OQL a bare-name scan must not read as a member:
// operators, literals, clause words, CAST's types and DATEPART's parts.
var oqlKeywords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`select distinct from where join inner left right full outer on as
		and or not is null in like between exists true false empty case when then else end
		group by order asc desc having limit offset union all any some
		cast string integer long decimal boolean datetime float int
		year quarter month dayofyear day week weekday hour minute second millisecond`) {
		m[w] = true
	}
	return m
}()

// systemAwareMemberModel answers a System entity's links from the measured
// System module (meta.SystemEntities), as missingSourceEntities answers its
// names, so neither depends on what a project stores for System; every other
// link comes from the script and the project.
type systemAwareMemberModel struct{ inner memberModel }

func (m systemAwareMemberModel) memberLink(entityQN, name string) (memberLinkFacts, bool) {
	if mod, ent, ok := strings.Cut(entityQN, "."); ok && strings.EqualFold(mod, systemModuleName) {
		for _, def := range meta.SystemEntities {
			if !strings.EqualFold(def.Name, ent) {
				continue
			}
			facts := memberLinkFacts{generalization: def.Generalization, storesDate: def.Stores(name)}
			for _, a := range def.Attributes {
				if a.Name == name {
					facts.attribute = true
				}
			}
			for _, a := range meta.SystemAssociations {
				if a.Name == name {
					facts.association = true
				}
			}
			return facts, true
		}
	}
	return m.inner.memberLink(entityQN, name)
}
