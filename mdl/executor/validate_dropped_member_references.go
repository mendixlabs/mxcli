// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// droppedMemberRefRule is the rule ID for "this script drops an attribute, entity,
// association, microflow, nanoflow, page, enumeration or workflow that something
// still uses", and for "edits a workflow activity away from a microflow that
// targets it" (validate_workflow_activity_targets.go).
const droppedMemberRefRule = "MDL108"

// Dropping an attribute, an entity or an association that a document still uses
// breaks that document. Measured on MxBuild 11.16.1, ONE project per case (CE1613
// is an unresolved reference and hides every other error):
//
//	drop attribute used in a microflow `change`      CE1613 on the microflow
//	  ... in a page, a snippet or a nanoflow         CE1613 on each
//	  ... only in a retrieve's XPath                 CE0161 on the microflow
//	  ... only in an expression (`$P/Code`)          CE0117 on the microflow or snippet
//	drop entity used as a microflow parameter        CE1613
//	drop association used by a retrieve or a page    CE1613
//	drop entity that only an association points at   clean (the association goes with it)
//	drop entity, association or attribute a view     CE0174 on the view entity
//	  entity's OQL names (11.18.0, ako/mxcli#3356)
//	drop the attribute, then add it again            clean
//
// Dropping a DOCUMENT is the same failure (ako/mxcli#2915), measured on MxBuild
// 11.12.6 the same way — CE1613 at every user, nothing else:
//
//	drop microflow a flow calls / an entity's event handler names
//	drop nanoflow behind a page's action button
//	drop page a microflow shows / only the navigation shows
//	drop enumeration typing an attribute, or whose value a flow uses
//	drop workflow a microflow or a workflow calls, or whose activity a
//	  microflow notifies or activates (11.18.0)
//
// `check` passed every rejected case and `exec` applied it, with at most a "may
// still reference" warning — `drop entity` said nothing at all — so the project
// stopped building and only `mx check` said why. The catalog already holds the
// references (`show references to`), so this reads them.
//
// What is NOT reported: a document the script itself drops, creates, replaces or
// alters (it may well fix the reference, and a verdict on a half-known result would
// be a guess); a member the script puts back; a source of a type the build was not
// measured on (a mapping). The catalog is a full build, so it is only opened for a
// script that drops one of these, or that leaves a workflow without an activity a
// microflow could target (lostWorkflowTargets) — another script pays nothing.
func (e *Executor) CheckDroppedMemberReferences(prog *ast.Program) []linter.Violation {
	if e == nil || prog == nil {
		return nil
	}
	drops := scriptDropsReferencedKind(prog)
	if !drops && !scriptRewritesWorkflow(prog) {
		return nil
	}
	ctx := e.newExecContext(context.Background())
	defer ctx.releaseCatalog()
	if !ctx.Connected() {
		return nil
	}
	if !drops && len(lostWorkflowTargets(ctx, prog)) == 0 {
		return nil
	}
	if err := ensureCatalog(ctx, true); err != nil {
		return nil
	}
	return CheckDroppedMemberReferences(ctx, prog)
}

// measuredReferenceSources are the document kinds MxBuild was measured to reject
// (CE1613, or CE0161 for an XPath) when something they use is gone.
var measuredReferenceSources = "'MICROFLOW','NANOFLOW','PAGE','SNIPPET'"

// measuredDocumentReferenceSources adds, for a dropped document, the two users
// measured beyond those: an entity (an enumeration attribute's type, an event
// handler) and a navigation profile (home page, menu item).
var measuredDocumentReferenceSources = measuredReferenceSources + ",'ENTITY','NAVIGATION'"

// measuredMicroflowReferenceSources adds, for a dropped microflow, the users
// that name a microflow and are no flow, page or entity — each measured on
// MxBuild 11.17.0, one project per case, `check --references` passing every one
// and `mx check` then reporting CE1613 at the user:
//
//	a scheduled event's microflow               at Scheduled event 'M.E'
//	after-startup / before-shutdown microflow   at Runtime settings
//	a published REST operation's microflow      at Operation GET /items
//	a published REST service's auth microflow   at Published REST service 'M.S'
//	a published OData read/auth/action flow     at Published entity / service / microflow
//	a business event service's handler          at Business Events Service 'M.S'
//
// A task queue's edge is not here: the queued microflow is named by the call
// activity that places it, a MICROFLOW source already reported.
var measuredMicroflowReferenceSources = measuredDocumentReferenceSources +
	",'SCHEDULED_EVENT','PROJECT_SETTINGS','PUBLISHED_REST_OPERATION','PUBLISHED_REST_SERVICE'," +
	"'PUBLISHED_ODATA_SERVICE','BUSINESS_EVENT_SERVICE'"

