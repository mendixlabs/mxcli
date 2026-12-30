// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/security"
)

// ReachablePageReadAccessRule (SEC012) predicts mxbuild's CE2729: a page a user
// role can reach shows an attribute, or lists an entity, that the role may not
// read (ako/mxcli#936).
//
//	CE2729 "No read access to attribute 'Title' in entity 'Probe.Ticket' for user
//	        role 'ProbeUser' (with role 'User' in module 'Probe')."
//	CE2729 "No access to entity 'Probe.Ticket2' for user role 'ProbeUser' …"
//
// `check --references`, `exec` and `lint` all passed such projects; only a
// build reported it. It is a question about the whole project, worked out per
// user role, so it belongs here and not in a script check.
//
// # When mxbuild reports it (measured on 11.15.0, Production security)
//
// Only for a page the user role can REACH and VIEW. Reached:
//   - from navigation: a menu item; the role's home page — its role-based one,
//     else the profile's — which is checked even when the role may not view it;
//   - from a reached page or snippet: a show-page action, a snippet call, a
//     microflow or nanoflow it calls that the role may execute;
//   - from a reached microflow: a show page, and any sub-microflow it calls
//     (the sub-microflow's own allowed roles do not matter).
//
// Not reported: a page nothing reaches, a page reached only through a
// microflow the role may not execute, and a page in the menu the role may not
// view. An inherited attribute counts against the specialization's rules, and
// a role with no read rule at all gets both the entity and the attribute error.
//
// A page with a URL and nothing linking to it was reported in fresh 11.13.0 and
// 11.15.0 apps, and was NOT in JTSBootLogboek (11.13.0), for any user role. Until
// what decides that is known, a URL does not make a page reachable here: mxbuild
// still reports those, and a lint finding mxbuild does not is worse than one it
// reports alone.
//
// # What is left out
//
// Attributes of System entities (their access comes from the platform, see
// SEC010), attributes read only in a text template parameter's expression
// (mxbuild does not check those, measured on 11.18.0: ako/mxcli#3357),
// a visibility expression's read of a data view whose source states no entity
// (a microflow or nanoflow source; a read off a database, association or
// parameter source is reported, as mxbuild reports it),
// associations a widget binds, layouts' own menus, and pages in
// Marketplace modules. When a page lists several entities an attribute could
// belong to, it is reported only if the role reads it on none of them.
type ReachablePageReadAccessRule struct{}

// NewReachablePageReadAccessRule creates the SEC012 rule.
func NewReachablePageReadAccessRule() *ReachablePageReadAccessRule {
	return &ReachablePageReadAccessRule{}
}

func (r *ReachablePageReadAccessRule) ID() string                       { return "SEC012" }
func (r *ReachablePageReadAccessRule) Name() string                     { return "ReachablePageNotReadable" }
func (r *ReachablePageReadAccessRule) Category() string                 { return "security" }
func (r *ReachablePageReadAccessRule) DefaultSeverity() linter.Severity { return linter.SeverityError }

func (r *ReachablePageReadAccessRule) Description() string {
	return "Checks that every page a user role can reach shows only attributes and entities the role may read (mxbuild CE2729)"
}

