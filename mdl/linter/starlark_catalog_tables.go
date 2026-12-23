// SPDX-License-Identifier: Apache-2.0

package linter

import (
	"fmt"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Starlark builtins over the catalog tables that had no typed accessor
// (mendixlabs/mxcli#1265, #1269). See context_catalog_tables.go for the
// iterators and the filtering they apply.

func (r *StarlarkRule) builtinAssociations(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for a := range r.ctx.Associations() {
		out = append(out, associationToStarlark(a))
	}
	return starlark.NewList(out), nil
}

func (r *StarlarkRule) builtinEntityEventHandlers(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for h := range r.ctx.EntityEventHandlers() {
		out = append(out, entityEventHandlerToStarlark(h))
	}
	return starlark.NewList(out), nil
}

func (r *StarlarkRule) builtinNavigationMenuItems(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for n := range r.ctx.NavigationMenuItems() {
		out = append(out, navigationMenuItemToStarlark(n))
	}
	return starlark.NewList(out), nil
}

func (r *StarlarkRule) builtinJarDependencies(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for j := range r.ctx.JarDependencies() {
		out = append(out, jarDependencyToStarlark(j))
	}
	return starlark.NewList(out), nil
}

// builtinStrings is strings(language = None). The table is filled only by a
// FULL catalog build, which is why "strings" is in fullBuiltins.
func (r *StarlarkRule) builtinStrings(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var lang starlark.Value = starlark.None
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "language?", &lang); err != nil {
		return nil, err
	}
	language := ""
	switch v := lang.(type) {
	case starlark.NoneType:
	case starlark.String:
		language = string(v)
	default:
		return nil, fmt.Errorf("%s: language must be a string or None, got %s", b.Name(), lang.Type())
	}
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for s := range r.ctx.Strings(language) {
		out = append(out, catalogStringToStarlark(s))
	}
	return starlark.NewList(out), nil
}

func (r *StarlarkRule) builtinLayouts(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for l := range r.ctx.Layouts() {
		out = append(out, layoutToStarlark(l))
	}
	return starlark.NewList(out), nil
}

func (r *StarlarkRule) builtinPublishedRestOperations(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for o := range r.ctx.PublishedRestOperations() {
		out = append(out, publishedRestOperationToStarlark(o))
	}
	return starlark.NewList(out), nil
}

// builtinMicroflowParameters lists a flow's parameters in declared order, or
// every user flow's with no name (ako/mxcli#2666).
func (r *StarlarkRule) builtinMicroflowParameters(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var flow string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "microflow_qualified_name?", &flow); err != nil {
		return nil, err
	}
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for p := range r.ctx.MicroflowParameters(flow) {
		out = append(out, starlarkstruct.FromStringDict(starlark.String("microflow_parameter"), starlark.StringDict{
			"microflow":   starlark.String(p.Microflow),
			"module_name": starlark.String(p.ModuleName),
			"name":        starlark.String(p.Name),
			"type":        starlark.String(p.Type),
			"description": starlark.String(p.Description),
			"ordinal":     starlark.MakeInt(p.Ordinal),
		}))
	}
	return starlark.NewList(out), nil
}

// builtinExpressionsFor lists the expressions, XPath constraints and bare
// variable references of a flow's objects, with the variables each reads
// (ako/mxcli#1432).
func (r *StarlarkRule) builtinExpressionsFor(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var flow string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "microflow_qualified_name", &flow); err != nil {
		return nil, err
	}
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for e := range r.ctx.FlowExpressions(flow) {
		vars := make([]starlark.Value, len(e.Variables))
		for i, v := range e.Variables {
			vars[i] = starlark.String(v)
		}
		out = append(out, starlarkstruct.FromStringDict(starlark.String("flow_expression"), starlark.StringDict{
			"activity_id": starlark.String(e.ActivityID),
			"microflow":   starlark.String(e.Microflow),
			"module_name": starlark.String(e.ModuleName),
			"owner_type":  starlark.String(e.OwnerType),
			"property":    starlark.String(e.Property),
			"kind":        starlark.String(e.Kind),
			"text":        starlark.String(e.Text),
			"variables":   starlark.NewList(vars),
		}))
	}
	return starlark.NewList(out), nil
}

