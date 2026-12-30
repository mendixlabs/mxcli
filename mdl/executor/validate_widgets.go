// SPDX-License-Identifier: Apache-2.0

// Widget property validation for `mxcli check`. Walks CREATE PAGE / CREATE
// SNIPPET / ALTER PAGE statements, finds pluggable widget AST nodes, and
// verifies that each property key the user wrote matches a known property
// in the widget's .def.json. Catches the most common authoring mistake:
// typos like `expanBehavior` instead of `expandBehavior`.
//
// Requires either built-in registry alone (no project context) or the
// project's .mxcli/widgets/*.def.json files (richer coverage) loaded via
// LoadUserDefinitions.
package executor

import (
	"fmt"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/texttemplate"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// extraUniversalWidgetProperties are AST keys produced by the visitor that
// aren't already covered by isBuiltinPropName (e.g. conditional-binding
// metadata). The main allow-list is derived from isBuiltinPropName so the
// validator stays in sync with whatever the widget engine actually accepts.
var extraUniversalWidgetProperties = map[string]bool{
	"conditionalvisibility":  true,
	"conditionaleditability": true,
}

// ValidateWidgetProperties walks pluggable widget AST nodes in the program
// and flags property keys that the widget definition doesn't recognize.
// projectPath, if non-empty, loads project-level .def.json files so
// project-installed widgets get validated too; otherwise only built-in
// definitions are consulted.
func ValidateWidgetProperties(prog *ast.Program, projectPath string) []linter.Violation {
	// The registry is loaded only when the script has a document whose
	// widgets these rules read. With a project a load reads the installed .mpk
	// files, which a script without a widget document (page, snippet, layout,
	// building block, page template, alter page) must
	// not pay for (ako/mxcli#2984's class).
	if prog == nil || !programHasWidgetDocument(prog) {
		return nil
	}
	registry := LoadWidgetRegistry(projectPath)
	if registry == nil {
		return nil
	}
	var violations []linter.Violation
	for _, stmt := range prog.Statements {
		violations = append(violations, ValidateWidgetPropertiesForStatement(stmt, registry)...)
	}
	return GateWidgetViolations(violations, prog.LanguageVersion)
}

// LoadWidgetRegistry returns a widget registry loaded with both the built-in
// definitions and (when projectPath is non-empty) project-level .def.json
// files. Returns nil if registry initialization fails. The LSP uses this to
// load the registry once per session rather than per validation pass.
func LoadWidgetRegistry(projectPath string) *WidgetRegistry {
	widgetRegistryLoads.Add(1)
	registry, err := NewWidgetRegistry()
	if err != nil || registry == nil {
		return nil
	}
	if projectPath != "" {
		_ = LoadProjectWidgetDefinitions(registry, projectPath)
		registry.projectPath = projectPath
		// The validator and DESCRIBE WIDGET must agree about which properties a
		// widget has; they read different sources, so the definition is topped up
		// from the same .mpk DESCRIBE parses. See
		// widget_known_props_from_mpk.go for why this is not a list of nine.
		enrichKnownPropertiesFromMPK(registry, projectPath)
	} else {
		// No project to read packages from: the embedded template is the
		// widget's schema, so check without -p accepts what DESCRIBE prints
		// by key (mendixlabs/mxcli#1586).
		enrichKnownPropertiesFromTemplates(registry)
	}
	return registry
}

// LoadProjectWidgetDefinitions loads a project's widget definitions into
// registry, first generating `.mxcli/widgets/*.def.json` from the project's
// installed .mpk when they are missing or behind this build — exactly as the
// page builder does before it reads them (cmd_pages_builder.go).
//
// Every reader of the project's widgets must go through here. `.mxcli/` is
// gitignored, so a clone, a CI container or a new machine never has the
// definitions; a reader that only calls LoadUserDefinitions knows the nine
// embedded widgets and calls every installed one unknown. That happened twice:
// `check -p --references` reported installed widgets as "not a widget in this
// project" while exec wrote the page (mendixlabs/mxcli#1135), and DESCRIBE
// WIDGET / `widget list` called `fieldset` unknown while page authoring
// accepted it and DESCRIBE PAGE emitted it (ako/mxcli#663).
//
// The self-healing is what made both read as flaky: the first exec writes the
// definitions and every reader after it is right.
//
// Best-effort. A project whose definitions cannot be written — read-only
// checkout, no widgets/ at all — gets the registry it got before, which is
// strictly better than failing over a cache. The returned error is
// LoadUserDefinitions' (a malformed .def.json), for callers that report it.
func LoadProjectWidgetDefinitions(registry *WidgetRegistry, projectPath string) error {
	if registry == nil || projectPath == "" {
		return nil
	}
	if _, err := RefreshStaleWidgetDefinitions(projectPath); err != nil {
		log.Printf("warning: updating widget definitions: %v", err)
	}
	return registry.LoadUserDefinitions(projectPath)
}

// ValidateWidgetPropertiesForStatement runs widget property validation on a
// single statement using a pre-loaded registry. Returns no violations for
// statements that carry no widgets.
func ValidateWidgetPropertiesForStatement(stmt ast.Statement, registry *WidgetRegistry) []linter.Violation {
	if registry == nil {
		return nil
	}
	return withDocumentLocation(validateWidgetPropertiesOf(stmt, registry), stmt)
}

// withDocumentLocation fills in the document a widget violation belongs to.
// The widget rules name it only in the message, so a report grouped by
// location printed them under "(no module)" with a blank "at" (ako/mxcli#943).
// A violation that already carries a location keeps it.
func withDocumentLocation(vs []linter.Violation, stmt ast.Statement) []linter.Violation {
	var loc linter.Location
	switch s := stmt.(type) {
	case *ast.CreatePageStmtV3:
		loc = linter.Location{Module: s.Name.Module, DocumentType: "page", DocumentName: s.Name.Name}
	case *ast.CreateSnippetStmtV3:
		loc = linter.Location{Module: s.Name.Module, DocumentType: "snippet", DocumentName: s.Name.Name}
	case *ast.CreateBuildingBlockStmt:
		loc = linter.Location{Module: s.Name.Module, DocumentType: "building block", DocumentName: s.Name.Name}
	case *ast.CreatePageTemplateStmt:
		loc = linter.Location{Module: s.Name.Module, DocumentType: "page template", DocumentName: s.Name.Name}
	case *ast.AlterPageStmt:
		kind := "page"
		if strings.EqualFold(s.ContainerType, "snippet") {
			kind = "snippet"
		}
		loc = linter.Location{Module: s.PageName.Module, DocumentType: kind, DocumentName: s.PageName.Name}
	default:
		return vs
	}
	for i := range vs {
		if vs[i].Location == (linter.Location{}) {
			vs[i].Location = loc
		}
	}
	return vs
}

func validateWidgetPropertiesOf(stmt ast.Statement, registry *WidgetRegistry) []linter.Violation {
	if label, widgets, ok := documentWidgets(stmt); ok {
		out := validateDocumentWidgetTree(widgets, registry, label, documentEntityParameters(stmt))
		out = append(out, validateNamedObjectBindings(widgets, documentEntityParameters(stmt), label)...)
		_, isSnippet := stmt.(*ast.CreateSnippetStmtV3)
		for _, msg := range fileManagersWithoutContext(widgets, isSnippet) {
			out = append(out, linter.Violation{
				RuleID:     "MDL-WIDGET45",
				Severity:   linter.SeverityError,
				Message:    label + ": " + msg,
				Suggestion: "Put the file manager in a data view whose object extends System.FileDocument.",
			})
		}
		return append(out, validatePageVariableBindings(widgets, documentVariables(stmt), documentPrimitiveParameters(stmt), label)...)
	}
	switch s := stmt.(type) {
	case *ast.CreateBuildingBlockStmt:
		// A building block and a page template have no parameters, so a
		// `$name.Attr` binding can only read a data view that encloses the
		// widget. Exec refuses any other; check passed it (ako/mxcli#3291).
		return validateNamedObjectBindings(s.Widgets, nil, "building block "+s.Name.String())
	case *ast.CreatePageTemplateStmt:
		return validateNamedObjectBindings(pageTemplateWidgets(s), nil, "page template "+s.Name.String())
	case *ast.CreateLayoutStmt:
		// A layout's widgets were checked by no widget rule at all, so a
		// property its scroll container does not take passed check and was
		// refused — or, before ako/mxcli#1698, dropped — only at exec.
		return validateNativeWidgetPropsTree(s.AllWidgets(), nil, nil, nil, registry, "layout "+s.Name.String())
	case *ast.AlterPageStmt:
		var out []linter.Violation
		for _, op := range s.Operations {
			switch o := op.(type) {
			case *ast.InsertWidgetOp:
				out = append(out, validateAlterFragment(o.Widgets, o.Target, registry, "alter "+s.PageName.String())...)
			case *ast.ReplaceWidgetOp:
				out = append(out, validateAlterFragment(o.NewWidgets, o.Target, registry, "alter "+s.PageName.String())...)
			case *ast.SetPropertyOp:
				out = append(out, validateAlterSetLegacyExpressionText(o, "alter "+s.PageName.String())...)
				out = append(out, validateAlterSetColumnVisibleScope(o, "alter "+s.PageName.String())...)
				out = append(out, validateAlterSetVisibleInListExpression(o, "alter "+s.PageName.String())...)
				out = append(out, validateAlterSetTemplateParamKinds(o, "alter "+s.PageName.String())...)
			}
		}
		return out
	}
	return nil
}

// validateWidgetTree recursively walks a WHOLE document's AST widget tree —
// CREATE PAGE/SNIPPET, where `widgets` is the root — and validates the pluggable
// widgets it encounters.
//
// The root of a document has no context object: nothing encloses it, so
// $currentObject is unbound there. That is a fact this pass can state, unlike
// validateWidgetSubtree below, and MDL-PAGEARG01 needs it (#1029).
func validateWidgetTree(widgets []*ast.WidgetV3, registry *WidgetRegistry, locationPrefix string) []linter.Violation {
	return validateDocumentWidgetTree(widgets, registry, locationPrefix, nil)
}

// validateDocumentWidgetTree is validateWidgetTree for a document whose
// entity-typed parameters are known (a CREATE PAGE / SNIPPET's `Params:`).
func validateDocumentWidgetTree(widgets []*ast.WidgetV3, registry *WidgetRegistry, locationPrefix string, params []string) []linter.Violation {
	out := validateWidgetTreeIn(widgets, registry, locationPrefix, nil, nil, nil, atDocumentRoot().withDocumentParameters(params))
	// Only a whole document: an ALTER fragment's parent is out of sight, and
	// whether a row or column stores a name depends on it (#749).
	for _, msg := range checkMissingWidgetNames(widgets) {
		out = append(out, linter.Violation{
			RuleID:     "MDL-WIDGET35",
			Severity:   linter.SeverityError,
			Message:    locationPrefix + ": " + msg,
			Suggestion: "Give the widget a name, unique on the page.",
		})
	}
	return out
}

// validateWidgetSubtree is validateWidgetTree for widgets that will be grafted
// into a page this pass never sees — ALTER PAGE's INSERT and REPLACE. What
// encloses them is unknown, so rules that depend on the enclosing context stand
// down rather than guess.
// validateAlterFragment validates the widgets an INSERT or REPLACE places. A
// fragment addressed `grid column(…)` is Data grid 2 columns, so its columns
// are judged by the column schema, as they are inside the grid in CREATE PAGE;
// judged with no parent, a declared key such as minWidth was reported as
// dropped (ako/mxcli#2718).
func validateAlterFragment(widgets []*ast.WidgetV3, target ast.WidgetRef, registry *WidgetRegistry, locationPrefix string) []linter.Violation {
	if !target.IsColumnAddress() {
		return validateWidgetSubtree(widgets, registry, locationPrefix)
	}
	// With a project the grid has a definition, and its columns are its
	// object-list items, judged by the item schema (as validateWidgetTreeIn
	// passes a widget's own children); without one, by the embedded schema.
	grid := &ast.WidgetV3{Type: "datagrid", Name: target.Widget}
	return validateWidgetTreeIn(widgets, registry, locationPrefix, objectListMappingSet(lookupWidgetDef(grid, registry)), grid, nil, pageArgContext{})
}

func validateWidgetSubtree(widgets []*ast.WidgetV3, registry *WidgetRegistry, locationPrefix string) []linter.Violation {
	return validateWidgetTreeIn(widgets, registry, locationPrefix, nil, nil, nil, pageArgContext{})
}

// validateWidgetTreeIn is validateWidgetTree with the *parent* widget's
// object-list mappings keyed by container keyword (e.g. a chart's SERIES / LINE,
// a Maps DYNAMICMARKER). A child whose Type is one of those is an object-list
// item, not a built-in widget — its sub-properties (staticDataSource,
// staticXAttribute, …) are resolved by the object-list engine and written, so it
// must be exempt from the MDL-WIDGET07 "unrecognized property, silently dropped"
// warning. When the parent mapping is known, the child's enumeration
// sub-properties are validated against their member keys (MDL-WIDGET08). (9a)
//
// parentItem is the object-list mapping of the parent when the parent is an
// object-list ITEM (an Accordion group): its widget slots (`headercontent`)
// are containers of that item, not widgets (#1453).
func validateWidgetTreeIn(widgets []*ast.WidgetV3, registry *WidgetRegistry, locationPrefix string, parentObjectLists map[string]*ObjectListMapping, parent *ast.WidgetV3, parentItem *ObjectListMapping, argCtx pageArgContext) []linter.Violation {
	var out []linter.Violation
	for _, w := range widgets {
		if w == nil {
			continue
		}
		mapping := parentObjectLists[strings.ToUpper(w.Type)]
		isObjectListItem := mapping != nil || isUniversalObjectListKeyword(w.Type)
		// Slice 0: is this a widget at all, and does the parent declare this
		// container? Both were previously left to `exec`.
		out = append(out, validateWidgetKind(w, registry, lookupWidgetDef(parent, registry), parentObjectLists, parentItem, locationPrefix)...)
		// A keyword whose stored $Type Mendix no longer has. Unlike MDL-WIDGET25
		// this needs no project: the type is unknown to every Mendix version.
		out = append(out, validateRetiredWidgetKind(w, locationPrefix)...)
		// A keyword the page builder has no writer for (ako/mxcli#563).
		out = append(out, validateUnbuildableWidgetKind(w, registry, locationPrefix)...)
		out = append(out, validatePluggableWidgetProperties(w, registry, locationPrefix)...)
		// A repeatable property written as a property value — `attributes:
		// [(…)]` — which used to check clean, exec, and vanish (#999). Runs for
		// every widget kind and needs no definition: the SHAPE is wrong whatever
		// the widget declares.
		out = append(out, validateObjectEntryProperties(w, registry, locationPrefix)...)
		// An expression property written in brackets — the spelling #750
		// proposes — parses as a list and was discarded on write.
		out = append(out, validateExpressionPropertyLists(w, locationPrefix)...)
		// …and the OLD spelling, a quoted string holding the expression's text,
		// which now stores that text as a class name (MDL-WIDGET33).
		out = append(out, validateLegacyExpressionText(w, locationPrefix)...)
		// A column's Visible has no row object (MDL-WIDGET43, CE0117).
		out = append(out, validateColumnVisibleScope(w, locationPrefix)...)
		// DESCRIBE's attribute condition pasted as expression text (#3011).
		out = append(out, validateVisibleInListExpression(w, locationPrefix)...)
		// …and a layout-grid column's Visible has nowhere to be stored (#1461).
		out = append(out, validateLayoutGridColumnVisible(w, locationPrefix)...)
		// #1062: an action slot holding something that is not an action, which
		// used to check clean, exec clean, build clean and render dead. Runs for
		// every widget kind and needs no definition, for the same reason as the
		// rule above: the SHAPE of the value is wrong whatever the widget is.
		out = append(out, validateWidgetActionSlot(w, locationPrefix)...)
		// #842: a Gallery row click the widget itself calls ambiguous.
		out = append(out, validateGalleryClickAmbiguity(w, locationPrefix)...)
		// Check-gap f289: desktop columns outside 1–12.
		out = append(out, validateGalleryDesktopColumns(w, locationPrefix)...)
		// ako/mxcli#854: an enumeration value the installed widget declares no
		// key for — stored as given, and ignored by the widget.
		out = append(out, validatePluggableEnumValues(w, lookupWidgetDef(w, registry), locationPrefix)...)
		// #928: contentparams with no `{N}` placeholder to consume them.
		if lookupWidgetDef(w, registry) != nil {
			out = append(out, validatePluggableContentParams(w, locationPrefix)...)
			// #575: the same drop, per text-template property.
			out = append(out, validatePluggableTemplateParams(w, locationPrefix)...)
		}
		out = append(out, validateWidgetVisibility(w, registry, locationPrefix)...)
		// `Attribute:` naming the association the widget binds; the one
		// spelling is `Association:` (MDL-WIDGET57, ako/mxcli#2709).
		out = append(out, validateAttributeForAssociation(lookupWidgetDef(w, registry), w, locationPrefix)...)
		// A required property the package declares, left unset: CE0642 /
		// CE4899 at build time (MDL-WIDGET56).
		out = append(out, validateWidgetRequired(w, registry, locationPrefix)...)
		// #1519: several attributes for a widget with one attribute slot — the
		// drop-down filter. exec refuses it; so does check.
		if m, attrs, over := singleAttributeOverflow(lookupWidgetDef(w, registry), w); over {
			out = append(out, linter.Violation{
				RuleID:     "MDL-WIDGET47",
				Severity:   linter.SeverityError,
				Message:    locationPrefix + ": " + singleAttributeOverflowMessage(w, m, attrs),
				Suggestion: "A drop-down filter compares one attribute; list several only on a textfilter.",
			})
		}
		// An IMAGE with nothing to show — the default source needs an image
		// reference MDL cannot author. See validate_widget_image.go.
		out = append(out, validateImageSource(w, locationPrefix)...)
		out = append(out, validateStaticWidgetOf(w, lookupWidgetDef(w, registry), locationPrefix)...)
		// #1511: a snippet call renders no element, so its Class / Style /
		// DynamicClasses / design properties never reach the page.
		out = append(out, validateSnippetCallAppearance(w, locationPrefix)...)
		out = append(out, validateDynamicTextFormatting(w, locationPrefix)...)
		out = append(out, validateInputFormatting(w, locationPrefix)...)
		// A text input's SubmitBehaviour and a layout grid's Width (ako/mxcli-ledger FINDINGS #170).
		out = append(out, validateInputSubmitAndGridWidth(w, locationPrefix)...)
		// A quoted template parameter that reads like an expression is stored
		// as its text (ako/mxcli#969).
		out = append(out, validateQuotedTemplateParams(w, locationPrefix)...)
		// …and an unquoted one whose expression is not a String: CE0117 (ako/mxcli#3189).
		out = append(out, validateTemplateParamKinds(w, locationPrefix)...)
		out = append(out, validateDatasourceXPathAssociationEmpty(w, locationPrefix)...)
		out = append(out, validateDatasourceXPathVariableTraversal(w, locationPrefix)...)
		out = append(out, validateComboBoxAssociation(w, locationPrefix)...)
		// #1420: an association-mode combo box with no object to start from.
		out = append(out, validateComboBoxAssociationObject(w, argCtx, locationPrefix)...)
		// #631: inputs inside a list view that will be written read-only.
		out = append(out, validateListViewEditableInputs(w, registry, locationPrefix)...)
		// A show_page argument naming anything but the context object is dropped.
		// The widget's OWN action is judged in the context IT establishes, not the
		// one it sits in — a list widget's onClick is row-scoped (ako/mxcli#552).
		out = append(out, validateShowPageArguments(w, argContextForOwnAction(w, argCtx), locationPrefix)...)
		// A bare `delete` with no object to delete is CE7005 (ako/mxcli#1932).
		out = append(out, validateDeleteSource(w, argContextForOwnAction(w, argCtx), locationPrefix)...)
		// An `Attribute:` binding with no object to bind to is written empty.
		out = append(out, validateInputBindingContext(w, argCtx, locationPrefix)...)
		// Unknown-property warning applies only to built-in widgets; pluggable
		// widgets get the stricter def.json check (MDL-WIDGET01) above, and
		// object-list items get its item-level twin below
		// (validateObjectListItemUnknownProps).
		def := lookupWidgetDef(w, registry)
		// #2 from the view-entity-examples findings: a child the parent has
		// nowhere to put. MDL-WIDGET26 above covers a container KEYWORD in that
		// position; this covers a real widget, which resolves fine on its own and
		// so gets past every other rule. Needs the parent's definition, and stays
		// quiet without one for the same reason MDL-WIDGET26 does.
		out = append(out, validateUnroutedChildren(w, def, locationPrefix)...)
		// ako/mxcli#1744: a slot's switch against its content — a combo box's
		// custom-content type 'yes' with no content is CE0642.
		out = append(out, validateSlotSwitches(w, def, locationPrefix)...)
		// A keyword widget the registry has no definition for (DATAGRID: its
		// definition is generated from the project's package) is judged by the
		// property list of the template mxcli embeds for it, not by the
		// vocabulary of the built-in widgets.
		var embedded *embeddedWidgetSchema
		if def == nil && !isObjectListItem {
			embedded = embeddedSchemaFor(w, parent)
		}
		// An expression on a generic key whose schema kind takes none — which
		// used to be written as an empty value (MDL-WIDGET42).
		if mapping != nil {
			out = append(out, validateWidgetExpressionValues(w, nil, mapping, true, locationPrefix)...)
		} else {
			out = append(out, validateWidgetExpressionValuesIn(w, def, nil, isObjectListItem, embedded, locationPrefix)...)
			// …and a built-in widget's text written as a bare attribute path (#3107).
			out = append(out, validateBarePathWidgetText(w, locationPrefix)...)
			// An Expression property's value of the wrong kind (MDL-WIDGET49).
			out = append(out, validateWidgetExpressionReturnTypes(w, def, embedded, locationPrefix)...)
			// A selection that is not one, or two of them (MDL-WIDGET50, #1618).
			out = append(out, validateWidgetSelectionValues(w, def, embedded, locationPrefix)...)
		}
		// A generic widget type that resolved to nothing is already reported as
		// MDL-WIDGET25 (the kind is wrong). Validating its properties on top of
		// that says the kind is fine and the property is not, which points at
		// the wrong token — measured on `htmlelemnt frame (tagName: 'div')`,
		// which drew a `tagName` warning beside the real error. A built-in
		// (TypeIsGeneric false) keeps the check, since its properties are the
		// only thing that can be wrong about it. An explicit widget id
		// (`pluggablewidget '<id>'`) is never a built-in either: with a project
		// an unknown one is MDL-WIDGET25, and with none the registry simply has
		// no definition for the project's own widget — the built-in allow-list
		// would report every property it has.
		if def == nil && !isObjectListItem && !w.TypeIsGeneric && explicitWidgetID(w) == "" {
			// A built-in element is judged by the properties ITS builder writes
			// (ako/mxcli#1698); the cross-widget vocabulary of MDL-WIDGET07 is
			// kept for the keywords without such a set.
			if kind := nativeWidgetKindInPosition(w, parent, parentItem, registry, argCtx.known); kind != "" && embedded == nil {
				out = append(out, validateNativeWidgetProps(kind, w, locationPrefix)...)
			} else {
				out = append(out, validateStaticWidgetUnknownPropsIn(w, locationPrefix, embedded, registryProjectPath(registry) != "")...)
			}
			// #1465: the vocabulary above is a cross-widget union, so a key a
			// tab page cannot store (CaptionParams, Class, Style) passes it.
			out = append(out, validateTabPageProps(w, locationPrefix)...)
			out = append(out, validateTabPageBadge(w, locationPrefix)...)
			out = append(out, validateTabContainerBehavior(w, locationPrefix)...)
			// #928: `editable:` on a widget Mendix gives no editability — same
			// "silently dropped on write" family, but the flat property
			// allow-list cannot see it because it is type-agnostic.
			out = append(out, validateWidgetEditability(w, locationPrefix)...)
			// FINDINGS §21: the same blind spot for `onclick:`/`action:`, which
			// only three static widget kinds actually store.
			out = append(out, validateWidgetOnClick(w, locationPrefix)...)
		} else if def != nil {
			out = append(out, validatePluggableSystemProps(w, def, registry, locationPrefix)...)
		}
		if mapping != nil {
			// A key the item's schema does not have is never visited by the
			// item builder, so it is dropped on write (#891 follow-up).
			out = append(out, validateObjectListItemUnknownProps(w, mapping, locationPrefix)...)
			out = append(out, validateObjectListItemEnums(w, mapping, locationPrefix)...)
			// #931: a sub-property the widget's editorConfig hides must hold its
			// default; a non-default value there is CE0463.
			out = append(out, validateWidgetItemVisibility(parent, w, mapping, registry, locationPrefix)...)
		}
		if len(w.Children) > 0 {
			out = append(out, validateWidgetTreeIn(w.Children, registry, locationPrefix, objectListMappingSet(def), w, mapping, argContextForChildren(w, argCtx))...)
		}
	}
	out = append(out, validateConsecutiveDynamicText(widgets, locationPrefix)...)
	return out
}

// validateDatasourceXPathAssociationEmpty flags `[Module.Association = empty]` in
// a widget's database datasource `where` clause — the page-datasource counterpart
// of the microflow-retrieve MDL047 check. Mendix XPath has no `= empty` for an
// association (CE0161); the nullability test is `not(Assoc/Target)`. (ledger #25,
// verification round: MDL047 originally covered only microflow retrieves.)
func validateDatasourceXPathAssociationEmpty(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	ds := w.GetDataSource()
	if ds == nil || ds.Where == "" {
		return nil
	}
	var out []linter.Violation
	for _, h := range xpathAssociationEmptyMatches(ds.Where) {
		out = append(out, linter.Violation{
			RuleID:   "MDL047",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s: widget `%s` datasource constraint tests association `%s`, which Mendix XPath does not support (CE0161 \"Error(s) in XPath constraint\") — `empty` compares attributes, not associations",
				locationPrefix, w.Name, h.test()),
			Suggestion: h.fix(),
		})
	}
	for _, path := range xpathBareAssociationTerms(ds.Where) {
		out = append(out, linter.Violation{
			RuleID:     "MDL047",
			Severity:   linter.SeverityError,
			Message:    bareAssociationMessage(fmt.Sprintf("%s: widget `%s` datasource constraint", locationPrefix, w.Name), path),
			Suggestion: bareAssociationFix(path),
		})
	}
	return out
}

// validateDatasourceXPathVariableTraversal flags a widget database datasource
// whose `where` reaches two or more hops off a variable
// (`[Name = $currentObject/Mod.Assoc/Name]`) — the page-datasource counterpart
// of the microflow-retrieve MDL055 check (mendixlabs/mxcli#1466).
//
// Measured on fresh 11.13.0 and 11.14.0 projects: the two-hop form is CE0161 in
// a combobox, list view, data grid 2 and gallery, while one hop
// (`[Mod.A = $currentObject/Mod.B]`), the context object's own attribute and
// the inverted form (`[Mod.A/Mod.E/Mod.B = $currentObject]`) all build at 0
// errors — the same boundary as a retrieve, so the same regex.
func validateDatasourceXPathVariableTraversal(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	ds := w.GetDataSource()
	if ds == nil || ds.Where == "" {
		return nil
	}
	var out []linter.Violation
	for _, t := range xpathVariableTraversals(ds.Where) {
		out = append(out, linter.Violation{
			RuleID:   "MDL055",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s: widget `%s` datasource constraint traverses an association from a variable (`%s`), which Mendix XPath does not support (CE0161 \"Error(s) in XPath constraint\") — a constraint reaches at most one hop off a variable",
				locationPrefix, w.Name, t.path),
			Suggestion: fmt.Sprintf(
				"Invert the constraint so the traversal starts at the listed entity: `[<Mod.Assoc>/<Mod.Entity>/%s = $%s]`, "+
					"or compare one hop: `[<Mod.Assoc> = $%s/%s]`. Both build clean.",
				t.firstHop, t.root, t.root, t.firstHop),
		})
	}
	return out
}

// comboBoxOptionsDataSourceKey is the ComboBox schema property holding the
// association mode's option list — the named spelling of what the generic
// `datasource:` clause fills.
const comboBoxOptionsDataSourceKey = "optionsSourceAssociationDataSource"

// validateComboBoxAssociation flags an incomplete association-mode ComboBox.
// A ComboBox that binds an association (`Association:`) needs an options
// datasource (`DataSource:`, the entity whose objects populate the dropdown) and
// a caption attribute (`CaptionAttribute:`) — without a datasource the writer
// falls back to enumeration mode and drops the association, so the build fails
// CE0642 ("Property 'Attribute' is required"). Flag it at check time with the
// full, working syntax instead. (traceops #23)
func validateComboBoxAssociation(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil || !strings.EqualFold(w.Type, "combobox") {
		return nil
	}
	// A data source is what selects association mode (the def's `hasDataSource`
	// condition), whichever key names the association — `Association:` or the
	// `Attribute:` spelling — so the caption is judged before either is read.
	if comboBoxHasOptionsDataSource(w) {
		return validateComboBoxCaption(w, locationPrefix)
	}
	if comboBoxMode(w) == "database" {
		return validateComboBoxDatabase(w, locationPrefix)
	}
	if w.GetStringProp("Association") == "" {
		return nil
	}
	return []linter.Violation{{
		RuleID:   "MDL-WIDGET16",
		Severity: linter.SeverityError,
		Message: fmt.Sprintf(
			"%s: combobox `%s` binds an association (`Association:`) but has no `datasource:` — Mendix drops the binding and fails the build with CE0642 (\"Property 'Attribute' is required\")",
			locationPrefix, w.Name),
		Suggestion: "Association mode needs the option list and a caption: `combobox " + w.Name + " (Association: Module.Ref, datasource: database Module.TargetEntity, CaptionAttribute: Name)`.",
	}}
}

// attributeForAssociationRule refuses `Attribute:` naming the association a
// widget's mode binds (ako/mxcli#2709).
const attributeForAssociationRule = "MDL-WIDGET57"

// attributeNamesBoundAssociation reports whether w writes the association its
// mode binds under `Attribute:`: the mode def selects for w maps a property
// from `Association:` and none from `Attribute:`, and w sets `Attribute:` but
// not `Association:`. That spelling was accepted as an alias, and the readers
// of a script disagreed on it — exec wrote the association, the
// required-property check saw it unset (MDL-WIDGET56) — so there is one
// spelling, `Association:`, and this one is refused by check and exec alike.
func attributeNamesBoundAssociation(def *WidgetDefinition, w *ast.WidgetV3) bool {
	if def == nil || w == nil || w.GetStringProp("Association") != "" || w.GetAttribute() == "" {
		return false
	}
	mode, err := (&PluggableWidgetEngine{}).selectMode(def, w)
	if err != nil || mode == nil {
		return false
	}
	takesAssociation := false
	for _, mappings := range [][]PropertyMapping{def.PropertyMappings, mode.PropertyMappings} {
		for _, m := range mappings {
			switch m.Source {
			case "Association":
				takesAssociation = true
			case "Attribute":
				return false
			}
		}
	}
	return takesAssociation
}

// attributeForAssociationMessage is the refusal check and exec give.
func attributeForAssociationMessage(w *ast.WidgetV3) (message, suggestion string) {
	attr := w.GetAttribute()
	message = fmt.Sprintf("%s `%s` binds an association, written `Attribute: %s`: an association is written `Association:`",
		strings.ToLower(w.Type), w.Name, attr)
	suggestion = fmt.Sprintf("Write `Association: %s` instead of `Attribute: %s`; `Attribute:` names an attribute. "+
		"describe prints `Association:` for this binding.", attr, attr)
	return message, suggestion
}

// validateAttributeForAssociation is MDL-WIDGET57 (attributeNamesBoundAssociation).
func validateAttributeForAssociation(def *WidgetDefinition, w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if !attributeNamesBoundAssociation(def, w) {
		return nil
	}
	msg, suggestion := attributeForAssociationMessage(w)
	return []linter.Violation{{
		RuleID:     attributeForAssociationRule,
		Severity:   linter.SeverityError,
		Message:    locationPrefix + ": " + msg,
		Suggestion: suggestion,
	}}
}

// comboBoxDefinition is the built-in combo box definition. Check asks its mode
// selection rather than restating it, so the two cannot drift.
var comboBoxDefinition = sync.OnceValue(func() *WidgetDefinition {
	reg, err := NewWidgetRegistry()
	if err != nil {
		return nil
	}
	def, _ := reg.Get("COMBOBOX")
	return def
})

// comboBoxMode is the mode exec builds a combo box in — "association",
// "database" or "default" (enumeration) — by the definition's own conditions:
// the generic `datasource:` clause or the association key selects association
// mode, `optionsSourceDatabaseDataSource` the database mode
// (mendixlabs/mxcli#1583). "" when it cannot be told.
func comboBoxMode(w *ast.WidgetV3) string {
	def := comboBoxDefinition()
	if def == nil || w == nil {
		return ""
	}
	mode, err := (&PluggableWidgetEngine{}).selectMode(def, w)
	if err != nil || mode == nil {
		return ""
	}
	return mode.Name
}

// comboBoxHasOptionsDataSource reports whether a ComboBox carries the option
// list of association mode. The option list may also be given under the schema
// key the widget declares for it. Reading only the generic clause made
// MDL-WIDGET16 contradict MDL-WIDGET05, which had just accepted the same value:
// one said the datasource was fine, the other that there was none.
func comboBoxHasOptionsDataSource(w *ast.WidgetV3) bool {
	if w.GetDataSource() != nil {
		return true
	}
	_, named := lookupProperty(w.Properties, comboBoxOptionsDataSourceKey)
	return named
}

// validateComboBoxCaption flags an association-mode ComboBox with no caption —
// MDL-WIDGET16's second half (mendixlabs/mxcli#1466). The issue's own script
// omitted `CaptionAttribute:` on both of its combo boxes; check and exec passed
// and mxbuild reported, per combo box:
//
//	[error] [CE0642] "Property 'Caption' is required." at Combo box 'cb'
//
// Measured on fresh 11.13.0 and 11.14.0 projects, identical on both. The
// caption the build reads is the one the caption TYPE selects:
//
//	no caption (database or microflow source, either association spelling)  CE0642
//	CaptionAttribute / optionsSourceAssociationCaptionAttribute                ok
//	CaptionType expression + CaptionExpression                                 ok
//	CaptionType expression + only CaptionAttribute                             CE0642
//	CaptionType expression, nothing else                                       CE0642
//	CaptionExpression with no type, or with type attribute                     CE0642
//	enumeration mode (`Attribute: Kind`, no data source)                       ok
//
// Enumeration mode is not judged: it has no Caption property at all.
func validateComboBoxCaption(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	byExpression := strings.EqualFold(comboBoxPropText(w, "optionsSourceAssociationCaptionType"), "expression")
	if byExpression {
		if comboBoxPropText(w, "optionsSourceAssociationCaptionExpression") != "" {
			return nil
		}
	} else if comboBoxPropText(w, "CaptionAttribute") != "" ||
		comboBoxPropText(w, "optionsSourceAssociationCaptionAttribute") != "" {
		return nil
	}
	why := "has an options data source (association mode) but no caption"
	fix := "Name the attribute shown for each option: `CaptionAttribute: <attribute of the listed entity>`, " +
		"or give an expression caption: `optionsSourceAssociationCaptionType: expression, " +
		"optionsSourceAssociationCaptionExpression: '$currentObject/<Attr>'`."
	if !byExpression && comboBoxPropText(w, "optionsSourceAssociationCaptionExpression") != "" {
		why = "has `optionsSourceAssociationCaptionExpression` but not `optionsSourceAssociationCaptionType: expression`, so the build reads the (absent) caption attribute"
		fix = "Add `optionsSourceAssociationCaptionType: expression`, or replace the expression with `CaptionAttribute: <Attr>`."
	}
	if byExpression {
		why = "sets `optionsSourceAssociationCaptionType: expression` but no `optionsSourceAssociationCaptionExpression` — the expression type ignores `CaptionAttribute`"
		fix = "Add `optionsSourceAssociationCaptionExpression: '$currentObject/<Attr>'`, or drop the caption type and use `CaptionAttribute: <Attr>`."
	}
	return []linter.Violation{{
		RuleID:   "MDL-WIDGET16",
		Severity: linter.SeverityError,
		Message: fmt.Sprintf(
			"%s: combobox `%s` %s — mxbuild fails the build with CE0642 (\"Property 'Caption' is required.\")",
			locationPrefix, w.Name, why),
		Suggestion: fix,
	}}
}

// validateComboBoxDatabase is MDL-WIDGET16 for the database mode
// (mendixlabs/mxcli#1583): the option caption, and — when the combo box stores
// the chosen option on an attribute of its own object — the option attribute
// whose value it stores. Measured on a fresh 11.12.5 project, Combo box 2.5.0,
// one combo box per row:
//
//	no caption                                         CE0642 'Caption'
//	caption type expression, only CaptionAttribute      CE0642 'Caption'
//	Attribute: (or databaseAttributeString:), no value  CE0642 'Value'
//	no target attribute, no value attribute             ok
//	optionsSourceDatabaseItemSelection: Multi           ok (hides both)
//	caption expression with the expression type         ok
func validateComboBoxDatabase(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	var out []linter.Violation
	required := func(property, why, fix string) {
		out = append(out, linter.Violation{
			RuleID:   "MDL-WIDGET16",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf("%s: combobox `%s` takes its options from `optionsSourceDatabaseDataSource` (database mode) %s — "+
				"mxbuild fails the build with CE0642 (\"Property '%s' is required.\")", locationPrefix, w.Name, why, property),
			Suggestion: fix,
		})
	}
	if strings.EqualFold(comboBoxPropText(w, "optionsSourceDatabaseCaptionType"), "expression") {
		if comboBoxPropText(w, "optionsSourceDatabaseCaptionExpression") == "" {
			required("Caption", "and sets `optionsSourceDatabaseCaptionType: expression` but no `optionsSourceDatabaseCaptionExpression`",
				"Add `optionsSourceDatabaseCaptionExpression: '$currentObject/<Attr>'`, or drop the caption type and use `CaptionAttribute: <Attr>`.")
		}
	} else if comboBoxPropText(w, "CaptionAttribute") == "" && comboBoxPropText(w, "optionsSourceDatabaseCaptionAttribute") == "" {
		required("Caption", "but has no caption",
			"Name the attribute shown for each option: `CaptionAttribute: <attribute of the listed entity>`, or give an expression caption: "+
				"`optionsSourceDatabaseCaptionType: expression, optionsSourceDatabaseCaptionExpression: '$currentObject/<Attr>'`.")
	}
	multi := strings.EqualFold(comboBoxPropText(w, "optionsSourceDatabaseItemSelection"), "Multi") ||
		strings.EqualFold(w.GetSelection(), "Multi")
	target := w.GetAttribute() != "" || comboBoxPropText(w, "databaseAttributeString") != ""
	if !multi && target && comboBoxPropText(w, "optionsSourceDatabaseValueAttribute") == "" {
		required("Value", "and stores the chosen option on an attribute, but does not say which of the option's attributes to store",
			"Name it: `optionsSourceDatabaseValueAttribute: <attribute of the listed entity>`. "+
				"Without a target attribute (`Attribute:`) the combo box only selects, and needs no value attribute.")
	}
	return out
}

// comboBoxPropText is a ComboBox property's value as text, "" when it is absent
// or empty. An expression value that is not a plain string counts as set.
func comboBoxPropText(w *ast.WidgetV3, key string) string {
	v, ok := lookupProperty(w.Properties, key)
	if !ok || v == nil {
		return ""
	}
	if s, isString := v.(string); isString {
		return strings.TrimSpace(s)
	}
	if s := strings.TrimSpace(stringifyAny(v)); s != "" {
		return s
	}
	return "set"
}

// headingRenderModeRe matches the block-level dynamictext render modes H1–H6.
var headingRenderModeRe = regexp.MustCompile(`(?i)^h[1-6]$`)

// inlineDynamicText reports whether a widget is a dynamictext that renders
// INLINE — i.e. a `<span>`. Only the heading modes H1–H6 are genuinely
// block-level (`display: block`); `Text`/unset AND `Paragraph` both render as an
// inline `<span>` (verified on Mendix 11.12.1 + Atlas), so adjacent ones fuse.
// A heading followed by a subtitle therefore does NOT concatenate and must not
// be flagged. (ledger #27; #29 corrected the earlier mis-classification of
// Paragraph as block-level.)
func inlineDynamicText(w *ast.WidgetV3) bool {
	if w == nil || !strings.EqualFold(w.Type, "dynamictext") {
		return false
	}
	return !headingRenderModeRe.MatchString(w.GetRenderMode())
}

// styledDynamicText reports whether a dynamictext carries its own class or
// style. The author has laid it out — a theme class that makes it a block, a
// margin, a flex item — so the "no separator" advice does not apply to it.
func styledDynamicText(w *ast.WidgetV3) bool {
	return strings.TrimSpace(w.GetClass()) != "" || strings.TrimSpace(w.GetStyle()) != "" ||
		strings.TrimSpace(w.GetDynamicClasses()) != ""
}

// validateConsecutiveDynamicText emits an advisory (MDL-WIDGET15) when two or
// more INLINE dynamictext widgets are direct siblings: Mendix renders a Text- or
// Paragraph-mode DynamicText inline (a `<span>`), so adjacent ones concatenate
// with no separator (`€ 310` + `7/24/2026` → `€ 3107/24/2026`). Only a heading
// render mode (H1–H6) is block-level and breaks the run. Info severity — it does
// not fail the build, it warns the author about a layout surprise. (ledger #27/#29)
//
// A text with its own `class:` or `style:` is not counted and breaks the run:
// its layout is the author's, not Atlas's default inline span. Report pages
// that lay out label/value pairs with SCSS drew ~35 of these notes, none of
// them about text that actually fused (ako/mxcli#943).
// consecutiveDynamicTextRule is MDL-WIDGET15's id, named so a filter that
// drops it on native pages (withoutWebOnlyNotesOnNativePages) does not raise
// it a second time.
const consecutiveDynamicTextRule = "MDL-WIDGET15"

func validateConsecutiveDynamicText(siblings []*ast.WidgetV3, locationPrefix string) []linter.Violation {
	var run []*ast.WidgetV3
	for _, w := range siblings {
		if inlineDynamicText(w) && !styledDynamicText(w) {
			run = append(run, w)
		} else {
			run = nil
		}
		// Emit once, on the second inline dynamictext of a run, so a group of N
		// only warns once.
		if len(run) == 2 {
			return []linter.Violation{{
				RuleID:   consecutiveDynamicTextRule,
				Severity: linter.SeverityInfo,
				Message: fmt.Sprintf(
					"%s: adjacent inline dynamictext widgets — %s and %s — (RenderMode Text or Paragraph, both <span>) render with no separator, so their text concatenates. Merge them into one dynamictext with multiple content params, wrap each in its own container, give them a class or style that lays them out, or use a heading RenderMode (H1–H6, which is block-level). Note: Paragraph does NOT fix this — it also renders inline.",
					locationPrefix, widgetLabel(run[0].Name, run[0].Type), widgetLabel(run[1].Name, run[1].Type)),
			}}
		}
	}
	return nil
}

// validateWidgetVisibility flags (MDL-WIDGET10) a property the user set on a
// pluggable widget that is hidden under that widget's current configuration — the
// widget's editorConfig.js suppresses it. A value equal to the property's default
// is merely ignored (warning); a non-default one is CE0463 and fails the build
// (error) — see hiddenPropertySeverity.
// Rules come from the widget's .def.json (propertyVisibility); for built-in
// widgets whose def carries none they are lifted on the fly from the installed
// .mpk's editorConfig.js (#574). Conservative by design: it only warns when the
// property is explicitly set AND the hiding condition's value is determinable
// from the MDL or a mapping default, so it never guesses.
func validateWidgetVisibility(w *ast.WidgetV3, registry *WidgetRegistry, locationPrefix string) []linter.Violation {
	def := lookupWidgetDef(w, registry)
	if def == nil {
		return nil
	}
	values, explicit := widgetValueMap(w, def)
	// The configuration exec writes, not only what the statement states
	// (ako/mxcli#2522): a rule on `source` was never judged.
	fillTemplateValues(values, def)
	// Answered by the package's own getProperties where it runs (ako/mxcli#1776).
	rules := evaluatedVisibilityRules(registryProjectPath(registry), def.WidgetID, visibilityRulesFor(def, registry), values)
	if len(rules) == 0 {
		return nil
	}
	defaults := widgetPropertyDefaults(registryProjectPath(registry), def.WidgetID)

	var out []linter.Violation
	reported := map[string]bool{}
	// A property the package hides can carry both its lifted rule and the
	// evaluated one; the lifted one names the condition, so it reports first.
	sortLiftedFirst(rules)
	for _, rule := range rules {
		// A nested rule is about a property of an object-list ITEM, not of the
		// widget — validateWidgetItemVisibility evaluates those, against the item.
		if rule.Nested() || rule.HiddenWhen == nil {
			continue
		}
		if !explicit[strings.ToLower(rule.PropertyKey)] {
			continue // user didn't set this property — nothing to warn about
		}
		// EVERY term of the rule's conjunction must hold; a rule read through
		// HiddenWhen alone over-fires (see WidgetVisibilityRule.And).
		fires, determinable := rule.Fires(func(c types.WidgetVisibilityCondition) (string, bool) {
			v, ok := values[strings.ToLower(c.PropertyKey)]
			return v, ok
		})
		if !determinable || !fires {
			continue // indeterminable, or the configuration does not hide it
		}
		if reported[strings.ToLower(rule.PropertyKey)] {
			continue
		}
		reported[strings.ToLower(rule.PropertyKey)] = true
		out = append(out, hiddenPropertyViolation(locationPrefix, w.Name, def.MDLName, "", rule,
			values[strings.ToLower(rule.PropertyKey)],
			declaredDefault(defaults, def.PropertyMappings, nil, "", rule.PropertyKey),
			mappingOperationFor(def, rule.PropertyKey)))
	}
	return out
}

// widgetValueMap resolves a widget's current property values (keyed by
// lowercased widget property key), and reports which were set explicitly in the
// MDL (vs. filled from a mapping default). MDL keywords are resolved to widget
// keys via the def's property mappings (source/aliases), plus any direct
// key-named MDL property. Selection values are canonicalised (None/Single/Multi)
// to match how editorConfig conditions compare them.
func widgetValueMap(w *ast.WidgetV3, def *WidgetDefinition) (values map[string]string, explicit map[string]bool) {
	values = map[string]string{}
	explicit = map[string]bool{}

	mappings := append([]PropertyMapping(nil), def.PropertyMappings...)
	// A mode the widget is NOT built in writes none of its constants, so they
	// are not the widget's configuration. Reading them anyway let whichever mode
	// came last decide: a drop-down filter given `attributes:` builds with
	// attrChoice "linked" and baseType at its default, but the union read the
	// default mode's "auto" and the association mode's "ref", and reported its
	// `attr` as hidden twice over (#1519). What the script wrote still counts.
	inactive := map[int]bool{}
	active, _ := (&PluggableWidgetEngine{}).selectMode(def, w)
	for i := range def.Modes {
		mode := &def.Modes[i]
		for _, m := range mode.PropertyMappings {
			if active != nil && mode != active {
				inactive[len(mappings)] = true
			}
			mappings = append(mappings, m)
		}
	}
	// An MDL source keyword shared by SEVERAL properties does not name any one of
	// them. File Uploader 2.5.0 routes both `associatedFiles` and
	// `associatedImages` from `DataSource:`, and `uploadMode` decides which one
	// Studio Pro shows — so a script writing `DataSource:` once has named the
	// keyword, not the hidden property, and must not be reported as having set
	// it (#956). The value is still recorded, because conditions read from it.
	sharedSource := map[string]int{}
	for _, m := range mappings {
		if m.Source != "" {
			sharedSource[m.Source]++
		}
	}
	for i, m := range mappings {
		key := strings.ToLower(m.PropertyKey)
		val, set := "", false
		viaSharedSource := false
		if m.Source != "" {
			if v, ok := lookupWidgetProp(w, m.Source); ok {
				val, set = v, true
				viaSharedSource = sharedSource[m.Source] > 1
			}
		}
		if !set {
			for _, a := range m.MdlAliases {
				if v, ok := lookupWidgetProp(w, a); ok {
					val, set = v, true
					break
				}
			}
		}
		if !set {
			if v, ok := lookupWidgetProp(w, m.PropertyKey); ok {
				val, set = v, true
			}
		}
		if set {
			if !viaSharedSource {
				explicit[key] = true
			}
		} else if inactive[i] {
			continue // a constant of a mode the widget is not built in
		} else if m.Default != "" {
			val = m.Default
		} else if m.Operation == "primitive" && m.Value != "" {
			// A primitive mapping carries the widget XML's defaultValue in Value
			// (Default is only populated for selections), and the builder WRITES
			// that value when the script names nothing — so reading it here is
			// not a guess about the widget's configuration, it is the
			// configuration. Without it every rule keyed on an unnamed
			// enumeration is indeterminable and silently does not fire.
			//
			// Measured on File Uploader 2.5.0: `uploadMode` defaults to "files",
			// which hides `associatedImages`. With the condition unknown, the
			// `DataSource:` clause fanned out into BOTH datasource properties —
			// and a value in a pruned slot is CE0463 on every page carrying the
			// widget, with nothing having warned (#956). This is the same shape
			// as the selection case below, which was fixed first because
			// DataGrid2 was the widget then under test.
			val = m.Value
		} else if m.Operation == "selection" {
			// An omitted `Selection:` is written as None. That is the builder's
			// own behaviour rather than a guess — the stored itemSelection reads
			// `Selection None` on a DataGrid2 whose script never named it — and
			// the .mpk declares no defaultValue for a selection property, so
			// without this the condition is indeterminable and every rule keyed
			// on a selection silently does not fire. That includes
			// `onSelectionChange`, whose action then reaches the model as CE0463
			// with nothing having warned (#956).
			val = "None"
		}
		if val != "" {
			if m.Operation == "selection" {
				val = canonicalSelection(val)
			}
			values[key] = val
		}
	}
	// A widgets slot filled by a child block (`emptyplaceholder { … }`) is set as
	// surely as a `key: value` property, but has no property to read. Counting
	// it lets MDL-WIDGET10 see a slot the configuration hides: a Data grid 2
	// placeholder under showEmptyPlaceholder "none" built and then failed mx
	// check with CE0463 (ako/mxcli#1862).
	if slots, _ := selectedChildSlots(def, w); len(slots) > 0 {
		for _, c := range w.Children {
			if c == nil || len(c.Children) == 0 {
				continue
			}
			for _, cs := range slots {
				if strings.EqualFold(cs.MDLContainer, defaultSlotContainer) {
					continue // the catch-all template is not a choice the script made
				}
				if strings.EqualFold(cs.MDLContainer, c.Type) || strings.EqualFold(cs.PropertyKey, c.Name) ||
					(strings.EqualFold(c.Type, "container") && strings.EqualFold(cs.MDLContainer, c.Name)) {
					key := strings.ToLower(cs.PropertyKey)
					values[key] = slotFilledValue
					explicit[key] = true
				}
			}
		}
	}
	// Direct MDL properties named after a widget key (not covered by a mapping).
	for k, raw := range w.Properties {
		lk := strings.ToLower(k)
		if _, ok := values[lk]; ok {
			continue
		}
		if s := stringifyPropValue(raw); s != "" {
			values[lk] = s
			explicit[lk] = true
		}
	}
	return values, explicit
}

// slotFilledValue stands for a widgets slot holding widgets in the value map;
// a slot's default is empty, so a hidden filled slot is reported as an error.
const slotFilledValue = "(widgets)"

// lookupWidgetProp reads a widget property from the MDL by name (case-insensitive)
// as a string, reporting whether it was present.
func lookupWidgetProp(w *ast.WidgetV3, name string) (string, bool) {
	for k, v := range w.Properties {
		if strings.EqualFold(k, name) {
			return stringifyPropValue(v), true
		}
	}
	return "", false
}

// editorIconType is an `Icon:` value as a widget's editorConfig sees it: the
// `type` Studio Pro passes for an icon property — "glyph", "image", or "icon"
// for an icon-collection icon. The Image widget hides `iconSize` unless that
// type is glyph or icon; formatting the AST value instead hid it for every icon
// image (ako/mxcli#3010).
func editorIconType(icon *ast.WidgetIcon) string {
	if icon == nil {
		return ""
	}
	switch icon.Kind {
	case types.MenuIconGlyph:
		return "glyph"
	case types.MenuIconImage:
		return "image"
	case types.MenuIconCollection:
		return "icon"
	}
	return ""
}

// stringifyPropValue renders an MDL property value as a plain string for
// condition evaluation (strings, bools, ints).
func stringifyPropValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", x)
	case int64:
		return fmt.Sprintf("%d", x)
	case float64:
		return fmt.Sprintf("%g", x)
	case nil:
		return ""
	case *ast.WidgetIcon:
		return editorIconType(x)
	default:
		return fmt.Sprintf("%v", x)
	}
}