// measuredWorkflowReferenceSources adds, for a dropped workflow, the workflow
// that calls it — CE1613 at its Call workflow activity (mx check 11.18.0).
var measuredWorkflowReferenceSources = measuredReferenceSources + ",'WORKFLOW'"

func scriptRewritesWorkflow(prog *ast.Program) bool {
	for _, stmt := range prog.Statements {
		switch stmt.(type) {
		case *ast.CreateWorkflowStmt, *ast.AlterWorkflowStmt:
			return true
		}
	}
	return false
}

func scriptDropsReferencedKind(prog *ast.Program) bool {
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.DropEntityStmt, *ast.DropAssociationStmt,
			*ast.DropMicroflowStmt, *ast.DropNanoflowStmt, *ast.DropPageStmt, *ast.DropEnumerationStmt,
			*ast.DropWorkflowStmt:
			return true
		case *ast.AlterEntityStmt:
			if s.Operation == ast.AlterEntityDropAttribute {
				return true
			}
		}
	}
	return false
}

// CheckDroppedMemberReferences is the ExecContext-level entry point; it judges
// against the catalog already loaded in ctx and returns nothing without one.
func CheckDroppedMemberReferences(ctx *ExecContext, prog *ast.Program) []linter.Violation {
	if ctx == nil || ctx.Catalog == nil || prog == nil {
		return nil
	}
	rewritten := rewrittenDocuments(prog)
	var out []linter.Violation
	for i, stmt := range prog.Statements {
		var (
			target, what string
			prefix       bool
			module, doc  string
			docType      = "entity"
			sources      = measuredReferenceSources
			ce           = "CE1613 \"The selected … no longer exists\" on each (CE0117 where it is in an expression, CE0161 in an XPath)"
			restored     func(ast.Statement) bool
			lister       string
		)
		// dropped is the case shared by the document drops: an exact name (an
		// enumeration's values and a workflow's activities are named under it,
		// hence the prefix), put back only by a create of the same kind.
		dropped := func(kind string, name ast.QualifiedName, values bool) {
			target, prefix = name.String(), values
			what = "drop " + kind + " " + name.String()
			module, doc, docType = name.Module, name.Name, kind
			sources = measuredDocumentReferenceSources
			ce = "CE1613 \"The selected … no longer exists\" on each"
			lister = "`show references to " + target + "` lists them."
			restored = func(later ast.Statement) bool {
				n, ok := createdDocument(later, kind)
				return ok && strings.EqualFold(n.String(), name.String())
			}
		}
		switch s := stmt.(type) {
		case *ast.AlterEntityStmt:
			if s.Operation != ast.AlterEntityDropAttribute {
				continue
			}
			target = s.Name.String() + "." + s.AttributeName
			what = fmt.Sprintf("alter entity %s drop attribute %q", s.Name, s.AttributeName)
			module, doc = s.Name.Module, s.Name.Name
			restored = func(later ast.Statement) bool { return restoresAttribute(later, s.Name, s.AttributeName) }
		case *ast.DropEntityStmt:
			target, prefix = s.Name.String(), true
			what = "drop entity " + s.Name.String()
			module, doc = s.Name.Module, s.Name.Name
			restored = func(later ast.Statement) bool {
				c, ok := later.(*ast.CreateEntityStmt)
				return ok && strings.EqualFold(c.Name.String(), s.Name.String())
			}
		case *ast.DropAssociationStmt:
			target = s.Name.String()
			what = "drop association " + s.Name.String()
			module, doc = s.Name.Module, s.Name.Name
			restored = func(later ast.Statement) bool {
				c, ok := later.(*ast.CreateAssociationStmt)
				return ok && strings.EqualFold(c.Name.String(), s.Name.String())
			}
		case *ast.DropMicroflowStmt:
			dropped("microflow", s.Name, false)
			sources = measuredMicroflowReferenceSources
		case *ast.DropNanoflowStmt:
			dropped("nanoflow", s.Name, false)
		case *ast.DropPageStmt:
			dropped("page", s.Name, false)
		case *ast.DropEnumerationStmt:
			dropped("enumeration", s.Name, true)
		case *ast.DropWorkflowStmt:
			dropped("workflow", s.Name, true)
			sources = measuredWorkflowReferenceSources
			// An activity's users are recorded against the activity.
			lister = "`show references to " + target + "` lists who calls it, `show references to " + target + ".<activity>` who notifies or activates one of its activities."
		default:
			continue
		}
		if lister == "" {
			lister = "`show references to " + target + "` lists them."
		}
		put := false
		for _, later := range prog.Statements[i+1:] {
			if restored(later) {
				put = true
				break
			}
		}
		if put {
			continue
		}
		users := referencingDocuments(ctx, target, prefix, "", sources, rewritten)
		if len(users) == 0 {
			continue
		}
		out = append(out, linter.Violation{
			RuleID:   droppedMemberRefRule,
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"`%s` leaves %s still using it — mxbuild reports %s, and exec applies the drop",
				what, describeUsers(users), ce),
			Location:   linter.Location{Module: module, DocumentType: docType, DocumentName: doc},
			Suggestion: "Change those first (an `alter` of each, or drop them in this script), or keep what is dropped. " + lister,
		})
	}
	return append(out, checkLostWorkflowTargets(ctx, lostWorkflowTargets(ctx, prog), rewritten)...)
}

