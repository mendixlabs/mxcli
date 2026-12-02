// Package plan predicts, from the MDL alone, what several scripts touch and where two
// of them collide. It parses each script with the mxcli parser and reads the
// targets off the AST: no project, no copy, no execution. EXPERIMENT.
//
// Usage: mxcli plan a.mdl b.mdl [c.mdl ...]   (the order given is the apply order)
// Exit code 1 when at least one CONFLICT is found.
package plan

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// touch is one thing a statement does to the model.
type touch struct {
	Script string
	Unit   string // the document ("page:M.P", "microflow:M.F", "domainmodel:M"...)
	Elem   string // element inside the unit; "" = the whole document
	Op     string // create, replace, drop, move, set, insert, dropwidget, movewidget, wrap, replacewidget, layout, flowop, flowbody, other
	Props  []string
	Anchor string   // insert position + target, for ordering
	Line   int      // 1-based statement index in the script
	Guess  bool     // statement type not modelled: treated as touching its target as a whole
	Keeps  []string // replacewidget: the widgets the replacement brings, which stay
	Below  []string // dropwidget, replacewidget: the widgets the scripts show inside Elem
}

var readOnlyPrefixes = []string{"Show", "Describe", "Connect", "Disconnect", "Status", "Lint", "Search", "Check", "Help", "Exit", "Set", "Refresh", "Update", "Import", "Export", "Test", "Run", "Explain", "Select", "Sql", "Oql", "Catalog", "Open", "Close"}

func stmtTypeName(s ast.Statement) string {
	n := reflect.TypeOf(s).String()
	n = n[strings.LastIndexByte(n, '.')+1:]
	return n
}

func isReadOnly(name string) bool {
	for _, p := range readOnlyPrefixes {
		if strings.HasPrefix(name, p) && !strings.HasPrefix(name, "SetLayout") {
			return true
		}
	}
	return false
}

func qn(v reflect.Value, field string) (ast.QualifiedName, bool) {
	f := v.FieldByName(field)
	if !f.IsValid() {
		return ast.QualifiedName{}, false
	}
	q, ok := f.Interface().(ast.QualifiedName)
	return q, ok
}

// firstTarget finds what an unmodelled statement is aimed at: the first
// QualifiedName field (other than a list of roles), else the first non-empty
// string among the usual naming fields. The Result is used as a whole-document
// target, which is the conservative reading.
func firstTarget(v reflect.Value) (ast.QualifiedName, bool) {
	for i := 0; i < v.NumField(); i++ {
		if !v.Type().Field(i).IsExported() {
			continue
		}
		if q, ok := v.Field(i).Interface().(ast.QualifiedName); ok && (q.Name != "" || q.Module != "") {
			return q, true
		}
	}
	for _, n := range []string{"Name", "ModuleName", "Module", "ProfileName", "RoleName", "UserName", "ConstantId", "Language", "Target", "FolderPath", "Folder"} {
		if f := v.FieldByName(n); f.IsValid() && f.Kind() == reflect.String && f.String() != "" {
			return ast.QualifiedName{Name: f.String()}, true
		}
	}
	return ast.QualifiedName{}, false
}

func boolField(v reflect.Value, names ...string) bool {
	for _, n := range names {
		if f := v.FieldByName(n); f.IsValid() && f.Kind() == reflect.Bool && f.Bool() {
			return true
		}
	}
	return false
}

func widget(r ast.WidgetRef) string {
	if n := r.Name(); n != "" {
		return n
	}
	return "(page)"
}

func sortedProps(m map[string]interface{}) []string {
	var out []string
	for k := range m {
		out = append(out, strings.ToLower(k))
	}
	sort.Strings(out)
	return out
}

// touches turns one statement into the touches it implies, with no project.
func touches(script string, idx int, s ast.Statement) []touch {
	return touchesWith(script, idx, s, Options{})
}

