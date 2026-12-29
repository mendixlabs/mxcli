// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"regexp"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/oqltext"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// View entity OQL references (ako/mxcli#3356, mendixlabs/mxcli#2272).
//
// A view entity's query is stored as one OQL string in a
// DomainModels$ViewEntitySourceDocument, where every entity, association and
// attribute it uses is named inside a sentence. The member walk matches a
// string that IS a name, or a path token of an expression, and the document
// type was not walked at all, so nothing the OQL names had an edge: `refs` and
// `impact` answered "no references", and the drop-in-use check (MDL108) let a
// script drop an association the view navigates — mx check then reported
// CE0174 "Cannot resolve association" on the view entity.
//
// The edges go from the VIEW ENTITY (the entity whose source the document is):
//   - `retrieve` to each entity the query selects from or joins;
//   - `member` to each association and attribute a path or an `alias.Attr`
//     column names, resolved the way an XPath is: an alias stands for its
//     entity, and a path step for the entity it arrives at.
//
// What is not resolved: a name inside a subquery whose alias shadows an outer
// one (the first binding wins), and a bare column name with no alias.

// oqlFromJoin matches `from|join <entity or path> [as] <alias>`.
var oqlFromJoin = regexp.MustCompile(`(?i)\b(?:from|join)\s+([A-Za-z_"][\w"]*(?:[./][A-Za-z_"][\w"]*)*)\s+(?:as\s+)?([A-Za-z_]\w*)`)

// oqlToken matches a name, a qualified name or a path.
var oqlToken = regexp.MustCompile(`[A-Za-z_"][\w"]*(?:[./][A-Za-z_"][\w"]*)*`)

// oqlLiterals matches a string literal, a doubled single quote escaping one.
var oqlLiterals = regexp.MustCompile(`'(?:[^']|'')*'`)

// oqlAliasWords are the words that follow a FROM/JOIN entity and are not an
// alias (`from M.E where …` has none).
var oqlAliasWords = map[string]bool{
	"where": true, "join": true, "inner": true, "left": true, "right": true, "full": true, "outer": true,
	"on": true, "group": true, "order": true, "select": true, "limit": true, "offset": true, "union": true,
	"having": true,
}

// oqlRefs are the edges a view entity's query gives it.
func oqlRefs(oql string, idx *memberRefIndex) []refEdge {
	var set edgeSet
	text := oqlLiterals.ReplaceAllStringFunc(oqltext.StripComments(oql), func(s string) string {
		return strings.Repeat(" ", len(s))
	})
	unq := func(s string) string { return strings.ReplaceAll(s, `"`, "") }
	emit := func(targetType, name string) { set.add(targetType, name, RefKindMember) }

	// The aliases, from the FROM and JOIN clauses, in order: a join over a
	// path (`join c/M.C_P/M.P as p`) names its entity through an earlier alias.
	aliases := map[string]string{}
	resolve := func(path string) (end string) {
		segs := strings.Split(path, "/")
		ctx := ""
		if e, ok := aliases[strings.ToLower(segs[0])]; ok && len(segs) > 1 {
			ctx, path = e, strings.Join(segs[1:], "/")
		}
		_, end = resolvePath(path, ctx, idx, emit)
		return end
	}
	for _, m := range oqlFromJoin.FindAllStringSubmatch(text, -1) {
		source, alias := unq(m[1]), strings.ToLower(m[2])
		entity := ""
		if idx.entities[source] {
			entity = source
		} else if strings.Contains(source, "/") {
			entity = resolve(source)
		}
		if entity == "" {
			continue
		}
		set.add(RefObjectEntity, entity, RefKindRetrieve)
		if !oqlAliasWords[alias] {
			aliases[alias] = entity
		}
	}

	for _, tok := range oqlToken.FindAllString(text, -1) {
		tok = unq(tok)
		switch {
		case strings.Contains(tok, "/"):
			resolve(tok)
		case idx.associations[tok]:
			emit(RefObjectAssociation, tok)
		case strings.Count(tok, ".") == 1:
			alias, attr, _ := strings.Cut(tok, ".")
			if e, ok := aliases[strings.ToLower(alias)]; ok {
				if qn, ok := idx.resolveAttribute(e, attr); ok {
					emit(RefObjectAttribute, qn)
				}
			}
		}
	}
	return set.sorted()
}

// extractOQLRefs emits the edges of every view entity's query, from the view
// entity. The rows are owned by the source document, which is the unit an
// edit of the query rewrites.
func (b *Builder) extractOQLRefs(stmt *Stmt, idx *memberRefIndex, projectID, snapshotID string) int {
	dms, err := b.cachedDomainModels()
	if err != nil {
		return 0
	}
	// The view entity each source document belongs to.
	viewOf := map[string]struct{ id, qn string }{}
	for _, dm := range dms {
		module := b.hierarchy.getModuleName(b.hierarchy.findModuleID(dm.ContainerID))
		for _, e := range dm.Entities {
			if e != nil && e.SourceDocumentRef != "" {
				viewOf[e.SourceDocumentRef] = struct{ id, qn string }{string(e.ID), module + "." + e.Name}
			}
		}
	}
	units, err := b.lister().ListRawUnitsByType("DomainModels$ViewEntitySourceDocument")
	if err != nil {
		return 0
	}
	defer b.disown()
	count := 0
	for _, u := range units {
		if u.Type != "DomainModels$ViewEntitySourceDocument" || len(u.Contents) == 0 || !b.ownRows(string(u.ID)) {
			continue
		}
		var doc struct {
			Name string `bson:"Name"`
			Oql  string `bson:"Oql"`
		}
		if bson.Unmarshal(u.Contents, &doc) != nil || doc.Name == "" || doc.Oql == "" {
			continue
		}
		moduleName := b.hierarchy.getModuleName(b.hierarchy.findModuleID(u.ContainerID))
		view, ok := viewOf[moduleName+"."+doc.Name]
		if !ok {
			continue
		}
		for _, e := range oqlRefs(doc.Oql, idx) {
			if e.TargetType == RefObjectEntity && e.TargetName == view.qn {
				continue
			}
			if _, err := stmt.Exec(RefObjectEntity, view.id, view.qn,
				e.TargetType, "", e.TargetName,
				e.RefKind, moduleName, projectID, snapshotID); err == nil {
				count++
			}
		}
	}
	return count
}
