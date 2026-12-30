// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"database/sql"
	"regexp"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Member references: the edges from a document to an ATTRIBUTE, an
// ASSOCIATION it navigates, an ENUMERATION it types something as, or an
// ENUMERATION_VALUE it names.
//
// Until these existed the reference graph stopped at documents, so
// `impact Module.Entity.Attr` answered "not referenced" for an attribute that a
// microflow writes and a page displays (Evora Factory Management:
// DigitalTwin.Machine.NumberOfIncidents). A missing edge is a wrong answer, not
// a missing feature — the tool states it confidently and the caller deletes.
//
// The sites are found by walking the RAW document, not the typed readers. A
// typed walk reaches the sites someone wrote a case for — change members,
// retrieve sorting — and silently misses the rest (aggregate-by-attribute,
// list operations, text template parameters, conditional visibility, pluggable
// widget attribute properties, mapping elements …). Every one of those stores
// the member by its fully qualified name, so matching every string value
// against the set of names the model actually declares reaches all of them with
// no per-type code. The match is on the WHOLE string (or on a whole path token
// inside an expression), against names that exist, so an unrelated string
// cannot produce an edge.
//
// What this cannot see: an attribute named only by its bare name through a
// variable in an expression (`$Order/Total`), because resolving `$Order` needs
// the variable's type. The variables whose entity the document itself states are
// the exception — an object-typed parameter, a database retrieve's result, a
// created object and a loop item, so `$Param/Total` resolves (ako/mxcli#2468);
// a data view's object, a retrieve over an association and a variable the flow
// receives some other way do not. In a page or snippet, a widget's visibility
// expression also resolves `$currentObject` against the data container around
// it (visibilityContextRefs). XPath is different — its context entity is known — and
// is handled by xpathRefs below.

// memberRefSourceTypes maps the unit types whose documents are walked to the
// catalog object type recorded as refs.SourceType. It is a closed list: the
// SourceType vocabulary is documented to lint-rule authors, and walking every
// unit would put values there (PAGE_TEMPLATE, BUILDING_BLOCK) that name
// design-time templates rather than anything that runs. Domain models are
// absent on purpose: an entity's own access rules and indexes name its members,
// and those are the entity describing itself, not another document using it.
var memberRefSourceTypes = map[string]string{
	"Microflows$Microflow":         RefObjectMicroflow,
	"Microflows$Nanoflow":          RefObjectNanoflow,
	"Microflows$Rule":              RefObjectRule,
	"Microflows$Testflow":          RefObjectTestflow,
	"Forms$Page":                   RefObjectPage,
	"Forms$Snippet":                RefObjectSnippet,
	"Workflows$Workflow":           RefObjectWorkflow,
	"ImportMappings$ImportMapping": RefObjectImportMapping,
	"ExportMappings$ExportMapping": RefObjectExportMapping,
	// A message definition exposes an entity, its attributes and associations
	// by qualified name (#1781). Before 11.15 the definitions sit inside a
	// collection document; from 11.15 each is a document of its own.
	"MessageDefinitions$MessageDefinitionCollection": RefObjectMessageDefinitionCollection,
	"MessageDefinitions$MessageDefinition2":          RefObjectMessageDefinition,
}

// constantReadSourceTypes are the further unit types walked for one kind of
// edge only: the constants they read (ako/mxcli#2799). Each stores a constant
// either by qualified name (a REST client's Rest$ConstantValue, a database
// connection's connection string) or as `@Mod.Const` in an expression (a task
// queue's thread count, a consumed OData service's URL). Their other strings are
// not matched: a service document naming an attribute is not a use of it.
var constantReadSourceTypes = map[string]string{
	"Queues$Queue":                         RefObjectTaskQueue,
	"Rest$ConsumedODataService":            RefObjectConsumedODataService,
	"Rest$ConsumedRestService":             RefObjectConsumedRestService,
	"Rest$PublishedRestService":            RefObjectPublishedRestService,
	"DatabaseConnector$DatabaseConnection": RefObjectDatabaseConnection,
}

// constantRefPattern finds the constant reads in an expression: `@` and a
// qualified name. Only a name the model declares as a constant makes an edge.
var constantRefPattern = regexp.MustCompile(`@([A-Za-z_][A-Za-z0-9_]*\.[A-Za-z_][A-Za-z0-9_]*)`)