// canonicalSelection normalises a selection value to the PascalCase form
// (None/Single/Multi) editorConfig conditions compare against.
func canonicalSelection(v string) string {
	switch strings.ToLower(v) {
	case "single":
		return "Single"
	case "multi", "multiple":
		return "Multi"
	case "none":
		return "None"
	}
	return v
}

// visibilityCondWord renders a visibility condition's operator+value as English
// for the MDL-WIDGET10 message.
func visibilityCondWord(c *types.WidgetVisibilityCondition) string {
	switch c.Operator {
	case "eq":
		return fmt.Sprintf("is %q", c.Value)
	case "ne":
		return fmt.Sprintf("is not %q", c.Value)
	case "truthy":
		return "is enabled"
	case "falsy":
		return "is disabled"
	case "empty":
		return "is empty"
	case "notempty":
		return "is not empty"
	case "in":
		return "is one of " + quotedCSV(c.Value)
	case "notin":
		// A switch's default arm (Timeline's `groupByKey` other than day/month).
		return "is none of " + quotedCSV(c.Value)
	default:
		return "matches"
	}
}

// quotedCSV renders an `in`/`notin` condition's comma-separated values as a
// quoted, comma-separated list.
func quotedCSV(csv string) string {
	parts := strings.Split(csv, ",")
	for i, p := range parts {
		parts[i] = fmt.Sprintf("%q", p)
	}
	return strings.Join(parts, ", ")
}

