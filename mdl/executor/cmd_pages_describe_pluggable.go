// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"strings"
	"sync"

	"github.com/mendixlabs/mxcli/mdl/types"
)

// buildPropertyTypeKeyMap builds a map from PropertyType $ID to PropertyKey for a CustomWidget.
// This resolves TypePointer references in Object.Properties back to their property names.
// If withFallback is true, also checks widgetType["PropertyTypes"] directly (for widgets like
// Gallery/DataGrid2 that may store PropertyTypes at different nesting levels).
func buildPropertyTypeKeyMap(w map[string]any, withFallback bool) map[string]string {
	propTypeKeyMap := make(map[string]string)
	widgetType, ok := w["Type"].(map[string]any)
	if !ok {
		return propTypeKeyMap
	}
	var propTypes []any
	if objType, ok := widgetType["ObjectType"].(map[string]any); ok {
		propTypes = getBsonArrayElements(objType["PropertyTypes"])
	}
	if withFallback && len(propTypes) == 0 {
		propTypes = getBsonArrayElements(widgetType["PropertyTypes"])
	}
	for _, pt := range propTypes {
		ptMap, ok := pt.(map[string]any)
		if !ok {
			continue
		}
		key := extractString(ptMap["PropertyKey"])
		if key == "" {
			continue
		}
		id := extractBinaryID(ptMap["$ID"])
		if id != "" {
			propTypeKeyMap[id] = key
		}
	}
	return propTypeKeyMap
}

// buildPropertyValueTypeMap maps a PropertyType's $ID to its DECLARED value
// type ("String", "Boolean", "Integer", "Enumeration", ...).
//
// It walks the same PropertyTypes array as buildPropertyTypeKeyMap, which reads
// only the key and throws the type away. The type is what tells DESCRIBE
// whether to quote a value; the value's own shape cannot, because a String
// property holding "30" is indistinguishable from an Integer holding 30 once it
// is a string in BSON (ledger #104).
//
// An absent entry is not an error — a document whose widget schema is missing
// still describes, with the emitter falling back to the value's shape.
func buildPropertyValueTypeMap(w map[string]any) map[string]string {
	out := make(map[string]string)
	widgetType, ok := w["Type"].(map[string]any)
	if !ok {
		return out
	}
	objType, ok := widgetType["ObjectType"].(map[string]any)
	if !ok {
		return out
	}
	for _, pt := range getBsonArrayElements(objType["PropertyTypes"]) {
		ptMap, ok := pt.(map[string]any)
		if !ok {
			continue
		}
		id := extractBinaryID(ptMap["$ID"])
		if id == "" {
			continue
		}
		if vt, ok := ptMap["ValueType"].(map[string]any); ok {
			if t := extractString(vt["Type"]); t != "" {
				out[id] = t
			}
		}
	}
	return out
}

// extractCustomWidgetAttribute extracts the attribute from a CustomWidget (e.g., ComboBox).
// Specifically looks for attributeAssociation or attributeEnumeration properties by key,
// avoiding false matches from other properties that also have AttributeRef (e.g., CaptionAttribute).
func extractCustomWidgetAttribute(ctx *ExecContext, w map[string]any) string {
	// Try association attribute first, then enumeration attribute
	for _, key := range []string{"attributeAssociation", "attributeEnumeration"} {
		if attr := extractCustomWidgetPropertyAttributeRef(ctx, w, key); attr != "" {
			// Read from a page or snippet parameter — the combo box placed in a
			// snippet with no data container (TestApp
			// Snip_TaskDashboard_Header): `$Param.Attr`.
			if param := customWidgetPropertyParameter(w, key); param != "" {
				return parameterAttributeMDL(param, attr)
			}
			return attr
		}
	}
	return ""
}

// extractCustomWidgetType extracts the widget type ID from a CustomWidget.
func extractCustomWidgetType(ctx *ExecContext, w map[string]any) string {
	typeObj, ok := w["Type"].(map[string]any)
	if !ok {
		return ""
	}
	if widgetID, ok := typeObj["WidgetId"].(string); ok {
		// Return short name based on widget ID (uppercase for MDL keywords)
		switch widgetID {
		case "com.mendix.widget.web.combobox.Combobox":
			return "combobox"
		case "com.mendix.widget.web.datagrid.Datagrid":
			return "datagrid2"
		case "com.mendix.widget.web.gallery.Gallery":
			return "gallery"
		case "com.mendix.widget.web.datagridtextfilter.DatagridTextFilter":
			return "textfilter"
		case "com.mendix.widget.web.datagridnumberfilter.DatagridNumberFilter":
			return "numberfilter"
		case "com.mendix.widget.web.datagriddropdownfilter.DatagridDropdownFilter":
			return "dropdownfilter"
		case "com.mendix.widget.web.datagriddatefilter.DatagridDateFilter":
			return "datefilter"
		case "com.mendix.widget.web.dropdownsort.DropdownSort":
			return "dropdownsort"
		case "com.mendix.widget.web.image.Image":
			return "image"
		default:
			// The last part of the widget ID, lowercased. It routes describe,
			// so it must not name a dedicated branch: those were written for
			// the web widgets matched above, and another widget ending in the
			// same segment — the native Gallery and Image — was described as
			// the web one and rebuilt as it on re-run.
			parts := strings.Split(widgetID, ".")
			seg := strings.ToLower(parts[len(parts)-1])
			if isKnownCustomWidgetType(seg) {
				return "customwidget"
			}
			return seg
		}
	}
	return ""
}

// extractComboBoxDataSource extracts the datasource from a ComboBox CustomWidget in association mode.
// Returns nil for enumeration mode (no datasource).
func extractComboBoxDataSource(ctx *ExecContext, w map[string]any) *rawDataSource {
	// Check if optionsSourceType is "association" first
	sourceType := extractCustomWidgetPropertyString(ctx, w, "optionsSourceType")
	if sourceType != "association" {
		return nil
	}
	return extractCustomWidgetPropertyDataSource(ctx, w, "optionsSourceAssociationDataSource")
}

// extractCustomWidgetPropertyDataSource reads the DataSource held by a named
// pluggable-widget property. Used by the association modes, where the option
// list lives on a mode-specific property rather than the widget's own
// `datasource` (ComboBox `optionsSourceAssociationDataSource`, drop-down filter
// `refOptions`).
func extractCustomWidgetPropertyDataSource(ctx *ExecContext, w map[string]any, wantKey string) *rawDataSource {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		typePointerID := extractBinaryID(propMap["TypePointer"])
		if propTypeKeyMap[typePointerID] != wantKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		dsVal, hasDS := value["DataSource"]
		if !hasDS {
			continue
		}
		if ds, ok := dsVal.(map[string]any); ok && ds != nil {
			return parseCustomWidgetDataSource(ctx, ds)
		}
	}
	return nil
}

// gridSortDirection reads a grid sort item's direction. A Pages/Forms$GridSortItem
// (pluggable DataGrid2/Gallery, ListView) stores it under SortDirection — the name
// Studio Pro and the modelsdk engine write. The legacy sdk/mpr writer used the
// SortOrder key (correct only for Microflows$SortItem / DocumentTemplates), so we
// fall back to it to keep pre-fix files readable. Returns the raw Mendix enum value
// ("Ascending"/"Descending"), or "" when unset.
func gridSortDirection(sortItem map[string]any) string {
	if v := extractString(sortItem["SortDirection"]); v != "" {
		return v
	}
	return extractString(sortItem["SortOrder"])
}