// createdDocument is the name a statement creates a document of kind under.
func createdDocument(stmt ast.Statement, kind string) (ast.QualifiedName, bool) {
	switch s := stmt.(type) {
	case *ast.CreateMicroflowStmt:
		return s.Name, kind == "microflow"
	case *ast.CreateNanoflowStmt:
		return s.Name, kind == "nanoflow"
	case *ast.CreatePageStmtV3:
		return s.Name, kind == "page"
	case *ast.CreateEnumerationStmt:
		return s.Name, kind == "enumeration"
	case *ast.CreateWorkflowStmt:
		return s.Name, kind == "workflow"
	}
	return ast.QualifiedName{}, false
}

// restoresAttribute reports whether a later statement puts the attribute back.
func restoresAttribute(stmt ast.Statement, entity ast.QualifiedName, attr string) bool {
	switch s := stmt.(type) {
	case *ast.AlterEntityStmt:
		return s.Operation == ast.AlterEntityAddAttribute && s.Attribute != nil &&
			strings.EqualFold(s.Name.String(), entity.String()) && strings.EqualFold(s.Attribute.Name, attr)
	case *ast.CreateEntityStmt:
		if !strings.EqualFold(s.Name.String(), entity.String()) {
			return false
		}
		for _, a := range s.Attributes {
			if strings.EqualFold(a.Name, attr) {
				return true
			}
		}
	}
	return false
}

type referenceUser struct{ kind, name string }

// referencingDocuments is every source of a measured kind that refers to target
// (or, for an entity, enumeration or workflow, to one of its members) and that
// the script does not touch. refKind narrows to one kind of reference; "" is any.
func referencingDocuments(ctx *ExecContext, target string, prefix bool, refKind, sources string, rewritten map[string]bool) []referenceUser {
	esc := escapeSQLString(target)
	where := fmt.Sprintf("lower(TargetName) = lower('%s')", esc)
	if prefix {
		where = fmt.Sprintf(`(%s or lower(TargetName) like lower('%s.%%') escape '\')`, where, escapeSQLString(escapeSQLLike(target)))
	}
	if refKind != "" {
		where += " and RefKind = '" + escapeSQLString(refKind) + "'"
	}
	// A view entity's query (an ENTITY source with a `retrieve` or `member`
	// edge, the only ones an entity makes) breaks the same way: measured on
	// MxBuild 11.18.0, dropping the association, an attribute or the entity it
	// names is CE0174 "Error(s) in OQL query" on the view entity
	// (ako/mxcli#3356).
	res, err := ctx.Catalog.Query(`select distinct SourceType, SourceName from refs where ` + where +
		` and (SourceType in (` + sources + `) or (SourceType = 'ENTITY' and RefKind in ('retrieve', 'member')))` +
		` order by SourceType, SourceName`)
	if err != nil || res == nil {
		return nil
	}
	var out []referenceUser
	for _, row := range res.Rows {
		if len(row) < 2 {
			continue
		}
		kind, name := strings.ToLower(fmt.Sprint(row[0])), fmt.Sprint(row[1])
		if rewritten[kind+":"+strings.ToLower(name)] {
			continue
		}
		// An operation is named "<service> <resource> <method>": the script
		// rewrites it by creating, altering or dropping its service.
		if svc, _, ok := strings.Cut(name, " "); ok && kind == "published_rest_operation" &&
			rewritten["published_rest_service:"+strings.ToLower(svc)] {
			continue
		}
		out = append(out, referenceUser{kind: kind, name: name})
	}
	return out
}