// touchesWith is touches with what the caller can tell about the project.
func touchesWith(script string, idx int, s ast.Statement, opts Options) []touch {
	name := stmtTypeName(s)
	if isReadOnly(name) {
		return nil
	}
	base := touch{Script: script, Line: idx}
	switch st := s.(type) {
	case *ast.AlterPageStmt:
		unit := strings.ToLower(st.ContainerType) + ":" + st.PageName.String()
		var out []touch
		for _, op := range st.Operations {
			t := base
			t.Unit = unit
			switch o := op.(type) {
			case *ast.SetPropertyOp:
				t.Op, t.Elem, t.Props = "set", widget(o.Target), sortedProps(o.Properties)
				out = append(out, t)
			case *ast.InsertWidgetOp:
				t.Op, t.Elem, t.Anchor = "insert", widget(o.Target), o.Position+" "+widget(o.Target)
				out = append(out, t)
			case *ast.DropWidgetOp:
				for _, tg := range o.Targets {
					d := t
					d.Op, d.Elem = "dropwidget", widget(tg)
					out = append(out, d)
				}
			case *ast.MoveWidgetOp:
				t.Op, t.Elem = "movewidget", widget(o.Target)
				out = append(out, t)
				d := t
				d.Op, d.Elem, d.Anchor = "insert", widget(o.Destination), o.Position+" "+widget(o.Destination)
				out = append(out, d)
			case *ast.WrapWidgetOp:
				t.Op, t.Elem = "wrap", widget(o.Target)
				out = append(out, t)
			case *ast.ReplaceWidgetOp:
				t.Op, t.Elem = "replacewidget", widget(o.Target)
				t.Keeps = widgetNames(o.NewWidgets)
				out = append(out, t)
			case *ast.DropListViewTemplateOp:
				// The template lives inside its list view: it is a change of that widget,
				// and it fails once the other script has dropped, replaced or moved the
				// list view (widget not found).
				t.Op, t.Elem, t.Props = "set", o.ListView, []string{"template:" + strings.ToLower(o.Specialization)}
				out = append(out, t)
			case *ast.SetLayoutOp:
				t.Op, t.Elem = "layout", "(layout)"
				out = append(out, t)
			case *ast.AddVariableOp:
				t.Op, t.Elem = "set", "$var:"+o.Variable.Name
				t.Props = []string{"declared"}
				out = append(out, t)
			case *ast.DropVariableOp:
				t.Op, t.Elem = "dropwidget", "$var:"+o.VariableName
				out = append(out, t)
			case *ast.AddParameterOp:
				t.Op, t.Elem = "set", "$param:"+o.Parameter.Name
				t.Props = []string{"declared"}
				out = append(out, t)
			case *ast.DropParameterOp:
				t.Op, t.Elem = "dropwidget", "$param:"+o.ParameterName
				out = append(out, t)
			default:
				t.Op, t.Elem, t.Guess = "other", "(page)", true
				out = append(out, t)
			}
		}
		return out
	case *ast.AlterFlowStmt:
		unit := st.Kind() + ":" + st.Name.String()
		var out []touch
		for _, op := range st.Operations {
			t := base
			t.Unit = unit
			if op.Op == ast.AlterFlowReplaceBody {
				t.Op, t.Elem = "flowbody", ""
			} else {
				t.Op, t.Elem = "flowop", op.Target
			}
			out = append(out, t)
		}
		return out
	case *ast.AlterWorkflowStmt:
		unit := "workflow:" + st.Name.String()
		var out []touch
		act := func(ref string, at int) string {
			if at > 0 {
				return fmt.Sprintf("act:%s@%d", ref, at)
			}
			return "act:" + ref
		}
		for _, op := range st.Operations {
			t := base
			t.Unit = unit
			switch o := op.(type) {
			case *ast.SetWorkflowPropertyOp:
				t.Op, t.Elem, t.Props = "set", "(workflow)", []string{strings.ToLower(o.Property)}
			case *ast.SetActivityPropertyOp:
				t.Op, t.Elem, t.Props = "set", act(o.ActivityRef, o.AtPosition), []string{strings.ToLower(o.Property)}
			case *ast.InsertAfterOp:
				t.Op, t.Elem, t.Anchor = "insert", act(o.ActivityRef, o.AtPosition), "after "+act(o.ActivityRef, o.AtPosition)
			case *ast.InsertBeforeOp:
				t.Op, t.Elem, t.Anchor = "insert", act(o.ActivityRef, o.AtPosition), "before "+act(o.ActivityRef, o.AtPosition)
			case *ast.DropActivityOp:
				t.Op, t.Elem = "dropwidget", act(o.ActivityRef, o.AtPosition)
			case *ast.ReplaceActivityOp:
				t.Op, t.Elem = "replacewidget", act(o.ActivityRef, o.AtPosition)
			case *ast.InsertOutcomeOp:
				t.Op, t.Elem, t.Anchor = "insert", act(o.ActivityRef, o.AtPosition), "outcome "+o.OutcomeName+" of "+act(o.ActivityRef, o.AtPosition)
			case *ast.DropOutcomeOp:
				t.Op, t.Elem = "dropwidget", act(o.ActivityRef, o.AtPosition)+"/outcome:"+o.OutcomeName
			case *ast.InsertPathOp:
				t.Op, t.Elem, t.Anchor = "insert", act(o.ActivityRef, o.AtPosition), fmt.Sprintf("path %d of %s", o.PathNumber, act(o.ActivityRef, o.AtPosition))
			case *ast.DropPathOp:
				t.Op, t.Elem = "dropwidget", act(o.ActivityRef, o.AtPosition)+"/path:"+o.PathCaption
			case *ast.InsertBranchOp:
				t.Op, t.Elem, t.Anchor = "insert", act(o.ActivityRef, o.AtPosition), "branch "+o.Condition+" of "+act(o.ActivityRef, o.AtPosition)
			case *ast.DropBranchOp:
				t.Op, t.Elem = "dropwidget", act(o.ActivityRef, o.AtPosition)+"/branch:"+o.BranchName
			default:
				t.Op, t.Elem, t.Guess = "other", "(workflow)", true
				t.Props = []string{fmt.Sprintf("%T", op)}
			}
			out = append(out, t)
		}
		return out
	case *ast.AlterNavigationStmt:
		return menuTouches(base, "navigation:"+st.ProfileName, st.Operations)
	case *ast.AlterMenuStmt:
		return menuTouches(base, "menu:"+st.Name.String(), st.Operations)
	case *ast.RenameStmt:
		if st.DryRun {
			return nil
		}
		t := base
		t.Op, t.Props = "rename", []string{st.NewName}
		if st.ObjectType == "entity" || st.ObjectType == "association" {
			prefix := "entity:"
			if st.ObjectType == "association" {
				prefix = "assoc:"
			}
			t.Unit, t.Elem = "domainmodel:"+st.Name.Module, prefix+st.Name.Name
		} else {
			t.Unit = st.ObjectType + ":" + st.Name.String()
		}
		return []touch{t}
	case *ast.AlterPagesLayoutStmt:
		// Two bulk repoints of the same pages to different layouts overwrite each
		// other: key the touch by the pages it covers, not by the target layout.
		scope := st.Module
		if scope == "" {
			scope = "*"
		}
		if st.WhereLayout != nil {
			scope += " where " + st.WhereLayout.String()
		}
		t := base
		t.Unit, t.Op, t.Elem = "pageslayout:"+scope, "layout", "(layout)"
		return []touch{t}
	case *ast.AlterProjectSecurityStmt:
		t := base
		t.Unit, t.Op, t.Elem, t.Props = "settings:security", "set", "(security)", []string{"projectsecurity"}
		return []touch{t}
	case *ast.AlterSettingsStmt:
		t := base
		t.Unit, t.Op, t.Elem = "settings:"+strings.ToLower(st.Section)+":"+st.ConfigName, "set", "(settings)"
		switch {
		case st.ConstantId != "":
			t.Elem, t.Props = "constant:"+st.ConstantId, []string{"value"}
		case st.LanguageCode != "":
			t.Elem, t.Props = "language:"+st.LanguageCode, []string{"enabled"}
		default:
			t.Props = sortedProps(st.Properties)
		}
		return []touch{t}
	case *ast.MoveStmt:
		return moveTouches(base, st)
	case *ast.MoveFolderStmt:
		// Into another module, the folder takes every document in it along. Within
		// its module it is the generic move of one folder, below.
		if st.TargetModule != "" && !strings.EqualFold(st.TargetModule, st.Name.Module) {
			return moveFolderTouches(base, st, opts)
		}
	case *ast.CreateEntityStmt:
		op := "create"
		if st.CreateOrModify {
			op = "replace"
		}
		return []touch{{Script: script, Line: idx, Unit: "domainmodel:" + st.Name.Module, Elem: "entity:" + st.Name.Name, Op: op}}
	case *ast.DropEntityStmt:
		return []touch{{Script: script, Line: idx, Unit: "domainmodel:" + st.Name.Module, Elem: "entity:" + st.Name.Name, Op: "drop"}}
	case *ast.CreateAssociationStmt:
		return []touch{{Script: script, Line: idx, Unit: "domainmodel:" + st.Name.Module, Elem: "assoc:" + st.Name.Name, Op: "create"}}
	case *ast.DropAssociationStmt:
		return []touch{{Script: script, Line: idx, Unit: "domainmodel:" + st.Name.Module, Elem: "assoc:" + st.Name.Name, Op: "drop"}}
	}

	v := reflect.ValueOf(s)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	// Grants and revokes: an additive change to the access of one document.
	if strings.HasPrefix(name, "Grant") || strings.HasPrefix(name, "Revoke") {
		op := "grant"
		kind := strings.TrimPrefix(name, "Grant")
		if strings.HasPrefix(name, "Revoke") {
			op, kind = "revoke", strings.TrimPrefix(name, "Revoke")
		}
		kind = strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(kind, "Stmt"), "Access"))
		var target ast.QualifiedName
		found := false
		for i := 0; i < v.NumField() && !found; i++ {
			if v.Type().Field(i).Name == "Roles" {
				continue
			}
			if q, ok := v.Field(i).Interface().(ast.QualifiedName); ok {
				target, found = q, true
			}
		}
		var roles []string
		if r := v.FieldByName("Roles"); r.IsValid() {
			if rs, ok := r.Interface().([]ast.QualifiedName); ok {
				for _, q := range rs {
					roles = append(roles, strings.ToLower(q.String()))
				}
			}
		}
		sort.Strings(roles)
		if found {
			unit := kind + ":" + target.String()
			if kind == "entity" {
				unit = "domainmodel:" + target.Module
			}
			base.Unit, base.Op, base.Elem, base.Props = unit, op, "access:"+target.String(), roles
			return []touch{base}
		}
	}

	// Generic: a statement with a qualified Name is a whole-document create,
	// replace, drop or move of that document.
	q, ok := qn(v, "Name")
	if !ok {
		q, ok = qn(v, "PageName")
	}
	if !ok {
		q, ok = firstTarget(v)
	}
	if !ok {
		base.Unit, base.Op, base.Guess, base.Props = "module:*", "other", true, []string{name}
		return []touch{base}
	}
	kind := name
	op := "create"
	switch {
	case strings.HasPrefix(kind, "Create"):
		kind = strings.TrimPrefix(kind, "Create")
		if boolField(v, "IsReplace", "IsModify", "CreateOrModify", "CreateOrReplace") {
			op = "replace"
		}
	case strings.HasPrefix(kind, "Drop"):
		kind, op = strings.TrimPrefix(kind, "Drop"), "drop"
	case strings.HasPrefix(kind, "Move"):
		kind, op = strings.TrimPrefix(kind, "Move"), "move"
	case strings.HasPrefix(kind, "Alter"):
		kind, op = strings.TrimPrefix(kind, "Alter"), "replace"
		base.Guess = true
	default:
		base.Guess = true
		op = "replace"
	}
	kind = strings.TrimSuffix(strings.TrimSuffix(kind, "StmtV3"), "Stmt")
	base.Unit = strings.ToLower(kind) + ":" + q.String()
	base.Op = op
	return []touch{base}
}