// extractDataGrid2DataSource extracts the datasource from a DataGrid2
// CustomWidget: it lives on one of the widget object's properties.
func extractDataGrid2DataSource(ctx *ExecContext, w map[string]any) *rawDataSource {
	return firstObjectPropertyDataSource(w)
}

func extractDataGrid2Columns(ctx *ExecContext, w map[string]any, entityContext ...string) []rawDataGridColumn {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}

	// Build column property key map from Type.ObjectType.PropertyTypes -> columns -> ValueType.ObjectType.PropertyTypes
	colPropKeyMap := buildColumnPropertyKeyMap(ctx, w)
	// The widget's own property keys, to find the `columns` list by name.
	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	// Search through properties for columns
	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		propKey := propTypeKeyMap[extractBinaryID(propMap["TypePointer"])]
		if propKey != "" && propKey != "columns" {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		// Check for Objects array (columns are stored as Objects)
		objects := getBsonArrayElements(value["Objects"])
		if len(objects) == 0 {
			continue
		}

		entCtx := ""
		if len(entityContext) > 0 {
			entCtx = entityContext[0]
		}
		var columns []rawDataGridColumn
		colSchemas := objectListPropertySchemas(w, "columns")
		for _, colObj := range objects {
			colMap, ok := colObj.(map[string]any)
			if !ok {
				continue
			}
			col := extractDataGrid2Column(ctx, colMap, colPropKeyMap, entCtx)
			col.ExtraProps, col.OmittedProps = extractDataGrid2ColumnByKeyProps(ctx, colMap, colSchemas, entCtx)
			// Every object of the resolved `columns` list is a column. The
			// actions column has no attribute and an empty header, and keeping
			// only columns with one of those dropped it with all its widgets,
			// so the next describe -> edit -> exec deleted it
			// (mendixlabs/mxcli#1520). Only when the key did not resolve does
			// the heuristic separate columns from another object list, widened
			// to a column that carries content or a content mode.
			if propKey == "columns" || col.Attribute != "" || col.Caption != "" ||
				col.ShowContentAs != "" || len(col.ContentWidgets) > 0 || len(col.FilterWidgets) > 0 {
				columns = append(columns, col)
			}
		}
		if len(columns) > 0 {
			return columns
		}
	}
	return nil
}

// buildColumnPropertyKeyMap builds a map from TypePointer ID to property key
// for column-level properties (alignment, wrapText, etc.) from the widget Type.
func buildColumnPropertyKeyMap(ctx *ExecContext, w map[string]any) map[string]string {
	result := make(map[string]string)
	widgetType, ok := w["Type"].(map[string]any)
	if !ok {
		return result
	}
	objType, ok := widgetType["ObjectType"].(map[string]any)
	if !ok {
		return result
	}
	// Find the "columns" property type
	propTypes := getBsonArrayElements(objType["PropertyTypes"])
	for _, pt := range propTypes {
		ptMap, ok := pt.(map[string]any)
		if !ok {
			continue
		}
		key := extractString(ptMap["PropertyKey"])
		if key != "columns" {
			continue
		}
		// Get ValueType.ObjectType.PropertyTypes for column-level properties
		valueType, ok := ptMap["ValueType"].(map[string]any)
		if !ok {
			break
		}
		colObjType, ok := valueType["ObjectType"].(map[string]any)
		if !ok {
			break
		}
		colPropTypes := getBsonArrayElements(colObjType["PropertyTypes"])
		for _, cpt := range colPropTypes {
			cptMap, ok := cpt.(map[string]any)
			if !ok {
				continue
			}
			colKey := extractString(cptMap["PropertyKey"])
			if colKey == "" {
				continue
			}
			id := extractBinaryID(cptMap["$ID"])
			if id != "" {
				result[id] = colKey
			}
		}
		break
	}
	return result
}

// extractDataGrid2Column extracts a single column's info from its WidgetObject.
// DataGrid2 columns have several properties:
// - "header": TextTemplate for column header caption (with optional parameters)
// - "attribute": AttributeRef for the attribute binding
// - "showContentAs": enum value ("attribute", "dynamicText", "customContent")
// - "content": Widgets array for custom content
// - "dynamicText": TextTemplate for dynamic text (when showContentAs = "dynamicText")
// - "alignment": enum value ("left", "center", "right")
// - "wrapText": boolean ("true", "false")
// columnAttributeFromRef reconstructs a DataGrid2 column's `attribute:` value
// from its DomainModels$AttributeRef. For an own-entity attribute it returns the
// short attribute name; for an attribute navigated over associations
// (AttributeRef.EntityRef = IndirectEntityRef of steps) it returns
// `Assoc/.../Attr` using SHORT association names — the column-attribute grammar
// (attributePathV3) accepts bare segments only, so a module-qualified association
// would not re-parse.
func columnAttributeFromRef(ctx *ExecContext, attrRef map[string]any) string {
	if path := associationPathMDL(attrRef, true, describeAssociationEnds(ctx)); path != "" {
		return path
	}
	return shortAttributeName(extractString(attrRef["Attribute"]))
}

func extractDataGrid2Column(ctx *ExecContext, colObj map[string]any, colPropKeyMap map[string]string, entityContext string) rawDataGridColumn {
	col := rawDataGridColumn{}

	// Track if we've found the header to avoid overwriting with dynamicText's TextTemplate
	foundHeader := false

	props := getBsonArrayElements(colObj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}

		// Resolve property key via TypePointer if available
		propKey := ""
		if len(colPropKeyMap) > 0 {
			typePointerID := extractBinaryID(propMap["TypePointer"])
			propKey = colPropKeyMap[typePointerID]
		}

		// Extract alignment and wrapText by property key
		if propKey == "alignment" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.Alignment = primVal
			}
			continue
		}
		if propKey == "wrapText" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.WrapText = primVal
			}
			continue
		}
		if propKey == "sortable" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.Sortable = primVal
			}
			continue
		}
		if propKey == "resizable" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.Resizable = primVal
			}
			continue
		}
		if propKey == "draggable" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.Draggable = primVal
			}
			continue
		}
		if propKey == "hidable" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.Hidable = primVal
			}
			continue
		}
		if propKey == "width" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.ColumnWidth = primVal
			}
			continue
		}
		if propKey == "size" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				col.Size = primVal
			}
			continue
		}
		if propKey == "visible" {
			if expr := extractString(value["Expression"]); expr != "" {
				col.Visible = expr
			}
			continue
		}
		if propKey == "columnClass" {
			if expr := extractString(value["Expression"]); expr != "" {
				col.DynamicCellClass = expr
			}
			continue
		}
		if propKey == "tooltip" {
			// Its parameters too: a `{1}` without them is CE0720 on a rewrite
			// from DESCRIBE (ako/mxcli#3153).
			if text, tt := extractTextTemplateText(ctx, value); text != "" {
				col.Tooltip = text
				col.TooltipParams = extractTextTemplateParameters(ctx, tt)
			}
			continue
		}
		// Route header / dynamicText by property key so the read result doesn't
		// depend on property iteration order. The writer emits properties
		// alphabetically, which puts dynamicText before header — the old
		// "first TextTemplate is the header" heuristic was wrong for that order.
		if propKey == "header" {
			if text, tt := extractTextTemplateText(ctx, value); text != "" {
				col.Caption = text
				col.CaptionParams = extractTextTemplateParameters(ctx, tt)
				foundHeader = true
			}
			continue
		}
		if propKey == "dynamicText" {
			if text, tt := extractTextTemplateText(ctx, value); text != "" {
				col.DynamicText = text
				col.DynamicTextParams = extractTextTemplateParameters(ctx, tt)
			}
			continue
		}

		// Check for AttributeRef (attribute property)
		if col.Attribute == "" {
			if attrRef, ok := value["AttributeRef"].(map[string]any); ok && attrRef != nil {
				col.Attribute = columnAttributeFromRef(ctx, attrRef)
			}
		}

		// Check for PrimitiveValue (could be showContentAs enum)
		if col.ShowContentAs == "" {
			if primVal := extractString(value["PrimitiveValue"]); primVal != "" {
				// Check if it's a showContentAs enum value
				if primVal == "attribute" || primVal == "dynamicText" || primVal == "customContent" {
					col.ShowContentAs = primVal
				}
			}
		}

		// A column has TWO Widgets-typed slots — `content` (custom content) and
		// `filter` — so route on the property key. Taking the first Widgets array
		// instead dropped the filter of any column that also had custom content:
		// the writer emits properties alphabetically, so `content` came first and
		// won, and describe→exec then deleted the filter (ako/mxcli#489).
		if propKey == "content" || propKey == "filter" {
			widgets := parseColumnSlotWidgets(ctx, value, entityContext)
			if propKey == "filter" {
				col.FilterWidgets = append(col.FilterWidgets, widgets...)
			} else {
				col.ContentWidgets = append(col.ContentWidgets, widgets...)
			}
			continue
		}

		// Fallback for a document whose property keys did not resolve (no key map):
		// the first Widgets array is the column's content.
		if propKey == "" && len(col.ContentWidgets) == 0 {
			col.ContentWidgets = append(col.ContentWidgets, parseColumnSlotWidgets(ctx, value, entityContext)...)
		}

		// Check for TextTemplate (could be header or dynamicText property)
		if text, textTemplate := extractTextTemplateText(ctx, value); text != "" {
			if !foundHeader {
				// First TextTemplate with text is the header
				col.Caption = text
				col.CaptionParams = extractTextTemplateParameters(ctx, textTemplate)
				foundHeader = true
			} else if col.DynamicText == "" {
				// Second TextTemplate is dynamicText (if showContentAs = dynamicText)
				col.DynamicText = text
				col.DynamicTextParams = extractTextTemplateParameters(ctx, textTemplate)
			}
		}
	}
	return col
}