func describeUsers(users []referenceUser) string {
	const show = 6
	parts := make([]string, 0, show)
	for i, u := range users {
		if i == show {
			break
		}
		parts = append(parts, strings.ReplaceAll(u.kind, "_", " ")+" "+u.name)
	}
	s := strings.Join(parts, ", ")
	if len(users) > show {
		s += fmt.Sprintf(" and %d more", len(users)-show)
	}
	return s
}

// rewrittenDocuments is the sources the script drops, creates, replaces or
// alters, keyed "<kind>:<lower-cased qualified name>" with kind as the catalog's
// SourceType lower-cased — a page and a microflow may share a name.
func rewrittenDocuments(prog *ast.Program) map[string]bool {
	out := map[string]bool{}
	add := func(kind string, q ast.QualifiedName) { out[kind+":"+strings.ToLower(q.String())] = true }
	nav := func(profile string) { out["navigation:navigation."+strings.ToLower(profile)] = true }
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.DropMicroflowStmt:
			add("microflow", s.Name)
		case *ast.DropNanoflowStmt:
			add("nanoflow", s.Name)
		case *ast.DropPageStmt:
			add("page", s.Name)
		case *ast.DropSnippetStmt:
			add("snippet", s.Name)
		case *ast.CreateMicroflowStmt:
			add("microflow", s.Name)
		case *ast.CreateNanoflowStmt:
			add("nanoflow", s.Name)
		case *ast.CreatePageStmtV3:
			add("page", s.Name)
		case *ast.CreateSnippetStmtV3:
			add("snippet", s.Name)
		case *ast.AlterFlowStmt:
			if s.Nanoflow {
				add("nanoflow", s.Name)
			} else {
				add("microflow", s.Name)
			}
		case *ast.AlterPageStmt:
			add(strings.ToLower(s.ContainerType), s.PageName)
		case *ast.DropEntityStmt:
			add("entity", s.Name)
		case *ast.CreateEntityStmt:
			add("entity", s.Name)
		case *ast.AlterEntityStmt:
			add("entity", s.Name)
		case *ast.CreateWorkflowStmt:
			add("workflow", s.Name)
		case *ast.AlterWorkflowStmt:
			add("workflow", s.Name)
		case *ast.DropWorkflowStmt:
			add("workflow", s.Name)
		case *ast.CreateNavigationStmt:
			nav(s.ProfileName)
		case *ast.AlterNavigationStmt:
			nav(s.ProfileName)
		case *ast.CreateScheduledEventStmt:
			add("scheduled_event", s.Name)
		case *ast.DropScheduledEventStmt:
			add("scheduled_event", s.Name)
		case *ast.CreatePublishedRestServiceStmt:
			add("published_rest_service", s.Name)
		case *ast.AlterPublishedRestServiceStmt:
			add("published_rest_service", s.Name)
		case *ast.DropPublishedRestServiceStmt:
			add("published_rest_service", s.Name)
		case *ast.CreateODataServiceStmt:
			add("published_odata_service", s.Name)
		case *ast.AlterODataServiceStmt:
			add("published_odata_service", s.Name)
		case *ast.DropODataServiceStmt:
			add("published_odata_service", s.Name)
		case *ast.CreateBusinessEventServiceStmt:
			add("business_event_service", s.Name)
		case *ast.DropBusinessEventServiceStmt:
			add("business_event_service", s.Name)
		case *ast.AlterSettingsStmt:
			// A project setting's source name is its key (AfterStartupMicroflow);
			// setting it again in the script repoints or clears it.
			for k := range s.Properties {
				out["project_settings:"+strings.ToLower(k)] = true
			}
		}
	}
	return out
}