// validateObjectListItemEnums flags an enumeration sub-property of an object-list
// item (e.g. a Maps marker `LocationType`, a chart series `Interpolation`) whose
// value isn't one of the widget's declared member keys. Studio Pro silently
// defaults an invalid enum value, so this class of typo otherwise fails quietly
// at build (e.g. CE "a dynamic marker requires an address"). MDL-WIDGET08.
func validateObjectListItemEnums(w *ast.WidgetV3, mapping *ObjectListMapping, locationPrefix string) []linter.Violation {
	var out []linter.Violation
	for _, ip := range mapping.ItemProperties {
		if len(ip.EnumValues) == 0 {
			continue
		}
		raw, ok := w.Properties[ip.PropertyKey]
		if !ok {
			// case-insensitive fallback (MDL keys keep the author's casing)
			for k, v := range w.Properties {
				if strings.EqualFold(k, ip.PropertyKey) {
					raw, ok = v, true
					break
				}
			}
		}
		if !ok {
			continue
		}
		val, isStr := raw.(string)
		if !isStr || val == "" {
			continue
		}
		if enumValuesContain(ip.EnumValues, val) {
			continue
		}
		out = append(out, linter.Violation{
			RuleID:   "MDL-WIDGET08",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s: %s property `%s` has invalid value `%s` — valid values are %s",
				locationPrefix, widgetLabel(w.Name, w.Type), ip.PropertyKey, val, strings.Join(ip.EnumValues, ", "),
			),
		})
	}
	return out
}