// moveKind is the kind word of a MOVE's document type as the unit of every
// other statement about that document spells it (`create java action` and
// `drop java action` are "javaaction:M.A"), so a move meets them on one key.
func moveKind(d ast.DocumentType) string {
	return strings.ToLower(strings.ReplaceAll(string(d), " ", ""))
}

// moveTouches reads a MOVE of one document. It is keyed by the document, like a
// create or a drop of it, and has one of two meanings:
//
//   - into another module ("move"): the document is then known by another name,
//     so an alter or a drop of the old name applied after it fails ("not found"),
//     and it collides with anything else that touches the document.
//   - within its module, to a folder or to the module it is already in
//     ("movefolder"): the name and the content stay, so it composes with an alter
//     or a rewrite of the document; compare says what it does collide with.
//
// A move into another module also creates the document under its new name, which
// is what lets a script that creates, drops or alters Other.P collide with the move
// and one that uses it be ordered after it, by the rules of any other create.
//
// An entity lives in its domain model and an ALTER ENTITY is keyed by the entity,
// so a move into another module touches both on the old name; under the new one
// it is an entity created in the domain model of the target module.
func moveTouches(base touch, st *ast.MoveStmt) []touch {
	base.Unit = moveKind(st.DocumentType) + ":" + st.Name.String()
	if st.TargetModule == "" || strings.EqualFold(st.TargetModule, st.Name.Module) {
		base.Op = "movefolder"
		if st.Folder != "" {
			base.Props = []string{st.Folder}
		}
		return []touch{base}
	}
	base.Op, base.Props = "move", []string{strings.ToLower(st.TargetModule)}
	arrived := base
	arrived.Op, arrived.Props = "create", []string{"moved from " + st.Name.String()}
	if st.DocumentType == ast.DocumentTypeEntity {
		dm := base
		dm.Unit, dm.Elem = "domainmodel:"+st.Name.Module, "entity:"+st.Name.Name
		arrived.Unit, arrived.Elem = "domainmodel:"+st.TargetModule, "entity:"+st.Name.Name
		return []touch{dm, base, arrived}
	}
	arrived.Unit = moveKind(st.DocumentType) + ":" + st.TargetModule + "." + st.Name.Name
	return []touch{base, arrived}
}