// extractDataGrid2ControlBar extracts the CONTROLBAR widgets from a DataGrid2 CustomWidget.
// DataGrid2 stores header/filter widgets in the 'filtersPlaceholder' property, same as Gallery.
func extractDataGrid2ControlBar(ctx *ExecContext, w map[string]any) []rawWidget {
	return extractGalleryWidgetsByPropertyKey(ctx, w, "filtersPlaceholder")
}

// extractTextTemplateText finds the first non-empty Text item inside a
// WidgetValue's TextTemplate (Forms$ClientTemplate → Texts$Text → Items[]).
// Returns the text and the TextTemplate map so callers can also pull
// Parameters from it. Returns ("", nil) when the value has no template text.
func extractTextTemplateText(ctx *ExecContext, value map[string]any) (string, map[string]any) {
	textTemplate, ok := value["TextTemplate"].(map[string]any)
	if !ok || textTemplate == nil {
		return "", nil
	}
	template, ok := textTemplate["Template"].(map[string]any)
	if !ok || template == nil {
		return "", nil
	}
	// The project's default language, as for every other text DESCRIBE prints.
	// The first stored translation showed English on a Dutch-default app while
	// `set` compared with the Dutch text (ako/mxcli#3165), and a template whose
	// default-language text was cleared came back as another language's text
	// (ako/mxcli#3153).
	if text := selectTranslationText(getBsonArrayElements(template["Items"]), describeDefaultLanguage(ctx)); text != "" {
		return text, textTemplate
	}
	return "", nil
}

// sourceVariableBinding reads the SourceVariable of a stored
// Forms$ClientTemplateParameter and reports which variable it names, and whether
// that variable is a page-level LOCAL one.
//
// Studio Pro distinguishes three bindings on the same Forms$PageVariable —
// LocalVariable (a page `Variables:` entry), PageParameter, and SnippetParameter
// — and exactly one is populated. The two describers used to read this
// separately, and one of them looked only at PageParameter: a local-variable
// binding came back as `<unbound>` from that reader and as `$Name` from the
// other, for the same bytes (upstream #977). One shape, one resolver.
//
// A local variable renders bare (`$Name`); the other two carry an AttributeRef
// and render as `$Name.Attr`, which is why the caller needs the distinction.
func sourceVariableBinding(param map[string]any) (name string, isLocal bool) {
	srcVar, ok := param["SourceVariable"].(map[string]any)
	if !ok || srcVar == nil {
		return "", false
	}
	// Read through a data view: Widget names it, and the data view's own
	// variable sits beside it. `$dataView1.Attr` is what re-executes into that
	// pair; the parameter alone would drop the Widget (ako/mxcli#826).
	if v, ok := srcVar["Widget"].(string); ok && v != "" {
		return v, false
	}
	if v, ok := srcVar["LocalVariable"].(string); ok && v != "" {
		return v, true
	}
	if v, ok := srcVar["PageParameter"].(string); ok && v != "" {
		return v, false
	}
	if v, ok := srcVar["SnippetParameter"].(string); ok && v != "" {
		return v, false
	}
	return "", false
}

// extractTextTemplateParameters renders the parameters of a stored
// Forms$ClientTemplate as the MDL values of its `{n} = …` list. It is the one
// reader of a template parameter: the core describer's
// extractClientTemplateParameters delegates here.
func extractTextTemplateParameters(ctx *ExecContext, textTemplate map[string]any) []string {
	params := getBsonArrayElements(textTemplate["Parameters"])
	if params == nil || len(params) == 0 {
		return nil
	}
	var result []string
	var suffixes []string // per-param format block " (decimalPrecision: 0, …)", "" when default
	for _, p := range params {
		pMap, ok := p.(map[string]any)
		if !ok {
			continue
		}
		// One suffix per emitted param, in the same order, zipped in after the
		// value string is chosen so a DataGrid2 dynamic-text column's per-parameter
		// formatting round-trips through DESCRIBE (ledger #77).
		suffixes = append(suffixes, formatParamFormatSuffix(ctx, pMap))
		// Check for Expression first (literal value)
		if expr, ok := pMap["Expression"].(string); ok && expr != "" {
			// The expression as stored. `toString($Order/Total)` used to be
			// unwrapped to `$Order.Total`, the spelling mxcli once wrapped in
			// toString itself; that spelling now binds the attribute (#823,
			// MDL-V1-TEMPLATEATTR), so unwrapping changed the page's output on
			// describe -> exec. The write side stores a non-attribute value as
			// an expression (isTemplateExpression), so the text round-trips.
			result = append(result, strings.TrimSpace(expr))
			continue
		}

		sourceVarName, isLocalVariable := sourceVariableBinding(pMap)

		// Local variable: emit as bare $varName (no .attribute suffix).
		if isLocalVariable {
			result = append(result, "$"+sourceVarName)
			continue
		}

		// Check for AttributeRef
		if attrRef, ok := pMap["AttributeRef"].(map[string]any); ok && attrRef != nil {
			// Attribute navigated over associations (AttributeRef.EntityRef):
			// reconstruct the "Assoc/.../Attr" path so DESCRIBE round-trips. The
			// bare attribute re-executes against the widget's own entity (CE1365,
			// mendixlabs/mxcli#1494).
			if assocPath := associationTemplateParamPath(ctx, attrRef); assocPath != "" {
				// Read from a named object (a parameter, a data view): the root
				// is part of the binding. Without it the path re-executed against
				// the context with no source, CE0402 (ako/mxcli#833).
				if sourceVarName != "" {
					assocPath = "$" + sourceVarName + "/" + assocPath
				}
				result = append(result, assocPath)
				continue
			}
			if attr, ok := attrRef["Attribute"].(string); ok {
				if sourceVarName != "" {
					// Has SourceVariable - this is a page parameter reference
					parts := strings.Split(attr, ".")
					attrName := parts[len(parts)-1]
					result = append(result, "$"+sourceVarName+"."+attrName)
				} else {
					// No SourceVariable - use short attribute name
					result = append(result, describeAttr(ctx, attr))
				}
				continue
			}
		}
		// A page parameter or page variable with no attribute: a primitive
		// page parameter bound as itself (ako/mxcli#2132), which the builder
		// writes back to the same slot from the bare `$Name`.
		if sourceVarName != "" {
			if srcVar, _ := pMap["SourceVariable"].(map[string]any); extractString(srcVar["Widget"]) == "" {
				result = append(result, "$"+sourceVarName)
				continue
			}
		}
		// Parameter exists but has no binding
		result = append(result, "<unbound>")
	}
	// Append each param's format block to its value string; result and suffixes
	// are aligned (one of each per param that had a valid pMap).
	for i := range result {
		if i < len(suffixes) && suffixes[i] != "" {
			result[i] += suffixes[i]
		}
	}
	return result
}