// builtinWidgetObjects lists a widget's object-list items — a Data grid 2's
// columns — or every user widget's with no id (ako/mxcli#2633).
func (r *StarlarkRule) builtinWidgetObjects(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var widgetID string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "widget_id?", &widgetID); err != nil {
		return nil, err
	}
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for o := range r.ctx.WidgetObjects(widgetID) {
		out = append(out, starlarkstruct.FromStringDict(starlark.String("widget_object"), starlark.StringDict{
			"id":                       starlark.String(o.ID),
			"widget_id":                starlark.String(o.WidgetID),
			"parent_object_id":         starlark.String(o.ParentObjectID),
			"list_key":                 starlark.String(o.ListKey),
			"ordinal":                  starlark.MakeInt(o.Ordinal),
			"properties":               jsonPropertiesToStarlark(o.Properties),
			"container_qualified_name": starlark.String(o.ContainerQualifiedName),
			"container_type":           starlark.String(o.ContainerType),
			"module_name":              starlark.String(o.ModuleName),
		}))
	}
	return starlark.NewList(out), nil
}

// builtinWidgetActions lists the microflows and nanoflows a widget calls with
// the event that calls each, or every user widget's with no id
// (ako/mxcli#3280).
func (r *StarlarkRule) builtinWidgetActions(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var widgetID string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "widget_id?", &widgetID); err != nil {
		return nil, err
	}
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for a := range r.ctx.WidgetActions(widgetID) {
		out = append(out, starlarkstruct.FromStringDict(starlark.String("widget_action"), starlark.StringDict{
			"widget_id":                starlark.String(a.WidgetID),
			"event":                    starlark.String(a.Event),
			"target_type":              starlark.String(a.TargetType),
			"target":                   starlark.String(a.Target),
			"container_qualified_name": starlark.String(a.ContainerQualifiedName),
			"container_type":           starlark.String(a.ContainerType),
			"module_name":              starlark.String(a.ModuleName),
		}))
	}
	return starlark.NewList(out), nil
}

// builtinPublishedWebServices lists the published SOAP web services
// (ako/mxcli#1295).
func (r *StarlarkRule) builtinPublishedWebServices(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackArgs(b.Name(), args, kwargs); err != nil {
		return nil, err
	}
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for w := range r.ctx.PublishedWebServices() {
		out = append(out, starlarkstruct.FromStringDict(starlark.String("published_web_service"), starlark.StringDict{
			"id":                    starlark.String(w.ID),
			"qualified_name":        starlark.String(w.QualifiedName),
			"name":                  starlark.String(w.Name),
			"module_name":           starlark.String(w.ModuleName),
			"folder":                starlark.String(w.Folder),
			"documentation":         starlark.String(w.Documentation),
			"excluded":              starlark.Bool(w.Excluded),
			"version_count":         starlark.MakeInt(w.VersionCount),
			"operation_count":       starlark.MakeInt(w.OperationCount),
			"latest_version":        starlark.MakeInt(w.LatestVersion),
			"target_namespace":      starlark.String(w.TargetNamespace),
			"header_authentication": starlark.String(w.HeaderAuthentication),
			"header_microflow":      starlark.String(w.HeaderMicroflow),
			"header_import_mapping": starlark.String(w.HeaderImportMapping),
		}))
	}
	return starlark.NewList(out), nil
}

// builtinPublishedWebServiceOperations lists the operations of every version of
// every published SOAP web service, with the microflow each runs.
func (r *StarlarkRule) builtinPublishedWebServiceOperations(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackArgs(b.Name(), args, kwargs); err != nil {
		return nil, err
	}
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for o := range r.ctx.PublishedWebServiceOperations() {
		out = append(out, starlarkstruct.FromStringDict(starlark.String("published_web_service_operation"), starlark.StringDict{
			"id":              starlark.String(o.ID),
			"service":         starlark.String(o.Service),
			"version":         starlark.MakeInt(o.Version),
			"name":            starlark.String(o.Name),
			"microflow":       starlark.String(o.Microflow),
			"description":     starlark.String(o.Description),
			"documentation":   starlark.String(o.Documentation),
			"parameter_count": starlark.MakeInt(o.ParameterCount),
			"module_name":     starlark.String(o.ModuleName),
		}))
	}
	return starlark.NewList(out), nil
}