// widgetTree is what the scripts show of how a page or snippet nests its widgets:
// for each unit, the widgets named inside each widget. Only the widgets written
// out in a script are known (a `create page`, or the body of an insert, replace
// or wrap); the tree of the page as the project has it is not.
type widgetTree map[string]map[string][]string

func (w widgetTree) add(unit, parent, child string) {
	if w[unit] == nil {
		w[unit] = map[string][]string{}
	}
	w[unit][parent] = append(w[unit][parent], child)
}

// adopt records that the named widgets of ws sit inside parent ("" when the
// script does not say), and those of their children inside them. A widget with
// no name (a list view template) lets its children sit inside the parent.
func (w widgetTree) adopt(unit, parent string, ws []*ast.WidgetV3) {
	for _, x := range ws {
		p := parent
		if x.Name != "" {
			if parent != "" {
				w.add(unit, parent, x.Name)
			}
			p = x.Name
		}
		w.adopt(unit, p, x.Children)
	}
}

// widgetNames lists the names of the widgets of ws and of all they hold.
func widgetNames(ws []*ast.WidgetV3) []string {
	var out []string
	for _, x := range ws {
		if x.Name != "" {
			out = append(out, x.Name)
		}
		out = append(out, widgetNames(x.Children)...)
	}
	return out
}

// read adds the nesting a statement writes out.
func (w widgetTree) read(s ast.Statement) {
	switch st := s.(type) {
	case *ast.CreatePageStmtV3:
		w.adopt("page:"+st.Name.String(), "", st.Widgets)
		for _, p := range st.Placeholders {
			w.adopt("page:"+st.Name.String(), "", p.Widgets)
		}
	case *ast.CreateSnippetStmtV3:
		w.adopt("snippet:"+st.Name.String(), "", st.Widgets)
	case *ast.AlterPageStmt:
		unit := strings.ToLower(st.ContainerType) + ":" + st.PageName.String()
		for _, op := range st.Operations {
			switch o := op.(type) {
			case *ast.InsertWidgetOp:
				parent := ""
				if o.Position == "INTO" {
					parent = widget(o.Target)
				}
				w.adopt(unit, parent, o.Widgets)
			case *ast.ReplaceWidgetOp:
				w.adopt(unit, "", o.NewWidgets)
			case *ast.WrapWidgetOp:
				w.adopt(unit, "", o.Container)
			case *ast.MoveWidgetOp:
				if o.Position == "INTO" {
					w.add(unit, widget(o.Destination), widget(o.Target))
				}
			}
		}
	}
}

// below lists every widget the scripts show inside elem of unit, at any depth.
func (w widgetTree) below(unit, elem string) []string {
	seen := map[string]bool{elem: true}
	var out []string
	for queue := []string{elem}; len(queue) > 0; queue = queue[1:] {
		for _, c := range w[unit][queue[0]] {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
				queue = append(queue, c)
			}
		}
	}
	sort.Strings(out)
	return out
}

// FolderDoc is a document a folder holds, as a project names it: Kind is the
// noun for its type ("page", "json structure", "task queue").
type FolderDoc struct{ Kind, Name string }

// Options is what the planner may be given besides the scripts. The zero value
// is the planner with no project, which is what plan has always been.
type Options struct {
	// FolderDocs lists the documents a folder of a module holds, the folders below
	// it included, as the project has them now (scripts applied earlier may have
	// put others there). Without it, a move of a folder into another module is a
	// statement the planner does not model, since it cannot tell what moves.
	FolderDocs func(module, folder string) ([]FolderDoc, error)
}