// extractGalleryDataSource extracts the datasource from a Gallery widget,
// which may be stored either as a pluggable widget (datasource on one of the
// object's properties) or as the older Forms$Gallery (datasource at the top
// level).
func extractGalleryDataSource(ctx *ExecContext, w map[string]any) *rawDataSource {
	if ds := firstObjectPropertyDataSource(w); ds != nil {
		return ds
	}
	top, ok := w["DataSource"].(map[string]any)
	if !ok || top == nil {
		return nil
	}
	return parseDataSource(top)
}

// firstObjectPropertyDataSource returns the datasource of the first property of
// a pluggable widget's object that carries one.
//
// Shared by every pluggable container rather than copied per widget: where the
// datasource sits is a property of the storage format, not of the widget, and
// the per-widget copies of this walk were what let their datasource switches
// drift apart (#941).
func firstObjectPropertyDataSource(w map[string]any) *rawDataSource {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		ds, ok := value["DataSource"].(map[string]any)
		if !ok || ds == nil {
			continue
		}
		if result := parseDataSource(withWidgetValueSourceVariable(ds, value)); result != nil {
			return result
		}
	}
	return nil
}

// withWidgetValueSourceVariable returns ds with the WidgetValue's SourceVariable
// when ds has no SourceVariable key of its own. Before Mendix 10 a pluggable
// widget's datasource did not declare one (Forms$EntityPathSource.sourceVariable
// is introduced in 10.0.0): the page or snippet parameter a source reached over
// an association starts from is stored on the WidgetValue beside it. Reading the
// datasource alone described the path from $currentObject (mendixlabs/mxcli#1399).
// A source that declares the key — null included — is returned as it is.
func withWidgetValueSourceVariable(ds, value map[string]any) map[string]any {
	if _, declared := ds["SourceVariable"]; declared {
		return ds
	}
	sv, ok := value["SourceVariable"].(map[string]any)
	if !ok || sv == nil {
		return ds
	}
	out := make(map[string]any, len(ds)+1)
	for k, v := range ds {
		out[k] = v
	}
	out["SourceVariable"] = sv
	return out
}

func microflowSourceRef(ds map[string]any) string {
	if mf := extractString(ds["Microflow"]); mf != "" {
		return mf
	}
	if settings, ok := ds["MicroflowSettings"].(map[string]any); ok {
		return extractString(settings["Microflow"])
	}
	return ""
}

// nanoflowSourceRef is the Forms$NanoflowSource counterpart of microflowSourceRef.
func nanoflowSourceRef(ds map[string]any) string {
	if nf := extractString(ds["Nanoflow"]); nf != "" {
		return nf
	}
	if settings, ok := ds["NanoflowSettings"].(map[string]any); ok {
		return extractString(settings["Nanoflow"])
	}
	return ""
}

// parseCustomWidgetDataSource reads a pluggable widget property's datasource.
// Kept as a named seam over the shared reader because callers read better for
// it; the switch itself lives in one place (see cmd_pages_describe_datasource.go).
func parseCustomWidgetDataSource(ctx *ExecContext, ds map[string]any) *rawDataSource {
	return parseDataSource(ds)
}

func extractGalleryContent(ctx *ExecContext, w map[string]any, entityContext ...string) []rawWidget {
	entCtx := ""
	if len(entityContext) > 0 {
		entCtx = entityContext[0]
	}
	return extractGalleryWidgetsByPropertyKey(ctx, w, "content", entCtx)
}

// extractGalleryWidgetsByPropertyKey extracts widgets from a named property of a CustomWidget Gallery.
// entityContext is the resolved entity context to propagate to child widgets.
func extractGalleryWidgetsByPropertyKey(ctx *ExecContext, w map[string]any, targetKey string, entityContext ...string) []rawWidget {
	entCtx := ""
	if len(entityContext) > 0 {
		entCtx = entityContext[0]
	}
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}

	// Build a map from PropertyType ID to PropertyKey (with fallback for Gallery/DataGrid2)
	propTypeKeyMap := buildPropertyTypeKeyMap(w, true)

	// Search through properties for the named property
	props := getBsonArrayElements(obj["Properties"])

	// First pass: try to match by property key
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}

		// Check property key via TypePointer - can be string, binary, or map with $Subtype
		typePointerID := extractBinaryID(propMap["TypePointer"])
		propKey := propTypeKeyMap[typePointerID]

		// Skip if not the target property
		if propKey != targetKey {
			continue
		}

		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		// Check for Widgets array
		widgetsArr := getBsonArrayElements(value["Widgets"])
		if len(widgetsArr) == 0 {
			continue
		}

		var result []rawWidget
		for _, wgt := range widgetsArr {
			wgtMap, ok := wgt.(map[string]any)
			if !ok {
				continue
			}
			result = append(result, parseRawWidget(ctx, wgtMap, entCtx)...)
		}
		return result
	}

	// Fallback: if no property key map, scan all properties with Widgets
	// This handles cases where PropertyKey field isn't available
	if len(propTypeKeyMap) == 0 && targetKey == "content" {
		for _, prop := range props {
			propMap, ok := prop.(map[string]any)
			if !ok {
				continue
			}
			value, ok := propMap["Value"].(map[string]any)
			if !ok {
				continue
			}
			// Check for Widgets array
			widgetsArr := getBsonArrayElements(value["Widgets"])
			if len(widgetsArr) == 0 {
				continue
			}
			var result []rawWidget
			for _, wgt := range widgetsArr {
				wgtMap, ok := wgt.(map[string]any)
				if !ok {
					continue
				}
				result = append(result, parseRawWidget(ctx, wgtMap, entCtx)...)
			}
			if len(result) > 0 {
				return result
			}
		}
	}

	return nil
}

// extractGalleryFilters extracts the filter widgets from a CustomWidget Gallery.
func extractGalleryFilters(ctx *ExecContext, w map[string]any) []rawWidget {
	return extractGalleryWidgetsByPropertyKey(ctx, w, "filtersPlaceholder")
}

// extractGallerySelection extracts the selection mode from a CustomWidget Gallery.
func extractGallerySelection(ctx *ExecContext, w map[string]any) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}

	// Search through properties for one with Selection != "None"
	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		// Check for Selection field
		if sel, ok := value["Selection"].(string); ok && sel != "None" && sel != "" {
			return sel
		}
	}
	return ""
}