// memberRefSkipKeys are string properties that hold prose or a document's own
// name, never a reference. XPath constraints are skipped too: xpathRefs reads
// them with their context entity, which resolves bare attribute names the raw
// walk cannot.
var memberRefSkipKeys = map[string]bool{
	"Name":            true,
	"Documentation":   true,
	"XPathConstraint": true,
	"XpathConstraint": true,
	// Module role names: `TcConnector.User` the role is not TcConnector.User
	// the entity (ako/mxcli#1829).
	"AllowedModuleRoles": true,
}

// memberRefProse are the string properties, by owning $Type, that hold text a
// person wrote: an annotation and a text's translation. A name in them is a
// mention, not a use; reading `Sums Shop.Order/Total` as a path gave the
// annotation a member edge to the attribute (ako/mxcli#1829).
var memberRefProse = map[[2]string]bool{
	{"Microflows$Annotation", "Caption"}: true,
	{"Workflows$Annotation", "Caption"}:  true,
	{"Texts$Translation", "Text"}:        true,
}

// entityTypeRef is the edge kind for an entity named whole at (owning $Type,
// key), where the owner's own enclosing $Type is parent ("" for any). These are
// the places a document names an entity as a type or a destination that no
// typed pass reads: an action's result variable, a list it creates, an entity-
// type argument, a snippet parameter, an association step's destination. A
// flow's own parameters and return type, and a page's parameters, are left to
// the typed passes, which emit `parameter` and `return` for them
// (ako/mxcli#1829).
var entityTypeRefs = []struct {
	owner, key, parent, kind string
}{
	{"DataTypes$ObjectType", "Entity", "Microflows$ResultHandling", RefKindType},
	{"DataTypes$ListType", "Entity", "Microflows$ResultHandling", RefKindType},
	{"Microflows$CreateListAction", "Entity", "", RefKindType},
	{"Microflows$EntityTypeCodeActionParameterValue", "Entity", "", RefKindType},
	{"DataTypes$ObjectType", "Entity", "Forms$SnippetParameter", RefKindParameter},
	{"DomainModels$EntityRefStep", "DestinationEntity", "", RefKindMember},
}

func entityTypeRefKind(owner, parent, key string) string {
	for _, r := range entityTypeRefs {
		if r.owner == owner && r.key == key && (r.parent == "" || r.parent == parent) {
			return r.kind
		}
	}
	return ""
}

// memberRefIndex is the set of names the model declares, which is what makes a
// string a reference rather than text.
type memberRefIndex struct {
	attributes     map[string]string // "Mod.Entity.Attr" -> enumeration QN, or "" when not an enumeration
	associations   map[string]bool
	enumerations   map[string]bool
	enumValues     map[string]bool // "Mod.Enum.Value"
	entities       map[string]bool
	generalization map[string]string // entity -> the entity it specializes
	microflows     map[string]bool   // a mapping's find-by microflow and value converter (ako/mxcli#2799)
	constants      map[string]bool   // what `@Mod.Const` and a by-name constant value read (ako/mxcli#2799)

	// vars is the entity of each object-typed parameter of the document being
	// walked, by parameter name: what resolves `$Param/Attr`. Set per document.
	vars map[string]string

	// probe, when set, is told every name looked up, found or not: the
	// document being walked depends on it (builder_coverage.go).
	probe func(name string)
}

// read reports a lookup of name to the probe.
func (idx *memberRefIndex) read(name string) {
	if idx.probe != nil {
		idx.probe(name)
	}
}