// validateObjectListItemUnknownProps refuses a property an object-list item
// (an Accordion GROUP, a DataGrid COLUMN, a chart SERIES) has no route for.
// The item builder walks the item's schema and looks each key up in the MDL
// property bag, so a key that matches none is never visited and never written:
// `group g1 (Caption: 'Group one')` passed check, exec reported success, and the
// group kept the widget's default header text (#891 follow-up). MDL-WIDGET01,
// the top-level rule's item-level twin.
//
// The vocabulary is exactly what buildObjectListItem reads: each schema key and
// its MDL aliases, the `<name>Params` companion of a text-template property under
// either spelling, and a chart series' friendly `DataSource:`. Unlike the
// top-level check this does NOT accept the universal builtin names (Caption,
// Class, Visible, …): the item builder routes none of them on its own, and
// accepting them is what let `Caption` through.
func validateObjectListItemUnknownProps(w *ast.WidgetV3, mapping *ObjectListMapping, locationPrefix string) []linter.Violation {
	known := map[string]bool{}
	var names []string
	add := func(n string) {
		if n == "" || known[strings.ToLower(n)] {
			return
		}
		known[strings.ToLower(n)] = true
		names = append(names, n)
	}
	for _, ip := range mapping.ItemProperties {
		spellings := append([]string{ip.PropertyKey}, ip.MdlAliases...)
		for _, n := range spellings {
			add(n)
		}
		if ip.Operation == "texttemplate" {
			for _, n := range spellings {
				add(n + "Params")
			}
		}
	}
	if isChartSeriesContainer(mapping.MDLContainer) {
		add("DataSource")
	}

	var out []linter.Violation
	for _, key := range sortedPropertyKeys(w) {
		if known[strings.ToLower(key)] {
			continue
		}
		hint := ""
		var slots []itemSlotHint
		for _, s := range mapping.ItemSlots {
			slots = append(slots, itemSlotHint{Key: s.PropertyKey, Accepts: s.AcceptedChildTypes})
		}
		if h := widgetSlotHint(key, strings.ToLower(mapping.MDLContainer), slots); h != "" {
			hint = h
		} else if ext := extensionsOf(key, names); len(ext) > 0 {
			// `attributeValue` on an HTMLElement attribute: the value lives under
			// attributeValueTemplate / attributeValueExpression, and edit
			// distance picks attributeName, the one key that is certainly wrong.
			hint = fmt.Sprintf(" — did you mean `%s`?", strings.Join(ext, "` or `"))
		} else if s := nearestKey(key, names); s != "" {
			hint = fmt.Sprintf(" — did you mean `%s`?", s)
		} else if len(names) > 0 {
			hint = fmt.Sprintf(" — its properties are %s", strings.Join(itemPropertyNames(mapping), ", "))
		}
		out = append(out, linter.Violation{
			RuleID:   "MDL-WIDGET01",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s: %s has no property `%s`, so the value would be dropped on write%s",
				locationPrefix, widgetLabel(w.Name, strings.ToLower(mapping.MDLContainer)), key, hint,
			),
		})
	}
	return out
}

// itemSlotHint is one widgets slot of a widget or object-list item: its key
// and the widget types it routes, when known.
type itemSlotHint struct {
	Key     string
	Accepts []string
}