// gallerySelectionIsNone reports whether a Gallery's stored itemSelection is
// "None". extractGallerySelection reads None as unset, which is right for a
// widget whose default is None and wrong for the Gallery, whose MDL default is
// Single: a Studio Pro gallery with no selection described without one, and
// describe → exec gave it a single selection (#842).
func gallerySelectionIsNone(w map[string]any) bool {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return false
	}
	propTypeKeyMap := buildPropertyTypeKeyMap(w, true)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok || propTypeKeyMap[extractBinaryID(propMap["TypePointer"])] != "itemSelection" {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			return false
		}
		sel, _ := value["Selection"].(string)
		return sel == "None"
	}
	return false
}

// extractFilterAttributes extracts the filter attributes from a TextFilter/NumberFilter widget.
func extractFilterAttributes(ctx *ExecContext, w map[string]any) []string {
	// Use the generic property extraction helper
	return extractCustomWidgetPropertyAttributes(ctx, w, "attributes")
}

// extractFilterExpression extracts the default filter expression from a TextFilter widget.
func extractFilterExpression(ctx *ExecContext, w map[string]any) string {
	return extractCustomWidgetPropertyString(ctx, w, "defaultFilter")
}

// extractCustomWidgetPropertyAttributeRef extracts an AttributeRef value from a named CustomWidget property.
func extractCustomWidgetPropertyAttributeRef(ctx *ExecContext, w map[string]any, propertyKey string) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	// Search through properties for the named property
	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		typePointerID := extractBinaryID(propMap["TypePointer"])
		propKey := propTypeKeyMap[typePointerID]
		if propKey != propertyKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		if attrRef, ok := value["AttributeRef"].(map[string]any); ok && attrRef != nil {
			if attr, ok := attrRef["Attribute"].(string); ok && attr != "" {
				return filterAttributeMDL(ctx, attrRef, attr)
			}
		}
	}
	return ""
}

// extractCustomWidgetPropertyAssociation extracts an association name from a named
// CustomWidget property that was written by opAssociation (setAssociationRef).
// The association is stored as EntityRef.Steps[1].Association (qualified path);
// this function returns only the short name (last segment after the final dot).
//
// This is the symmetric counterpart of extractCustomWidgetPropertyAttributeRef,
// handling the EntityRef storage format instead of AttributeRef.
func extractCustomWidgetPropertyAssociation(ctx *ExecContext, w map[string]any, propertyKey string) string {
	return shortAttributeName(extractCustomWidgetPropertyAssociationQN(ctx, w, propertyKey))
}

// associationRefForContext renders a stored association reference for MDL:
// bare when it is declared in the context entity's module, qualified otherwise.
//
// exec qualifies a bare name by looking the association up from the context,
// but the qualified form means the same thing without a lookup — so it is what
// describe emits whenever the modules differ, or the context is unknown. A
// bare `UserRoles` on a page over Administration.Account (extends System.User)
// was written back as `Administration.UserRoles` → CE1613 (ako/mxcli#662).
func associationRefForContext(assocQN, entityContext string) string {
	if assocQN == "" {
		return ""
	}
	dot := strings.Index(assocQN, ".")
	if dot < 0 {
		return assocQN
	}
	if ctxDot := strings.Index(entityContext, "."); ctxDot > 0 && entityContext[:ctxDot] == assocQN[:dot] {
		return assocQN[dot+1:]
	}
	return assocQN
}

// extractCustomWidgetPropertyAssociationQN returns the association a
// CustomWidget property binds, as stored: Module.Association.
func extractCustomWidgetPropertyAssociationQN(ctx *ExecContext, w map[string]any, propertyKey string) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	// Find the named property and extract EntityRef.Steps[1].Association
	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		typePointerID := extractBinaryID(propMap["TypePointer"])
		if propTypeKeyMap[typePointerID] != propertyKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		entityRef, ok := value["EntityRef"].(map[string]any)
		if !ok || entityRef == nil {
			return ""
		}
		steps := getBsonArrayElements(entityRef["Steps"])
		// Steps layout: [int32(2), step0, step1, ...] — first element is version marker
		for _, step := range steps {
			stepMap, ok := step.(map[string]any)
			if !ok {
				continue
			}
			if assoc := extractString(stepMap["Association"]); assoc != "" {
				return assoc
			}
		}
	}
	return ""
}

// extractCustomWidgetPropertyString extracts a string property value from a CustomWidget.
// extractCustomWidgetPropertyImage reads an image-typed property's stored
// reference — the WidgetValue's `Image` key, holding a three-part
// Module.Collection.Image qualified name.
//
// It resolves the property through its TypePointer like every other extractor
// here, rather than by position: the Image widget has TWO image-typed
// properties (`imageObject` and `defaultImageDynamic`), so taking the first
// Image found would return the wrong one.
func extractCustomWidgetPropertyImage(ctx *ExecContext, w map[string]any, propertyKey string) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}
	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		if propTypeKeyMap[extractBinaryID(propMap["TypePointer"])] != propertyKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		if img, ok := value["Image"].(string); ok {
			return img
		}
	}
	return ""
}

// extractCustomWidgetPropertyIcon reads an icon-typed property's stored Icon
// element — the Image widget's `imageIcon`, the icon an `ImageType: icon` image
// shows. It is the same element a button's Icon holds, so it is read the same
// way: name, $Type and glyph code, all three needed to rebuild the same element.
// Describe used to skip it, so a re-created icon image named no icon and
// mxbuild refused it with "No icon selected." (ako/mxcli#2174).
func extractCustomWidgetPropertyIcon(w map[string]any, propertyKey string) (name, iconType string, code int) {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return "", "", 0
	}
	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		if propTypeKeyMap[extractBinaryID(propMap["TypePointer"])] != propertyKey {
			continue
		}
		if value, ok := propMap["Value"].(map[string]any); ok {
			return extractButtonIcon(value)
		}
	}
	return "", "", 0
}

// extractCustomWidgetPropertyImageBound reports whether an image-typed
// property is bound to the object in context: its WidgetValue carries an
// EntityRef rather than a collection entry (mendixlabs/mxcli#1476).
func extractCustomWidgetPropertyImageBound(ctx *ExecContext, w map[string]any, propertyKey string) bool {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return false
	}
	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		if propTypeKeyMap[extractBinaryID(propMap["TypePointer"])] != propertyKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		ref, ok := value["EntityRef"].(map[string]any)
		return ok && ref != nil
	}
	return false
}

// extractCustomWidgetPropertyExpression reads an expression-typed property's
// stored Expression, or "" when it is unset.
func extractCustomWidgetPropertyExpression(w map[string]any, propertyKey string) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}
	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok || propTypeKeyMap[extractBinaryID(propMap["TypePointer"])] != propertyKey {
			continue
		}
		if value, ok := propMap["Value"].(map[string]any); ok {
			expr, _ := value["Expression"].(string)
			return expr
		}
	}
	return ""
}

func extractCustomWidgetPropertyString(ctx *ExecContext, w map[string]any, propertyKey string) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	// Search through properties for the named property
	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}

		// Check property key via TypePointer
		typePointerID := extractBinaryID(propMap["TypePointer"])
		propKey := propTypeKeyMap[typePointerID]
		if propKey != propertyKey {
			continue
		}

		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}

		// Extract PrimitiveValue for string properties
		if pv, ok := value["PrimitiveValue"].(string); ok && pv != "" {
			return pv
		}
	}
	return ""
}