// loadMemberRefIndex reads the name sets from the tables buildEntities,
// buildAssociations and buildEnumerations filled earlier in the transaction.
func (b *Builder) loadMemberRefIndex() *memberRefIndex {
	idx := &memberRefIndex{
		attributes:     map[string]string{},
		associations:   map[string]bool{},
		enumerations:   map[string]bool{},
		enumValues:     map[string]bool{},
		entities:       map[string]bool{},
		generalization: map[string]string{},
		microflows:     map[string]bool{},
		constants:      map[string]bool{},
	}
	scan := func(query string, fn func(a, b string)) {
		rows, err := b.tx.Query(query)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var a, c sql.NullString
			if rows.Scan(&a, &c) == nil && a.String != "" {
				fn(a.String, c.String)
			}
		}
	}
	scan(`SELECT EntityQualifiedName || '.' || Name, COALESCE(EnumerationQualifiedName, '') FROM attributes_data`,
		func(qn, enum string) { idx.attributes[qn] = enum })
	scan(`SELECT QualifiedName, '' FROM associations_data`,
		func(qn, _ string) { idx.associations[qn] = true })
	scan(`SELECT QualifiedName, '' FROM enumerations_data`,
		func(qn, _ string) { idx.enumerations[qn] = true })
	scan(`SELECT EnumerationQualifiedName || '.' || Name, '' FROM enumeration_values_data`,
		func(qn, _ string) { idx.enumValues[qn] = true })
	scan(`SELECT QualifiedName, COALESCE(Generalization, '') FROM entities_data`,
		func(qn, gen string) {
			idx.entities[qn] = true
			if gen != "" {
				idx.generalization[qn] = gen
			}
		})
	scan(`SELECT QualifiedName, '' FROM microflows_data WHERE MicroflowType = 'MICROFLOW'`,
		func(qn, _ string) { idx.microflows[qn] = true })
	scan(`SELECT QualifiedName, '' FROM constants_data`,
		func(qn, _ string) { idx.constants[qn] = true })
	return idx
}

// resolveAttribute finds the attribute `name` on entity, or on the entity it
// specializes: an XPath over a specialization names inherited attributes
// bare, and the attribute's qualified name is the generalization's.
func (idx *memberRefIndex) resolveAttribute(entity, name string) (string, bool) {
	seen := map[string]bool{}
	for e := entity; e != "" && !seen[e]; e = idx.generalization[e] {
		seen[e] = true
		idx.read(e + "." + name)
		if _, ok := idx.attributes[e+"."+name]; ok {
			return e + "." + name, true
		}
	}
	return "", false
}

// missingEnumValue returns the enumeration of `Mod.Enum.Value` when the
// enumeration exists but has no such value, else "".
func (idx *memberRefIndex) missingEnumValue(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || strings.Count(name, ".") != 2 || idx.enumValues[name] {
		return ""
	}
	if enum := name[:i]; idx.enumerations[enum] {
		return enum
	}
	return ""
}

// refEdge is one outbound edge found in a document.
type refEdge struct {
	TargetType, TargetName, RefKind string
	// Via is refs.Via: viaTemplateExpression when the document names the
	// target only inside a text template parameter's expression, "" else.
	Via string
}

// viaTemplateExpression marks a member edge found only in a text template
// parameter's expression (Forms$ClientTemplateParameter.Expression).
// Measured on MxBuild 11.18.0: read access is not checked there — an
// attribute the user role may not read is 0 errors in such an expression,
// directly or through an association, and CE2729 when the parameter binds it
// or a visibility expression reads it — so SEC012 must not report it
// (ako/mxcli#3357).
const viaTemplateExpression = "template_expression"

// edgeSet collects edges once each, in a deterministic order. An edge found
// both with and without a Via keeps none: a binding anywhere is a binding.
type edgeSet struct {
	seen  map[refEdge]int
	edges []refEdge
}

func (s *edgeSet) add(targetType, targetName, kind string) {
	s.addVia(targetType, targetName, kind, "")
}

func (s *edgeSet) addVia(targetType, targetName, kind, via string) {
	e := refEdge{TargetType: targetType, TargetName: targetName, RefKind: kind}
	if s.seen == nil {
		s.seen = map[refEdge]int{}
	}
	if i, ok := s.seen[e]; ok {
		if s.edges[i].Via != via {
			s.edges[i].Via = ""
		}
		return
	}
	s.seen[e] = len(s.edges)
	e.Via = via
	s.edges = append(s.edges, e)
}

func (s *edgeSet) sorted() []refEdge {
	sort.Slice(s.edges, func(i, j int) bool {
		a, b := s.edges[i], s.edges[j]
		if a.TargetType != b.TargetType {
			return a.TargetType < b.TargetType
		}
		if a.TargetName != b.TargetName {
			return a.TargetName < b.TargetName
		}
		return a.RefKind < b.RefKind
	})
	return s.edges
}

