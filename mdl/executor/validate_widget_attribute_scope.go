// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"sort"
	"strings"
	"sync"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// validatePluggableAttributeScopes is the check-time half of ako/mxcli#647: a
// pluggable widget's unqualified attribute names, judged by the SAME rule exec
// writes them by (resolveBindingScope) and refused by the SAME function
// (misboundAttributeError).
//
// Before, check never asked which entity a widget attribute binds to, and exec
// answered "the last datasource" — so a two-datasource widget inside a data view
// passed check and failed mx check ten times over. Now exec binds by the
// widget's own rule, and a name that rule cannot place — an attribute of another
// entity in the widget's scope rather than of the one its property binds to — is
// refused here with the candidates, before a build cycle is spent on it.
//
// Inputs are the statically-known versions of what the engine sees live:
//
//   - the template's property links, loaded through the same backend call the
//     engine makes (LoadWidgetTemplate);
//   - the enclosing data container's entity, from the dataContext walk
//     validateFlowArguments already uses;
//   - each datasource's entity, from the same childContext rules;
//   - the domain model plus the entities this script creates.
//
// Anything it cannot work out — an unresolved context, a flow created later, a
// template that does not load — leaves the property unjudged rather than
// guessed at, so the check can only be quieter than exec, never louder.
//
// The same walk judges the BUILT-IN input widgets on the page, which need the
// same data context: an attribute of a type the widget does not take
// (MDL-WIDGET39, CE2421) and the classic drop-down on a React-client project
// (MDL-WIDGET40, CE0582). See validate_widget_attribute_type.go. Those need
// neither the widget registry nor the templates, so they run without them.
func validatePluggableAttributeScopes(ctx *ExecContext, layout string, params []ast.PageParameter, widgets []*ast.WidgetV3, sc *scriptContext) []string {
	if ctx == nil || !ctx.Connected() || len(widgets) == 0 {
		return nil
	}
	registry := pageContextWidgetRegistry(ctx)
	var templates func(string) map[string]pages.PropertyTypeIDEntry
	if wb, ok := ctx.Backend.(backend.WidgetBuilderBackend); ok && registry != nil {
		templates = passTemplatePropertyTypes(ctx, wb)
	} else {
		registry = nil
	}
	sigs := buildFlowSignatures(ctx)
	if sc != nil {
		for name, sig := range sc.flowParams {
			sigs[name] = sig
		}
	}
	pageParams := make(map[string]string, len(params))
	for _, p := range params {
		if qn := p.EntityType.String(); qn != "" && qn != "." {
			pageParams[strings.ToLower(p.Name)] = qn
		}
	}
	v := &attributeScopeValidator{
		registry:    registry,
		templates:   templates,
		sigs:        sigs,
		pageParams:  pageParams,
		index:       checkAttributeIndex(ctx, sc),
		types:       checkMemberTypeIndex(ctx, sc),
		reactClient: usesReactClient(ctx) && !layoutIsNative(ctx, layout),
		assocs:      checkAssociationShapes(ctx, sc),
		pb:          &pageBuilder{ctx: ctx, backend: ctx.Backend, execCache: ctx.Cache},
		members:     newFlowMemberRefs(ctx, sc),
	}
	if sc != nil {
		v.generalizations = sc.entityGeneralizations
		v.decls = sc.entityDecls
		v.sc = sc
		v.scriptNames = scriptDeclaredNames(sc)
	}
	for _, w := range widgets {
		v.walk(w, dataContext{})
	}
	if sc != nil {
		// MDL-ATTRPATH01 says what exec stores; it never blocks.
		sc.warnings = append(sc.warnings, v.warns...)
	}
	return v.errs
}