// extractCustomWidgetPropertySelection reads the Selection a named property
// holds ("None", "Single", "Multi"); "" when the widget has no such property.
func extractCustomWidgetPropertySelection(ctx *ExecContext, w map[string]any, propertyKey string) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}
	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok || propTypeKeyMap[extractBinaryID(propMap["TypePointer"])] != propertyKey {
			continue
		}
		if value, ok := propMap["Value"].(map[string]any); ok {
			sel, _ := value["Selection"].(string)
			return sel
		}
	}
	return ""
}

// extractCustomWidgetPropertyAttributes extracts attribute references from a CustomWidget property.
// filterAttributeMDL renders a filter widget's stored attribute: `Assoc/…/Attr`
// when its AttributeRef carries association hops (ako/mxcli#2234), else the
// attribute as describeAttr shows it. The final attribute alone would
// re-execute against the grid's entity — another binding, or a refusal.
func filterAttributeMDL(ctx *ExecContext, attrRef map[string]any, attr string) string {
	if attrRef["EntityRef"] != nil {
		if path := columnAttributeFromRef(ctx, attrRef); strings.Contains(path, "/") {
			return path
		}
	}
	return describeAttr(ctx, attr)
}

func extractCustomWidgetPropertyAttributes(ctx *ExecContext, w map[string]any, propertyKey string) []string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	// Search through properties for the named property
	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}

		// Check property key via TypePointer
		typePointerID := extractBinaryID(propMap["TypePointer"])
		propKey := propTypeKeyMap[typePointerID]
		if propKey != propertyKey {
			continue
		}

		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}

		// Extract from Objects array (each object has an AttributeRef)
		objects := getBsonArrayElements(value["Objects"])
		var result []string
		for _, objItem := range objects {
			objMap, ok := objItem.(map[string]any)
			if !ok {
				continue
			}
			// Look for Properties inside each object
			objProps := getBsonArrayElements(objMap["Properties"])
			for _, objProp := range objProps {
				objPropMap, ok := objProp.(map[string]any)
				if !ok {
					continue
				}
				objValue, ok := objPropMap["Value"].(map[string]any)
				if !ok {
					continue
				}
				// Check for AttributeRef
				if attrRef, ok := objValue["AttributeRef"].(map[string]any); ok && attrRef != nil {
					if attr, ok := attrRef["Attribute"].(string); ok && attr != "" {
						result = append(result, filterAttributeMDL(ctx, attrRef, attr))
					}
				}
			}
		}
		return result
	}
	return nil
}

// extractCustomWidgetID extracts the full widget ID from a CustomWidget (e.g. "com.mendix.widget.custom.switch.Switch").
func extractCustomWidgetID(ctx *ExecContext, w map[string]any) string {
	typeObj, ok := w["Type"].(map[string]any)
	if !ok {
		return ""
	}
	if widgetID, ok := typeObj["WidgetId"].(string); ok {
		return widgetID
	}
	return ""
}

// isKnownCustomWidgetType returns true for widget types that have dedicated DESCRIBE extractors.
func isKnownCustomWidgetType(widgetType string) bool {
	switch widgetType {
	case "combobox", "datagrid2", "gallery", "image",
		"textfilter", "numberfilter", "dropdownfilter", "datefilter",
		"dropdownsort":
		return true
	}
	return false
}

// extractExplicitProperties extracts non-default property values from a CustomWidget BSON.
// Returns attribute references and primitive values for properties that differ from defaults.
//
// enclosingEntity is the entity of the data container the widget sits in. An
// attribute property linked to no datasource binds to that object, so one of
// another entity keeps its qualified name: shortened, re-exec bound it to the
// container's entity (mendixlabs/mxcli#1591, CE1613).
func extractExplicitProperties(ctx *ExecContext, w map[string]any, enclosingEntity ...string) []rawExplicitProp {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)
	if len(propTypeKeyMap) == 0 {
		return nil
	}
	valueTypes := buildPropertyValueTypeMap(w)
	schemas := widgetPropertySchemas(w)
	enclosing := ""
	if len(enclosingEntity) > 0 {
		enclosing = enclosingEntity[0]
	}

	var result []rawExplicitProp
	stored := map[string]string{}   // primitive values, for the visibility rules
	defaults := map[string]string{} // the stored schema's DefaultValue per key
	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		typePointerID := extractBinaryID(propMap["TypePointer"])
		propKey := propTypeKeyMap[typePointerID]
		if propKey == "" {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		if pv := extractString(value["PrimitiveValue"]); pv != "" {
			stored[propKey] = pv
		}
		defaults[propKey] = schemas[typePointerID].Default

		// Check for AttributeRef (attribute binding)
		if attrRef, ok := value["AttributeRef"].(map[string]any); ok && attrRef != nil {
			if attr := extractString(attrRef["Attribute"]); attr != "" {
				described := describeAttr(ctx, attr)
				if root := namedObjectSourceName(value["SourceVariable"]); root != "" && attrRef["EntityRef"] != nil {
					// The same object, with association steps: `$Root/Assoc/Attr`
					// (ako/mxcli#833), as FactoryManagement's
					// ConversationalUI.Span_TextGeneration_SlideIn stores it
					// (ako/mxcli#2107).
					if path := columnAttributeFromRef(ctx, attrRef); strings.Contains(path, "/") {
						described = "$" + root + "/" + path
					}
				} else if param := namedObjectSourceName(value["SourceVariable"]); param != "" && attrRef["EntityRef"] == nil {
					// Read from a page or snippet parameter, `$Param.Attr`, or an
					// enclosing data view, `$dataView1.Attr`. The qualified name
					// re-executes without the SourceVariable and binds against
					// the nearest container — CE7247 (mendixlabs/mxcli#1591,
					// ako/mxcli#2107).
					described = parameterAttributeMDL(param, attr)
				} else if path := columnAttributeFromRef(ctx, attrRef); attrRef["EntityRef"] != nil && strings.Contains(path, "/") {
					// Read over associations from the context object,
					// `Assoc/Attr` — what create page and alter page set store as
					// the final attribute plus its steps (ako/mxcli#2279,
					// #2283). The final attribute alone re-executed against the
					// context entity: another binding, or a refusal
					// (ako/mxcli#2295).
					described = path
				} else if schemas[typePointerID].DataSourceProperty == "" && strings.Contains(enclosing, ".") &&
					!strings.EqualFold(attributeEntity(attr), enclosing) {
					described = attr
				}
				result = append(result, rawExplicitProp{
					Key:   propKey,
					Value: described,
					IsRef: true,
				})
				continue
			}
		}

		// An icon property: its stored Icon element, in the spelling that
		// rebuilds the same element. This path read PrimitiveValue only, so a
		// Studio Pro-authored icon was described as absent and lost on replay.
		if valueTypes[typePointerID] == "Icon" {
			if p, ok := pluggableIconProp(ctx, propKey, value); ok {
				result = append(result, p)
			}
			continue
		}

		// An image property's collection entry, read from Value.Image — the
		// PrimitiveValue read below never sees it.
		if valueTypes[typePointerID] == "Image" {
			if p, ok := pluggableImageProp(ctx, propKey, value); ok {
				result = append(result, p)
			}
			continue
		}

		// A text-template property: its text, plus the `{N}` bindings under the
		// `<Key>Params` companion. An unset or widget-hidden template stores a
		// null or an empty ClientTemplate and yields "", so it emits nothing.
		if text, tt := extractTextTemplateText(ctx, value); text != "" {
			result = append(result, rawExplicitProp{
				Key:       propKey,
				Value:     text,
				ValueType: valueTypes[typePointerID],
				Params:    extractTextTemplateParameters(ctx, tt),
			})
			continue
		}

		// An expression property: its text, quoted. This path had no branch for
		// one, so a stored expression was described as absent — the Calendar's
		// `editable` and `showEventDate` (mendixlabs/mxcli#1578). Only an
		// Expression-typed property is read: a value of another type keeps
		// whatever its PrimitiveValue says below.
		if valueTypes[typePointerID] == "Expression" {
			if expr := extractString(value["Expression"]); expr != "" {
				result = append(result, rawExplicitProp{
					Key:       propKey,
					Value:     expr,
					ValueType: "Expression",
				})
			}
			continue
		}

		// An image property: the collection entry in the value's Image. It is
		// never in PrimitiveValue, where an earlier exec stored the native
		// Image's `imageObject` — mx reads that as no image, so printing it
		// described an image the page does not show (ako/mxcli#2921).
		if valueTypes[typePointerID] == "Image" {
			if img := extractString(value["Image"]); img != "" {
				result = append(result, rawExplicitProp{
					Key:       propKey,
					Value:     img,
					ValueType: "Image",
				})
			}
			continue
		}

		// A file property: it binds only the object in context, stored as an
		// EntityRef to its entity, and is written `file: $currentObject`
		// (ako/mxcli#3106).
		if valueTypes[typePointerID] == "File" {
			if ref, ok := value["EntityRef"].(map[string]any); ok && extractString(ref["Entity"]) != "" {
				result = append(result, rawExplicitProp{
					Key:       propKey,
					Value:     imageObjectVariable,
					ValueType: "File",
					IsRef:     true,
				})
			}
			continue
		}

		// Check for a PrimitiveValue.
		//
		// Booleans used to be dropped here as "common defaults". They are not:
		// a widget's default may be either, the document only stores what the
		// author set, and discarding one made DESCRIBE emit a page whose
		// re-execution silently turned the property off (ledger #104).
		if pv := extractString(value["PrimitiveValue"]); pv != "" {
			result = append(result, rawExplicitProp{
				Key:       propKey,
				Value:     pv,
				ValueType: valueTypes[typePointerID],
			})
		}
	}
	return withoutHiddenDefaults(ctx, extractCustomWidgetID(ctx, w), result, stored, defaults)
}