// moveFolderTouches reads a MOVE FOLDER into another module: every document in
// the folder changes module, so it is one move into another module per document,
// when the project says which they are; the folder is one touch itself, so two
// moves of one folder collide. A folder whose contents are not known, or hold a
// document of a type MOVE does not know, is a statement not modelled.
func moveFolderTouches(base touch, st *ast.MoveFolderStmt, opts Options) []touch {
	unmodelled := func(why string) []touch {
		base.Unit, base.Op, base.Guess = "module:*", "other", true
		base.Props = []string{"move folder " + st.Name.String() + " to " + st.TargetModule + ": " + why}
		return []touch{base}
	}
	if opts.FolderDocs == nil {
		return unmodelled("every document in the folder changes module and the planner does not know which they are (give it the project with --use-project)")
	}
	docs, err := opts.FolderDocs(st.Name.Module, st.Name.Name)
	if err != nil {
		return unmodelled("the project could not list the folder: " + err.Error())
	}
	folder := base
	folder.Unit, folder.Op = "folder:"+st.Name.String(), "move"
	out := []touch{folder}
	for _, d := range docs {
		dt, ok := ast.MoveDocumentTypeByKeyword[strings.ToUpper(strings.ReplaceAll(d.Kind, " ", ""))]
		if !ok {
			return unmodelled("the folder holds " + d.Name + ", a " + d.Kind + ", which MOVE does not know")
		}
		out = append(out, moveTouches(base, &ast.MoveStmt{DocumentType: dt, Name: ast.QualifiedName{Module: st.Name.Module, Name: d.Name}, TargetModule: st.TargetModule})...)
	}
	return out
}

// menuTouches maps the operations of ALTER NAVIGATION / ALTER MENU.
func menuTouches(base touch, unit string, ops []ast.MenuAlterOp) []touch {
	var out []touch
	for _, op := range ops {
		t := base
		t.Unit = unit
		switch o := op.(type) {
		case *ast.InsertMenuItemsOp:
			t.Op, t.Elem, t.Anchor = "insert", "(menu)", "top"
			if o.Target != nil {
				t.Elem, t.Anchor = o.Target.String(), o.Position+" "+o.Target.String()
			}
		case *ast.ReplaceMenuItemOp:
			t.Op, t.Elem = "replacewidget", o.Target.String()
		case *ast.MoveMenuItemOp:
			t.Op, t.Elem = "movewidget", o.Item.String()
			out = append(out, t)
			t.Op, t.Elem, t.Anchor = "insert", o.Target.String(), o.Position+" "+o.Target.String()
		case *ast.DropMenuItemsOp:
			for _, tg := range o.Targets {
				d := t
				d.Op, d.Elem = "dropwidget", tg.String()
				out = append(out, d)
			}
			continue
		case *ast.SetMenuItemOp:
			t.Op, t.Elem = "set", o.Target.String()
			if o.Caption != nil {
				t.Props = append(t.Props, "caption")
			}
			if o.SetAction {
				t.Props = append(t.Props, "onclick")
			}
			if o.SetIcon {
				t.Props = append(t.Props, "icon")
			}
		case *ast.SetNavPageClauseOp, *ast.DropNavPageClauseOp:
			t.Op, t.Elem, t.Props = "set", "(page clauses)", []string{strings.ReplaceAll(op.String(), " ", "_")}
			var clause string
			switch c := op.(type) {
			case *ast.SetNavPageClauseOp:
				clause = c.Clause
				if c.Clause == "home" && c.Home.ForRole != nil {
					clause += ":" + c.Home.ForRole.String()
				}
			case *ast.DropNavPageClauseOp:
				clause = c.Clause
				if c.Role != nil {
					clause += ":" + c.Role.String()
				}
			}
			t.Props = []string{clause}
		default:
			t.Op, t.Elem, t.Guess = "other", "(navigation)", true
		}
		out = append(out, t)
	}
	return out
}

func wholeDoc(t touch) bool {
	switch t.Op {
	case "create", "replace", "drop", "move":
		return t.Elem == "" || strings.HasPrefix(t.Unit, "domainmodel:")
	}
	return false
}

// refsOf collects every qualified name a statement mentions: QualifiedName
// values and strings of the form Module.Name, found by walking the whole node.
func refsOf(s ast.Statement) map[string]bool {
	out := map[string]bool{}
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value, depth int)
	walk = func(v reflect.Value, depth int) {
		// seen already stops a pointer cycle; the depth is only a backstop. Each
		// level of nesting in a statement costs about four steps here (pointer,
		// interface, struct, slice), so a small limit hid references ten levels down.
		if depth > 10000 || !v.IsValid() {
			return
		}
		switch v.Kind() {
		case reflect.Ptr, reflect.Interface:
			if v.IsNil() {
				return
			}
			if v.Kind() == reflect.Ptr {
				if seen[v.Pointer()] {
					return
				}
				seen[v.Pointer()] = true
			}
			walk(v.Elem(), depth+1)
		case reflect.Struct:
			if q, ok := valueAs[ast.QualifiedName](v); ok {
				if q.Module != "" && q.Name != "" {
					out[q.Module+"."+q.Name] = true
				}
				return
			}
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i), depth+1)
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i), depth+1)
			}
		case reflect.Map:
			for _, k := range v.MapKeys() {
				walk(v.MapIndex(k), depth+1)
			}
		case reflect.String:
			if str := v.String(); strings.Count(str, ".") == 1 && !strings.ContainsAny(str, " ()'\"\n") {
				out[str] = true
			}
		}
	}
	walk(reflect.ValueOf(s), 0)
	return out
}

