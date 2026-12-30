// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
)

// WritableWithoutInputRule flags attributes a user role may write that no
// page the role can open lets it edit, and no nanoflow it can run changes
// (ako/mxcli#3369, rule 1).
//
// Entity access is enforced on the server for whatever the client sends, not
// for what the pages show. A write grant with no input behind it is a grant
// nobody needs, and it lets a crafted request change the value: in the
// benchmark behind the issue a guest could send a cart's price, or an order's
// status and total, along with a page action. Strict mode does not stop it,
// because the change travels with an object the action already sends.
//
// What counts as a legitimate writer, for user role U:
//   - an input widget (text box, text area, date picker, check box, drop-down,
//     radio buttons, or a pluggable widget's attribute property, Data grid 2,
//     its filters, galleries and charts aside) bound to the attribute on a page
//     one of U's module roles may view, in its layout (and that layout's
//     master layouts), or in a snippet any of these places, unless the widget
//     is never editable;
//   - a Change or Create object activity setting it in a nanoflow one of U's
//     module roles may execute: a nanoflow change needs the client write grant.
//
// A microflow does not count: it writes without entity access unless told to
// apply it, so it needs no grant. A JavaScript action that sets a value is not
// seen. Calculated and AutoNumber attributes are not reported: the client
// cannot write them anyway.
//
// Severity: warning for the anonymous user role when guest access is on,
// info for other roles. Number and enumeration attributes are listed first,
// since prices, totals and statuses live there.
type WritableWithoutInputRule struct{}

// NewWritableWithoutInputRule creates the rule.
func NewWritableWithoutInputRule() *WritableWithoutInputRule { return &WritableWithoutInputRule{} }

func (r *WritableWithoutInputRule) ID() string       { return "SEC014" }
func (r *WritableWithoutInputRule) Name() string     { return "WritableWithoutInput" }
func (r *WritableWithoutInputRule) Category() string { return "security" }
func (r *WritableWithoutInputRule) DefaultSeverity() linter.Severity {
	return linter.SeverityInfo
}

func (r *WritableWithoutInputRule) Description() string {
	return "A user role may write an attribute that no page it can open lets it edit, so the grant is only useful to a crafted request"
}