// withoutHiddenDefaults drops the described properties the widget's own
// editorConfig hides in its stored configuration while they hold their
// default. Such a property says nothing — exec writes a hidden property the
// script leaves out at that same default (hiddenUnnamedProperties) — and
// printing it drew an MDL-WIDGET10 warning on describe's own output: every
// Timeline hides one of its two format enumerations (ako/mxcli#1762).
//
// The rules are the ones `check` evaluates (the project's widget registry), so
// the two cannot disagree about what is hidden. A hidden property holding a
// NON-default value is kept: that widget fails mx check with CE0463, and
// printing the value is what lets `check` say so instead of describe hiding it.
func withoutHiddenDefaults(ctx *ExecContext, widgetID string, props []rawExplicitProp, stored, defaults map[string]string) []rawExplicitProp {
	reg := ctx.GetWidgetRegistry()
	if reg == nil || widgetID == "" || len(props) == 0 {
		return props
	}
	def, ok := reg.GetByWidgetID(widgetID)
	if !ok {
		return props
	}
	hidden := map[string]bool{}
	for _, rule := range visibilityRulesFor(def, reg) {
		if rule.Nested() || rule.HiddenWhen == nil {
			continue
		}
		fires, determinable := rule.Fires(func(c types.WidgetVisibilityCondition) (string, bool) {
			v, ok := stored[c.PropertyKey]
			return v, ok
		})
		if determinable && fires {
			hidden[rule.PropertyKey] = true
		}
	}
	if len(hidden) == 0 {
		return props
	}
	out := props[:0:0]
	for _, p := range props {
		if hidden[p.Key] && !p.IsRef && len(p.Params) == 0 && defaults[p.Key] != "" && p.Value == defaults[p.Key] {
			continue
		}
		out = append(out, p)
	}
	return out
}

// extractImageProperties extracts properties from a pluggable Image CustomWidget.
func extractImageProperties(ctx *ExecContext, w map[string]any, widget *rawWidget) {
	widget.ImageType = extractCustomWidgetPropertyString(ctx, w, "datasource")
	widget.ImageObject = extractCustomWidgetPropertyImage(ctx, w, "imageObject")
	widget.ImageFromObject = extractCustomWidgetPropertyImageBound(ctx, w, "imageObject")
	widget.DefaultImage = extractCustomWidgetPropertyImage(ctx, w, "defaultImageDynamic")
	widget.Icon, widget.IconType, widget.IconCode = extractCustomWidgetPropertyIcon(w, "imageIcon")
	widget.ImageUrl, widget.ImageUrlParams = extractCustomWidgetPropertyTextTemplate(ctx, w, "imageUrl")
	widget.AlternativeText, widget.AlternativeTextParams = extractCustomWidgetPropertyTextTemplate(ctx, w, "alternativeText")
	widget.ImageWidth = extractCustomWidgetPropertyString(ctx, w, "width")
	widget.ImageHeight = extractCustomWidgetPropertyString(ctx, w, "height")
	widget.WidthUnit = extractCustomWidgetPropertyString(ctx, w, "widthUnit")
	widget.HeightUnit = extractCustomWidgetPropertyString(ctx, w, "heightUnit")
	widget.DisplayAs = extractCustomWidgetPropertyString(ctx, w, "displayAs")
	widget.Responsive = extractCustomWidgetPropertyString(ctx, w, "responsive")
	widget.OnClickType = extractCustomWidgetPropertyString(ctx, w, "onClickType")
	widget.Action = extractCustomWidgetPropertyAction(ctx, w, "onClick")
	widget.IconSize = extractCustomWidgetPropertyString(ctx, w, "iconSize")
	// A background image holds widgets in its `content` slot; without these two
	// a rewrite from DESCRIBE deleted them (ako/mxcli#3143).
	widget.IsBackgroundImage = extractCustomWidgetPropertyString(ctx, w, "isBackgroundImage")
	widget.ChildSlots = extractChildSlots(ctx, w, widget.EntityContext)
}

// extractCustomWidgetPropertyTextTemplate extracts the text of a TextTemplate
// property of a CustomWidget, together with the `{N}` parameters bound to it.
//
// The parameters are returned separately rather than folded into the text
// because MDL spells them separately: `imageUrl: '{1}', imageUrlParams: ({1} =
// PictureUrl)` (#575).
func extractCustomWidgetPropertyTextTemplate(ctx *ExecContext, w map[string]any, propertyKey string) (string, []string) {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return "", nil
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		typePointerID := extractBinaryID(propMap["TypePointer"])
		propKey := propTypeKeyMap[typePointerID]
		if propKey != propertyKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		// Extract text from TextTemplate
		if text, tt := extractTextTemplateText(ctx, value); text != "" {
			return text, extractTextTemplateParameters(ctx, tt)
		}
	}
	return "", nil
}

// customWidgetPropertyActionMap returns the raw Forms$*ClientAction map stored on
// a CustomWidget property (e.g. DataGrid2 `onClick`), or nil when unset or a
// NoAction. Unlike extractCustomWidgetPropertyAction (which formats a one-line
// summary), this returns the action map so callers can render it with full
// parameter mappings via renderClientActionMDL — a faithful describe round-trip.
func customWidgetPropertyActionMap(ctx *ExecContext, w map[string]any, propertyKey string) map[string]any {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}
	// DataGrid2/Gallery keep PropertyTypes at the ObjectType level, so use the
	// fallback form (same as the widget-slot readers).
	propTypeKeyMap := buildPropertyTypeKeyMap(w, true)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		if propTypeKeyMap[extractBinaryID(propMap["TypePointer"])] != propertyKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		action, ok := value["Action"].(map[string]any)
		if !ok || action == nil {
			return nil
		}
		// A default/empty action serializes as NoAction — treat it as unset so the
		// describe output stays clean.
		if t := extractString(action["$Type"]); t == "Forms$NoAction" || t == "Pages$NoAction" {
			return nil
		}
		return action
	}
	return nil
}