// memberRefsInUnit returns the member, enumeration and (for mappings and
// message definitions) entity edges one stored document makes.
func memberRefsInUnit(contents []byte, sourceType string, idx *memberRefIndex) []refEdge {
	var doc bson.D
	if err := bson.Unmarshal(contents, &doc); err != nil {
		return nil
	}
	// Only these name an entity by a bare string that is a use of it; anywhere
	// else an entity name is matched by the typed reference extractors.
	isMapping := sourceType == RefObjectImportMapping || sourceType == RefObjectExportMapping ||
		sourceType == RefObjectMessageDefinitionCollection || sourceType == RefObjectMessageDefinition
	var set edgeSet
	// A service or queue document is walked for the constants it reads, and
	// for nothing else (constantReadSourceTypes).
	constantsOnly := isConstantReadOnlySource(sourceType)
	idx.vars = documentParameterEntities(doc)
	defer func() { idx.vars = nil }()
	walkBSONStringsTyped(doc, "", "", "", func(owner, parent, key, v string) {
		if memberRefSkipKeys[key] || memberRefProse[[2]string{owner, key}] || v == "" {
			return
		}
		// A constant, named whole (Rest$ConstantValue, a connection string) or
		// read in an expression as `@Mod.Const`.
		if idx.constants[v] {
			idx.read(v)
			set.add(RefObjectConstant, v, RefKindRead)
			return
		}
		if strings.Contains(v, "@") {
			for _, m := range constantRefPattern.FindAllStringSubmatch(v, -1) {
				idx.read(m[1])
				if idx.constants[m[1]] {
					set.add(RefObjectConstant, m[1], RefKindRead)
				}
			}
		}
		if constantsOnly {
			return
		}
		if kind := entityTypeRefKind(owner, parent, key); kind != "" {
			idx.read(v)
			if idx.entities[v] {
				set.add(RefObjectEntity, v, kind)
			}
			return
		}
		// A whole-string match is a structured reference: MemberChange.Attribute,
		// AttributeRef.Attribute, EntityRefStep.Association, EnumerationType.Enumeration,
		// ObjectMappingElement.Entity.
		idx.read(v)
		switch {
		case hasKey(idx.attributes, v):
			set.add(RefObjectAttribute, v, RefKindMember)
			return
		case idx.associations[v]:
			set.add(RefObjectAssociation, v, RefKindMember)
			return
		case idx.enumerations[v]:
			set.add(RefObjectEnumeration, v, RefKindType)
			return
		case idx.enumValues[v]:
			set.add(RefObjectEnumerationValue, v, RefKindValue)
			return
		case isMapping && idx.entities[v]:
			set.add(RefObjectEntity, v, RefKindMapping)
			return
		// A mapping's find-by microflow (MappingMicroflowCall.Microflow) and a
		// value element's converter: the mapping calls them, and no typed pass
		// reads either (ako/mxcli#2799). Mappings only — in a flow or a page a
		// microflow name is an action the typed passes already emit.
		case isMapping && idx.microflows[v]:
			set.add(RefObjectMicroflow, v, RefKindCall)
			return
		}
		// Otherwise it may be an expression: enumeration values are always
		// written qualified, and an association path names its members.
		if strings.ContainsAny(v, "./") {
			via := ""
			if owner == "Forms$ClientTemplateParameter" && key == "Expression" {
				via = viaTemplateExpression
			}
			scanPaths(v, "", idx, func(targetType, name string) {
				kind := RefKindMember
				if targetType == RefObjectEnumerationValue || targetType == RefObjectEnumeration {
					kind = RefKindValue
				}
				set.addVia(targetType, name, kind, via)
			})
		}
	})
	if sourceType == RefObjectPage || sourceType == RefObjectSnippet {
		visibilityContextRefs(doc, idx, &set)
	}
	return set.sorted()
}

// isConstantReadOnlySource reports whether sourceType comes from
// constantReadSourceTypes and not from memberRefSourceTypes.
func isConstantReadOnlySource(sourceType string) bool {
	for _, st := range memberRefSourceTypes {
		if st == sourceType {
			return false
		}
	}
	for _, st := range constantReadSourceTypes {
		if st == sourceType {
			return true
		}
	}
	return false
}