func valueAs[T any](v reflect.Value) (T, bool) {
	var zero T
	if v.CanInterface() {
		if t, ok := v.Interface().(T); ok {
			return t, true
		}
	}
	return zero, false
}

// createdName is the qualified name of the document a touch creates ("" if none).
func createdName(t touch) string {
	if t.Op != "create" && t.Op != "replace" {
		return ""
	}
	if strings.HasPrefix(t.Unit, "domainmodel:") {
		if e, ok := strings.CutPrefix(t.Elem, "entity:"); ok {
			return strings.TrimPrefix(t.Unit, "domainmodel:") + "." + e
		}
		return ""
	}
	if i := strings.IndexByte(t.Unit, ':'); i >= 0 && t.Elem == "" {
		return t.Unit[i+1:]
	}
	return ""
}

func overlap(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

type finding struct {
	Level string // CONFLICT, ORDER, DEPENDS
	A, B  touch
	Why   string
}

func (t touch) String() string {
	e := t.Elem
	if e == "" {
		e = "*"
	}
	return fmt.Sprintf("%s#%d %s %s/%s", t.Script, t.Line, t.Op, t.Unit, e)
}

// compare judges two touches of the same unit from different scripts (a is
// applied before b).
func compare(a, b touch) *finding {
	f := func(level, why string) *finding { return &finding{Level: level, A: a, B: b, Why: why} }
	if a.Unit == "module:*" {
		return nil // statement type not modelled: reported separately
	}
	isAccess := func(t touch) bool { return t.Op == "grant" || t.Op == "revoke" }
	if isAccess(a) || isAccess(b) {
		switch {
		case isAccess(a) && isAccess(b):
			if a.Op != b.Op && overlap(a.Props, b.Props) {
				return f("CONFLICT", "one grants and the other revokes the same role")
			}
			return nil
		case isAccess(a) && wholeDoc(b) && b.Op != "drop":
			return f("ORDER", "the grant is applied before the document is rewritten: apply it after")
		case isAccess(b) && wholeDoc(a):
			return nil
		}
		return nil
	}
	movedOut := func(t touch) bool { return t.Op == "move" && len(t.Props) == 1 }
	// A move to a folder keeps the document's name and content: it composes with
	// whatever else touches the document (a drop applied before it is caught by
	// the name it mentions, a create by the order of the scripts) except another
	// move of the same document, and a move into another module applied before
	// it, which leaves nothing under the old name.
	if a.Op == "movefolder" || b.Op == "movefolder" {
		switch {
		case a.Op == "movefolder" && b.Op == "movefolder":
			return f("CONFLICT", "whole document moved to a folder by both")
		case movedOut(a):
			return f("CONFLICT", "the document was moved into another module before: nothing is left under its old name to move to a folder")
		}
		return nil
	}
	// A move into another module frees the old name: a create or replace of it,
	// before or after the move, composes.
	makes := func(t touch) bool { return t.Op == "create" || (t.Op == "replace" && !t.Guess) }
	if (movedOut(a) && makes(b)) || (movedOut(b) && makes(a)) {
		return nil
	}
	isDM := strings.HasPrefix(a.Unit, "domainmodel:")
	if isDM {
		if a.Elem != b.Elem {
			return nil // different entity/association in one domain model: replays compose
		}
		if a.Op == "create" && b.Op == "create" {
			return f("CONFLICT", "both create the same element")
		}
		return f("CONFLICT", "same element created/replaced/dropped by both")
	}
	if wholeDoc(a) || wholeDoc(b) {
		if (a.Op == "create" && !wholeDoc(b)) || (b.Op == "create" && !wholeDoc(a)) {
			return f("DEPENDS", "one script creates the document, the other alters it: create must come first")
		}
		return f("CONFLICT", "whole document created/replaced/dropped by one and touched by the other")
	}
	switch {
	case a.Op == "flowbody" || b.Op == "flowbody":
		return f("CONFLICT", "replace body of a flow touched by both")
	case a.Op == "layout" && b.Op == "layout":
		return f("CONFLICT", "both change the layout")
	case a.Op == "set" && b.Op == "set":
		if a.Elem == b.Elem && overlap(a.Props, b.Props) {
			return f("CONFLICT", "same property of the same element set by both")
		}
		return nil
	case a.Op == "insert" && b.Op == "insert":
		if a.Anchor == b.Anchor {
			return f("ORDER", "both insert at the same anchor: apply order decides the final order")
		}
		return nil
	case a.Op == "flowop" && b.Op == "flowop":
		if a.Elem == b.Elem {
			return f("CONFLICT", "both change the same flow activity")
		}
		return nil
	}
	// Drop/move/wrap/replace on an element that the other touches.
	destructive := func(t touch) bool {
		return t.Op == "dropwidget" || t.Op == "movewidget" || t.Op == "wrap" || t.Op == "replacewidget"
	}
	if (destructive(a) || destructive(b)) && a.Elem == b.Elem {
		return f("CONFLICT", "one script drops/moves/wraps/replaces an element the other touches or anchors on")
	}
	// A workflow activity owns its outcomes, paths and branches (elements named
	// "act:T1/outcome:B"): dropping or replacing the activity takes them with it,
	// so a drop of one of them applied after that fails ("alter target not found")
	// and one applied before it is lost. The reverse does not hold: a drop of an
	// outcome says nothing about its task, and a set on the task composes.
	owns := func(x, y touch) bool {
		return destructive(x) && strings.HasPrefix(x.Unit, "workflow:") && strings.HasPrefix(y.Elem, x.Elem+"/")
	}
	if owns(a, b) || owns(b, a) {
		return f("CONFLICT", "one script drops/moves/wraps/replaces an activity whose outcome, path or branch the other changes")
	}
	// A widget holds the widgets the scripts show inside it: dropping or replacing
	// it takes them with it, so a change of one of them applied after it fails
	// ("widget not found") and one applied before it is lost. A drop of an inner
	// widget before the outer one is dropped loses nothing. Wrapping or moving the
	// outer widget takes them along and leaves them where they can be found.
	holds := func(x, y touch) bool { return slices.Contains(x.Below, y.Elem) }
	if holds(a, b) || (holds(b, a) && a.Op != "dropwidget") {
		return f("CONFLICT", "one script drops/replaces a widget that holds a widget the other changes")
	}
	return nil
}

// Result is what analyze found.
type Result struct {
	Names      []string // display name of each script, in apply order
	Touches    []touch
	Findings   []finding
	Unmodelled []touch // statements of a type the planner does not understand
}

func (r Result) Conflicts() int {
	n := 0
	for _, f := range r.Findings {
		if f.Level == "CONFLICT" {
			n++
		}
	}
	return n
}

// removedName is the qualified name a touch drops or renames away ("" if none).
func removedName(t touch) string {
	if t.Op != "drop" && t.Op != "rename" {
		return ""
	}
	if strings.HasPrefix(t.Unit, "domainmodel:") {
		if e, ok := strings.CutPrefix(t.Elem, "entity:"); ok {
			return strings.TrimPrefix(t.Unit, "domainmodel:") + "." + e
		}
		return ""
	}
	if i := strings.IndexByte(t.Unit, ':'); i >= 0 && t.Elem == "" {
		return t.Unit[i+1:]
	}
	return ""
}

// analyze predicts, for scripts applied in the order given, what each touches
// and where two of them collide. names and progs are parallel; names should be
// unique.
func Analyze(names []string, progs []*ast.Program) Result {
	return AnalyzeWith(names, progs, Options{})
}

// AnalyzeWith is Analyze with options.
func AnalyzeWith(names []string, progs []*ast.Program, opts Options) Result {
	res := Result{Names: names}
	order := map[string]int{}
	refs := map[string]map[string]bool{}
	for k, prog := range progs {
		script := names[k]
		order[script] = k
		refs[script] = map[string]bool{}
		for i, st := range prog.Statements {
			if st == nil {
				continue
			}
			res.Touches = append(res.Touches, touchesWith(script, i+1, st, opts)...)
			if !isReadOnly(stmtTypeName(st)) {
				for r := range refsOf(st) {
					refs[script][r] = true
				}
			}
		}
	}
	// Dropping or replacing a widget takes the widgets inside it along, and a
	// script cannot say what the project has inside it: the nesting is what the
	// scripts write out.
	tree := widgetTree{}
	for _, prog := range progs {
		for _, st := range prog.Statements {
			if st != nil {
				tree.read(st)
			}
		}
	}
	for i, t := range res.Touches {
		if t.Op == "dropwidget" || t.Op == "replacewidget" {
			for _, n := range tree.below(t.Unit, t.Elem) {
				if !slices.Contains(t.Keeps, n) {
					res.Touches[i].Below = append(res.Touches[i].Below, n)
				}
			}
		}
	}
	all := res.Touches
	for _, t := range all {
		if t.Guess && t.Unit == "module:*" {
			res.Unmodelled = append(res.Unmodelled, t)
		}
	}
	for i := range all {
		for j := range all {
			a, b := all[i], all[j]
			if a.Script == b.Script || a.Unit != b.Unit || i >= j {
				continue
			}
			if fi := compare(a, b); fi != nil {
				res.Findings = append(res.Findings, *fi)
			}
		}
	}

	// What each script creates (a rename creates the new name) and removes.
	creates := map[string]map[string]bool{}
	removes := map[string]map[string]bool{}
	add := func(m map[string]map[string]bool, s, n string) {
		if n == "" {
			return
		}
		if m[s] == nil {
			m[s] = map[string]bool{}
		}
		m[s][n] = true
	}
	// A `create or modify` may create the document or only rewrite one the
	// project has: it is a dependency for a script applied after it, never a
	// reason to call a script applied before it wrong.
	mayCreate := map[string]map[string]bool{}
	// The documents each script acts on itself (rewrites, alters, grants): a
	// script that does so is not a caller waiting on someone else's create.
	actsOn := map[string]map[string]bool{}
	for _, t := range all {
		if i := strings.IndexByte(t.Unit, ':'); i >= 0 && !strings.HasPrefix(t.Unit, "domainmodel:") {
			add(actsOn, t.Script, t.Unit[i+1:])
		}
	}
	for _, t := range all {
		if t.Op == "create" {
			add(creates, t.Script, createdName(t))
		}
		if t.Op == "replace" && !t.Guess {
			add(mayCreate, t.Script, createdName(t))
		}
		if n := removedName(t); n != "" {
			add(removes, t.Script, n)
		}
		if t.Op == "rename" && len(t.Props) == 1 {
			base := removedName(t)
			if i := strings.LastIndexByte(base, '.'); i >= 0 {
				add(creates, t.Script, base[:i+1]+t.Props[0])
			}
		}
	}
	scripts := make([]string, 0, len(order))
	for s := range order {
		scripts = append(scripts, s)
	}
	sort.Slice(scripts, func(i, j int) bool { return order[scripts[i]] < order[scripts[j]] })
	uses := touch{Op: "uses", Unit: "-"}
	makes := touch{Op: "creates", Unit: "-"}
	for _, b := range scripts {
		for _, a := range scripts {
			if a == b {
				continue
			}
			// b mentions a document a creates.
			var needs []string
			for n := range creates[a] {
				if refs[b][n] && !creates[b][n] {
					needs = append(needs, n)
				}
			}
			if order[a] < order[b] {
				for n := range mayCreate[a] {
					if refs[b][n] && !creates[a][n] && !creates[b][n] && !mayCreate[b][n] && !actsOn[b][n] {
						needs = append(needs, n)
					}
				}
			}
			sort.Strings(needs)
			if len(needs) > 0 {
				lvl, why := "DEPENDS", "needs "+strings.Join(needs, ", ")+" created by "+a+" (apply order ok)"
				if order[a] > order[b] {
					lvl, why = "CONFLICT", "needs "+strings.Join(needs, ", ")+" created by "+a+", which is applied AFTER it: wrong order"
				}
				u, c := uses, makes
				u.Script, c.Script = b, a
				res.Findings = append(res.Findings, finding{Level: lvl, A: u, B: c, Why: why})
			}
			// b mentions a document a drops or renames away, and a runs first.
			if order[a] < order[b] {
				var gone []string
				for n := range removes[a] {
					if refs[b][n] && !removes[b][n] && !creates[a][n] {
						gone = append(gone, n)
					}
				}
				sort.Strings(gone)
				if len(gone) > 0 {
					u, c := uses, touch{Op: "drops/renames", Unit: "-"}
					u.Script, c.Script = b, a
					res.Findings = append(res.Findings, finding{Level: "CONFLICT", A: u, B: c,
						Why: "uses " + strings.Join(gone, ", ") + ", which " + a + " drops or renames before it runs"})
				}
			}
		}
	}
	return res
}

// uniqueNames makes a display name for each path, distinct even when two files
// share a base name.
func uniqueNames(paths []string) []string {
	out := make([]string, len(paths))
	seen := map[string]int{}
	for i, p := range paths {
		b := filepath.Base(p)
		seen[b]++
		if seen[b] > 1 {
			b = fmt.Sprintf("%s#%d", b, seen[b])
		}
		out[i] = b
	}
	return out
}

// AnalyzeFiles reads and parses the scripts (applied in the order given) and
// analyses them. A script that cannot be read or parsed is an error naming it.
func AnalyzeFiles(paths []string) (Result, error) {
	return AnalyzeFilesWith(paths, Options{})
}

// AnalyzeFilesWith is AnalyzeFiles with options.
func AnalyzeFilesWith(paths []string, opts Options) (Result, error) {
	progs := make([]*ast.Program, len(paths))
	for i, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return Result{}, fmt.Errorf("read %s: %w", p, err)
		}
		raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		prog, errs := visitor.Build(string(raw))
		if len(errs) > 0 {
			return Result{}, fmt.Errorf("%s: parse error: %v", p, errs[0])
		}
		progs[i] = prog
	}
	return AnalyzeWith(uniqueNames(paths), progs, opts), nil
}