// RequiredCatalogMode: refs (member, show_page, action, call) and permissions
// are written by REFRESH CATALOG FULL.
func (r *ReachablePageReadAccessRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

type reachEdge struct{ kind, targetType, target string }

// A node of the walk is a document's kind and name (node). A Marketplace
// module can hold a microflow and a snippet of the same name, and keyed by
// name alone the two were one node: a menu item calling the microflow reached
// the snippet, without the execute check, and the walk followed both
// documents' references (ako/mxcli#2730).
const (
	nodePage      = "PAGE"
	nodeSnippet   = "SNIPPET"
	nodeMicroflow = "MICROFLOW"
	nodeNanoflow  = "NANOFLOW"
)

func node(kind, name string) string { return kind + "\x00" + name }

// nodeName is the qualified name of a node.
func nodeName(n string) string {
	_, name, _ := strings.Cut(n, "\x00")
	return name
}

// nodeKind is the kind of a node.
func nodeKind(n string) string {
	kind, _, _ := strings.Cut(n, "\x00")
	return kind
}

// reachModel is the project as the walk needs it.
type reachModel struct {
	edges        map[string][]reachEdge         // source node -> refs out of it
	snippets     map[string]bool                // qualified names of snippets
	pages        map[string]bool                // qualified names of pages
	nanoflows    map[string]bool                // qualified names of nanoflows
	module       map[string]string              // page/snippet node -> module
	market       map[string]bool                // module -> is a Marketplace module
	views        map[string]map[string]bool     // page -> module roles that may view it
	executes     map[string]map[string]bool     // microflow/nanoflow node -> module roles that may execute it
	gen          map[string]string              // entity -> generalization
	reads        map[string]map[string]bool     // entity -> module roles with a READ rule
	members      map[string]map[string]bool     // entity+"\x00"+member -> module roles reading it
	listed       map[string]map[string]bool     // entity -> module roles whose rule lists members
	defaultRO    map[string]map[string]bool     // entity -> module roles whose rule's default reads
	entries      []string                       // menu page and flow nodes
	profileHomes map[string]string              // navigation profile -> its home node
	roleHomes    map[string]map[string][]string // profile -> user role -> role-based home nodes
	ids          map[string]string              // page/snippet node -> unit id
}

// Check reports, per page or snippet a user role reaches, each attribute or
// entity the role may not read.
func (r *ReachablePageReadAccessRule) Check(ctx *linter.LintContext) []linter.Violation {
	reader := ctx.Reader()
	if reader == nil {
		return nil
	}
	ps, err := reader.GetProjectSecurity()
	if err != nil || ps == nil || ps.SecurityLevel != security.SecurityLevelProduction || len(ps.UserRoles) == 0 {
		return nil
	}
	m := loadReachModel(ctx)

	type finding struct {
		doc, entity, member string // member "" for the entity-level error
		roles               []string
	}
	found := map[string]*finding{}
	var order []string
	vis := newRoleVisibility(reader, m.ids)
	note := func(doc, entity, member, userRole string, roles map[string]bool) {
		target := member
		if target == "" {
			target = entity
		}
		if vis.hidden(doc, target, roles) {
			return
		}
		k := doc + "\x00" + entity + "\x00" + member
		f, ok := found[k]
		if !ok {
			f = &finding{doc: doc, entity: entity, member: member}
			found[k] = f
			order = append(order, k)
		}
		f.roles = append(f.roles, userRole)
	}

	for _, ur := range ps.UserRoles {
		roles := map[string]bool{}
		for _, mr := range ur.ModuleRoles {
			roles[mr] = true
		}
		for _, doc := range m.reach(ur.Name, roles) {
			if mod := m.module[doc]; m.market[mod] || ctx.IsExcluded(mod) {
				continue
			}
			var entities []string
			for _, e := range m.edges[doc] {
				if e.kind == "datasource" && e.targetType == "ENTITY" {
					entities = append(entities, e.target)
				}
			}
			blindEntity := map[string]bool{}
			for _, e := range entities {
				if !strings.HasPrefix(e, "System.") && !m.readsEntity(e, roles) && !blindEntity[e] {
					blindEntity[e] = true
					note(doc, e, "", ur.Name, roles)
				}
			}
			for _, e := range m.edges[doc] {
				if e.kind != "member" || e.targetType != "ATTRIBUTE" || strings.HasPrefix(e.target, "System.") {
					continue
				}
				i := strings.LastIndex(e.target, ".")
				if i <= 0 {
					continue
				}
				declaring := e.target[:i]
				candidates := m.holders(declaring, entities)
				readable := false
				for _, c := range candidates {
					if m.readsMember(c, e.target, roles) {
						readable = true
						break
					}
				}
				if !readable {
					note(doc, candidates[0], e.target, ur.Name, roles)
				}
			}
		}
	}

	var violations []linter.Violation
	for _, k := range order {
		f := found[k]
		sort.Strings(f.roles)
		kind := "page"
		if nodeKind(f.doc) == nodeSnippet {
			kind = "snippet"
		}
		docName := nodeName(f.doc)
		v := linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Location: linter.Location{
				Module:       m.module[f.doc],
				DocumentType: kind,
				DocumentName: docNameFromQualified(docName),
			},
		}
		who := fmt.Sprintf("user role%s %s", plural(f.roles), quoteList(f.roles))
		if f.member == "" {
			v.Message = fmt.Sprintf("%s %s lists %s, which %s can reach but may not read at all — mxbuild reports CE2729 \"No access to entity '%s'\"",
				kind, docName, f.entity, who, f.entity)
			v.Suggestion = fmt.Sprintf("GRANT READ on %s to a module role those user roles hold, or keep the page out of their reach", f.entity)
		} else {
			attr := f.member[strings.LastIndex(f.member, ".")+1:]
			v.Message = fmt.Sprintf("%s %s shows %s, which %s can reach but may not read on %s — mxbuild reports CE2729 \"No read access to attribute '%s' in entity '%s'\"",
				kind, docName, f.member, who, f.entity, attr, f.entity)
			v.Suggestion = fmt.Sprintf("Add %s to the READ member list of %s's access rule for a module role those user roles hold (repeat that rule's XPath so the grant merges into it), or keep the page out of their reach",
				attr, f.entity)
		}
		violations = append(violations, v)
	}
	return violations
}