type attributeScopeValidator struct {
	registry   *WidgetRegistry
	templates  func(widgetID string) map[string]pages.PropertyTypeIDEntry
	sigs       map[string]*flowSignature
	pageParams map[string]string
	index      attributeIndex
	errs       []string
	// warns are reported, never block (validate_qualified_attribute_path.go).
	warns []string

	// The built-in input widget checks (validate_widget_attribute_type.go).
	types       memberTypeIndex
	reactClient bool

	// assocs feeds MDL-ASSOCDS01 (validate_assoc_list_source.go).
	assocs map[string]assocShape

	// generalizations are the script's entities' EXTENDS targets (lower-cased
	// name -> generalization, "" for none), ahead of the project's, for
	// MDL-ASSOCDS03 (validate_assoc_hop_start.go).
	generalizations map[string]string

	// pb answers the association-as-attribute question with exec's own
	// function (validate_assoc_as_attribute.go).
	pb *pageBuilder

	// decls are the script's entity declarations, for the audit fields'
	// declared names (validate_expr_system_member.go).
	decls map[string]*ast.CreateEntityStmt
	// sc is the whole script's context, for the questions decls alone cannot
	// answer (validate_nonpersistent_sources.go).
	sc *scriptContext

	// scriptNames are the entities and associations this script declares,
	// lower-cased, both qualified and short: what the stored model cannot
	// resolve yet (namesScriptMember).
	scriptNames map[string]bool

	// members resolves the members a widget expression names, with the
	// microflow expression check's verdict (validate_expr_system_member.go).
	members *flowMemberRefs

	// snippetSigs caches snippet parameter lists, lower-cased qualified name
	// -> parameters (validate_mapping_snippet_gaps.go).
	snippetSigs map[string][]snippetParamDecl

	// controlBarEntity is the entity of the data grid whose control bar the
	// walk is in: the source its filters bind to (ako/mxcli#2234).
	controlBarEntity string

	// containerEntities are the data containers the walk has entered, by
	// lower-cased widget name -> the entity they hold: what an argument
	// `$dataView1` names (validate_mapping_snippet_gaps.go).
	containerEntities map[string]string
}

// paramEntity is the entity of the document parameter `$name`, or "".
func (v *attributeScopeValidator) paramEntity(name string) string {
	return v.pageParams[strings.ToLower(name)]
}

func (v *attributeScopeValidator) walk(w *ast.WidgetV3, enclosing dataContext) {
	if w == nil {
		return
	}
	inner := childContext(enclosing, w.GetDataSource(), v.sigs, v.pageParams)
	// The widget's own source, before the slot rule below can withdraw it
	// from its children: what a control bar's filters bind to.
	own := inner
	// A list view's specialization template renders its own entity: its
	// widgets bind to the specialization, not the list view's (generalized)
	// source. Judged against the source, a template's own attributes were
	// "no attribute" errors on Studio Pro-authored pages (TestApp's
	// Pages.Vehicle templates), and so was every expression naming them.
	if w.Specialization != "" && !enclosing.unresolved {
		inner = inner.with(unquoteQualifiedName(w.Specialization))
	}
	if w.Name != "" && w.GetDataSource() != nil && !own.unresolved && len(own.entities) > len(enclosing.entities) {
		if v.containerEntities == nil {
			v.containerEntities = map[string]string{}
		}
		v.containerEntities[strings.ToLower(w.Name)] = own.entities[len(own.entities)-1]
	}
	v.checkInputBinding(w, enclosing)
	v.checkTemplateParams(w, enclosing)
	v.checkAssocListSource(w, enclosing)
	v.checkAssocObjectSource(w, enclosing)
	v.checkViewAssocReverse(w, enclosing)
	v.checkAssocHopStart(w, enclosing)
	v.checkReactUnsupported(w)
	v.checkExprSystemMembers(w, enclosing)
	v.checkDatabaseSourcePersistable(w)
	// Check-gap sweep 3: a data source's return shape, a non-Boolean
	// condition, an action argument of the wrong type (validate_page_gaps.go).
	v.checkDataSourceShape(w)
	v.checkBooleanConditions(w, enclosing)
	v.checkEnumStringConditions(w, enclosing)
	v.checkActionArgTypes(w, enclosing, inner)
	v.checkOpenLinkAttribute(w, enclosing, inner)
	v.checkSnippetCallParams(w, enclosing)
	v.checkQualifiedAttributePaths(w, enclosing)
	if v.registry == nil {
		// No registry: the pluggable half cannot run, and a pluggable widget's
		// slots cannot be told apart, so nothing inside one is judged rather
		// than judged against the wrong context.
		if w.Type == "pluggablewidget" || w.Type == "customwidget" {
			inner = enclosing.withUnresolved()
		}
	} else if def := lookupWidgetDef(w, v.registry); def != nil {
		named := v.checkWidget(w, def, enclosing)
		if named && v.singleSourceItemSlot(w, def) {
			// One datasource, given as `DataSource:` — the same name as its
			// key, which is all that made it "named". Its item template is
			// the source's context; the other slots stay unjudged (check-gap
			// sweep 10 f222: an unknown attribute in a gallery, CE1613).
			v.checkDataWidgetItemPaths(w)
			for _, c := range w.Children {
				switch {
				case c == nil:
				case isControlBar(c):
					v.walk(c, enclosing.withUnresolved())
				case strings.EqualFold(c.Type, defaultSlotContainer):
					v.walk(c, inner)
				case slotContainerChild(def, c, "filter"):
					// A gallery's filters bind to its source too: an unknown
					// attribute there is CE1613 as well (MxBuild 11.18.0).
					v.walk(c, inner)
				case slotContainerChild(def, c, ""):
					v.walk(c, enclosing.withUnresolved())
				default:
					v.walk(c, inner)
				}
			}
			return
		}
		if named {
			// A widget with datasources named by key gives each child slot the
			// context its own link says; this walk does not model slots, so it
			// judges nothing inside rather than judging it wrongly.
			inner = enclosing.withUnresolved()
			v.checkDataWidgetItemPaths(w)
		}
	}
	for _, c := range w.Children {
		if isControlBar(c) {
			prev := v.controlBarEntity
			v.controlBarEntity = ""
			if !own.unresolved && len(own.entities) > 0 {
				v.controlBarEntity = own.entities[len(own.entities)-1]
			}
			v.walk(c, enclosing)
			v.controlBarEntity = prev
			continue
		}
		v.walk(c, inner)
	}
}