func hasKey(m map[string]string, k string) bool {
	_, ok := m[k]
	return ok
}

// walkBSONStringsTyped calls fn for every string property value in a decoded
// document, with the property's key, the $Type of the object holding it
// (owner) and the $Type of the object enclosing that one (parent). Arrays of
// strings are visited with the array's key. A $Type value itself is not
// visited.
func walkBSONStringsTyped(v any, key, owner, parent string, fn func(owner, parent, key, value string)) {
	switch t := v.(type) {
	case string:
		fn(owner, parent, key, t)
	case bson.D:
		typ := owner
		for _, e := range t {
			if e.Key == "$Type" {
				if s, ok := e.Value.(string); ok {
					typ = s
				}
			}
		}
		up := parent
		if typ != owner {
			up = owner
		}
		for _, e := range t {
			if e.Key != "$Type" {
				walkBSONStringsTyped(e.Value, e.Key, typ, up, fn)
			}
		}
	case bson.A:
		for _, x := range t {
			walkBSONStringsTyped(x, key, owner, parent, fn)
		}
	case []any:
		for _, x := range t {
			walkBSONStringsTyped(x, key, owner, parent, fn)
		}
	}
}

// xpathKeywords are XPath/expression words that can stand where an attribute
// name does and must never resolve to one.
var xpathKeywords = map[string]bool{
	"and": true, "or": true, "not": true, "true": true, "false": true,
	"empty": true, "div": true, "mod": true, "if": true, "then": true, "else": true,
}

// scanPaths finds the members an XPath constraint or an expression names.
//
// context is the entity bare names are resolved against — the retrieved entity
// for an XPath, "" for an expression (where a bare name hangs off a variable
// whose type is not known here). Inside a path, an entity segment becomes the
// context for the next one, and a predicate `[...]` after a path is evaluated
// against the path's last entity, so `Mod.Assoc/Mod.Other[Name = 'x']` resolves
// Name on Mod.Other.
//
// An enumeration attribute compared to a string literal (`Status = 'Open'`)
// names that enumeration value: XPath spells values as their bare name in
// quotes, so this is the only place an XPath reference to a value is visible.
func scanPaths(text, context string, idx *memberRefIndex, emit func(targetType, name string)) {
	stack := []string{context}
	top := func() string { return stack[len(stack)-1] }
	lastPathEntity := ""
	pendingEnum := "" // enumeration of the attribute just seen, until a comparison literal or anything else
	i := 0
	for i < len(text) {
		c := text[i]
		switch {
		case c == '\'':
			// String literal with '' escaping.
			j := i + 1
			var lit strings.Builder
			for j < len(text) {
				if text[j] == '\'' {
					if j+1 < len(text) && text[j+1] == '\'' {
						lit.WriteByte('\'')
						j += 2
						continue
					}
					break
				}
				lit.WriteByte(text[j])
				j++
			}
			if pendingEnum != "" {
				idx.read(pendingEnum + "." + lit.String())
			}
			if pendingEnum != "" && idx.enumValues[pendingEnum+"."+lit.String()] {
				emit(RefObjectEnumerationValue, pendingEnum+"."+lit.String())
			}
			pendingEnum = ""
			lastPathEntity = ""
			i = j + 1
		case c == '%':
			// XPath token such as '%CurrentDateTime%' outside quotes.
			j := strings.IndexByte(text[i+1:], '%')
			if j < 0 {
				return
			}
			pendingEnum = ""
			i += j + 2
		case c == '[':
			ctx := top()
			if lastPathEntity != "" {
				ctx = lastPathEntity
			}
			stack = append(stack, ctx)
			lastPathEntity = ""
			pendingEnum = ""
			i++
		case c == ']':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			lastPathEntity = ""
			pendingEnum = ""
			i++
		case isIdentChar(c) || c == '$' || c == '.' || c == '/':
			j := i
			for j < len(text) && (isIdentChar(text[j]) || text[j] == '$' || text[j] == '.' || text[j] == '/') {
				j++
			}
			chunk := text[i:j]
			i = j
			// A function name (`contains(`, `toString(`) is not a member.
			k := j
			for k < len(text) && text[k] == ' ' {
				k++
			}
			if k < len(text) && text[k] == '(' {
				pendingEnum = ""
				lastPathEntity = ""
				continue
			}
			pendingEnum, lastPathEntity = resolvePath(chunk, top(), idx, emit)
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '=' || c == '!':
			i++
		default:
			pendingEnum = ""
			lastPathEntity = ""
			i++
		}
	}
}