// widgetSlotHint explains a key that names one of the item's widgets slots —
// `Filterable: true` on a column, whose filter is the `filter` slot. A slot
// takes child widgets, written in the item's braces, never a property value;
// the generic "did you mean" picked an unrelated key there (`FilterType`), and
// the property list did not mention the slot at all (mendixlabs/mxcli#177).
func widgetSlotHint(key, kind string, slots []itemSlotHint) string {
	lower := strings.ToLower(key)
	for _, s := range slots {
		if s.Key == "" || !strings.HasPrefix(lower, strings.ToLower(s.Key)) {
			continue
		}
		child := "<widget>"
		if len(s.Accepts) > 0 {
			child = s.Accepts[0]
		}
		hint := fmt.Sprintf(" — `%s` is a slot for child widgets, not a property: put the widget in the %s's braces, "+
			"e.g. `%s (…) { %s w1 (…) }`", s.Key, kind, kind, child)
		if len(s.Accepts) > 1 {
			hint += fmt.Sprintf(" (it takes %s)", strings.Join(s.Accepts, ", "))
		}
		return hint
	}
	return ""
}

// extensionsOf returns the candidates that extend key (case-insensitively),
// excluding `…Params` companions — the names a truncated key most likely meant.
func extensionsOf(key string, candidates []string) []string {
	lower := strings.ToLower(key)
	var out []string
	for _, c := range candidates {
		lc := strings.ToLower(c)
		if lc != lower && strings.HasPrefix(lc, lower) && !strings.HasSuffix(lc, "params") {
			out = append(out, c)
		}
	}
	return out
}

// itemPropertyNames lists an item's schema keys, each with its first MDL alias
// when it has one — the spelling an author is most likely to want.
func itemPropertyNames(mapping *ObjectListMapping) []string {
	out := make([]string, 0, len(mapping.ItemProperties))
	for _, ip := range mapping.ItemProperties {
		n := ip.PropertyKey
		if len(ip.MdlAliases) > 0 {
			n += " (" + ip.MdlAliases[0] + ")"
		}
		out = append(out, n)
	}
	return out
}

// enumValuesContain reports whether val matches any member key case-insensitively.
func enumValuesContain(members []string, val string) bool {
	for _, m := range members {
		if strings.EqualFold(m, val) {
			return true
		}
	}
	return false
}

// isUniversalObjectListKeyword reports whether a widget Type is one of the
// grammar's object-list container keywords (the singular forms routed via a
// parent's def.json `objectLists`). These are never built-in widgets, so their
// sub-properties must be exempt from the MDL-WIDGET07 static-widget check even
// when no project def is loaded (syntax-only `check`). Mirrors the object-list
// keywords in MDLPage.g4 `widgetTypeV3`. Chart series (9a).
func isUniversalObjectListKeyword(widgetType string) bool {
	switch strings.ToUpper(widgetType) {
	case "SERIES", "LINE", "GROUP", "CUSTOMITEM", "ITEM", "MARKER", "DYNAMICMARKER":
		return true
	}
	return false
}

// objectListMappingSet returns a widget definition's object-list mappings keyed
// by uppercase container keyword (nil when def is nil or has none).
func objectListMappingSet(def *WidgetDefinition) map[string]*ObjectListMapping {
	if def == nil || len(def.ObjectLists) == 0 {
		return nil
	}
	set := make(map[string]*ObjectListMapping, len(def.ObjectLists))
	for i := range def.ObjectLists {
		set[strings.ToUpper(def.ObjectLists[i].MDLContainer)] = &def.ObjectLists[i]
	}
	return set
}

// staticWidgetKnownProps is the lowercase vocabulary of properties a built-in
// (non-pluggable) page widget can legitimately carry. It is the union of the
// grammar keyword properties, every key the executor builders consume, and every
// property `describe page` can emit (so the describe→create roundtrip never
// self-warns). A property outside this set on a core widget is not consumed by
// any builder — i.e. it is silently dropped — so it earns an MDL-WIDGET07
// warning. It is deliberately generous (a union across all widget types, not
// per-type) to avoid false positives. TestStaticWidgetKnownProps_CoverSourceVocabulary
// derives the builder and describe vocabulary from the source and fails on any
// key missing here — the hand-typed sample in TestStaticWidgetKnownPropsCoverDescribe
// drifted with the list it guarded (mendixlabs/mxcli#1346).
var staticWidgetKnownProps = func() map[string]bool {
	names := []string{
		// grammar keyword properties (widgetPropertyV3)
		"DataSource", "Attribute", "Binds", "Action", "OnClick", "OnChange", "Placeholder",
		"Caption", "Label",
		"Attr", "Content", "RenderMode", "ContentParams", "CaptionParams", "ButtonStyle",
		"Class", "Style", "TabIndex", "DesktopWidth", "TabletWidth", "PhoneWidth", "Selection",
		"Snippet", "Params", "Attributes", "FilterType", "DesignProperties", "Width",
		"Height", "Visible", "Editable", "Tooltip", "TooltipParams",
		// keys the builders/visitor consume and the conditional-binding metadata
		"CaptionAttribute", "Collapsible", "DatabaseHost", "DefaultLanguage", "Footer",
		"FormOrientation", "HeaderMode", "LabelWidth", "Prefix", "ShowContentAs", "Title",
		"Widget", "WidgetType", "ShowLabel", "VisibleIf", "VisibleWhen", "VisibleRoles", "EditableIf", "EditableWhen", "DynamicClasses",
		// vocabulary describe page emits (native widgets + datagrid columns)
		"Alignment", "AlternativeText", "ColumnClass", "ColumnWidth", "DesktopColumns",
		"DisplayAs", "Draggable", "DynamicCellClass", "HeightUnit", "Hidable", "ImageType",
		"IconSize", "ImageUrl", "LabelPosition", "RenderHorizontal", "PageSize", "Pagination", "PagingPosition",
		"PhoneColumns", "ReadOnlyStyle", "Resizable", "Responsive", "ShowPagingButtons",
		"Size", "Sortable", "TabletColumns", "WidthUnit", "WrapText", "Name",
		// input-widget properties describe page emits (ako/mxcli#550): a text
		// box's password flag and its Forms$WidgetValidation. Leaving them out
		// makes the describe -> create round trip warn about its own output.
		"Password", "Validation", "ValidationMessage",
		// A text box's Auto focus (ako/mxcli#2519).
		"AutoFocus",
		// An input's Aria required, a text box's autocomplete purpose (ako/mxcli#2710).
		"AriaRequired", "AutocompletePurpose",
		// a text area's (ako/mxcli#977)
		"NumberOfLines", "Autocomplete",
		// button icon-collection reference (issue #602)
		"Icon",
		// staticimage's image-collection reference, Module.Collection.Image
		// (mendixlabs/mxcli#1057). Describe emits it, so leaving it out here
		// makes the describe -> create round trip warn about its own output.
		"Image",
		// dynamicimage's fallback image, and the two display flags it shares
		// with the pluggable image widget. Same reason: describe emits them.
		"DefaultImage", "OnClickType",
		// read by a builder and emitted by describe, but missing here until
		// mendixlabs/mxcli#1346: a dataview's explicit footer flag (#813), the
		// menu source and orientation of navigationtree / menubar /
		// simplemenubar, and a scroll-container region's size mode.
		"ShowFooter", "NoEntityMessage", "Menu", "Profile", "Orientation", "SizeMode",
		// a scroll-container region's toggle mode, which a sidebartoggle opens
		// (mendixlabs/mxcli#1220).
		"ToggleMode",
		// a scroll container's Headline / Sidebar frame (ako/mxcli#1703).
		"LayoutMode",
		// a dynamic text's style on a native page (ako/mxcli#1677).
		"NativeTextStyle",
		// a layout-grid row's and column's alignment, read by
		// buildLayoutGridRowV3 / buildLayoutGridColumnV3 and emitted by describe.
		"VerticalAlignment", "HorizontalAlignment", "SpacingBetweenColumns",
		// a file manager's own four, read by buildFileManagerV3 and emitted by
		// describe (mendixlabs/mxcli#151).
		"Type", "MaxFileSize", "AllowedExtensions", "ShowFileInBrowser",
		// a classic layout table's grid and its cells' spans (ako/mxcli#2622).
		"ColumnWidths", "RowSpan", "ColSpan", "Header",
		// fragment / building-block sentinel-internal keys (USE_FRAGMENT /
		// USE_BUILDING_BLOCK), consumed by the expander, never serialized
		"Args", "DataSourceOverride", "ActionOverride",
	}
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[strings.ToLower(n)] = true
	}
	return m
}()

// staticWidgetKnownPropList is the canonical-cased key list used for "did you
// mean" suggestions on MDL-WIDGET07.
var staticWidgetKnownPropList = func() []string {
	seen := map[string]bool{}
	var list []string
	add := func(names ...string) {
		for _, n := range names {
			if l := strings.ToLower(n); !seen[l] {
				seen[l] = true
				list = append(list, n)
			}
		}
	}
	add("DataSource", "Attribute", "Action", "OnClick", "Caption", "Label", "Content",
		"RenderMode", "ContentParams", "CaptionParams", "ButtonStyle", "Class", "Style",
		"DesktopWidth", "TabletWidth", "PhoneWidth", "Selection", "Snippet", "Params",
		"Attributes", "FilterType", "DesignProperties", "Width", "Height", "Visible",
		"Editable", "Tooltip", "DynamicClasses", "WidthUnit", "HeightUnit",
		"DesktopColumns", "TabletColumns", "PhoneColumns", "PageSize", "Pagination",
		"Image", "DefaultImage", "DisplayAs", "OnClickType", "ShowFooter", "Menu",
		"Profile", "Orientation", "SizeMode", "ToggleMode")
	return list
}()

// isKnownStaticWidgetProp reports whether key is a recognized property for a
// built-in widget (case-insensitively).
func isKnownStaticWidgetProp(key string) bool {
	if isBuiltinPropName(key) {
		return true
	}
	l := strings.ToLower(key)
	return extraUniversalWidgetProperties[l] || staticWidgetKnownProps[l]
}

// validateStaticWidgetUnknownProps warns (MDL-WIDGET07) about property keys on a
// built-in widget that no builder consumes — they pass `check`/`exec` but are
// silently dropped on write. It is a warning, not an error: the core-widget
// property vocabulary can't be proven complete per widget type, so a hard reject
// could false-positive on a valid property. Pluggable widgets are validated
// separately (MDL-WIDGET01) and must not reach here.
func validateStaticWidgetUnknownProps(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	return validateStaticWidgetUnknownPropsIn(w, locationPrefix, nil, false)
}

// validateStaticWidgetUnknownPropsIn is validateStaticWidgetUnknownProps for a
// widget that may have an embedded schema (embeddedSchemaFor): Data grid 2,
// whose definition only a project can supply. A key that schema declares is
// known. A key it does not is reported as one that cannot be verified, not as
// one that is dropped — the schema is the baseline template, and a newer
// widget version can declare more.
func validateStaticWidgetUnknownPropsIn(w *ast.WidgetV3, locationPrefix string, schema *embeddedWidgetSchema, projectOpen bool) []linter.Violation {
	var out []linter.Violation
	for _, key := range sortedPropertyKeys(w) {
		if isKnownStaticWidgetProp(key) || schema.declares(key) {
			continue
		}
		// Dynamic-text format keys placed at the widget level are reported by
		// MDL-WIDGET18 (with actionable move-into-format-block guidance); don't
		// also warn about them here.
		if paramFormatKeys[strings.ToLower(key)] && strings.EqualFold(w.Type, "dynamictext") {
			continue
		}
		// A date picker's or text box's own FormattingInfo (ako/mxcli#968). The
		// exemption above used to cover every widget type, so `DateFormat:` on
		// any widget passed silently — on a date picker, too, where nothing
		// read it. It is per type: on a widget with no FormattingInfo the key
		// is still dropped, and still warned about.
		if _, ok := inputFormatProp(w.Type, key); ok {
			continue
		}
		// A text box's or text area's SubmitBehaviour / SubmitOnInputDelay,
		// per type for the same reason (ako/mxcli-ledger FINDINGS #170).
		if isInputSubmitProp(w.Type, key) {
			continue
		}
		// A text box's KeyboardType, per type for the same reason
		// (ako/mxcli#1209).
		if isKeyboardTypeProp(w.Type, key) {
			continue
		}
		// A tab page's Badge / BadgeParams, per type for the same reason
		// (mendixlabs/mxcli#1644).
		if isTabPageBadgeProp(w.Type, key) {
			continue
		}
		// A tab container's DefaultTab / ActiveTabAttribute / OnActiveTabChange,
		// per type for the same reason.
		if isTabContainerBehaviorProp(w.Type, key) {
			continue
		}
		candidates := staticWidgetKnownPropList
		if schema != nil {
			// The widget's own names first: they are what the key was meant to be.
			candidates = append(append([]string(nil), schema.Names...), staticWidgetKnownPropList...)
		}
		hint := ""
		if h := widgetSlotHint(key, strings.ToLower(w.Type), schema.widgetSlots()); h != "" {
			hint = h
		} else if suggestion := nearestKey(key, candidates); suggestion != "" {
			hint = fmt.Sprintf(" — did you mean `%s`?", suggestion)
		}
		message := fmt.Sprintf(
			"%s: %s property `%s` is not recognized and will be silently dropped on write%s",
			locationPrefix, widgetLabel(w.Name, w.Type), key, hint,
		)
		if schema != nil {
			// Not "will be dropped": the template is the oldest supported version,
			// and the installed widget may declare more.
			message = fmt.Sprintf(
				"%s: %s property `%s` is not declared by the embedded %s definition (%s), so it cannot be verified without a project — "+
					"it is silently dropped on write unless the installed widget declares it%s",
				locationPrefix, widgetLabel(w.Name, w.Type), key, schema.Title, schema.Version, hint,
			)
		}
		v := linter.Violation{
			RuleID:   "MDL-WIDGET07",
			Severity: linter.SeverityWarning,
			Message:  message,
		}
		if schema != nil && !projectOpen {
			v.Suggestion = "Run check with -p <project.mpr> to look the key up in the installed widget."
		}
		out = append(out, v)
	}
	return out
}

// paramFormatKeys are the recognized keys inside a dynamic-text parameter format
// block, e.g. `{1} = Amount (decimalPrecision: 2, groupDigits: true)`. They map to
// the Mendix ClientTemplateParameter FormattingInfo fields.
var paramFormatKeys = map[string]bool{
	"decimalprecision": true, "groupdigits": true,
	"dateformat": true, "customdateformat": true, "enumformat": true,
}

var paramFormatKeyList = []string{"decimalPrecision", "groupDigits", "dateFormat", "customDateFormat", "enumFormat"}
var paramDateFormats = map[string]bool{"date": true, "datetime": true, "time": true, "custom": true}
var paramEnumFormats = map[string]bool{"text": true, "image": true}