// checkWidget judges one pluggable widget's attribute properties. It reports
// whether the widget names any datasource by its schema key.
func (v *attributeScopeValidator) checkWidget(w *ast.WidgetV3, def *WidgetDefinition, enclosing dataContext) (namedDataSource bool) {
	ids := v.templates(def.WidgetID)
	engine := &PluggableWidgetEngine{currentDef: def}
	mappings, _, err := engine.selectMappings(def, w)
	if err != nil {
		return false
	}

	// Each datasource's entity, keyed as the engine records it.
	dsEntities := map[string]string{}
	dsKeys := dataSourceMappingKeys(mappings)
	for _, m := range mappings {
		if m.Source != "DataSource" || m.PropertyKey == "" {
			continue
		}
		ds := namedDataSourceValue(m, w)
		if ds != nil {
			namedDataSource = true
		} else if len(dsKeys) <= 1 {
			ds = w.GetDataSource()
		}
		if entity := v.dataSourceEntity(ds); entity != "" {
			dsEntities[m.PropertyKey] = entity
		}
	}
	if len(dsKeys) == 0 && w.GetDataSource() != nil {
		// The engine's auto-datasource path: the template's one datasource.
		if keys := dataSourceTypedTemplateKeys(ids); len(keys) == 1 {
			if entity := v.dataSourceEntity(w.GetDataSource()); entity != "" {
				dsEntities[keys[0]] = entity
			}
		}
	}
	if len(ids) == 0 {
		return namedDataSource
	}

	outer := ""
	if !enclosing.unresolved && len(enclosing.entities) > 0 {
		outer = enclosing.entities[len(enclosing.entities)-1]
	}

	// The value each attribute property ends up with: the mapping pass first,
	// then a property authored by its own schema key, which the engine applies
	// after it (and which therefore wins).
	values := map[string]string{}
	var order []string
	set := func(key, val string) {
		if _, seen := values[key]; !seen {
			order = append(order, key)
		}
		values[key] = val
	}
	sources := map[string]bool{}
	fromMapping := map[string]bool{}
	for _, m := range mappings {
		if m.Source != "" {
			sources[m.Source] = true
		}
		if m.Source != "Attribute" {
			continue
		}
		val := namedPropValue(m, w)
		if val == "" && engine.isPrimaryAttributeMapping(m) {
			val = w.GetAttribute()
		}
		if val != "" {
			set(m.PropertyKey, val)
			fromMapping[m.PropertyKey] = true
		}
	}
	for propName, propVal := range w.Properties {
		if sources[propName] || isBuiltinPropName(propName) {
			continue
		}
		entry, ok := ids[propName]
		if !ok || entry.ValueType != "Attribute" {
			continue
		}
		if s, ok := propVal.(string); ok && s != "" {
			set(propName, s)
		}
	}

	sort.Strings(order)
	for _, key := range order {
		entry, declared := ids[key]
		scope := resolveBindingScope(entry.DataSourceProperty, declared, outer, dsEntities, "")
		if _, isPath := contextAssociationAttributePath(values[key]); isPath {
			// `Assoc/Attr` from the context object: exec's own resolver and hop
			// rule (ako/mxcli#2279), judged only where the stored model can
			// answer — a context this walk could not resolve, or a path naming
			// what the script creates, is left to exec.
			if scope.Entity != "" && !v.namesScriptMember(scope.Entity, values[key]) {
				if _, _, err := v.pb.pluggableAssociationAttributePath(w, key, values[key], scope.Entity,
					singleValueAttributeProperty(ids, key)); err != nil {
					v.errs = append(v.errs, err.Error())
				}
			}
			continue
		}
		// An association where the attribute belongs: exec refuses it in the
		// engine's Attribute mapping, so only a value that mapping reads is
		// judged (mendixlabs/mxcli#1440).
		if fromMapping[key] {
			if err := associationAsAttributeError(v.pb, w, key, values[key], scope.Entity, v.paramEntity); err != nil {
				v.errs = append(v.errs, err.Error())
				continue
			}
		}
		if err := misboundAttributeError(
			"widget `"+w.Name+"` property `"+key+"`",
			values[key], scope, outer, dsEntities, v.index,
		); err != nil {
			v.errs = append(v.errs, err.Error())
		}
	}

	// An `Attributes:` list — a data grid filter's attributes — takes the
	// same association paths, judged by exec's resolver (ako/mxcli#2234). The
	// filter's attribute is linked to the grid's datasource, so no hop rule.
	for _, m := range mappings {
		if m.Source != "Attributes" || m.PropertyKey == "" {
			continue
		}
		entry, declared := ids[m.PropertyKey]
		entity := resolveBindingScope(entry.DataSourceProperty, declared, outer, dsEntities, "").Entity
		if entity == "" {
			// In a data grid's control bar, the walk's context is the one
			// outside the grid; the filter still binds to the grid's source.
			entity = v.controlBarEntity
		}
		for _, attr := range w.GetAttributes() {
			if _, isPath := contextAssociationAttributePath(attr); !isPath {
				continue
			}
			if entity == "" || v.namesScriptMember(entity, attr) {
				continue
			}
			if _, _, err := v.pb.pluggableAssociationAttributePath(w, m.PropertyKey, attr, entity, false); err != nil {
				v.errs = append(v.errs, err.Error())
			}
		}
	}
	return namedDataSource
}