// resolvePath resolves one navigation path such as
// `Mod.Assoc/Mod.Entity/Attr`, `$var/Mod.Assoc/Mod.Entity/Attr` or `Attr`,
// emitting the associations, attributes and enumeration values it names. It
// returns the enumeration of an attribute that ends the path (for a following
// `= 'Value'`) and the entity the path ends on (for a following predicate).
func resolvePath(chunk, context string, idx *memberRefIndex, emit func(targetType, name string)) (pendingEnum, endEntity string) {
	cur := context
	segs := strings.Split(chunk, "/")
	afterAssociation := false
	for n, seg := range segs {
		pendingEnum, endEntity = "", ""
		idx.read(seg)
		wasAssociation := afterAssociation
		afterAssociation = false
		switch {
		case seg == "":
			cur = ""
		case strings.HasPrefix(seg, "$"):
			// A variable. When the document states its entity (a parameter, a
			// database retrieve's result, a created object, a loop item) the bare
			// attribute after it resolves (ako/mxcli#2468). Any other variable — a
			// data view's object, a retrieve over an association — has no type
			// here, so what hangs off it directly stays unresolved; qualified
			// segments after it still resolve.
			cur = ""
			if n == 0 {
				cur = idx.vars[strings.TrimPrefix(seg, "$")]
			}
		case idx.associations[seg]:
			emit(RefObjectAssociation, seg)
			cur = ""
			afterAssociation = true
		case idx.entities[seg]:
			// The entity an association step arrives at is one the document
			// navigates to (`$O/Mod.O_C/Mod.C`), and often its only mention of
			// it (ako/mxcli#1829). An entity standing alone is not emitted: the
			// typed passes cover casts and type checks.
			if wasAssociation {
				emit(RefObjectEntity, seg)
			}
			cur = seg
			endEntity = seg
		case idx.enumValues[seg]:
			emit(RefObjectEnumerationValue, seg)
			cur = ""
		case idx.missingEnumValue(seg) != "":
			// `Mod.Enum.Gone`: a value the enumeration does not have. The
			// document still uses the enumeration, and is rebuilt when the
			// value is added (ako/mxcli#1829).
			emit(RefObjectEnumeration, idx.missingEnumValue(seg))
			cur = ""
		case !strings.Contains(seg, ".") && cur != "" && !xpathKeywords[seg]:
			if attr, ok := idx.resolveAttribute(cur, seg); ok {
				emit(RefObjectAttribute, attr)
				if n == len(segs)-1 {
					pendingEnum = idx.attributes[attr]
				}
			}
			cur = ""
		default:
			cur = ""
		}
	}
	return pendingEnum, endEntity
}

// extractMemberRefs walks every document of the types in memberRefSourceTypes
// and emits its member, enumeration and mapping-entity edges.
func (b *Builder) extractMemberRefs(stmt *Stmt, idx *memberRefIndex, projectID, snapshotID string) int {
	idx.probe = b.probe(siteMemberRefs)
	defer func() { idx.probe = nil }()
	sourceTypes := map[string]string{}
	for t, st := range memberRefSourceTypes {
		sourceTypes[t] = st
	}
	for t, st := range constantReadSourceTypes {
		sourceTypes[t] = st
	}
	unitTypes := make([]string, 0, len(sourceTypes))
	for t := range sourceTypes {
		unitTypes = append(unitTypes, t)
	}
	sort.Strings(unitTypes)

	count := 0
	for _, unitType := range unitTypes {
		sourceType := sourceTypes[unitType]
		units, err := b.lister().ListRawUnitsByType(unitType)
		if err != nil {
			continue
		}
		for _, u := range units {
			if !b.ownRows(string(u.ID)) {
				continue
			}
			// ListRawUnitsByType matches a PREFIX: Forms$Page also returns
			// Forms$PageTemplate units, which are not pages.
			if u.Type != unitType || len(u.Contents) == 0 {
				continue
			}
			var named struct {
				Name string `bson:"Name"`
			}
			if bson.Unmarshal(u.Contents, &named) != nil || named.Name == "" {
				continue
			}
			moduleName := b.hierarchy.getModuleName(b.hierarchy.findModuleID(u.ContainerID))
			sourceQN := moduleName + "." + named.Name
			for _, e := range memberRefsInUnit(u.Contents, sourceType, idx) {
				res, err := stmt.Exec(sourceType, string(u.ID), sourceQN,
					e.TargetType, "", e.TargetName,
					e.RefKind, moduleName, projectID, snapshotID)
				if err != nil {
					continue
				}
				count++
				if e.Via != "" {
					if id, err := res.LastInsertId(); err == nil {
						_, _ = b.tx.Exec(`UPDATE refs SET Via = ? WHERE Id = ?`, e.Via, id)
					}
				}
			}
		}
		b.disown()
	}
	return count
}