// validateDynamicTextFormatting (MDL-WIDGET18) checks per-parameter formatting on
// dynamic text. It (1) turns a widget-level format property (e.g. a bare
// `decimalPrecision:` on the widget) into an actionable ERROR pointing at the
// ContentParams format block — instead of the old silent drop (ledger #75) — and
// (2) validates the keys/values inside each format block so typos and bad enum
// values fail at `check` time rather than building wrong.
func validateDynamicTextFormatting(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil {
		return nil
	}
	var out []linter.Violation

	// (1) Format keys placed at the widget level are silently dropped on write —
	// formatting is per-parameter. Flag them with the correct location.
	if strings.EqualFold(w.Type, "dynamictext") {
		for _, key := range sortedPropertyKeys(w) {
			if paramFormatKeys[strings.ToLower(key)] {
				out = append(out, linter.Violation{
					RuleID:   "MDL-WIDGET18",
					Severity: linter.SeverityError,
					Message: fmt.Sprintf(
						"%s: widget `%s`: `%s` is a per-parameter format, not a widget property — put it in the ContentParams format block, e.g. `ContentParams: ({1} = Attr format (%s: <value>))`. A widget-level `%s` is dropped on write.",
						locationPrefix, w.Name, key, strings.ToLower(key), key,
					),
				})
			}
		}
	}

	// (2) Validate the keys/values inside each parameter format block.
	for _, p := range w.GetContentParams() {
		if p.Format == nil {
			continue
		}
		for _, fp := range p.Format.Props {
			if !paramFormatKeys[fp.Key] {
				hint := ""
				if s := nearestKey(fp.Key, paramFormatKeyList); s != "" {
					hint = fmt.Sprintf(" — did you mean `%s`?", s)
				}
				out = append(out, violation18(locationPrefix, w,
					fmt.Sprintf("unknown format key `%s`%s", fp.Key, hint)))
				continue
			}
			switch fp.Key {
			case "decimalprecision":
				if n, err := strconv.Atoi(fp.Value); err != nil || n < -1 {
					out = append(out, violation18(locationPrefix, w,
						fmt.Sprintf("decimalPrecision must be a non-negative integer, or -1 for no fixed precision, got `%s`", fp.Value)))
				}
			case "groupdigits":
				if !strings.EqualFold(fp.Value, "true") && !strings.EqualFold(fp.Value, "false") {
					out = append(out, violation18(locationPrefix, w,
						fmt.Sprintf("groupDigits must be true or false, got `%s`", fp.Value)))
				}
			case "dateformat":
				if !paramDateFormats[strings.ToLower(fp.Value)] {
					out = append(out, violation18(locationPrefix, w,
						fmt.Sprintf("dateFormat must be one of Date, DateTime, Time, Custom, got `%s`", fp.Value)))
				}
			case "enumformat":
				if !paramEnumFormats[strings.ToLower(fp.Value)] {
					out = append(out, violation18(locationPrefix, w,
						fmt.Sprintf("enumFormat must be Text or Image, got `%s`", fp.Value)))
				}
			}
		}
		// customDateFormat is only meaningful with dateFormat: Custom. A pattern
		// with NO dateFormat is a mistake — it never applies. One beside an
		// explicit other dateFormat is what Studio Pro stores after the format
		// is switched away from Custom (TestApp's
		// WorkflowCommons.Snip_Workflow_CommentsAndAttachments: DateTime +
		// 'MM/dd/yyyy . hh:mma'), and describe prints both, so refusing it
		// failed check on describe's own output (ako/mxcli#968).
		if _, hasCustom := p.Format.Get("customdateformat"); hasCustom {
			if _, hasDF := p.Format.Get("dateformat"); !hasDF {
				out = append(out, violation18(locationPrefix, w,
					"customDateFormat requires `dateFormat: Custom`"))
			}
		}
	}
	return out
}

// validateInputFormatting (MDL-WIDGET18) checks the formatting properties of a
// date picker or text box — DateFormat, CustomDateFormat, DecimalPrecision,
// GroupDigits — with the same function the builder refuses them with, so check
// and exec cannot disagree (ako/mxcli#968).
func validateInputFormatting(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil {
		return nil
	}
	var out []linter.Violation
	for _, msg := range inputFormattingProblems(w) {
		out = append(out, violation18(locationPrefix, w, msg))
	}
	return out
}

func violation18(locationPrefix string, w *ast.WidgetV3, msg string) linter.Violation {
	return linter.Violation{
		RuleID:   "MDL-WIDGET18",
		Severity: linter.SeverityError,
		Message:  fmt.Sprintf("%s: widget `%s`: %s", locationPrefix, w.Name, msg),
	}
}

// validateStaticWidget checks value-level constraints on built-in (non-pluggable)
// widgets that the grammar can't express and that otherwise fail silently or at
// build time rather than at `mxcli check` time.
// validateConsumableConditional (MDL-WIDGET19) rejects a `Visible:` / `Editable:`
// value that no builder can consume, so an expression the visitor failed to turn
// into VisibleIf/EditableIf fails the command instead of vanishing from the page.
//
// The bracket form is routed to VisibleIf/EditableIf by the visitor; the plain
// slot then holds only a static form, which pages.StaticVisibleExpression reads
// from a bool or a string. Anything else is parse residue — the `[...]` matched
// the generic property-value alternative rather than an xpathConstraint — and the
// builder's `else if` simply doesn't fire. That is the silent-drop mechanism
// behind issue #852, where `trim(…)`/`length(…)` were unparseable as conditional
// expressions and the whole property disappeared; a missing Visible defaults to
// "always visible", so nothing downstream could notice.
//
// The grammar fix removes the known trigger. This rule is the general guard: the
// next function name promoted to a lexer token fails loudly here instead.
func validateConsumableConditional(w *ast.WidgetV3, def *WidgetDefinition, locationPrefix string) []linter.Violation {
	var out []linter.Violation
	for _, p := range []struct{ plain, routed string }{
		{"Visible", "VisibleIf"},
		{"Editable", "EditableIf"},
	} {
		if _, routed := w.Properties[p.routed]; routed {
			continue
		}
		v, present := w.Properties[p.plain]
		if !present || v == nil {
			continue
		}
		switch v.(type) {
		case bool, string:
			// A static form StaticVisibleExpression / StaticEditability consumes.
			// Visible takes any string as its condition; Editable takes an enum
			// word, a boolean or a condition, and refuses what is none of them
			// here, because the writer has nowhere to put it.
			//
			// Not on a pluggable widget declaring an `editable` key of its own
			// (the native Slider, Range slider, Rating and Toggle buttons:
			// `default` | `never`, and no Editability system property). exec
			// writes the value there, and validatePluggableEnumValues judges
			// it against the keys the package declares, as for a PDS Button's
			// own buttonStyle (ako/mxcli#2180).
			if p.plain == "Editable" && !defDeclaresOwnKey(def, "editable") {
				if problem := editableValueProblem(w); problem != "" {
					out = append(out, linter.Violation{
						RuleID:   "MDL-WIDGET19",
						Severity: linter.SeverityError,
						Message: fmt.Sprintf(
							"%s: %s: %s — Editable takes Always, Never (or true / false), or a condition "+
								"expression such as `Editable: $currentObject/Locked = false`, bare or in quotes; "+
								"anything else cannot be stored and would leave the widget editable",
							locationPrefix, widgetLabel(w.Name, w.Type), problem),
					})
				}
			}
			continue
		}
		out = append(out, linter.Violation{
			RuleID:   "MDL-WIDGET19",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s: %s has a `%s` value that could not be parsed as a conditional expression "+
					"and would be dropped on write (leaving the widget unconditionally %s) — "+
					"check the expression inside `%s: [ ... ]`",
				locationPrefix, widgetLabel(w.Name, w.Type), strings.ToLower(p.plain),
				map[string]string{"Visible": "visible", "Editable": "editable"}[p.plain],
				strings.ToLower(p.plain),
			),
		})
	}
	return out
}

func validateStaticWidget(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	return validateStaticWidgetOf(w, nil, locationPrefix)
}

// validateStaticWidgetOf is validateStaticWidget for a widget whose definition
// is known (nil for a built-in widget or no registry).
func validateStaticWidgetOf(w *ast.WidgetV3, def *WidgetDefinition, locationPrefix string) []linter.Violation {
	var out []linter.Violation

	// An unrecognized (often mis-cased) button style is silently degraded to
	// btn-default by MxBuild. Reject it at check time. CanonicalButtonStyle is
	// case-insensitive, so legitimate lowercase values still pass.
	//
	// Not on a pluggable widget that declares a `buttonStyle` of its own (a
	// PDS Button: fill, fillBlue, outline, …): that is its own enumeration,
	// judged against the keys its package declares by
	// validatePluggableEnumValues, and Mendix's button styles mean nothing to
	// it (ako/mxcli#2180).
	if bs := w.GetButtonStyle(); bs != "" && !defOwnsCoreName(def, "buttonStyle") {
		if _, ok := pages.CanonicalButtonStyle(bs); !ok {
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET02",
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: widget `%s` has unknown button style `%s` — valid styles are %s",
					locationPrefix, w.Name, bs, strings.Join(pages.ValidButtonStyleList(), ", "),
				),
			})
		}
	}

	// A dynamic text whose template references a {N} placeholder with no matching
	// parameter binding is an orphaned ClientTemplate — MxBuild fails with CE0720
	// and Studio Pro throws a NullReferenceException when the widget is opened
	// (issue #650). Catch it at check time.
	//
	// The text itself has the grammar of every Mendix template: a brace opens a
	// numbered placeholder or is escaped as {{ (MDL-TEMPLATE02, CE0712…,
	// ako/mxcli#1397). mxbuild reports one problem per text, the grammar
	// before the count, and so does this.
	if g := validateClientTemplateGrammar(w, locationPrefix); g != nil {
		out = append(out, *g)
	} else if v := validateDynamicTextPlaceholders(w, locationPrefix); v != nil {
		out = append(out, *v)
	}

	out = append(out, validateConsumableConditional(w, def, locationPrefix)...)

	// A DataView cannot use a database data source — a data view shows one object,
	// so Mendix offers only Context / Microflow / Nanoflow / Listen sources.
	// mxcli used to accept it: the modelsdk engine then errors "not yet supported —
	// rerun with legacy", and the legacy engine silently writes a Forms$DataViewSource
	// that MxBuild rejects with CE7007 "Selected value is not valid for entity". Flag
	// it here so the user gets an actionable message.
	// (An *association* DataView source IS valid — "data from context over an
	// association" — so it is deliberately NOT flagged here.)
	if strings.EqualFold(w.Type, "dataview") {
		if ds := w.GetDataSource(); ds != nil && ds.Type == "database" {
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET09",
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: dataview `%s` cannot use a database data source (`from %s`) — a data view shows one object; use a microflow/nanoflow source (or a page parameter), or a list widget (listview/datagrid/gallery) for a collection",
					locationPrefix, w.Name, databaseSourceFrom(ds),
				),
			})
		}
	}

	// A widget EXPRESSION property (DynamicClasses / VisibleIf / EditableIf) that
	// walks an association fails the build with CE0117 — Mendix client-side
	// expressions cannot traverse associations (only data bindings such as
	// contentparams/attribute can). This is statically checkable and easy to trip
	// over, because a data binding on the SAME widget can traverse the same
	// association legitimately. (findings #4)
	out = append(out, validateWidgetExpressionAssociations(w, locationPrefix)...)
	out = append(out, validateWidgetExpressionRoles(w, locationPrefix)...)

	// A contentparams/captionparams value is a DATA BINDING (an attribute path),
	// not a client-side expression: mxcli stores an unquoted value as an attribute
	// name, so a function call like `formatDateTime($obj/Date, 'd MMM')` is written
	// as a bogus attribute and Studio Pro rejects the page with CE1613 "attribute
	// no longer exists". Catch it at check time. (ledger finding #26)

	return out
}

// exprAssociationStepRe matches an association step inside an expression: a
// slash-delimited, module-qualified name (e.g. `/Feedline.Article_Source/`). A
// plain attribute access (`$obj/Slug`) is a single unqualified segment and does
// not match; a qualified enum literal (`Mod.Enum.Value`) has no leading slash and
// does not match either.
var exprAssociationStepRe = regexp.MustCompile(`/([A-Za-z_][A-Za-z0-9_]*\.[A-Za-z_][A-Za-z0-9_]*)/`)

// expressionWidgetProps are the widget property keys whose value is a client-side
// Mendix expression (never a data binding). An association step in any of these
// is always CE0117.
var expressionWidgetProps = []string{"DynamicClasses", "VisibleIf", "EditableIf"}

// validateWidgetExpressionAssociations flags an association traversal inside an
// expression-typed widget property (MDL-WIDGET13).
func validateWidgetExpressionAssociations(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	var out []linter.Violation
	for _, key := range expressionWidgetProps {
		expr, ok := lookupWidgetProp(w, key)
		shown := key
		if key == "EditableIf" && (!ok || expr == "") {
			// A quoted `Editable: '<expr>'` is the same condition.
			if e, quoted := editableCondition(w); quoted {
				expr, ok, shown = e, true, "Editable"
			}
		}
		if !ok || expr == "" {
			continue
		}
		if m := exprAssociationStepRe.FindStringSubmatch(expr); m != nil {
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET13",
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: widget `%s` property `%s` expression traverses association `%s` — Mendix expressions cannot follow associations (CE0117). Bind the value via a data binding (contentparams/attribute) or precompute it onto the bound entity (e.g. a calculated attribute).",
					locationPrefix, w.Name, shown, m[1],
				),
			})
		}
	}
	return out
}

// MDL-WIDGET14 refused an expression in a contentparams / captionparams slot,
// because mxcli stored any unquoted value as an attribute path and the
// expression became a bogus attribute name (ledger finding #26). The writer now
// stores a value that is not an attribute reference as the parameter's
// Expression — Studio Pro's "Parameter type: Expression" — so there is nothing
// left to refuse (isTemplateExpression, ako/mxcli#823 option C). The code is
// not reused.

// validateDynamicTextPlaceholders flags a dynamictext whose Content template has
// a placeholder index higher than the number of bound parameters. Parameter
// sources mirror buildDynamicTextV3: explicit ContentParams, a single Attribute
// binding, or a whole-content reference (which carries no {N}, so is irrelevant
// here).
//
// An action/link button's Caption is the same ClientTemplate and orphans the
// same way (CE0720). Its parameters mirror buildButtonV3: CaptionParams, or the
// ContentParams spelling DESCRIBE emitted for buttons before #632.
func validateDynamicTextPlaceholders(w *ast.WidgetV3, locationPrefix string) *linter.Violation {
	if isButtonKeyword(w.Type) {
		return validateButtonCaptionPlaceholders(w, locationPrefix)
	}
	if !strings.EqualFold(w.Type, "dynamictext") {
		return nil
	}
	maxIdx := maxTemplatePlaceholder(w.GetContent())
	if maxIdx == 0 {
		return nil // no placeholders → nothing to orphan
	}
	params := 0
	if cp := w.GetContentParams(); len(cp) > 0 {
		params = len(cp)
	} else if w.GetAttribute() != "" {
		params = 1
	}
	if maxIdx <= params {
		return nil
	}
	return &linter.Violation{
		RuleID:   "MDL-WIDGET04",
		Severity: linter.SeverityError,
		Message: fmt.Sprintf(
			"%s: widget `%s` (dynamictext) references template placeholder {%d} but only %d parameter(s) are bound — bind it with `Attribute: <attr>` or `ContentParams: ({%d} = <attr>)`. An orphaned placeholder crashes Studio Pro.",
			locationPrefix, w.Name, maxIdx, params, maxIdx,
		),
	}
}