// builtinMendixVersion is the project's Mendix version ("11.12.6"), or "" when
// the catalog does not record one: a rule suggesting a construct a version
// introduced (a view entity, 10.18) says so only where the project has it
// (ako/mxcli#2779).
func (r *StarlarkRule) builtinMendixVersion(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackArgs(b.Name(), args, kwargs); err != nil {
		return nil, err
	}
	if r.ctx == nil {
		return starlark.String(""), nil
	}
	rows, err := r.ctx.Query(`SELECT COALESCE(MendixVersion, '') FROM projects LIMIT 1`)
	if err != nil {
		return starlark.String(""), nil
	}
	defer rows.Close()
	v := ""
	if rows.Next() {
		_ = rows.Scan(&v)
	}
	return starlark.String(v), nil
}

func (r *StarlarkRule) builtinModules(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for m := range r.ctx.Modules() {
		out = append(out, moduleToStarlark(m))
	}
	return starlark.NewList(out), nil
}

func (r *StarlarkRule) builtinAnnotations(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for a := range r.ctx.Annotations() {
		out = append(out, annotationToStarlark(a))
	}
	return starlark.NewList(out), nil
}

func annotationToStarlark(a Annotation) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("annotation"), starlark.StringDict{
		"id":          starlark.String(a.ID),
		"module_name": starlark.String(a.ModuleName),
		"caption":     starlark.String(a.Caption),
		"x":           starlark.MakeInt(a.X),
		"y":           starlark.MakeInt(a.Y),
		"width":       starlark.MakeInt(a.Width),
	})
}

func (r *StarlarkRule) builtinFolders(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for f := range r.ctx.Folders() {
		out = append(out, folderToStarlark(f))
	}
	return starlark.NewList(out), nil
}

func folderToStarlark(f Folder) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("folder"), starlark.StringDict{
		"id":             starlark.String(f.ID),
		"name":           starlark.String(f.Name),
		"module_name":    starlark.String(f.ModuleName),
		"path":           starlark.String(f.Path),
		"parent_path":    starlark.String(f.ParentPath),
		"depth":          starlark.MakeInt(f.Depth),
		"document_count": starlark.MakeInt(f.DocumentCount),
		"folder_count":   starlark.MakeInt(f.FolderCount),
	})
}

func associationToStarlark(a Association) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("association"), starlark.StringDict{
		"name":                      starlark.String(a.Name),
		"qualified_name":            starlark.String(a.QualifiedName),
		"module_name":               starlark.String(a.ModuleName),
		"from_entity":               starlark.String(a.FromEntity),
		"to_entity":                 starlark.String(a.ToEntity),
		"type":                      starlark.String(a.Type),
		"owner":                     starlark.String(a.Owner),
		"storage_format":            starlark.String(a.StorageFormat),
		"description":               starlark.String(a.Description),
		"to_delete_behavior":        starlark.String(a.ToDeleteBehavior),
		"from_delete_behavior":      starlark.String(a.FromDeleteBehavior),
		"to_delete_error_message":   starlark.String(a.ToDeleteErrorMessage),
		"from_delete_error_message": starlark.String(a.FromDeleteErrorMessage),
	})
}

func entityEventHandlerToStarlark(h EntityEventHandler) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("entity_event_handler"), starlark.StringDict{
		"entity":               starlark.String(h.Entity),
		"module_name":          starlark.String(h.ModuleName),
		"moment":               starlark.String(h.Moment),
		"event":                starlark.String(h.Event),
		"microflow":            starlark.String(h.Microflow),
		"raise_error_on_false": starlark.Bool(h.RaiseErrorOnFalse),
		"pass_event_object":    starlark.Bool(h.PassEventObject),
	})
}

func navigationMenuItemToStarlark(n NavigationMenuItem) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("navigation_menu_item"), starlark.StringDict{
		"profile":          starlark.String(n.Profile),
		"item_path":        starlark.String(n.ItemPath),
		"depth":            starlark.MakeInt(n.Depth),
		"caption":          starlark.String(n.Caption),
		"action_type":      starlark.String(n.ActionType),
		"target_page":      starlark.String(n.TargetPage),
		"target_microflow": starlark.String(n.TargetMicroflow),
	})
}

func jarDependencyToStarlark(j JarDependency) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("jar_dependency"), starlark.StringDict{
		"module_name": starlark.String(j.ModuleName),
		"group_id":    starlark.String(j.GroupID),
		"artifact_id": starlark.String(j.ArtifactID),
		"version":     starlark.String(j.Version),
		"coordinate":  starlark.String(j.Coordinate),
		"is_included": starlark.Bool(j.IsIncluded),
	})
}