// reach returns the pages and snippets userRole reaches, in walk order.
//
// A home page is checked whether or not the role may view it, and is walked
// onward only if it may (measured on JTSBootLogboek, 11.13.0: a user role
// holding no access to the profile's home page got CE2729 on that page's
// widgets and on nothing it links to). A profile's own home page applies to the
// user roles that have no role-based home page in that profile.
func (m *reachModel) reach(userRole string, roles map[string]bool) []string {
	held := keys(roles)
	seen := map[string]bool{}
	var docs []string
	type item struct {
		name  string
		entry bool // from navigation: a microflow needs execute rights
		home  bool // a home page: checked even when the role may not view it
	}
	var queue []item
	for _, h := range m.homesFor(userRole) {
		queue = append(queue, item{name: h, entry: true, home: true})
	}
	for _, e := range m.entries {
		queue = append(queue, item{name: e, entry: true})
	}
	for i := 0; i < len(queue); i++ {
		it := queue[i]
		n := it.name
		if seen[n] {
			continue
		}
		page := nodeKind(n) == nodePage
		flow := nodeKind(n) == nodeMicroflow || nodeKind(n) == nodeNanoflow
		viewable := page && reachAny(m.views[n], held)
		switch {
		case page && !viewable && !it.home:
			continue // a page the role may not view is not reached
		case flow && it.entry && !reachAny(m.executes[n], held):
			continue // an entry microflow the role may not execute
		}
		seen[n] = true
		if m.module[n] != "" {
			docs = append(docs, n)
		}
		if page && !viewable {
			continue // checked, but its links lead nowhere for this role
		}
		for _, e := range m.edges[n] {
			switch {
			case e.kind == "show_page" && e.targetType == "PAGE",
				e.kind == "snippet_call" && e.targetType == "SNIPPET":
				queue = append(queue, item{name: node(e.targetType, e.target)})
			case (e.kind == "action" || e.kind == "datasource") && (e.targetType == "MICROFLOW" || e.targetType == "NANOFLOW"):
				target := node(e.targetType, e.target)
				if reachAny(m.executes[target], held) {
					queue = append(queue, item{name: target})
				}
			case e.kind == "call" && (e.targetType == "MICROFLOW" || e.targetType == "NANOFLOW"):
				// A sub-microflow runs whatever its own allowed roles say
				// (measured). A microflow called from a nanoflow is a call from
				// the client, which needs execute rights.
				target := node(e.targetType, e.target)
				if e.targetType == "MICROFLOW" && nodeKind(n) == nodeNanoflow && !reachAny(m.executes[target], held) {
					continue
				}
				queue = append(queue, item{name: target})
			}
		}
	}
	return docs
}