// Write prints what each script touches, the findings, and the statements that
// were not modelled.
func (r Result) Write(w io.Writer) {
	fmt.Fprintln(w, "== what each script touches")
	for _, t := range r.Touches {
		g := ""
		if t.Guess {
			g = "  [statement type not modelled: treated as the whole document]"
		}
		fmt.Fprintf(w, "  %s %v%s\n", t, t.Props, g)
	}
	r.WriteFindings(w)
}

// WriteFindings prints only the findings and the unmodelled statements.
func (r Result) WriteFindings(w io.Writer) {
	fmt.Fprintln(w, "== findings")
	for _, fi := range r.Findings {
		fmt.Fprintf(w, "  %-8s %s  <>  %s :: %s\n", fi.Level, fi.A, fi.B, fi.Why)
	}
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "  none: the scripts compose in any order")
	}
	if len(r.Unmodelled) > 0 {
		fmt.Fprintf(w, "== not modelled: %d statement(s) with no conflict check (review them by hand or with mxcli diff)\n", len(r.Unmodelled))
		for _, t := range r.Unmodelled {
			fmt.Fprintf(w, "  %s#%d %v\n", t.Script, t.Line, t.Props)
		}
	}
}

// Culprits names the scripts that should not run if the others are to: for each
// CONFLICT, the script that has to give way. A conflict between two scripts that
// change the same thing yields the one applied later; a script that uses what an
// earlier one drops or renames, or needs what a later one creates, yields itself.
// The value says why.
func (r Result) Culprits() map[string]string {
	out := map[string]string{}
	for _, f := range r.Findings {
		if f.Level != "CONFLICT" {
			continue
		}
		who, other := f.B.Script, f.A.Script
		if f.A.Op == "uses" {
			who, other = f.A.Script, f.B.Script
		}
		if _, seen := out[who]; !seen {
			out[who] = fmt.Sprintf("conflicts with %s: %s", other, f.Why)
		}
	}
	return out
}