func catalogStringToStarlark(s CatalogString) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("catalog_string"), starlark.StringDict{
		"qualified_name": starlark.String(s.QualifiedName),
		"object_type":    starlark.String(s.ObjectType),
		"value":          starlark.String(s.Value),
		"context":        starlark.String(s.Context),
		"language":       starlark.String(s.Language),
		"element_id":     starlark.String(s.ElementID),
		"widget_id":      starlark.String(s.WidgetID),
		"module_name":    starlark.String(s.ModuleName),
	})
}

func layoutToStarlark(l Layout) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("layout"), starlark.StringDict{
		"name":           starlark.String(l.Name),
		"qualified_name": starlark.String(l.QualifiedName),
		"module_name":    starlark.String(l.ModuleName),
		"folder":         starlark.String(l.Folder),
		"layout_type":    starlark.String(l.LayoutType),
		"platform":       starlark.String(l.Platform),
		"description":    starlark.String(l.Description),
		// Named class_name because class is a Starlark keyword, as on a widget.
		"class_name":      starlark.String(l.Class),
		"style":           starlark.String(l.Style),
		"dynamic_classes": starlark.String(l.DynamicClasses),
	})
}

func publishedRestOperationToStarlark(o PublishedRestOperation) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("published_rest_operation"), starlark.StringDict{
		"service":     starlark.String(o.Service),
		"resource":    starlark.String(o.Resource),
		"http_method": starlark.String(o.HTTPMethod),
		"path":        starlark.String(o.Path),
		"summary":     starlark.String(o.Summary),
		"microflow":   starlark.String(o.Microflow),
		"deprecated":  starlark.Bool(o.Deprecated),
		"module_name": starlark.String(o.ModuleName),
	})
}

func moduleToStarlark(m Module) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("module"), starlark.StringDict{
		"id":                         starlark.String(m.ID),
		"name":                       starlark.String(m.Name),
		"domain_model_documentation": starlark.String(m.DomainModelDocumentation),
	})
}

func (r *StarlarkRule) builtinWorkflows(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for w := range r.ctx.Workflows() {
		out = append(out, workflowToStarlark(w))
	}
	return starlark.NewList(out), nil
}

func (r *StarlarkRule) builtinWorkflowActivities(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.ctx == nil {
		return starlark.NewList(nil), nil
	}
	var out []starlark.Value
	for a := range r.ctx.WorkflowActivities() {
		out = append(out, workflowActivityToStarlark(a))
	}
	return starlark.NewList(out), nil
}

func workflowToStarlark(w Workflow) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("workflow"), starlark.StringDict{
		"id":                   starlark.String(w.ID),
		"qualified_name":       starlark.String(w.QualifiedName),
		"name":                 starlark.String(w.Name),
		"module_name":          starlark.String(w.ModuleName),
		"description":          starlark.String(w.Description),
		"parameter_entity":     starlark.String(w.ParameterEntity),
		"activity_count":       starlark.MakeInt(w.ActivityCount),
		"user_task_count":      starlark.MakeInt(w.UserTaskCount),
		"microflow_call_count": starlark.MakeInt(w.MicroflowCallCount),
		"decision_count":       starlark.MakeInt(w.DecisionCount),
		"annotation":           starlark.String(w.Annotation),
	})
}

func workflowActivityToStarlark(a WorkflowActivity) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("workflow_activity"), starlark.StringDict{
		"id":                      starlark.String(a.ID),
		"workflow_qualified_name": starlark.String(a.WorkflowQualifiedName),
		"module_name":             starlark.String(a.ModuleName),
		"name":                    starlark.String(a.Name),
		"caption":                 starlark.String(a.Caption),
		"activity_type":           starlark.String(a.ActivityType),
		"microflow":               starlark.String(a.Microflow),
		"user_source_microflow":   starlark.String(a.UserSourceMicroflow),
		"on_created_microflow":    starlark.String(a.OnCreatedMicroflow),
		"completion_microflow":    starlark.String(a.CompletionMicroflow),
		"page":                    starlark.String(a.Page),
		"user_task_entity":        starlark.String(a.UserTaskEntity),
		"called_workflow":         starlark.String(a.CalledWorkflow),
		"annotation":              starlark.String(a.Annotation),
	})
}