// RequiredCatalogMode: the rule reads permissions and pages.
func (r *WritableWithoutInputRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

// Check compares, per user role, the attributes it may write with those its
// pages and nanoflows write.
func (r *WritableWithoutInputRule) Check(ctx *linter.LintContext) []linter.Violation {
	reader := ctx.Reader()
	if reader == nil {
		return nil
	}
	ps, err := reader.GetProjectSecurity()
	if err != nil || ps == nil {
		return nil
	}

	grants := writeGrants{}
	views := map[string][]string{}    // module role -> pages
	executes := map[string][]string{} // module role -> nanoflows
	for p := range ctx.Permissions() {
		switch {
		case p.ElementType == "ENTITY" && p.AccessType == "MEMBER_WRITE" && p.MemberName != "":
			grants.add(p.ModuleRoleName, p.ElementName, p.MemberName)
		case p.ElementType == "PAGE" && p.AccessType == "VIEW":
			views[p.ModuleRoleName] = append(views[p.ModuleRoleName], p.ElementName)
		case p.ElementType == "NANOFLOW" && p.AccessType == "EXECUTE":
			executes[p.ModuleRoleName] = append(executes[p.ModuleRoleName], p.ElementName)
		}
	}
	if len(grants) == 0 {
		return nil
	}

	docIDs := map[string]string{}
	for _, table := range []string{"pages", "snippets", "layouts"} {
		for qn, d := range catalogDocuments(ctx, table) {
			docIDs[qn] = d.ID
		}
	}
	nanoflowIDs := map[string]string{}
	for qn, d := range catalogDocuments(ctx, "microflows") {
		if d.Kind == "NANOFLOW" {
			nanoflowIDs[qn] = d.ID
		}
	}
	// Only the user's own modules are reported: a Marketplace module's access
	// rules are replaced on its next update.
	owned := map[string]bool{}
	for m := range ctx.Modules() {
		owned[m.Name] = true
	}
	rawOf := func(id string) map[string]any {
		if id == "" {
			return nil
		}
		raw, err := reader.GetRawUnit(model.ID(id))
		if err != nil {
			return nil
		}
		return raw
	}
	pageInputs := map[string]map[string]bool{}
	inputsOfPage := func(qn string) map[string]bool {
		if m, ok := pageInputs[qn]; ok {
			return m
		}
		m := editedAttributes(rawOf(docIDs[qn]), func(s string) map[string]any { return rawOf(docIDs[s]) })
		pageInputs[qn] = m
		return m
	}
	nanoflowWrites := map[string]map[string]bool{}
	writesOfNanoflow := func(qn string) map[string]bool {
		if m, ok := nanoflowWrites[qn]; ok {
			return m
		}
		m := rawMemberChanges(rawOf(nanoflowIDs[qn]))
		nanoflowWrites[qn] = m
		return m
	}

	attrs := map[string]map[string]linter.Attribute{}
	attribute := func(entity, name string) (linter.Attribute, bool) {
		m, ok := attrs[entity]
		if !ok {
			m = map[string]linter.Attribute{}
			for a := range ctx.AttributesFor(entity) {
				m[a.Name] = a
			}
			attrs[entity] = m
		}
		a, ok := m[name]
		return a, ok
	}

	var userRoles []string
	moduleRolesOf := map[string][]string{}
	for _, ur := range ps.UserRoles {
		userRoles = append(userRoles, ur.Name)
		moduleRolesOf[ur.Name] = ur.ModuleRoles
	}
	sort.Strings(userRoles)

	var violations []linter.Violation
	for _, ur := range userRoles {
		roles := moduleRolesOf[ur]
		edited := map[string]bool{}
		for _, mr := range roles {
			for _, pg := range views[mr] {
				for a := range inputsOfPage(pg) {
					edited[a] = true
				}
			}
			for _, nf := range executes[mr] {
				for a := range writesOfNanoflow(nf) {
					edited[a] = true
				}
			}
		}
		anonymous := ps.EnableGuestAccess && ur == ps.GuestUserRole
		sev := linter.SeverityInfo
		who := "User role " + ur
		if anonymous {
			sev = linter.SeverityWarning
			who = "The anonymous user role " + ur
		}
		for _, entity := range grants.entities(roles) {
			module := moduleOf(entity)
			if !owned[module] || ctx.IsExcluded(module) {
				continue
			}
			var members []writableMember
			for _, g := range grants.members(roles, entity) {
				if edited[g.Attribute] {
					continue
				}
				declaring, name := splitMember(g.Attribute)
				a, ok := attribute(declaring, name)
				if !ok || a.IsCalculated || strings.EqualFold(a.DataType, "AutoNumber") {
					continue
				}
				members = append(members, writableMember{Name: name, DataType: a.DataType, ModuleRoles: g.ModuleRoles})
			}
			if len(members) == 0 {
				continue
			}
			sortWritableMembers(members)
			names := make([]string, len(members))
			via := map[string]bool{}
			for i, m := range members {
				names[i] = m.Name
				for _, mr := range m.ModuleRoles {
					via[mr] = true
				}
			}
			violations = append(violations, linter.Violation{
				RuleID:   r.ID(),
				Severity: sev,
				Message: fmt.Sprintf("%s may write %s of %s (through %s), but no page it can open has an input for %s and no nanoflow it can run sets %s. "+
					"The grant only serves a crafted request.",
					who, strings.Join(names, ", "), entity, strings.Join(sortedKeys(via), ", "), pronounFor(len(names)), pronounFor(len(names))),
				Location: linter.Location{
					Module:       module,
					DocumentType: "entity",
					DocumentName: strings.TrimPrefix(entity, module+"."),
				},
				Suggestion: "Make these members read-only (or no access) in the entity access rule for that module role, and set them in a microflow instead.",
			})
		}
	}
	return violations
}

func pronounFor(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// writeGrants is MEMBER_WRITE by module role, entity and qualified member.
type writeGrants map[string]map[string]map[string]bool

func (g writeGrants) add(role, entity, member string) {
	if !strings.Contains(member, ".") {
		member = entity + "." + member
	}
	if g[role] == nil {
		g[role] = map[string]map[string]bool{}
	}
	if g[role][entity] == nil {
		g[role][entity] = map[string]bool{}
	}
	g[role][entity][member] = true
}

func (g writeGrants) entities(roles []string) []string {
	set := map[string]bool{}
	for _, r := range roles {
		for e := range g[r] {
			set[e] = true
		}
	}
	return sortedKeys(set)
}

type grantedMember struct {
	Attribute   string
	ModuleRoles []string
}

func (g writeGrants) members(roles []string, entity string) []grantedMember {
	by := map[string]map[string]bool{}
	for _, r := range roles {
		for m := range g[r][entity] {
			if by[m] == nil {
				by[m] = map[string]bool{}
			}
			by[m][r] = true
		}
	}
	names := make([]string, 0, len(by))
	for m := range by {
		names = append(names, m)
	}
	sort.Strings(names)
	out := make([]grantedMember, 0, len(names))
	for _, m := range names {
		out = append(out, grantedMember{Attribute: m, ModuleRoles: sortedKeys(by[m])})
	}
	return out
}

type writableMember struct {
	Name, DataType string
	ModuleRoles    []string
}

// sortWritableMembers puts numbers and enumerations first, then by name.
func sortWritableMembers(ms []writableMember) {
	rank := func(t string) int {
		switch strings.ToLower(t) {
		case "integer", "long", "decimal", "float", "currency", "enumeration":
			return 0
		}
		return 1
	}
	sort.SliceStable(ms, func(i, j int) bool {
		if ri, rj := rank(ms[i].DataType), rank(ms[j].DataType); ri != rj {
			return ri < rj
		}
		return ms[i].Name < ms[j].Name
	})
}

// classicInputWidgets are the built-in widgets that edit their AttributeRef.
var classicInputWidgets = map[string]bool{
	"Forms$TextBox":          true,
	"Forms$TextArea":         true,
	"Forms$DatePicker":       true,
	"Forms$CheckBox":         true,
	"Forms$DropDown":         true,
	"Forms$RadioButtonGroup": true,
}

// displayOnlyPluggable: a pluggable widget whose attribute properties show,
// sort or filter values rather than edit them.
func displayOnlyPluggable(widgetID string) bool {
	id := strings.ToLower(widgetID)
	return strings.Contains(id, "datagrid") || strings.Contains(id, "gallery") || strings.Contains(id, "chart")
}

// editedAttributes is every attribute an input widget in raw, in its layout
// chain, or in a snippet any of them places, is bound to. doc resolves a
// snippet or layout by qualified name.
func editedAttributes(raw map[string]any, doc func(string) map[string]any) map[string]bool {
	out := map[string]bool{}
	open := map[string]bool{}
	var walk func(v any, inPluggable bool)
	walk = func(v any, inPluggable bool) {
		switch val := v.(type) {
		case map[string]any:
			t := extractStr(val["$Type"])
			switch {
			case classicInputWidgets[t]:
				if extractStr(val["Editable"]) != "Never" {
					if ref, ok := val["AttributeRef"].(map[string]any); ok {
						if a := extractStr(ref["Attribute"]); a != "" {
							out[a] = true
						}
					}
				}
			case t == "CustomWidgets$CustomWidget":
				typ, _ := val["Type"].(map[string]any)
				inPluggable = !displayOnlyPluggable(extractStr(typ["WidgetId"]))
			case t == "CustomWidgets$WidgetValue" && inPluggable:
				if ref, ok := val["AttributeRef"].(map[string]any); ok {
					if a := extractStr(ref["Attribute"]); a != "" {
						out[a] = true
					}
				}
			case t == "Forms$SnippetCallWidget" && doc != nil:
				fc, _ := val["FormCall"].(map[string]any)
				if qn := extractStr(fc["Form"]); qn != "" && !open[qn] {
					if sraw := doc(qn); sraw != nil {
						open[qn] = true
						walk(sraw, false)
						delete(open, qn)
					}
				}
			}
			for _, child := range val {
				walk(child, inPluggable)
			}
		case []any:
			for _, child := range val {
				walk(child, inPluggable)
			}
		case bson.A:
			for _, child := range val {
				walk(child, inPluggable)
			}
		}
	}
	// The widgets of the page's layout, and of the master layouts that one is
	// built on, are on the page too (ako/mxcli#3384).
	seen := map[string]bool{}
	for d := raw; d != nil; {
		walk(d, false)
		qn := layoutNameOf(d)
		if qn == "" || seen[qn] || doc == nil {
			break
		}
		seen[qn] = true
		d = doc(qn)
	}
	return out
}

// layoutNameOf is the layout a page (FormCall.Form) or a layout
// (Content.LayoutCall.Form, null when it has no master) is built on.
func layoutNameOf(raw map[string]any) string {
	call, _ := raw["FormCall"].(map[string]any)
	if content, ok := raw["Content"].(map[string]any); ok {
		call, _ = content["LayoutCall"].(map[string]any)
	}
	return extractStr(call["Form"])
}

// rawMemberChanges is every attribute a stored flow's Create or Change object
// activities set. Their items are stored as Microflows$ChangeActionItem, the
// storage name of what the SDK calls MemberChange (ako/mxcli#3384).
func rawMemberChanges(raw map[string]any) map[string]bool {
	out := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch val := v.(type) {
		case map[string]any:
			if extractStr(val["$Type"]) == "Microflows$ChangeActionItem" {
				if a := extractStr(val["Attribute"]); a != "" {
					out[a] = true
				}
			}
			for _, child := range val {
				walk(child)
			}
		case []any:
			for _, child := range val {
				walk(child)
			}
		case bson.A:
			for _, child := range val {
				walk(child)
			}
		}
	}
	if raw != nil {
		walk(raw)
	}
	return out
}