// namesScriptMember reports whether entity, or any step of the association
// path, names an entity or association this script declares: the stored
// model the resolver reads does not hold them yet.
func (v *attributeScopeValidator) namesScriptMember(entity, path string) bool {
	if len(v.scriptNames) == 0 {
		return false
	}
	if v.scriptNames[strings.ToLower(entity)] {
		return true
	}
	p, _ := contextAssociationAttributePath(path)
	segs := strings.Split(p, "/")
	for _, seg := range segs[:len(segs)-1] {
		seg = strings.ToLower(unquoteQualifiedName(seg))
		if v.scriptNames[seg] {
			return true
		}
		if i := strings.LastIndex(seg, "."); i >= 0 && v.scriptNames[seg[i+1:]] {
			return true
		}
	}
	return false
}

// dataSourceEntity is the entity a datasource supplies, by the childContext
// rules; "" when that cannot be worked out.
func (v *attributeScopeValidator) dataSourceEntity(ds *ast.DataSourceV3) string {
	if ds == nil {
		return ""
	}
	c := childContext(dataContext{}, ds, v.sigs, v.pageParams)
	if c.unresolved || len(c.entities) != 1 {
		return ""
	}
	return c.entities[0]
}

// passTemplatePropertyTypes is templatePropertyTypes shared by the statements
// of one check. Each call of templatePropertyTypes starts an empty cache, and
// it was called per statement, so "once per widget for the run" was once per
// widget per statement: a template load, with its .mpk augmentation, for every
// widget of every page checked (ako/mxcli#2160).
func passTemplatePropertyTypes(ctx *ExecContext, wb backend.WidgetBuilderBackend) func(string) map[string]pages.PropertyTypeIDEntry {
	memo := ctx.checkMemo
	if memo == nil {
		return templatePropertyTypes(wb, ctx.Backend.Path())
	}
	memo.mu.Lock()
	defer memo.mu.Unlock()
	if memo.templates == nil {
		memo.templates = templatePropertyTypes(wb, ctx.Backend.Path())
	}
	return memo.templates
}