// customWidgetActionForSource returns the raw Forms$*ClientAction map stored on
// whichever of a widget's action slots MDL addresses as `source` ("OnClick" or
// "OnChange"), or nil when that slot is unset or holds a NoAction.
//
// It exists because the stored key is NOT the MDL name. Mendix's own widgets
// suffix their action slots — a BadgeButton's click slot is `onClickEvent`, a
// HeatMap's is `onClickAction`, a Combobox's change slot is `onChangeEvent` —
// and the writer already accounts for that: actionSourceForKey strips one
// Event/Action suffix before matching, which is the only reason `onClick:` and
// `OnChange:` reach those widgets. Looking the property up by the literal string
// "onClick" found it only on widgets spelled exactly that way, so on the rest
// mxcli wrote an action it could not read back and a describe→exec round-trip
// dropped the wiring (#956).
//
// Resolved through actionSourceForKey rather than a second copy of the rule, so
// the reader cannot drift from the writer again — a key the writer accepts is by
// construction a key this finds.
func customWidgetActionForSource(ctx *ExecContext, w map[string]any, source string) map[string]any {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}
	// DataGrid2/Gallery keep PropertyTypes at the ObjectType level, so use the
	// fallback form (same as the widget-slot readers).
	propTypeKeyMap := buildPropertyTypeKeyMap(w, true)
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		key := propTypeKeyMap[extractBinaryID(propMap["TypePointer"])]
		if key == "" || actionSourceForKey(key) != source {
			continue
		}
		if action := customWidgetPropertyActionMap(ctx, w, key); action != nil {
			return action
		}
	}
	return nil
}

// extractCustomWidgetPropertyAction extracts an action description from a CustomWidget property.
// Returns a formatted string like "call microflow Module.Flow" or "show page Module.Page".
func extractCustomWidgetPropertyAction(ctx *ExecContext, w map[string]any, propertyKey string) string {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return ""
	}

	propTypeKeyMap := buildPropertyTypeKeyMap(w, false)

	props := getBsonArrayElements(obj["Properties"])
	for _, prop := range props {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		typePointerID := extractBinaryID(propMap["TypePointer"])
		propKey := propTypeKeyMap[typePointerID]
		if propKey != propertyKey {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		action, ok := value["Action"].(map[string]any)
		if !ok || action == nil {
			continue
		}
		// The shared client-action renderer reads every stored shape — a page
		// in FormSettings.Form as well as PageSettings.Page, parameters, the
		// `with ( … )` settings. A private switch here looked only in
		// PageSettings, so an Image's show-page click action, stored in
		// FormSettings, described as nothing (ako/mxcli#3010).
		return renderClientActionMDL(ctx, action)
	}
	return ""
}

func (e *Executor) extractCustomWidgetPropertyAssociation(w map[string]any, propertyKey string) string {
	return extractCustomWidgetPropertyAssociation(e.newExecContext(context.Background()), w, propertyKey)
}

// namedCustomWidgetDataSources returns every datasource a pluggable widget's
// properties hold that names something, each with the schema property key it
// was stored under — skipping any that parse to an empty reference.
//
// firstObjectPropertyDataSource is NOT a substitute, and the difference is the
// whole point: it returns as soon as a property's DataSource parses to a
// non-nil value, even one carrying no reference. A File Uploader has such a
// property ahead of its real one, so the caller received an empty datasource,
// discarded it, and described the widget as having none — which is exactly the
// silent drop this exists to prevent (#956).
//
// The empty-reference filter also decides the single-vs-multi question for the
// caller: an unset second datasource parses to no reference and drops out, so a
// widget with one configured source is still described with the generic clause.
//
// A key that cannot be resolved from the widget's PropertyTypes is returned
// EMPTY rather than skipped. Skipping it would lose the datasource entirely,
// which is #956 again — the caller falls back to the unnamed spelling, which is
// the same output as before there was a key to print.
func namedCustomWidgetDataSources(w map[string]any) []rawNamedDataSource {
	obj, ok := w["Object"].(map[string]any)
	if !ok {
		return nil
	}
	propTypeKeyMap := buildPropertyTypeKeyMap(w, true)
	var out []rawNamedDataSource
	for _, prop := range getBsonArrayElements(obj["Properties"]) {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		value, ok := propMap["Value"].(map[string]any)
		if !ok {
			continue
		}
		ds, ok := value["DataSource"].(map[string]any)
		if !ok || ds == nil {
			continue
		}
		// An unsupported datasource is kept too, so the emitter can say it is
		// there: dropping it here was the silent half of mendixlabs/mxcli#1399.
		if result := parseDataSource(withWidgetValueSourceVariable(ds, value)); result != nil && (result.Reference != "" || result.Unsupported != "") {
			out = append(out, rawNamedDataSource{
				Key:        propTypeKeyMap[extractBinaryID(propMap["TypePointer"])],
				DataSource: result,
			})
		}
	}
	return out
}

// parseColumnSlotWidgets reads the widgets stored in one of a DataGrid2 column's
// Widgets-typed slots (`content` or `filter`).
func parseColumnSlotWidgets(ctx *ExecContext, value map[string]any, entityContext string) []rawWidget {
	var out []rawWidget
	for _, w := range getBsonArrayElements(value["Widgets"]) {
		wMap, ok := w.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, parseRawWidget(ctx, wMap, entityContext)...)
	}
	return out
}

// declaresSeveralAuthorableDataSources reports whether a pluggable widget's
// stored schema declares more than one datasource property MDL can set — the
// same count the builder's refuseAmbiguousGenericDataSource makes, read from the
// document instead of the definition.
//
// The two agree because a generated definition (the only kind a widget like the
// File Uploader has) maps every top-level datasource the package declares. A
// LINKED one is not counted: the platform fills it from the containing widget
// and a definition may not map it. A widget with an EMBEDDED definition is not
// counted either: those are hand-written, choose one datasource mapping per
// mode, and so accept the generic clause — a database-mode ComboBox declares
// two datasources and must keep describing as it always has.
func declaresSeveralAuthorableDataSources(w map[string]any) bool {
	widgetType, ok := w["Type"].(map[string]any)
	if !ok {
		return false
	}
	if id, _ := widgetType["WidgetId"].(string); embeddedDefinitionWidgetIDs()[id] {
		return false
	}
	objType, ok := widgetType["ObjectType"].(map[string]any)
	if !ok {
		return false
	}
	n := 0
	for _, pt := range getBsonArrayElements(objType["PropertyTypes"]) {
		ptMap, ok := pt.(map[string]any)
		if !ok {
			continue
		}
		vt, ok := ptMap["ValueType"].(map[string]any)
		if !ok || extractString(vt["Type"]) != "DataSource" {
			continue
		}
		if linked, _ := vt["IsLinked"].(bool); linked {
			continue
		}
		n++
	}
	return n > 1
}

var embeddedDefinitionWidgetIDs = sync.OnceValue(func() map[string]bool {
	ids := map[string]bool{}
	reg, err := NewWidgetRegistry()
	if err != nil {
		return ids
	}
	for _, def := range reg.All() {
		ids[def.WidgetID] = true
	}
	return ids
})