// extractEnumerationTypeRefs emits one `type` edge from every entity to each
// enumeration one of its attributes is typed as. Without it an enumeration had
// no inbound edge at all, and `impact` on it answered "not referenced".
func (b *Builder) extractEnumerationTypeRefs(projectID, snapshotID string) int {
	res, err := b.tx.Exec(
		`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ModuleName, ProjectId, SnapshotId)
		 SELECT DISTINCT ?, COALESCE(EntityId, ''), EntityQualifiedName, ?, '', EnumerationQualifiedName, ?, ModuleName, ?, ?
		 FROM attributes_data
		 WHERE EnumerationQualifiedName IS NOT NULL AND EnumerationQualifiedName != ''`,
		RefObjectEntity, RefObjectEnumeration, RefKindType, projectID, snapshotID)
	if err != nil {
		return 0
	}
	n, _ := res.RowsAffected()
	return int(n)
}

// xpathSourceTypes maps xpath_expressions_data.DocumentType to refs.SourceType.
// An access rule's constraint is recorded against the domain model with the
// entity as its qualified name; the entity is what depends on the attribute.
var xpathSourceTypes = map[string]string{
	"MICROFLOW":    RefObjectMicroflow,
	"NANOFLOW":     RefObjectNanoflow,
	"PAGE":         RefObjectPage,
	"SNIPPET":      RefObjectSnippet,
	"DOMAIN_MODEL": RefObjectEntity,
}

// userRoleTokenRe matches a user role token and captures the role's name.
var userRoleTokenRe = regexp.MustCompile(`\[%UserRole_([^%\]]+)%\]`)

// extractXPathRefs emits `xpath` edges for the attributes, associations and
// enumeration values each recorded XPath constraint names, resolved against the
// constraint's target entity. buildXPathExpressions runs before buildReferences
// so the table is populated.
func (b *Builder) extractXPathRefs(stmt *Stmt, idx *memberRefIndex, projectID, snapshotID string) int {
	rows, err := b.tx.Query(`SELECT DocumentType, DocumentId, DocumentQualifiedName, COALESCE(TargetEntity, ''),
		XPathExpression, COALESCE(ModuleName, '') FROM xpath_expressions_data ORDER BY Id`)
	if err != nil {
		return 0
	}
	type xp struct{ docType, docID, docQN, target, xpath, module string }
	var all []xp
	for rows.Next() {
		var r xp
		if rows.Scan(&r.docType, &r.docID, &r.docQN, &r.target, &r.xpath, &r.module) == nil {
			all = append(all, r)
		}
	}
	rows.Close()

	// User roles, for the `[%UserRole_X%]` tokens (ako/mxcli#2529): an edge
	// only to a role that exists, matched case-sensitively as mxbuild does.
	userRoles := map[string]bool{}
	if ps, err := b.reader.GetProjectSecurity(); err == nil && ps != nil {
		for _, ur := range ps.UserRoles {
			userRoles[ur.Name] = true
		}
	}

	count := 0
	written := map[string]bool{}
	for _, r := range all {
		sourceType, ok := xpathSourceTypes[r.docType]
		if !ok {
			continue
		}
		sourceID := r.docID
		if r.docType == "DOMAIN_MODEL" {
			sourceID = ""
		}
		var set edgeSet
		scanPaths(r.xpath, r.target, idx, func(targetType, name string) {
			set.add(targetType, name, RefKindXPath)
		})
		for _, m := range userRoleTokenRe.FindAllStringSubmatch(r.xpath, -1) {
			if userRoles[m[1]] {
				set.add(RefObjectUserRole, m[1], RefKindXPath)
			}
		}
		for _, e := range set.sorted() {
			key := sourceType + "\x00" + r.docQN + "\x00" + e.TargetType + "\x00" + e.TargetName
			if written[key] {
				continue
			}
			written[key] = true
			if _, err := stmt.Exec(sourceType, sourceID, r.docQN,
				e.TargetType, "", e.TargetName,
				e.RefKind, r.module, projectID, snapshotID); err == nil {
				count++
			}
		}
	}
	return count
}