// templatePropertyTypes loads a widget's template property metadata through the
// backend call the engine uses, once per widget for the run.
func templatePropertyTypes(wb backend.WidgetBuilderBackend, projectPath string) func(string) map[string]pages.PropertyTypeIDEntry {
	var mu sync.Mutex
	cache := map[string]map[string]pages.PropertyTypeIDEntry{}
	return func(widgetID string) map[string]pages.PropertyTypeIDEntry {
		mu.Lock()
		defer mu.Unlock()
		if ids, ok := cache[widgetID]; ok {
			return ids
		}
		var ids map[string]pages.PropertyTypeIDEntry
		if builder, err := wb.LoadWidgetTemplate(widgetID, projectPath); err == nil && builder != nil {
			ids = builder.PropertyTypeIDs()
		}
		cache[widgetID] = ids
		return ids
	}
}

// checkAttributeIndex is the attributeIndex over the project's domain model,
// overlaid with the entities this script creates.
func checkAttributeIndex(ctx *ExecContext, sc *scriptContext) attributeIndex {
	ix := attributeIndex{owners: map[string]map[string]bool{}, parents: map[string]string{}}
	for qn, ent := range buildEntityIndex(ctx) {
		attrs := make(map[string]bool, len(ent.Attributes))
		for _, a := range ent.Attributes {
			attrs[strings.ToLower(a.Name)] = true
		}
		ix.owners[qn] = attrs
		if ent.GeneralizationRef != "" {
			ix.parents[qn] = ent.GeneralizationRef
		}
	}
	if sc != nil {
		for qn, names := range sc.entityAttrs {
			attrs := make(map[string]bool, len(names))
			for n := range names {
				attrs[strings.ToLower(n)] = true
			}
			ix.owners[qn] = attrs
			delete(ix.parents, qn)
			if gen := sc.entityGeneralizations[strings.ToLower(qn)]; gen != "" {
				ix.parents[qn] = gen
			}
		}
		// What an earlier `alter entity` adds: a widget bound to it was
		// refused as CE1613 although the script creates it first
		// (ako/mxcli#2764).
		for qn, names := range sc.alterAddedAttrs {
			attrs := ix.owners[qn]
			if attrs == nil {
				attrs = map[string]bool{}
				ix.owners[qn] = attrs
			}
			for n := range names {
				attrs[strings.ToLower(n)] = true
			}
		}
	}
	return ix
}

// scriptDeclaredNames indexes the entities and associations sc declares,
// lower-cased, by qualified and by short name.
func scriptDeclaredNames(sc *scriptContext) map[string]bool {
	names := map[string]bool{}
	add := func(qn string) {
		qn = strings.ToLower(qn)
		names[qn] = true
		if i := strings.LastIndex(qn, "."); i >= 0 {
			names[qn[i+1:]] = true
		}
	}
	for qn := range sc.entityDecls {
		add(qn)
	}
	for qn := range sc.entityAttrs {
		add(qn)
	}
	for qn := range sc.associationShapes {
		add(qn)
	}
	return names
}

// singleSourceItemSlot reports whether w's only datasource is the one its
// `DataSource:` property gives, and its default (template) slot is a widgets
// slot: a gallery or a list-like pluggable widget whose children render per item.
func (v *attributeScopeValidator) singleSourceItemSlot(w *ast.WidgetV3, def *WidgetDefinition) bool {
	ds := w.GetDataSource()
	if ds == nil {
		return false
	}
	engine := &PluggableWidgetEngine{currentDef: def}
	mappings, slots, err := engine.selectMappings(def, w)
	if err != nil || len(dataSourceMappingKeys(mappings)) != 1 {
		return false
	}
	for _, m := range mappings {
		if m.Source == "DataSource" && namedDataSourceValue(m, w) != ds {
			return false
		}
	}
	for _, cs := range slots {
		if strings.EqualFold(cs.MDLContainer, defaultSlotContainer) && cs.Operation == "widgets" {
			return true
		}
	}
	return false
}

// slotContainerChild reports whether c is the block of one of def's named,
// non-default child slots (`filter { … }`, `emptyplaceholder { … }`), or of the
// one whose container keyword is only, when only is not "".
func slotContainerChild(def *WidgetDefinition, c *ast.WidgetV3, only string) bool {
	for _, cs := range def.ChildSlots {
		if strings.EqualFold(cs.MDLContainer, defaultSlotContainer) {
			continue
		}
		if only != "" && !strings.EqualFold(cs.MDLContainer, only) {
			continue
		}
		if strings.EqualFold(cs.MDLContainer, c.Type) || strings.EqualFold(cs.PropertyKey, c.Name) ||
			(strings.EqualFold(c.Type, "container") && strings.EqualFold(cs.MDLContainer, c.Name)) {
			return true
		}
	}
	return false
}