func isButtonKeyword(t string) bool {
	return strings.EqualFold(t, "actionbutton") || strings.EqualFold(t, "linkbutton")
}

func validateButtonCaptionPlaceholders(w *ast.WidgetV3, locationPrefix string) *linter.Violation {
	maxIdx := maxTemplatePlaceholder(w.GetCaption())
	if maxIdx == 0 {
		return nil
	}
	params := len(w.GetCaptionParams())
	if params == 0 {
		params = len(w.GetContentParams())
	}
	if maxIdx <= params {
		return nil
	}
	return &linter.Violation{
		RuleID:   "MDL-WIDGET04",
		Severity: linter.SeverityError,
		Message: fmt.Sprintf(
			"%s: %s caption references template placeholder {%d} but only %d parameter(s) are bound — bind it with `CaptionParams: ({%d} = <attr>)`. An orphaned placeholder fails the build (CE0720).",
			locationPrefix, widgetLabel(w.Name, strings.ToLower(w.Type)), maxIdx, params, maxIdx,
		),
	}
}

// maxTemplatePlaceholder is the highest placeholder template uses. An escaped
// `{{1}}` is the text "{1}", no placeholder — mxbuild builds it with no
// parameter, which a `\{(\d+)\}` match counted as an orphan (ako/mxcli#1397).
func maxTemplatePlaceholder(template string) int {
	return texttemplate.MaxPlaceholder(template)
}

// validateClientTemplateGrammar reports a dynamic text's content or an action
// or link button's caption whose braces mxbuild refuses (MDL-TEMPLATE02), the
// grammar every Mendix template has — measured on these two slots with the
// others on 10.24.24, 11.13.0 and 11.15.0. A label or any other widget's
// caption is plain text, where a brace is just a character.
func validateClientTemplateGrammar(w *ast.WidgetV3, locationPrefix string) *linter.Violation {
	var text, what string
	switch {
	case isButtonKeyword(w.Type):
		text, what = w.GetCaption(), "caption"
	case strings.EqualFold(w.Type, "dynamictext"):
		text, what = w.GetContent(), "content"
		if len(w.GetContentParams()) == 0 && isDynamicTextVariableRef(text) {
			return nil // stored as '{1}' with the variable as its parameter
		}
	default:
		return nil
	}
	if _, p := texttemplate.Placeholders(text); p == nil {
		return nil
	}
	msg, fix := templateTextRefusal(fmt.Sprintf("%s: %s %s", locationPrefix, widgetLabel(w.Name, strings.ToLower(w.Type)), what), text, 0)
	return &linter.Violation{RuleID: templateGrammarRule, Severity: linter.SeverityError, Message: msg, Suggestion: fix}
}

// validatePluggableWidgetProperties checks every AST property key on a
// pluggable widget against the widget's def.json. Non-pluggable widgets are
// skipped (those go through the static builder which already validates props).
func validatePluggableWidgetProperties(w *ast.WidgetV3, registry *WidgetRegistry, locationPrefix string) []linter.Violation {
	def := lookupWidgetDef(w, registry)
	if def == nil {
		return nil
	}
	allowed, knownKeys := allowedWidgetProperties(def)
	dsKeys := datasourceTypedKeys(def)
	actionKeys := actionStorageKeys(def)
	knownUnmapped := knownUnmappedProperties(def, allowed)

	var out []linter.Violation
	for _, key := range sortedPropertyKeys(w) {
		// Builtin property names (Label, Class, Visible, DataSource, …) are
		// MDL-recognized keywords that the widget engine routes via a
		// dedicated path rather than via propertyMappings. Accept them
		// universally so the validator doesn't false-positive on legitimate
		// MDL idioms like `Label: 'X'` on widgets whose def.json omits it.
		// A builtin name the engine has no route for on *this* widget is worse
		// than an unknown one: it is accepted here, dropped on write, and shows
		// up as a required-property error from MxBuild with nothing pointing at
		// the cause.
		if right, wrong := misusedBuiltinProperty(def.WidgetID, key); wrong {
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET17",
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: %s has no `%s` property — the value is dropped on write and "+
						"MxBuild then reports the property as missing. Use `%s:` instead",
					locationPrefix, widgetLabel(w.Name, def.MDLName), key, right),
			})
			continue
		}
		// `onClick:` and `OnChange:` are builtin names too, but unlike Label or
		// Class the engine routes them only through a mapping sourced from them.
		// A widget whose definition has none — a Gallery until #842, a data
		// grid filter's change until ako/mxcli#854, a combo box's click —
		// stored nothing, and a re-execution that changed only the action
		// reported "Unchanged".
		// Gated on the language version (validate_widget_language.go).
		if src, ok := actionKeywordSource(key); ok && !defRoutesActionSource(def, src) {
			out = append(out, linter.Violation{
				RuleID:   actionSlotRefused.Code,
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: %s has no action slot `%s:` writes to — the action is dropped on write, "+
						"and nothing in the widget would run it",
					locationPrefix, widgetLabel(w.Name, def.MDLName), actionKeywordSpelling(src)),
				Suggestion: "Put the action on a `container` or `actionbutton` inside the widget, " +
					"or set it in Studio Pro",
			})
			continue
		}
		if isBuiltinPropName(key) {
			continue
		}
		lower := strings.ToLower(key)

		// An image-typed key takes an image, never a `glyph N`: exec refuses
		// it (widget_engine.go, explicit pass), so check does too.
		if v := imageKeyGlyphViolation(w, def, key, lower, locationPrefix); v != nil {
			out = append(out, *v)
			continue
		}
		if v := scalarKeyIconViolation(w, def, key, lower, locationPrefix); v != nil {
			out = append(out, *v)
			continue
		}

		// A datasource-typed property takes a DATASOURCE, which the engine reads
		// under the property's own key — `optionsSourceAssociationDataSource:
		// database from Module.Entity`. That is how a widget exposing several of
		// them is addressed, and it is accepted here.
		//
		// A scalar in the same slot is not: `optionsSourceAssociationDataSource:
		// Module.Entity` merely names an entity, cannot be stored as a
		// datasource, and used to pass `check` and `exec` and then fail the build
		// with CE0642 "Property 'Entity' is required" — the silent drop behind
		// issue #643. The distinction is the VALUE's shape, not the key's.
		if dsKeys[lower] {
			if raw, ok := lookupProperty(w.Properties, key); ok {
				if _, isDS := raw.(*ast.DataSourceV3); isDS {
					continue
				}
			}
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET05",
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: %s property `%s` is datasource-typed — give it a datasource (e.g. `%s: database from Module.Entity`) or use the widget `datasource:` clause; the value written here names an entity but is not a datasource, and is not persisted",
					locationPrefix, widgetLabel(w.Name, def.MDLName), key, key,
				),
			})
			continue
		}

		// An action slot's storage key is not the MDL spelling — name the one
		// that is, rather than leaving the author to guess from a fuzzy match.
		if src, ok := actionKeys[lower]; ok {
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET01",
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: %s property `%s` is the widget's internal storage name and is not written from MDL — use `%s:` instead",
					locationPrefix, widgetLabel(w.Name, def.MDLName), key, src,
				),
			})
			continue
		}

		// A key the definition maps by its own name that the installed widget
		// does not declare is written nowhere. Gallery 3.4.0 has no `advanced`,
		// which the hand-written definition sets to a constant, so
		// `advanced: true` was dropped with check and exec clean
		// (mendixlabs/mxcli#1618). Known only from the project's package.
		if def.declaredKeys != nil && !def.declaredKeys[lower] && mapsOwnKey(def, lower) {
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET01",
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s: %s has no property `%s` — mxcli's definition maps one, but the installed widget %s does not declare it, so the value would be dropped",
					locationPrefix, widgetLabel(w.Name, def.MDLName), key, def.WidgetID,
				),
				Suggestion: "Remove it: this version of the widget has no such setting.",
			})
			continue
		}

		if allowed[lower] {
			continue
		}

		// Recognized real property the .def.json doesn't map to a write path:
		// don't reject it as unknown, but be honest that a non-default value
		// won't persist through mxcli yet (issue #643).
		if knownUnmapped[lower] && persistedByExplicitPass(def, lower) {
			continue
		}
		if knownUnmapped[lower] {
			out = append(out, linter.Violation{
				RuleID:   "MDL-WIDGET06",
				Severity: linter.SeverityWarning,
				Message: fmt.Sprintf(
					"%s: %s property `%s` is recognized but not yet persisted by mxcli — a non-default value will be dropped; set it in Studio Pro if needed",
					locationPrefix, widgetLabel(w.Name, def.MDLName), key,
				),
			})
			continue
		}

		suggestion := nearestKey(key, knownKeys)
		hint := ""
		if suggestion != "" {
			hint = fmt.Sprintf(" — did you mean `%s`?", suggestion)
		}
		out = append(out, linter.Violation{
			RuleID:   "MDL-WIDGET01",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s: %s has no property `%s`%s",
				locationPrefix, widgetLabel(w.Name, def.MDLName), key, hint,
			),
		})
	}
	return out
}

// childSlotKeyword returns the block keyword of the child slot whose property
// key is lower (any case), declared by def or by one of its modes; "" when
// none is. A mode's slot counts: written as a value, a combo box's custom
// content is MDL-WIDGET27 (ako/mxcli#1744), not a known-but-unmapped key.
func childSlotKeyword(def *WidgetDefinition, lower string) string {
	slots := append([]ChildSlotMapping(nil), def.ChildSlots...)
	for _, m := range def.Modes {
		slots = append(slots, m.ChildSlots...)
	}
	for _, cs := range slots {
		if strings.EqualFold(cs.PropertyKey, lower) {
			return strings.ToLower(cs.MDLContainer)
		}
	}
	return ""
}

// mapsOwnKey reports whether a mapping of def (or of one of its modes) writes
// the property named lower, the key itself lower-cased.
func mapsOwnKey(def *WidgetDefinition, lower string) bool {
	mappings := append([]PropertyMapping(nil), def.PropertyMappings...)
	for _, m := range def.Modes {
		mappings = append(mappings, m.PropertyMappings...)
	}
	for _, m := range mappings {
		if strings.ToLower(m.PropertyKey) == lower {
			return true
		}
	}
	return false
}

// datasourceTypedKeys returns the lowercased propertyKeys whose def.json mapping
// has operation "datasource" (across the top-level mappings and every mode).
// addMappingNames records the MDL names a PropertyMapping is authorable under.
//
// For most operations that is both the widget's own storage key and the engine's
// source name. An `action` mapping is the exception: resolveMapping reads the
// fixed AST slot (`w.GetAction()` / `w.GetOnChange()`), so ONLY the source name
// (`Action`/`OnClick`/`OnChange`) reaches the writer. Allowing the storage key
// would accept `onChangeEvent: …` on a Combobox and drop it on write — the
// silent-drop class FINDINGS #14 was about. It is reported by
// actionStorageKeys() instead, with the spelling that works.
func addMappingNames(add func(string), m PropertyMapping) {
	if !readsFixedASTSlot(m) {
		add(m.PropertyKey)
	}
	add(m.Source)
	// The aliases are the names people are TOLD to write, so they have to be
	// accepted here — the builder already resolves them (widget_engine.go), and
	// the knownProperties set in widget_defs.go already walks them. Leaving them
	// out made the validator the odd one out of three readers of the same
	// def.json: `ValueAttribute: Total` on a PieChart persisted correctly and
	// was still reported as MDL-WIDGET01 "has no property", which — because exec
	// refuses a script with errors — blocked the page from being written at all.
	for _, a := range m.MdlAliases {
		add(a)
	}
}

// addTemplateParamsNames records the `<Name>Params` companion of a text-template
// property. A `{1}`-style template needs its parameters bound beside it, and the
// companion's name is the widget's own property name — so it cannot have a token
// of its own, and the validator has to derive it from the definition the same way
// the engine does.
//
// Scoped to texttemplate mappings on purpose: a blanket "anything ending in
// Params" would take MDL-WIDGET01's job away from a typo (#575).
func addTemplateParamsNames(add func(string), m PropertyMapping) {
	if m.Operation != "texttemplate" {
		return
	}
	for _, n := range []string{m.PropertyKey, m.Source} {
		if n != "" {
			add(n + "Params")
		}
	}
	for _, a := range m.MdlAliases {
		if a != "" {
			add(a + "Params")
		}
	}
}

// readsFixedASTSlot reports whether an operation's value is resolved from a
// dedicated AST accessor rather than from a property looked up by name.
//
// resolveMapping switches on the mapping's Source, and for these operations it
// reads a fixed slot — `w.GetOnChange()` for an action, the association binding
// for an association — so a script naming the widget's own storage key is
// accepted by check and written by nothing.
//
// Measured on a Combobox against Mendix 11.13, which is why this is a list of
// two rather than "every operation with a Source": `attributeAssociation:` does
// not persist while `Association:` does, and `onChangeEvent:` does not persist
// while `OnChange:` does — but `optionsSourceAssociationCaptionAttribute:` DOES
// persist, so excluding every storage key would reject working syntax. Add an
// operation here only after checking the written document, not from the shape of
// the mapping.
// An action mapping with NO Source is a NAMED slot: resolveMapping reads it from
// the AST property called by the mapping's own PropertyKey, so that key is the
// authorable name rather than an internal one (#956).
func readsFixedASTSlot(m PropertyMapping) bool {
	switch m.Operation {
	case "association":
		return true
	case "action":
		return m.Source != ""
	}
	return false
}

// actionStorageKeys maps each action mapping's storage key to the MDL name that
// actually writes it, so the validator can say "use OnChange" rather than only
// "unknown property".
func actionStorageKeys(def *WidgetDefinition) map[string]string {
	out := make(map[string]string)
	collect := func(ms []PropertyMapping) {
		for _, m := range ms {
			if readsFixedASTSlot(m) && m.PropertyKey != "" && m.Source != "" {
				out[strings.ToLower(m.PropertyKey)] = m.Source
			}
		}
	}
	collect(def.PropertyMappings)
	for _, mode := range def.Modes {
		collect(mode.PropertyMappings)
	}
	return out
}

// datasourceTypedKeys returns every MDL spelling that takes a datasource: each
// datasource mapping's property key AND its aliases.
//
// The aliases belong here for the same reason the key does. namedDataSourceValue
// resolves a value under either, so both are authorable — and a SCALAR under
// either has to be caught. Listing only the key let `ItemsSource: 'x'` past this
// check and on into the generic property handling below, which is the exact
// silent drop (#643) this rule exists to stop, reached by the other spelling.
func datasourceTypedKeys(def *WidgetDefinition) map[string]bool {
	out := make(map[string]bool)
	collect := func(ms []PropertyMapping) {
		for _, m := range ms {
			if m.Operation != "datasource" {
				continue
			}
			if m.PropertyKey != "" {
				out[strings.ToLower(m.PropertyKey)] = true
			}
			for _, alias := range m.MdlAliases {
				if alias != "" {
					out[strings.ToLower(alias)] = true
				}
			}
		}
	}
	collect(def.PropertyMappings)
	for _, mode := range def.Modes {
		collect(mode.PropertyMappings)
	}
	return out
}