// parameterTypeKeys are the $Types that declare a document parameter, with the
// property that holds its type: a page's and a snippet's `ParameterType`, a
// microflow's and nanoflow's `VariableType`.
var parameterTypeKeys = map[string]string{
	"Forms$PageParameter":           "ParameterType",
	"Forms$SnippetParameter":        "ParameterType",
	"Microflows$MicroflowParameter": "VariableType",
}

// variableScope collects the entity of each object variable a document declares.
// A name given two different entities is dropped for good: a guess there would be
// a reference to the wrong attribute, which is worse than none.
type variableScope struct {
	entity    map[string]string
	ambiguous map[string]bool
}

func (v *variableScope) declare(name, entity string) {
	if name == "" || entity == "" || v.ambiguous[name] {
		return
	}
	if prev, ok := v.entity[name]; ok && prev != entity {
		delete(v.entity, name)
		v.ambiguous[name] = true
		return
	}
	v.entity[name] = entity
}

// documentParameterEntities returns the entity of each object variable the
// document declares, by name: its object-typed parameters, a database retrieve's
// result, a created object, and a loop's item (the entity of the list it walks).
// A list, an enumeration, a primitive and a retrieve over an association have no
// entity known here and are left out.
func documentParameterEntities(doc bson.D) map[string]string {
	scope := &variableScope{entity: map[string]string{}, ambiguous: map[string]bool{}}
	type loop struct{ list, item string }
	var loops []loop
	str := func(d bson.D, key string) string {
		for _, e := range d {
			if e.Key == key {
				s, _ := e.Value.(string)
				return s
			}
		}
		return ""
	}
	sub := func(d bson.D, key string) bson.D {
		for _, e := range d {
			if e.Key == key {
				s, _ := e.Value.(bson.D)
				return s
			}
		}
		return nil
	}
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case bson.D:
			typ := str(t, "$Type")
			if typeKey, ok := parameterTypeKeys[typ]; ok {
				if ot := sub(t, typeKey); str(ot, "$Type") == "DataTypes$ObjectType" {
					scope.declare(str(t, "Name"), str(ot, "Entity"))
				}
			}
			switch typ {
			case "Microflows$RetrieveAction":
				if src := sub(t, "RetrieveSource"); str(src, "$Type") == "Microflows$DatabaseRetrieveSource" {
					scope.declare(str(t, "ResultVariableName"), str(src, "Entity"))
				}
			case "Microflows$CreateChangeAction":
				scope.declare(str(t, "VariableName"), str(t, "Entity"))
			case "Microflows$IterableList":
				loops = append(loops, loop{list: str(t, "ListVariableName"), item: str(t, "VariableName")})
			}
			for _, e := range t {
				walk(e.Value)
			}
		case bson.A:
			for _, x := range t {
				walk(x)
			}
		case []any:
			for _, x := range t {
				walk(x)
			}
		}
	}
	walk(doc)
	// A loop item takes the entity of its list; resolved after every declaration
	// is known so the order the flow was walked in does not matter, and repeated
	// until a loop over a loop's own item settles.
	for range loops {
		for _, l := range loops {
			if e, ok := scope.entity[l.list]; ok {
				scope.declare(l.item, e)
			}
		}
	}
	return scope.entity
}