// homesFor returns userRole's home pages: its role-based home in a profile
// that has one for it, else that profile's own home page.
func (m *reachModel) homesFor(userRole string) []string {
	var out []string
	for profile, home := range m.profileHomes {
		if h, ok := m.roleHomes[profile][userRole]; ok {
			out = append(out, h...)
		} else if home != "" {
			out = append(out, home)
		}
	}
	sort.Strings(out)
	return out
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (m *reachModel) chain(entity string) []string {
	var c []string
	seen := map[string]bool{}
	for e := entity; e != "" && !seen[e]; e = m.gen[e] {
		seen[e] = true
		c = append(c, e)
	}
	return c
}

func (m *reachModel) readsEntity(entity string, roles map[string]bool) bool {
	for _, e := range m.chain(entity) {
		for r := range roles {
			if m.reads[e][r] {
				return true
			}
		}
	}
	return false
}

// readsMember reports whether roles read member on entity: through a rule on
// the entity or a generalization that lists it, or one that lists no members
// and reads by default (the catalog expands only the entity's own attributes
// for such a rule).
func (m *reachModel) readsMember(entity, member string, roles map[string]bool) bool {
	for _, e := range m.chain(entity) {
		for r := range roles {
			if m.members[e+"\x00"+member][r] {
				return true
			}
			if m.reads[e][r] && !m.listed[e][r] && m.defaultRO[e][r] {
				return true
			}
		}
	}
	return false
}

// holders returns the entities on the page an attribute of declaring can be
// shown through: those listed there that are declaring or specialize it. When
// none is (the object comes in over an association, a parameter, a microflow),
// declaring and every specialization of it are candidates — a page over
// Teamcenter.TcBOMLine shows Teamcenter.Node's attributes through
// TcBOMLine's rules, and Node has none of its own (FactoryManagement, where
// mxbuild reports no CE2729).
func (m *reachModel) holders(declaring string, entities []string) []string {
	var out []string
	for _, e := range entities {
		for _, c := range m.chain(e) {
			if c == declaring {
				out = append(out, e)
				break
			}
		}
	}
	if len(out) == 0 {
		specs := m.specializations(declaring)
		if len(specs) == 1 {
			// Named after the one entity it can be shown through, as mxbuild
			// names it (Administration.Account.FullName shown through
			// JTSBootLogboek.Bemanning is reported "in entity Bemanning").
			return []string{specs[0], declaring}
		}
		out = append([]string{declaring}, specs...)
	}
	return out
}

func (m *reachModel) specializations(entity string) []string {
	var out []string
	seen := map[string]bool{entity: true}
	queue := []string{entity}
	for len(queue) > 0 {
		e := queue[0]
		queue = queue[1:]
		for child, parent := range m.gen {
			if parent == e && !seen[child] {
				seen[child] = true
				out = append(out, child)
				queue = append(queue, child)
			}
		}
	}
	sort.Strings(out)
	return out
}

func loadReachModel(ctx *linter.LintContext) *reachModel {
	m := &reachModel{
		edges: map[string][]reachEdge{}, snippets: map[string]bool{}, module: map[string]string{},
		market: map[string]bool{}, views: map[string]map[string]bool{}, executes: map[string]map[string]bool{},
		pages: map[string]bool{}, nanoflows: map[string]bool{},
		gen: map[string]string{}, reads: map[string]map[string]bool{}, members: map[string]map[string]bool{},
		listed: map[string]map[string]bool{}, defaultRO: map[string]map[string]bool{}, roleHomes: map[string]map[string][]string{}, profileHomes: map[string]string{},
		ids: map[string]string{},
	}
	query := func(q string, scan func(cols []string)) {
		rows, err := ctx.Query(q)
		if err != nil {
			return
		}
		defer rows.Close()
		cols, _ := rows.Columns()
		vals := make([]any, len(cols))
		strs := make([]string, len(cols))
		for i := range vals {
			vals[i] = new(any)
		}
		for rows.Next() {
			if rows.Scan(vals...) != nil {
				continue
			}
			for i, v := range vals {
				strs[i] = ""
				if x := *(v.(*any)); x != nil {
					strs[i] = fmt.Sprint(x)
				}
			}
			scan(strs)
		}
	}
	query(`SELECT Name, COALESCE(Source, '') FROM modules`, func(c []string) { m.market[c[0]] = c[1] != "" })
	query(`SELECT QualifiedName, ModuleName, Id FROM pages`, func(c []string) {
		n := node(nodePage, c[0])
		m.pages[c[0]] = true
		m.module[n] = c[1]
		m.ids[n] = c[2]
		if m.views[n] == nil {
			m.views[n] = map[string]bool{}
		}
	})
	query(`SELECT QualifiedName, ModuleName, Id FROM snippets`, func(c []string) {
		n := node(nodeSnippet, c[0])
		m.module[n] = c[1]
		m.ids[n] = c[2]
		m.snippets[c[0]] = true
	})
	query(`SELECT QualifiedName FROM nanoflows`, func(c []string) { m.nanoflows[c[0]] = true })
	query(`SELECT QualifiedName, COALESCE(Generalization, '') FROM entities`, func(c []string) {
		if c[1] != "" {
			m.gen[c[0]] = c[1]
		}
	})
	// A member read only in a text template parameter's expression is not
	// checked by mxbuild (refs.Via, ako/mxcli#3357).
	query(`SELECT SourceType, SourceName, RefKind, TargetType, TargetName FROM refs
		WHERE RefKind IN ('show_page', 'snippet_call', 'action', 'call', 'member', 'datasource')
		AND Via != 'template_expression'`, func(c []string) {
		e := reachEdge{kind: c[2], targetType: c[3], target: c[4]}
		for _, kind := range m.sourceKinds(c[0], c[1]) {
			src := node(kind, c[1])
			m.edges[src] = append(m.edges[src], e)
		}
	})
	query(`SELECT COALESCE(TargetPage, ''), COALESCE(TargetMicroflow, '') FROM navigation_menu_items`, func(c []string) {
		if c[0] != "" {
			m.entries = append(m.entries, node(nodePage, c[0]))
		}
		if c[1] != "" {
			m.entries = append(m.entries, m.flowNode(c[1]))
		}
	})
	query(`SELECT ProfileName, COALESCE(HomePage, ''), COALESCE(HomePageType, '') FROM navigation_profiles`, func(c []string) {
		if c[1] == "" {
			m.profileHomes[c[0]] = ""
			return
		}
		if strings.EqualFold(c[2], nodeMicroflow) || strings.EqualFold(c[2], nodeNanoflow) {
			m.profileHomes[c[0]] = m.flowNode(c[1])
		} else {
			m.profileHomes[c[0]] = node(nodePage, c[1])
		}
	})
	query(`SELECT ProfileName, UserRole, COALESCE(Page, ''), COALESCE(Microflow, '') FROM navigation_role_homes`, func(c []string) {
		if m.roleHomes[c[0]] == nil {
			m.roleHomes[c[0]] = map[string][]string{}
		}
		if c[2] != "" {
			m.roleHomes[c[0]][c[1]] = append(m.roleHomes[c[0]][c[1]], node(nodePage, c[2]))
		}
		if c[3] != "" {
			m.roleHomes[c[0]][c[1]] = append(m.roleHomes[c[0]][c[1]], m.flowNode(c[3]))
		}
	})
	for p := range ctx.Permissions() {
		switch {
		case p.ElementType == "PAGE" && p.AccessType == "VIEW":
			reachGrant(m.views, node(nodePage, p.ElementName), p.ModuleRoleName)
		case (p.ElementType == "MICROFLOW" || p.ElementType == "NANOFLOW") && p.AccessType == "EXECUTE":
			reachGrant(m.executes, node(p.ElementType, p.ElementName), p.ModuleRoleName)
		case p.ElementType == "ENTITY" && p.AccessType == "READ" && p.MemberName == "":
			reachGrant(m.reads, p.ElementName, p.ModuleRoleName)
			if p.DefaultMemberAccessRights == "ReadOnly" || p.DefaultMemberAccessRights == "ReadWrite" {
				reachGrant(m.defaultRO, p.ElementName, p.ModuleRoleName)
			}
		case p.ElementType == "ENTITY" && p.AccessType == "MEMBER_READ" && p.MemberName != "":
			reachGrant(m.members, p.ElementName+"\x00"+p.MemberName, p.ModuleRoleName)
			reachGrant(m.listed, p.ElementName, p.ModuleRoleName)
		}
	}
	return m
}

// flowNode is the node of a flow a navigation item or home names: the
// nanoflow of that name if there is one, else the microflow.
func (m *reachModel) flowNode(name string) string {
	if m.nanoflows[name] {
		return node(nodeNanoflow, name)
	}
	return node(nodeMicroflow, name)
}

// sourceKinds are the node kinds a reference's source stands for. The
// catalog records its type (refs.SourceType), which is the one kind; a source
// whose type is none of the four is placed by the documents of its name, and
// failing those stands for either kind of flow.
func (m *reachModel) sourceKinds(sourceType, name string) []string {
	switch sourceType {
	case nodePage, nodeSnippet, nodeMicroflow, nodeNanoflow:
		return []string{sourceType}
	}
	switch {
	case m.pages[name]:
		return []string{nodePage}
	case m.snippets[name]:
		return []string{nodeSnippet}
	case m.nanoflows[name]:
		return []string{nodeNanoflow}
	}
	return []string{nodeMicroflow, nodeNanoflow}
}

func reachGrant(m map[string]map[string]bool, key, role string) {
	if m[key] == nil {
		m[key] = map[string]bool{}
	}
	m[key][role] = true
}

func reachAny(granted map[string]bool, roles []string) bool {
	for _, r := range roles {
		if granted[r] {
			return true
		}
	}
	return false
}

// roleVisibility answers whether everything a page or snippet shows of an
// entity or attribute sits inside widgets a user role cannot see.
//
// ako/mxcli#2356: mxbuild does not check read access for a widget hidden from
// the role by `Visible: roles (…)` (ConditionalVisibilitySettings.ModuleRoles),
// so data inside a container visible only to administrators is no CE2729 for a
// user role without that module role. The catalog's refs do not say which
// widget a reference sits in, so the stored widget tree is read.
type roleVisibility struct {
	reader linter.LintReader
	ids    map[string]string
	units  map[string]map[string]any
}

func newRoleVisibility(reader linter.LintReader, ids map[string]string) *roleVisibility {
	return &roleVisibility{reader: reader, ids: ids, units: map[string]map[string]any{}}
}

func (v *roleVisibility) unit(doc string) map[string]any {
	if u, ok := v.units[doc]; ok {
		return u
	}
	var u map[string]any
	if id := v.ids[doc]; id != "" && v.reader != nil {
		u, _ = v.reader.GetRawUnit(model.ID(id))
	}
	v.units[doc] = u
	return u
}

// hidden reports whether every occurrence of target (an entity or attribute
// qualified name) in doc is inside a widget whose role restriction excludes
// all of roles. No occurrence found, or an unreadable unit, is not hidden: the
// finding stands.
func (v *roleVisibility) hidden(doc, target string, roles map[string]bool) bool {
	u := v.unit(doc)
	if u == nil {
		return false
	}
	seen, visible := 0, false
	var walk func(node any, hiddenAbove bool)
	walk = func(node any, hiddenAbove bool) {
		if visible {
			return
		}
		switch n := node.(type) {
		case map[string]any:
			h := hiddenAbove || restrictsAway(n["ConditionalVisibilitySettings"], roles)
			for _, val := range n {
				walk(val, h)
			}
		case []any:
			for _, val := range n {
				walk(val, hiddenAbove)
			}
		case string:
			if refersTo(n, target) {
				seen++
				if !hiddenAbove {
					visible = true
				}
			}
		}
	}
	walk(u, false)
	return seen > 0 && !visible
}

// restrictsAway reports whether a ConditionalVisibilitySettings value limits
// the widget to module roles of which roles holds none.
func restrictsAway(settings any, roles map[string]bool) bool {
	s, ok := settings.(map[string]any)
	if !ok {
		return false
	}
	list, _ := s["ModuleRoles"].([]any)
	restricted := false
	for _, r := range list {
		name, ok := r.(string)
		if !ok {
			continue // the array's leading type marker
		}
		restricted = true
		if roles[name] {
			return false
		}
	}
	return restricted
}

// refersTo reports whether a stored string names target, alone or as a step
// of an association path ("Mod.Assoc/Mod.Entity").
func refersTo(s, target string) bool {
	if s == target {
		return true
	}
	for _, step := range strings.Split(s, "/") {
		if step == target {
			return true
		}
	}
	return false
}