// knownUnmappedProperties returns the lowercased def.KnownProperties that are
// not already in the mapped/allowed set (so they get the WIDGET04 warning, not
// silently accepted).
func knownUnmappedProperties(def *WidgetDefinition, allowed map[string]bool) map[string]bool {
	out := make(map[string]bool, len(def.KnownProperties))
	for _, k := range def.KnownProperties {
		l := strings.ToLower(k)
		if !allowed[l] {
			out[l] = true
		}
	}
	return out
}

// lookupWidgetDef finds the WidgetDefinition for an AST widget node.
// Tries `Properties["WidgetType"]` (set when MDL uses the explicit
// `pluggablewidget 'widget.id'` form) and then the registry's MDL-name
// lookup (when MDL uses a keyword like `accordion` or `combobox`).
// Returns nil for static built-in keywords (textbox, dataview, etc.)
// that don't go through the pluggable engine.
func lookupWidgetDef(w *ast.WidgetV3, registry *WidgetRegistry) *WidgetDefinition {
	if w == nil {
		return nil
	}
	if id, ok := w.Properties["WidgetType"].(string); ok && id != "" {
		if def, ok := registry.GetByWidgetID(id); ok {
			return def
		}
	}
	// A keyword the page builder builds itself never reaches the registry
	// there, so check must not resolve it through the registry either
	// (mendixlabs/mxcli#1463: `radiobuttons`).
	if w.Type == "" || isBuilderOwnedWidgetKeyword(w.Type) {
		return nil
	}
	if def, ok := registry.Get(strings.ToUpper(w.Type)); ok {
		return def
	}
	return nil
}

// allowedWidgetProperties returns the set of property keys (lowercased) that
// the widget definition recognizes — propertyMappings + childSlots +
// objectLists + mode-specific mappings + universal infrastructure keys.
// Also returns the same set as a slice in original case (for "did you mean"
// suggestions).
func allowedWidgetProperties(def *WidgetDefinition) (map[string]bool, []string) {
	allowed := make(map[string]bool, 32)
	var keys []string
	add := func(k string) {
		if k == "" {
			return
		}
		l := strings.ToLower(k)
		if !allowed[l] {
			allowed[l] = true
			keys = append(keys, k)
		}
	}

	for k := range extraUniversalWidgetProperties {
		allowed[k] = true
	}

	for _, m := range def.PropertyMappings {
		addMappingNames(add, m)
		addTemplateParamsNames(add, m)
	}
	for _, m := range def.ChildSlots {
		add(m.PropertyKey)
	}
	for _, m := range def.ObjectLists {
		add(m.PropertyKey)
	}
	for _, mode := range def.Modes {
		for _, m := range mode.PropertyMappings {
			addMappingNames(add, m)
			addTemplateParamsNames(add, m)
		}
		for _, m := range mode.ChildSlots {
			add(m.PropertyKey)
		}
	}

	sort.Strings(keys)
	return allowed, keys
}

// nearestKey returns the candidate key nearest to `input` by Levenshtein
// distance, when the distance is small enough (≤ 3 or ≤ ceil(len/3)).
// Returns "" when no candidate is close enough.
func nearestKey(input string, candidates []string) string {
	if len(candidates) == 0 {
		return ""
	}
	lower := strings.ToLower(input)
	best := ""
	bestDist := -1
	limit := 3
	if len(input)/3 > limit {
		limit = len(input) / 3
	}
	for _, c := range candidates {
		d := levenshtein(lower, strings.ToLower(c))
		if d > limit {
			continue
		}
		if bestDist == -1 || d < bestDist {
			best = c
			bestDist = d
		}
	}
	return best
}

// levenshtein returns the edit distance between two strings.
func levenshtein(a, b string) int {
	if a == b {
		return 0
	}
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min3(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

// builtinPropertyMisuse names builtin MDL properties that are wrong on a
// specific widget, and the one that is right.
//
// isBuiltinPropName accepts Label/Caption/Class/… on every widget, deliberately:
// the engine routes them through dedicated paths rather than through a def's
// propertyMappings, so validating them against the def would false-positive on
// ordinary MDL. The cost is that a builtin the engine does *not* route for a
// given widget is accepted and silently dropped.
//
// That bit a real project: `combobox cb (Association: …, Caption: Name)` passes
// `check`, executes, loses the caption, and fails the build with
//
//	[error] [CE0642] "Property 'Caption' is required." at Combo box 'cb'
//
// The working spelling is `CaptionAttribute:`, which round-trips — so the author
// was one property name away and concluded the feature was unusable
// (mxcli-owid, finding #38).
//
// This is an explicit list rather than something inferred. Whether a builtin is
// routed for a widget lives in the engine's own dispatch, not in the .def.json —
// the combobox def declares optionsSourceAssociationCaption{Type,Expression} and
// nothing called `Caption` — so inferring it would mean reimplementing that
// dispatch here and getting it wrong in the other direction. Add a row when a
// case is measured, and cite the build error in the commit.
var builtinPropertyMisuse = map[string]map[string]string{
	"com.mendix.widget.web.combobox.Combobox": {
		"Caption": "CaptionAttribute",
	},
}

// misusedBuiltinProperty reports the right property name when key is a builtin
// that this widget does not route, matching case-insensitively the way the rest
// of the property lookup does.
func misusedBuiltinProperty(widgetID, key string) (string, bool) {
	byName, ok := builtinPropertyMisuse[widgetID]
	if !ok {
		return "", false
	}
	for wrong, right := range byName {
		if strings.EqualFold(wrong, key) {
			return right, true
		}
	}
	return "", false
}

// mappingOperationFor returns the def's operation for a property key, or "" when
// the widget declares no mapping for it. Used to tell an action slot apart from a
// valued property when judging how bad a hidden-property violation is.
func mappingOperationFor(def *WidgetDefinition, propertyKey string) string {
	scan := func(ms []PropertyMapping) string {
		for _, m := range ms {
			if strings.EqualFold(m.PropertyKey, propertyKey) {
				return m.Operation
			}
		}
		return ""
	}
	if op := scan(def.PropertyMappings); op != "" {
		return op
	}
	for _, mode := range def.Modes {
		if op := scan(mode.PropertyMappings); op != "" {
			return op
		}
	}
	for _, ol := range def.ObjectLists {
		for _, ip := range ol.ItemProperties {
			if strings.EqualFold(ip.PropertyKey, propertyKey) {
				return ip.Operation
			}
		}
	}
	return ""
}

// sortedPropertyKeys returns a widget's property keys in a stable order.
//
// A validator that appends one violation per property key was iterating the map
// directly, so `mxcli check` printed the same warnings in a different order from
// one run to the next. Measured before the fix: two runs of the same binary over
// mdl-examples/ disagreed on 11 of 515 scripts.
//
// Nothing was wrong with the diagnostics — but "the output is stable" is what
// makes a before/after diff of `check` usable as a measurement, and it was not.
// This surfaced while diffing check output across the corpus to size the
// grammar change for slices 2-3: the noise floor of the tool was larger than
// the signal being looked for.
//
// The three call sites are the ones that emit PER KEY (MDL-WIDGET07, WIDGET17,
// WIDGET18). Two other loops over w.Properties do a case-insensitive LOOKUP and
// break on the first hit; those are left alone, since they are only
// order-sensitive when a widget carries two keys differing solely in case, and
// picking either is equally correct.
func sortedPropertyKeys(w *ast.WidgetV3) []string {
	if w == nil {
		return nil
	}
	out := make([]string, 0, len(w.Properties))
	for k := range w.Properties {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// rolesCallRe finds `roles (` in an expression, checked outside string
// literals by exprCallsRoles.
var rolesCallRe = regexp.MustCompile(`(?i)\broles\s*\(`)

// exprCallsRoles reports whether expr calls `roles (…)` outside a string
// literal. Mendix has no such function: it is MDL's "visible for module
// roles", which only the leading `roles (…) and <condition>` form, split by
// the parser, can carry (ako/mxcli#2319).
func exprCallsRoles(expr string) bool {
	var b strings.Builder
	inStr := false
	for i := 0; i < len(expr); i++ {
		c := expr[i]
		if c == '\'' {
			inStr = !inStr
			b.WriteByte(' ')
			continue
		}
		if inStr {
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
	}
	return rolesCallRe.MatchString(b.String())
}

// rolesInExpressionMessage is MDL-WIDGET54's text, shared by check and exec.
func rolesInExpressionMessage(where, widget, prop string) string {
	return fmt.Sprintf("%s: widget `%s` property `%s` calls `roles (…)` inside an expression. Mendix expressions have no roles "+
		"function: it would be stored as invalid expression text and the role restriction lost. Write the roles as their own "+
		"property beside the condition — `Visible: roles (Mod.Role), Visible: <condition>` — or lead with them: "+
		"`Visible: roles (Mod.Role) and <condition>` (both apply)", where, widget, prop)
}

// validateWidgetExpressionRoles refuses a `roles (…)` call left inside a widget
// expression property (MDL-WIDGET54, ako/mxcli#2319).
func validateWidgetExpressionRoles(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	var out []linter.Violation
	for _, key := range expressionWidgetProps {
		expr, ok := lookupWidgetProp(w, key)
		if !ok || !exprCallsRoles(expr) {
			continue
		}
		out = append(out, linter.Violation{
			RuleID:   "MDL-WIDGET54",
			Severity: linter.SeverityError,
			Message:  rolesInExpressionMessage(locationPrefix, w.Name, key),
		})
	}
	return out
}

// widgetRegistryLoads counts LoadWidgetRegistry calls, process-wide. With a
// project, a load reads the installed .mpk files and may rewrite the widget
// definitions, so a check of a script without a page, snippet or layout must
// not make one (ako/mxcli#2984's class). Tests assert the count.
var widgetRegistryLoads atomic.Int64

// programHasWidgetDocument reports whether any statement is one
// validateWidgetPropertiesOf reads: a page, a snippet, a layout or an alter
// page. For every other statement it returns nothing.
func programHasWidgetDocument(prog *ast.Program) bool {
	for _, stmt := range prog.Statements {
		switch stmt.(type) {
		case *ast.CreatePageStmtV3, *ast.CreateSnippetStmtV3, *ast.CreateLayoutStmt, *ast.AlterPageStmt,
			*ast.CreateBuildingBlockStmt, *ast.CreatePageTemplateStmt:
			return true
		}
	}
	return false
}

// pageTemplateWidgets is a page template's widgets, those in its placeholders
// included.
func pageTemplateWidgets(s *ast.CreatePageTemplateStmt) []*ast.WidgetV3 {
	out := append([]*ast.WidgetV3{}, s.Widgets...)
	for _, ph := range s.Placeholders {
		if ph != nil {
			out = append(out, ph.Widgets...)
		}
	}
	return out
}

// scalarKeyIconRule refuses a typed icon (`glyph N`, `image X`) on a pluggable
// widget's scalar key, which stores no icon: exec skipped the value and
// reported success (ako/mxcli#3377).
const scalarKeyIconRule = "MDL-WIDGET62"

// scalarIconlessTypes are the template property types whose value is a scalar.
var scalarIconlessTypes = map[string]bool{
	"string": true, "texttemplate": true, "expression": true, "integer": true,
	"decimal": true, "boolean": true, "enumeration": true,
}

// typedIconValue is the `glyph N` / `image X` a property value holds, nil for
// any other value. A collection icon is not one: `icon: bookmark` arrives
// typed, and on a String key it is the name written as text (ako/mxcli#2180).
func typedIconValue(v any) *ast.WidgetIcon {
	var spec *ast.WidgetIcon
	switch x := v.(type) {
	case *ast.WidgetIcon:
		spec = x
	case ast.WidgetIcon:
		spec = &x
	}
	if spec == nil || (spec.Kind != types.MenuIconGlyph && spec.Kind != types.MenuIconImage) {
		return nil
	}
	return spec
}

// scalarKeyIconMessage is the refusal check and exec share.
func scalarKeyIconMessage(widget, key, valueType string, spec *ast.WidgetIcon) string {
	written := "an icon"
	switch spec.Kind {
	case types.MenuIconGlyph:
		written = "a glyph"
	case types.MenuIconImage:
		written = "an image"
	}
	return fmt.Sprintf(
		"widget %q: `%s` is a %s property and holds no icon — %s would be dropped. Write a %s value for `%s`, or put the icon on the widget's icon property",
		widget, key, valueType, written, valueType, key)
}

// scalarKeyIconViolation is scalarKeyIconRule for one property, nil when the
// key is not scalar-typed or its value is not a typed icon.
func scalarKeyIconViolation(w *ast.WidgetV3, def *WidgetDefinition, key, lower, locationPrefix string) *linter.Violation {
	raw, ok := lookupProperty(w.Properties, key)
	if !ok {
		return nil
	}
	spec := typedIconValue(raw)
	if spec == nil {
		return nil
	}
	t, declared := def.declaredTypes[lower]
	if !declared {
		t = widgetPropertyTypes(def.WidgetID)[lower]
	}
	if !scalarIconlessTypes[strings.ToLower(t)] {
		return nil
	}
	return &linter.Violation{
		RuleID:   scalarKeyIconRule,
		Severity: linter.SeverityError,
		Message:  locationPrefix + ": " + scalarKeyIconMessage(w.Name, key, t, spec),
	}
}

// imageKeyGlyphRule refuses a `glyph N` on a pluggable widget's image-typed
// key, which names no image and was written as nothing the widget reads.
const imageKeyGlyphRule = "MDL-WIDGET60"

// imageKeyGlyphViolation is imageKeyGlyphRule for one property, nil when the
// key is not image-typed or its value is not a glyph.
func imageKeyGlyphViolation(w *ast.WidgetV3, def *WidgetDefinition, key, lower, locationPrefix string) *linter.Violation {
	raw, ok := lookupProperty(w.Properties, key)
	if !ok {
		return nil
	}
	icon, isIcon := raw.(*ast.WidgetIcon)
	if !isIcon || icon == nil || icon.Kind != types.MenuIconGlyph {
		return nil
	}
	t, declared := def.declaredTypes[lower]
	if !declared {
		t = widgetPropertyTypes(def.WidgetID)[lower]
	}
	if t != "image" {
		return nil
	}
	return &linter.Violation{
		RuleID:   imageKeyGlyphRule,
		Severity: linter.SeverityError,
		Message: fmt.Sprintf(
			"%s: %s property `%s` is an image — a glyph names no image. Write `%s: image Mod.Images.Name`, `%s: 'Mod.Images.Name'` or `%s: $currentObject`",
			locationPrefix, widgetLabel(w.Name, def.MDLName), key, key, key, key),
	}
}
