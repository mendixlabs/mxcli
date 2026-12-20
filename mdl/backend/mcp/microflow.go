// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

const microflowDocType = "Microflows$Microflow"

// CreateMicroflow creates a microflow via ped_create_document.
//
// The executor's object graph (Start/End/activities + sequence flows) is mapped
// onto the PED constructor: each object becomes a /objects entry and each
// SequenceFlow a /flows entry referencing objects by $id(/objects/N). Adding a
// new activity is one case in mapMicroflowAction. Object and action types that
// are not mapped yet are rejected with a clear error (the 130+ Microflows$*
// types are an iterative follow-on). See docs/03-development/PED_MCP_CAPABILITIES.md.
//
// Against a skeleton constructor (Studio Pro 11.14) the create carries only the
// canvas — positions, captions, flows, parameters, return type — and each
// object's behaviour (action, return value, split condition, loop source) is set
// by one ped_update_document right after; see adaptMicroflowSkeleton.
func (b *Backend) CreateMicroflow(mf *microflows.Microflow) error {
	moduleName, folderPath, err := b.resolveDocContainer(mf.ContainerID)
	if err != nil {
		return fmt.Errorf("resolve container for microflow %q: %w", mf.Name, err)
	}
	content, err := b.buildFlowDocContent("microflow", mf.Name, mf.Parameters, mf.ObjectCollection, mf.ReturnType)
	if err != nil {
		return err
	}
	content["returnVariableName"] = mf.ReturnVariableName
	var ops []pedOpEntry
	if b.microflowConstructorTakesSkeleton() {
		ops = adaptMicroflowSkeleton(content)
	} else if containsNote(content) {
		// The full constructor's flows carry no $Type, so a note's line could
		// only be read as a SequenceFlow — an execution edge out of the note.
		return fmt.Errorf("microflow %q has a note, which Studio Pro's MCP API takes only from the microflow constructor 11.14 introduced; this Studio Pro has the older one — remove the note or run without --mcp", mf.Name)
	}
	if err := b.ensureSchema(microflowDocType); err != nil {
		return err
	}
	if err := b.pedCreateDocument(moduleName, microflowDocType, mf.Name, content, folderPath); err != nil {
		return err
	}
	if mf.ID == "" {
		mf.ID = model.ID("mcp~mf~" + moduleName + "~" + mf.Name)
	}
	b.sessionMicroflows = append(b.sessionMicroflows, mf)
	qn := moduleName + "." + mf.Name
	if len(ops) > 0 {
		if err := b.pedUpdateDoc(microflowDocType, qn, ops...); err != nil {
			return fmt.Errorf("microflow %s was created, but setting its activities failed (the document is left in Studio Pro): %w", qn, err)
		}
	}
	return b.pedCheckDocument(microflowDocType, qn)
}

// microflowConstructorTakesSkeleton reports whether the connected server's
// Microflows$Microflow constructor is the skeleton shape. Studio Pro 11.14's is,
// and rejects the older shape outright — measured live: `"/flows/0/$Type":"Expected
// an element with $Type property."` and `"/returnType":"Expected one of [Void, …],
// got {"type":"Void"}"`, so every microflow create over MCP failed.
//
// The same constructor also stopped taking anything but the canvas: its object
// constructors declare only x/y (and a caption or loopType), and a create that
// still sends relativeMiddlePoint, action or returnValue is ACCEPTED with those
// silently dropped — measured: positions read back 0,0, `"action":null` ("No action
// defined"), empty return value. So the flag selects the whole two-phase write, not
// just the two rejected keys. Which release changed it is not established, and
// serverInfo.version is frozen at 1.0.0, so the shape is read off the live
// constructor schema (returnTypeEntity appears with it); the probe doubles as the
// schema fetch PED asks for before a create.
func (b *Backend) microflowConstructorTakesSkeleton() bool {
	if b.microflowCtorSkeleton != nil {
		return *b.microflowCtorSkeleton
	}
	takes := false
	if b.client != nil {
		res, err := b.client.CallTool("ped_get_schema", map[string]any{"elementTypes": []string{microflowDocType}})
		if err == nil && res != nil && !res.IsError {
			takes = strings.Contains(res.Text, "returnTypeEntity?: Reference<'DomainModels$Entity'")
			if b.schemaFetched == nil {
				b.schemaFetched = map[string]bool{}
			}
			b.schemaFetched[microflowDocType] = true
		}
	}
	b.microflowCtorSkeleton = &takes
	return takes
}

// adaptMicroflowSkeleton rewrites content built by buildFlowDocContent into the
// skeleton constructor's shape, in place, and returns the ped_update_document
// operations that set what the constructor no longer takes:
//
//   - leading parameter objects move to `parameters` (they still occupy the first
//     stored object slots), so flow references $id(/objects/N) shift down by the
//     parameter count while stored paths keep N;
//   - relativeMiddlePoint becomes x/y;
//   - action, returnValue, the split condition and the loop source become `set`
//     operations on the stored document (/objectCollection/objects/N/…, nesting
//     through a loop's objectCollection);
//   - each sequence flow gets its $Type (a note's line already has one), the
//     return type flattens to an enum plus
//     returnTypeEntity/returnTypeEnumeration, and returnVariableName becomes an
//     operation.
func adaptMicroflowSkeleton(content map[string]any) []pedOpEntry {
	var ops []pedOpEntry
	set := func(path string, v any) {
		ops = append(ops, pedOpEntry{Path: path, Operation: pedOperation{Type: "set", Value: v}})
	}

	objects, _ := content["objects"].([]any)
	params := make([]any, 0)
	for len(objects) > 0 {
		po, _ := objects[0].(map[string]any)
		if po["$Type"] != "Microflows$MicroflowParameterObject" {
			break
		}
		skeletonPosition(po)
		params = append(params, po)
		objects = objects[1:]
	}
	for i, o := range objects {
		if m, ok := o.(map[string]any); ok {
			skeletonObject(m, fmt.Sprintf("/objectCollection/objects/%d", len(params)+i), set)
		}
	}
	content["objects"] = objects
	if len(params) > 0 {
		content["parameters"] = params
	}

	flows, _ := content["flows"].([]any)
	for _, f := range flows {
		fm, ok := f.(map[string]any)
		if !ok {
			continue
		}
		if _, typed := fm["$Type"]; !typed {
			fm["$Type"] = "Microflows$SequenceFlow"
		}
		for _, k := range []string{"originId", "destinationId", "origin", "destination"} {
			if ref, ok := fm[k].(string); ok {
				fm[k] = shiftObjectRef(ref, len(params))
			}
		}
	}

	if rt, ok := content["returnType"].(map[string]any); ok {
		content["returnType"] = rt["type"]
		if e, ok := rt["entity"]; ok {
			content["returnTypeEntity"] = e
		}
		if e, ok := rt["enumeration"]; ok {
			content["returnTypeEnumeration"] = e
		}
	}
	if rvn, ok := content["returnVariableName"]; ok {
		delete(content, "returnVariableName")
		if s, _ := rvn.(string); s != "" {
			set("/returnVariableName", s)
		}
	}
	return ops
}

// skeletonObject strips one mapped canvas object (and its loop body) down to the
// skeleton constructor's properties, emitting a set operation at docPath for each
// behavioural property it removes.
func skeletonObject(m map[string]any, docPath string, set func(string, any)) {
	skeletonPosition(m)
	if a, ok := m["action"]; ok {
		delete(m, "action")
		set(docPath+"/action", a)
	}
	if rv, ok := m["returnValue"]; ok {
		delete(m, "returnValue")
		set(docPath+"/returnValue", rv)
	}
	if c, ok := m["expressionSplitCondition"]; ok {
		delete(m, "expressionSplitCondition")
		set(docPath+"/splitCondition", map[string]any{"$Type": "Microflows$ExpressionSplitCondition", "expression": c})
	}
	if src, ok := m["iterableListSource"].(map[string]any); ok {
		delete(m, "iterableListSource")
		m["loopType"] = "ForEach"
		set(docPath+"/loopSource", map[string]any{
			"$Type":            "Microflows$IterableList",
			"listVariableName": src["listVariableName"],
			"variableName":     src["iteratorVariableName"],
		})
	}
	if src, ok := m["whileLoopSource"].(map[string]any); ok {
		delete(m, "whileLoopSource")
		m["loopType"] = "While"
		set(docPath+"/loopSource", map[string]any{
			"$Type":           "Microflows$WhileLoopCondition",
			"whileExpression": src["condition"],
			"caption":         "",
		})
	}
	if body, ok := m["objects"].([]any); ok {
		for j, bo := range body {
			if bm, ok := bo.(map[string]any); ok {
				skeletonObject(bm, fmt.Sprintf("%s/objectCollection/objects/%d", docPath, j), set)
			}
		}
	}
}

// skeletonPosition replaces relativeMiddlePoint with the constructor's x/y.
func skeletonPosition(m map[string]any) {
	if p, ok := m["relativeMiddlePoint"].(map[string]int); ok {
		delete(m, "relativeMiddlePoint")
		m["x"], m["y"] = p["x"], p["y"]
	}
}

// shiftObjectRef lowers the top-level index of a $id(/objects/N…) reference by
// shift — the parameter objects that moved out of `objects`.
func shiftObjectRef(ref string, shift int) string {
	const prefix = "$id(/objects/"
	if shift == 0 || !strings.HasPrefix(ref, prefix) {
		return ref
	}
	rest := ref[len(prefix):]
	end := strings.IndexFunc(rest, func(r rune) bool { return r < '0' || r > '9' })
	if end <= 0 {
		return ref
	}
	n, err := strconv.Atoi(rest[:end])
	if err != nil || n < shift {
		return ref
	}
	return prefix + strconv.Itoa(n-shift) + rest[end:]
}

// buildFlowDocContent maps a microflow body — parameters as the leading canvas
// objects, the flow object tree, the sequence flows, and the return type — onto PED
// content. The caller adds doc-type-specific fields (returnVariableName) and picks
// the document type. kind labels errors. (Nanoflows share this body shape but can't
// be created over MCP — PED rejects the Microflows$Nanoflow doc type — so this has
// the single microflow caller today; see nanoflow.go.)
func (b *Backend) buildFlowDocContent(kind, name string, params []*microflows.MicroflowParameter, oc *microflows.MicroflowObjectCollection, returnType microflows.DataType) (map[string]any, error) {
	// Parameters occupy the first object slots (canvas objects that take part in no
	// flow); the executor's flow objects follow.
	objects := make([]any, 0, len(params)+2)
	for i, p := range params {
		typeName, entity, enumeration, err := mfDataType(p.Type)
		if err != nil {
			return nil, fmt.Errorf("%s %q parameter %q: %w", kind, name, p.Name, err)
		}
		po := map[string]any{
			"$Type":               "Microflows$MicroflowParameterObject",
			"name":                p.Name,
			"type":                typeName,
			"relativeMiddlePoint": map[string]int{"x": microflows.DerivedParameterPosition(i, params).X, "y": microflows.DerivedParameterPosition(i, params).Y},
		}
		if entity != "" {
			po["entity"] = entity
		}
		if enumeration != "" {
			po["enumeration"] = enumeration
		}
		objects = append(objects, po)
	}
	paramCount := len(objects)

	// Map the flow objects (Start/End/activities) and remember each object's index
	// so SequenceFlows can reference it by $id(/objects/N). idPath maps each
	// object's ID to its JSON-pointer path. Loop bodies nest, so a body object's
	// path is /objects/N/objects/M; flows (all at the top level, even loop-body
	// flows) reference objects by these paths.
	idPath := map[model.ID]string{}
	if oc != nil {
		for i, o := range oc.Objects {
			path := fmt.Sprintf("/objects/%d", paramCount+i)
			pedObj, err := b.mapObjectTree(o, path, idPath)
			if err != nil {
				return nil, fmt.Errorf("%s %q: %w", kind, name, err)
			}
			objects = append(objects, pedObj)
		}
	}

	flows := make([]any, 0)
	if oc != nil {
		for _, f := range oc.Flows {
			op, ok1 := idPath[f.OriginID]
			dp, ok2 := idPath[f.DestinationID]
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("%s %q: a sequence flow references an object that is not supported yet", kind, name)
			}
			if f.IsErrorHandler {
				// PED's SequenceFlow has no property marking an error-handler
				// flow, so this edge would be written as an ordinary one — a
				// second normal exit from the activity (mendixlabs/mxcli#698).
				return nil, fmt.Errorf("%s %q: an error handler flow cannot be authored over MCP (Studio Pro's PED API has no error-handler flow) — run without --mcp", kind, name)
			}
			pf := map[string]any{
				"originId":      fmt.Sprintf("$id(%s)", op),
				"destinationId": fmt.Sprintf("$id(%s)", dp),
			}
			setPEDSides(pf, f)
			cv, err := mapCaseValue(f.CaseValue)
			if err != nil {
				return nil, fmt.Errorf("%s %q: %w", kind, name, err)
			}
			if cv != nil {
				pf["caseValue"] = cv
			}
			flows = append(flows, pf)
		}
		// A note's line shares the flows list, after the sequence flows, as the
		// stored document has it.
		for _, af := range oc.AnnotationFlows {
			op, ok1 := idPath[af.OriginID]
			dp, ok2 := idPath[af.DestinationID]
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("%s %q: a note is attached to an object that is not supported yet", kind, name)
			}
			flows = append(flows, pedAnnotationFlow(af, fmt.Sprintf("$id(%s)", op), fmt.Sprintf("$id(%s)", dp)))
		}
	}

	returnTypeName, rtEntity, rtEnum, err := mfDataType(returnType)
	if err != nil {
		return nil, fmt.Errorf("%s %q return type: %w", kind, name, err)
	}
	rt := map[string]any{"type": returnTypeName}
	if rtEntity != "" {
		rt["entity"] = rtEntity
	}
	if rtEnum != "" {
		rt["enumeration"] = rtEnum
	}

	return map[string]any{"name": name, "objects": objects, "flows": flows, "returnType": rt}, nil
}

// ListMicroflows returns microflows from the local reader merged with those
// created over MCP this session (session entries take precedence by
// module+name) — for duplicate detection and create-then-reference in one run.
func (b *Backend) ListMicroflows() ([]*microflows.Microflow, error) {
	local, err := b.reader.ListMicroflows()
	if err != nil {
		return nil, err
	}
	if len(b.sessionMicroflows) == 0 {
		return local, nil
	}
	seen := make(map[string]bool, len(b.sessionMicroflows))
	out := make([]*microflows.Microflow, 0, len(local)+len(b.sessionMicroflows))
	for _, m := range b.sessionMicroflows {
		seen[mfKey(m)] = true
		out = append(out, m)
	}
	for _, m := range local {
		if !seen[mfKey(m)] {
			out = append(out, m)
		}
	}
	return out, nil
}

// DeleteMicroflow drops a microflow via deleteDocument: ped_delete_document
// (Studio Pro 11.16+).
func (b *Backend) DeleteMicroflow(id model.ID) error {
	mf, err := b.GetMicroflow(id)
	if err != nil {
		return fmt.Errorf("resolve microflow %s for DROP: %w", id, err)
	}
	modName, err := b.moduleNameForContainer(mf.ContainerID)
	if err != nil {
		return fmt.Errorf("resolve module for microflow %q: %w", mf.Name, err)
	}
	return b.deleteDocument(microflowDocType, modName, mf.Name)
}

// GetMicroflow resolves by ID, preferring session-created microflows.
func (b *Backend) GetMicroflow(id model.ID) (*microflows.Microflow, error) {
	for _, m := range b.sessionMicroflows {
		if m.ID == id {
			return m, nil
		}
	}
	return b.reader.GetMicroflow(id)
}

func mfKey(m *microflows.Microflow) string {
	return string(m.ContainerID) + "." + m.Name
}

// Nanoflow reads/writes live in nanoflow.go (they reuse buildFlowDocContent).
func (b *Backend) IsRule(qualifiedName string) (bool, error) { return b.reader.IsRule(qualifiedName) }

// Rule reads delegate to the local reader, like nanoflow reads: MDL cannot yet
// author a rule over MCP, so there is nothing session-local to merge.
func (b *Backend) ListRules() ([]*microflows.Rule, error) { return b.reader.ListRules() }

func (b *Backend) GetRule(id model.ID) (*microflows.Rule, error) { return b.reader.GetRule(id) }

// Testflow reads delegate to the local reader, as rule reads do; Studio Pro's
// Model API has no testflow verb, so authoring one stays unsupported (the
// generated unsupportedBackend refuses it).
func (b *Backend) ListTestflows() ([]*microflows.Testflow, error) { return b.reader.ListTestflows() }

func (b *Backend) GetTestflow(id model.ID) (*microflows.Testflow, error) {
	return b.reader.GetTestflow(id)
}

// Rule authoring is not available over MCP — Studio Pro's Model API has no rule
// verb, so there is nothing to delegate to.
func (b *Backend) CreateRule(*microflows.Rule) error {
	return errUnsupported("CreateRule")
}
func (b *Backend) UpdateRule(*microflows.Rule) error {
	return errUnsupported("UpdateRule")
}
func (b *Backend) DeleteRule(model.ID) error {
	return errUnsupported("DeleteRule")
}
func (b *Backend) MoveRule(*microflows.Rule) error {
	return errUnsupported("MoveRule")
}

// pedMiddlePoint converts an executor object position to a PED relativeMiddlePoint.
// The executor's layout engine already computes these coordinates (the same
// value the MPR writer serializes as RelativeMiddlePoint), so reusing them makes
// the MCP-authored canvas match the file-written one. Loop-body positions are
// relative to their loop container, which is exactly what PED expects for
// nested objects.
func pedMiddlePoint(pt model.Point) map[string]int {
	return map[string]int{"x": pt.X, "y": pt.Y}
}

var pedSides = []string{"Top", "Right", "Bottom", "Left"}

// setPEDSides names a sequence flow's connection sides on its PED constructor.
// Left out, Studio Pro draws every flow right -> left (measured on
// 11.15.0-rc.4), whatever the builder or @anchor chose.
func setPEDSides(v map[string]any, f *microflows.SequenceFlow) {
	if f.OriginConnectionIndex >= 0 && f.OriginConnectionIndex < 4 {
		v["originConnectionSide"] = pedSides[f.OriginConnectionIndex]
	}
	if f.DestinationConnectionIndex >= 0 && f.DestinationConnectionIndex < 4 {
		v["destinationConnectionSide"] = pedSides[f.DestinationConnectionIndex]
	}
}

// pedAnnotationFlow maps a note's line onto PED's Microflows$AnnotationFlow.
// Unlike a SequenceFlow it is an element, not a constructor: its ends are
// origin/destination (not originId/destinationId) and its sides are the
// required connection indexes themselves.
func pedAnnotationFlow(af *microflows.AnnotationFlow, origin, destination string) map[string]any {
	sides := af.SidesOrDefault()
	return map[string]any{
		"$Type":                      "Microflows$AnnotationFlow",
		"origin":                     origin,
		"destination":                destination,
		"originConnectionIndex":      sides.Origin,
		"destinationConnectionIndex": sides.Destination,
	}
}

// containsNote reports whether mapped content has a note anywhere on its
// canvas, loop bodies included.
func containsNote(content map[string]any) bool {
	var walk func(objs []any) bool
	walk = func(objs []any) bool {
		for _, o := range objs {
			m, _ := o.(map[string]any)
			if m["$Type"] == "Microflows$Annotation" {
				return true
			}
			if body, ok := m["objects"].([]any); ok && walk(body) {
				return true
			}
		}
		return false
	}
	objects, _ := content["objects"].([]any)
	return walk(objects)
}

// mapObjectTree maps one executor microflow object onto a PED /objects entry,
// registering its path in idPath and recursing into loop bodies (whose objects
// nest at <path>/objects/M). Positions come from the executor's layout engine.
// Unmapped object types are rejected.
func (b *Backend) mapObjectTree(o microflows.MicroflowObject, path string, idPath map[model.ID]string) (map[string]any, error) {
	idPath[o.GetID()] = path
	pos := pedMiddlePoint(o.GetPosition())
	switch obj := o.(type) {
	case *microflows.StartEvent:
		return map[string]any{
			"$Type":               "Microflows$StartEvent",
			"relativeMiddlePoint": pos,
		}, nil
	case *microflows.EndEvent:
		m := map[string]any{
			"$Type":               "Microflows$EndEvent",
			"relativeMiddlePoint": pos,
		}
		if obj.ReturnValue != "" {
			m["returnValue"] = obj.ReturnValue
		}
		return m, nil
	case *microflows.ActionActivity:
		action, err := mapMicroflowAction(obj.Action)
		if err != nil {
			return nil, err
		}
		if err := carryErrorHandlingType(obj.Action, action); err != nil {
			return nil, err
		}
		return map[string]any{
			"$Type":               "Microflows$ActionActivity",
			"relativeMiddlePoint": pos,
			"action":              action,
		}, nil
	case *microflows.ExclusiveSplit:
		m := map[string]any{
			"$Type":               "Microflows$ExclusiveSplit",
			"relativeMiddlePoint": pos,
		}
		switch c := obj.SplitCondition.(type) {
		case *microflows.ExpressionSplitCondition:
			m["expressionSplitCondition"] = c.Expression
		case microflows.ExpressionSplitCondition:
			m["expressionSplitCondition"] = c.Expression
		default:
			return nil, fmt.Errorf("exclusive split: only expression conditions are supported yet (got %T)", obj.SplitCondition)
		}
		if obj.Caption != "" {
			m["caption"] = obj.Caption
		}
		return m, nil
	case *microflows.ExclusiveMerge:
		return map[string]any{
			"$Type":               "Microflows$ExclusiveMerge",
			"relativeMiddlePoint": pos,
		}, nil
	case *microflows.BreakEvent:
		return map[string]any{
			"$Type":               "Microflows$BreakEvent",
			"relativeMiddlePoint": pos,
		}, nil
	case *microflows.ContinueEvent:
		return map[string]any{
			"$Type":               "Microflows$ContinueEvent",
			"relativeMiddlePoint": pos,
		}, nil
	case *microflows.LoopedActivity:
		m := map[string]any{
			"$Type":               "Microflows$LoopedActivity",
			"relativeMiddlePoint": pos,
		}
		// The loop container must be large enough to hold its (loop-relative)
		// body objects; reuse the executor's computed size.
		if obj.Size.Width > 0 && obj.Size.Height > 0 {
			m["size"] = map[string]int{"width": obj.Size.Width, "height": obj.Size.Height}
		}
		switch src := obj.LoopSource.(type) {
		case *microflows.IterableList:
			m["iterableListSource"] = map[string]any{
				"listVariableName":     src.ListVariableName,
				"iteratorVariableName": src.VariableName,
			}
		case *microflows.WhileLoopCondition:
			m["whileLoopSource"] = map[string]any{"condition": src.WhileExpression}
		default:
			return nil, fmt.Errorf("loop: unsupported loop source %T", obj.LoopSource)
		}
		// Body objects nest under <path>/objects/M. Their flows are already at
		// the microflow top level (the executor lifts them there), so we only
		// map objects here and register their nested paths.
		body := make([]any, 0)
		if obj.ObjectCollection != nil {
			for j, bo := range obj.ObjectCollection.Objects {
				bp := fmt.Sprintf("%s/objects/%d", path, j)
				pedBody, err := b.mapObjectTree(bo, bp, idPath)
				if err != nil {
					return nil, err
				}
				body = append(body, pedBody)
			}
		}
		m["objects"] = body
		return m, nil
	case *microflows.Annotation:
		m := map[string]any{
			"$Type":               "Microflows$Annotation",
			"relativeMiddlePoint": pos,
			"caption":             obj.Caption,
		}
		if obj.Size.Width > 0 && obj.Size.Height > 0 {
			m["size"] = map[string]int{"width": obj.Size.Width, "height": obj.Size.Height}
		}
		return m, nil
	default:
		return nil, fmt.Errorf("microflow object type %T is not yet supported by the MCP backend", o)
	}
}

// mapMicroflowAction maps one microflow action onto its PED action element.
// Add a case here to support a new activity type.
func mapMicroflowAction(a microflows.MicroflowAction) (map[string]any, error) {
	switch act := a.(type) {
	case *microflows.CreateVariableAction:
		varType, err := mfVariableType(act.DataType)
		if err != nil {
			return nil, fmt.Errorf("create variable %q: %w", act.VariableName, err)
		}
		m := map[string]any{
			"$Type":        "Microflows$CreateVariableAction",
			"variableName": act.VariableName,
			"variableType": varType,
		}
		if act.InitialValue != "" {
			m["initialValue"] = act.InitialValue
		}
		return m, nil
	case *microflows.ChangeVariableAction:
		return map[string]any{
			"$Type":              "Microflows$ChangeVariableAction",
			"changeVariableName": act.VariableName,
			"value":              act.Value,
		}, nil
	case *microflows.ShowMessageAction:
		messageType := string(act.Type)
		if messageType == "" {
			messageType = "Information"
		}
		return map[string]any{
			"$Type": "Microflows$ShowMessageAction",
			"type":  messageType,
			// ShowMessage's template is an inline object (no $Type).
			"template": mfStringTemplate("", act.Template, act.TemplateParameters),
		}, nil
	case *microflows.CreateObjectAction:
		if act.EntityQualifiedName == "" {
			return nil, fmt.Errorf("create object: missing entity")
		}
		m := map[string]any{
			"$Type":  "Microflows$CreateObjectAction",
			"entity": act.EntityQualifiedName,
			"commit": mfCommitType(act.Commit),
		}
		if act.OutputVariable != "" {
			m["outputVariableName"] = act.OutputVariable
		}
		if len(act.InitialMembers) > 0 {
			m["items"] = mapMemberChanges(act.InitialMembers)
		}
		return m, nil
	case *microflows.ChangeObjectAction:
		m := map[string]any{
			"$Type":              "Microflows$ChangeObjectAction",
			"changeVariableName": act.ChangeVariable,
			"commit":             mfCommitType(act.Commit),
			"refreshInClient":    act.RefreshInClient,
		}
		if len(act.Changes) > 0 {
			m["items"] = mapMemberChanges(act.Changes)
		}
		return m, nil
	case *microflows.CommitObjectsAction:
		return map[string]any{
			"$Type":              "Microflows$CommitAction",
			"commitVariableName": act.CommitVariable,
			"withEvents":         act.WithEvents,
			"refreshInClient":    act.RefreshInClient,
		}, nil
	case *microflows.DeleteObjectAction:
		return map[string]any{
			"$Type":              "Microflows$DeleteAction",
			"deleteVariableName": act.DeleteVariable,
			"refreshInClient":    act.RefreshInClient,
		}, nil
	case *microflows.RollbackObjectAction:
		return map[string]any{
			"$Type":                "Microflows$RollbackAction",
			"rollbackVariableName": act.RollbackVariable,
			"refreshInClient":      act.RefreshInClient,
		}, nil
	case *microflows.CreateListAction:
		if act.EntityQualifiedName == "" {
			return nil, fmt.Errorf("create list: missing entity")
		}
		return map[string]any{
			"$Type":              "Microflows$CreateListAction",
			"entity":             act.EntityQualifiedName,
			"outputVariableName": act.OutputVariable,
		}, nil
	case *microflows.ChangeListAction:
		m := map[string]any{
			"$Type":              "Microflows$ChangeListAction",
			"changeVariableName": act.ChangeVariable,
			"type":               string(act.Type),
		}
		if act.Value != "" {
			m["value"] = act.Value
		}
		return m, nil
	case *microflows.AggregateListAction:
		m := map[string]any{
			"$Type":              "Microflows$AggregateListAction",
			"inputVariableName":  act.InputVariable,
			"outputVariableName": act.OutputVariable,
			"function":           string(act.Function),
		}
		// Count needs neither; Sum/Average/Min/Max need an attribute or an
		// expression to aggregate over.
		if act.UseExpression && act.Expression != "" {
			m["expression"] = act.Expression
		} else if act.AttributeQualifiedName != "" {
			m["attribute"] = act.AttributeQualifiedName
		}
		return m, nil
	case *microflows.ListOperationAction:
		op, err := mapListOperation(act.Operation)
		if err != nil {
			return nil, err
		}
		m := map[string]any{"$Type": "Microflows$ListOperationAction", "operation": op}
		if act.OutputVariable != "" {
			m["outputVariableName"] = act.OutputVariable
		}
		return m, nil
	case *microflows.DownloadFileAction:
		return map[string]any{
			"$Type":                    "Microflows$DownloadFileAction",
			"fileDocumentVariableName": act.FileDocument,
			"showFileInBrowser":        act.ShowInBrowser,
		}, nil
	case *microflows.ClosePageAction:
		n := act.NumberOfPages
		if n <= 0 {
			n = 1
		}
		return map[string]any{
			"$Type":                "Microflows$CloseFormAction",
			"numberOfPagesToClose": fmt.Sprintf("%d", n),
		}, nil
	case *microflows.ValidationFeedbackAction:
		m := map[string]any{
			"$Type":              "Microflows$ValidationFeedbackAction",
			"objectVariableName": act.ObjectVariable,
			"feedbackTemplate":   mfStringTemplate("Microflows$TextTemplate", act.Template, act.TemplateParameters),
		}
		if act.AttributeName != "" {
			m["attribute"] = act.AttributeName
		}
		if act.AssociationName != "" {
			m["association"] = act.AssociationName
		}
		return m, nil
	case *microflows.ShowPageAction:
		return nil, fmt.Errorf("show page is not supported by the MCP backend — PED's ShowPageAction constructor does not expose the target page (pages are handled by the pg_* tools, not PED)")
	case *microflows.ShowHomePageAction:
		return map[string]any{"$Type": "Microflows$ShowHomePageAction"}, nil
	case *microflows.NanoflowCallAction:
		if act.NanoflowCall == nil || act.NanoflowCall.Nanoflow == "" {
			return nil, fmt.Errorf("call nanoflow: missing target nanoflow")
		}
		mappings := make([]any, 0, len(act.NanoflowCall.ParameterMappings))
		for _, pm := range act.NanoflowCall.ParameterMappings {
			mappings = append(mappings, map[string]any{
				"$Type":     "Microflows$NanoflowCallParameterMapping",
				"parameter": pm.Parameter,
				"argument":  pm.Argument,
			})
		}
		call := map[string]any{"$Type": "Microflows$NanoflowCall", "nanoflow": act.NanoflowCall.Nanoflow}
		if len(mappings) > 0 {
			call["parameterMappings"] = mappings
		}
		m := map[string]any{
			"$Type":             "Microflows$NanoflowCallAction",
			"nanoflowCall":      call,
			"useReturnVariable": act.UseReturnVariable,
		}
		if act.OutputVariableName != "" {
			m["outputVariableName"] = act.OutputVariableName
		}
		return m, nil
	case *microflows.JavaActionCallAction:
		if act.JavaAction == "" {
			return nil, fmt.Errorf("call java action: missing target java action")
		}
		mappings := make([]any, 0, len(act.ParameterMappings))
		for _, pm := range act.ParameterMappings {
			pv, err := mapCodeActionParameterValue(pm.Value)
			if err != nil {
				return nil, err
			}
			mappings = append(mappings, map[string]any{
				"$Type":          "Microflows$JavaActionParameterMapping",
				"parameter":      pm.Parameter,
				"parameterValue": pv,
			})
		}
		m := map[string]any{
			"$Type":             "Microflows$JavaActionCallAction",
			"javaAction":        act.JavaAction,
			"useReturnVariable": act.UseReturnVariable,
		}
		if len(mappings) > 0 {
			m["parameterMappings"] = mappings
		}
		if act.ResultVariableName != "" {
			m["outputVariableName"] = act.ResultVariableName
		}
		return m, nil
	case *microflows.JavaScriptActionCallAction:
		if act.JavaScriptAction == "" {
			return nil, fmt.Errorf("call javascript action: missing target javascript action")
		}
		mappings := make([]any, 0, len(act.ParameterMappings))
		for _, pm := range act.ParameterMappings {
			pv, err := mapCodeActionParameterValue(pm.Value)
			if err != nil {
				return nil, err
			}
			mappings = append(mappings, map[string]any{
				"$Type":          "Microflows$JavaScriptActionParameterMapping",
				"parameter":      pm.Parameter,
				"parameterValue": pv,
			})
		}
		m := map[string]any{
			"$Type":             "Microflows$JavaScriptActionCallAction",
			"javaScriptAction":  act.JavaScriptAction,
			"useReturnVariable": act.UseReturnVariable,
		}
		if len(mappings) > 0 {
			m["parameterMappings"] = mappings
		}
		if act.OutputVariableName != "" {
			m["outputVariableName"] = act.OutputVariableName
		}
		return m, nil
	case *microflows.MicroflowCallAction:
		if act.MicroflowCall == nil || act.MicroflowCall.Microflow == "" {
			return nil, fmt.Errorf("call microflow: missing target microflow")
		}
		mappings := make([]any, 0, len(act.MicroflowCall.ParameterMappings))
		for _, pm := range act.MicroflowCall.ParameterMappings {
			mappings = append(mappings, map[string]any{
				"$Type":     "Microflows$MicroflowCallParameterMapping",
				"parameter": pm.Parameter,
				"argument":  pm.Argument,
			})
		}
		call := map[string]any{
			"$Type":     "Microflows$MicroflowCall",
			"microflow": act.MicroflowCall.Microflow,
		}
		if len(mappings) > 0 {
			call["parameterMappings"] = mappings
		}
		m := map[string]any{
			"$Type":             "Microflows$MicroflowCallAction",
			"microflowCall":     call,
			"useReturnVariable": act.UseReturnVariable,
		}
		if act.ResultVariableName != "" {
			m["outputVariableName"] = act.ResultVariableName
		}
		return m, nil
	case *microflows.RetrieveAction:
		m := map[string]any{"$Type": "Microflows$RetrieveAction"}
		if act.OutputVariable != "" {
			m["outputVariableName"] = act.OutputVariable
		}
		switch src := act.Source.(type) {
		case *microflows.AssociationRetrieveSource:
			m["byAssociation"] = map[string]any{
				"startVariableName": src.StartVariable,
				"association":       src.AssociationQualifiedName,
			}
		case *microflows.DatabaseRetrieveSource:
			if len(src.Sorting) > 0 {
				return nil, fmt.Errorf("retrieve: sorting is not yet supported by the MCP backend")
			}
			if src.Range != nil && src.Range.RangeType == microflows.RangeTypeCustom {
				return nil, fmt.Errorf("retrieve: custom range (offset/limit) is not yet supported by the MCP backend")
			}
			q := map[string]any{"entity": src.EntityQualifiedName}
			if src.XPathConstraint != "" {
				q["xPathConstraint"] = src.XPathConstraint
			}
			if src.Range != nil && src.Range.RangeType == microflows.RangeTypeFirst {
				q["takeOnlyFirst"] = true
			}
			m["byDatabaseQuery"] = q
		default:
			return nil, fmt.Errorf("retrieve: unsupported source %T", act.Source)
		}
		return m, nil
	case *microflows.LogMessageAction:
		level := string(act.LogLevel)
		if level == "" {
			level = "Info"
		}
		m := map[string]any{
			"$Type": "Microflows$LogMessageAction",
			"level": level,
			// LogMessage's messageTemplate is a StringTemplate element ($Type required).
			"messageTemplate": mfStringTemplate("Microflows$StringTemplate", act.MessageTemplate, act.TemplateParameters),
		}
		if act.LogNodeName != "" {
			m["node"] = act.LogNodeName
		}
		// The Model SDK's name for "Include latest stack trace"; false is the
		// default, so it is sent only when ticked (mendixlabs/mxcli#1543).
		if act.IncludeLastStackTrace {
			m["includeLatestStackTrace"] = true
		}
		return m, nil
	case *microflows.NotifyWorkflowAction:
		// ped_get_schema, Studio Pro 11.14: workflowVariable, outputVariableName and
		// notifyTarget, whose reference is a qualified name under `activity` — or
		// `boundaryEvent` for a boundary-event target.
		m := map[string]any{
			"$Type":              "Microflows$NotifyWorkflowAction",
			"workflowVariable":   act.WorkflowVariable,
			"outputVariableName": act.OutputVariableName,
		}
		if act.ErrorHandlingType != "" {
			m["errorHandlingType"] = string(act.ErrorHandlingType)
		}
		if t := act.Target; t != nil {
			key := "activity"
			if t.Key() == "BoundaryEvent" {
				key = "boundaryEvent"
			}
			m["notifyTarget"] = map[string]any{"$Type": t.TypeName, key: t.Name}
		}
		return m, nil
	default:
		return nil, fmt.Errorf("microflow action %T is not yet supported by the MCP backend", a)
	}
}

// mapCodeActionParameterValue maps a Java-action parameter value onto its PED
// element. Basic (expression) and entity-type values are supported; other code
// value kinds are rejected.
func mapCodeActionParameterValue(v microflows.CodeActionParameterValue) (map[string]any, error) {
	switch cv := v.(type) {
	case *microflows.BasicCodeActionParameterValue:
		return map[string]any{"$Type": "Microflows$BasicCodeActionParameterValue", "argument": cv.Argument}, nil
	case microflows.BasicCodeActionParameterValue:
		return map[string]any{"$Type": "Microflows$BasicCodeActionParameterValue", "argument": cv.Argument}, nil
	case *microflows.EntityTypeCodeActionParameterValue:
		return map[string]any{"$Type": "Microflows$EntityTypeCodeActionParameterValue", "entity": cv.Entity}, nil
	case microflows.EntityTypeCodeActionParameterValue:
		return map[string]any{"$Type": "Microflows$EntityTypeCodeActionParameterValue", "entity": cv.Entity}, nil
	default:
		return nil, fmt.Errorf("java action parameter value %T is not yet supported by the MCP backend", v)
	}
}

// mapListOperation maps a list operation onto its PED element. The common
// operations (head/tail, expression filter/find, set ops) are supported;
// attribute-based filter/find/sort and contains/equals/range are rejected.
func mapListOperation(op microflows.ListOperation) (map[string]any, error) {
	binary := func(t, a, b string) map[string]any {
		return map[string]any{"$Type": t, "listVariableName": a, "secondListOrObjectVariableName": b}
	}
	attributeListOp := func(t, list, attr, assoc, expr string) map[string]any {
		m := map[string]any{"$Type": t, "listVariableName": list, "expression": expr}
		if attr != "" {
			m["attribute"] = attr
		}
		if assoc != "" {
			m["association"] = assoc
		}
		return m
	}
	switch o := op.(type) {
	case *microflows.HeadOperation:
		return map[string]any{"$Type": "Microflows$Head", "listVariableName": o.ListVariable}, nil
	case *microflows.TailOperation:
		return map[string]any{"$Type": "Microflows$Tail", "listVariableName": o.ListVariable}, nil
	case *microflows.FilterOperation:
		return map[string]any{"$Type": "Microflows$FilterByExpression", "listVariableName": o.ListVariable, "expression": o.Expression}, nil
	case *microflows.FindOperation:
		return map[string]any{"$Type": "Microflows$FindByExpression", "listVariableName": o.ListVariable, "expression": o.Expression}, nil
	case *microflows.FilterByAttributeOperation:
		return attributeListOp("Microflows$Filter", o.ListVariable, o.Attribute, o.Association, o.Expression), nil
	case *microflows.FindByAttributeOperation:
		return attributeListOp("Microflows$Find", o.ListVariable, o.Attribute, o.Association, o.Expression), nil
	case *microflows.SortOperation:
		items := make([]any, 0, len(o.Sorting))
		for _, si := range o.Sorting {
			steps := make([]any, 0, len(si.EntityRefSteps))
			for _, st := range si.EntityRefSteps {
				step := map[string]any{"$Type": "DomainModels$EntityRefStep"}
				if st.Association != "" {
					step["association"] = st.Association
				}
				if st.DestinationEntity != "" {
					step["destinationEntity"] = st.DestinationEntity
				}
				steps = append(steps, step)
			}
			order := string(si.Direction)
			if order == "" {
				order = "Ascending"
			}
			items = append(items, map[string]any{
				"$Type": "Microflows$SortItem",
				"attributeRef": map[string]any{
					"$Type":     "DomainModels$AttributeRef",
					"attribute": si.AttributeQualifiedName,
					"entityRef": map[string]any{"$Type": "DomainModels$IndirectEntityRef", "steps": steps},
				},
				"sortOrder": order,
			})
		}
		return map[string]any{
			"$Type":            "Microflows$Sort",
			"listVariableName": o.ListVariable,
			"sortItemList":     map[string]any{"$Type": "Microflows$SortItemList", "items": items},
		}, nil
	case *microflows.UnionOperation:
		return binary("Microflows$Union", o.ListVariable1, o.ListVariable2), nil
	case *microflows.IntersectOperation:
		return binary("Microflows$Intersect", o.ListVariable1, o.ListVariable2), nil
	case *microflows.SubtractOperation:
		return binary("Microflows$Subtract", o.ListVariable1, o.ListVariable2), nil
	case *microflows.ContainsOperation:
		return map[string]any{
			"$Type":                          "Microflows$Contains",
			"listVariableName":               o.ListVariable,
			"secondListOrObjectVariableName": o.ObjectVariable,
		}, nil
	case *microflows.EqualsOperation:
		return map[string]any{
			"$Type":                          "Microflows$ListEquals",
			"listVariableName":               o.ListVariable1,
			"secondListOrObjectVariableName": o.ListVariable2,
		}, nil
	default:
		return nil, fmt.Errorf("list operation %T is not yet supported by the MCP backend", op)
	}
}

// mapCaseValue maps a sequence-flow case value onto the PED flow caseValue
// object ({enumerationCase} for boolean/enum splits, {inheritanceCase} for
// inheritance splits). A nil / NoCase value yields no caseValue (non-split
// flow). Boolean branches arrive as ExpressionCase{"true"|"false"}.
func mapCaseValue(cv microflows.CaseValue) (map[string]any, error) {
	switch c := cv.(type) {
	case nil:
		return nil, nil
	case *microflows.ExpressionCase:
		return map[string]any{"enumerationCase": c.Expression}, nil
	case microflows.ExpressionCase:
		return map[string]any{"enumerationCase": c.Expression}, nil
	case *microflows.EnumerationCase:
		return map[string]any{"enumerationCase": c.Value}, nil
	case microflows.EnumerationCase:
		return map[string]any{"enumerationCase": c.Value}, nil
	case *microflows.BooleanCase:
		return map[string]any{"enumerationCase": boolString(c.Value)}, nil
	case microflows.BooleanCase:
		return map[string]any{"enumerationCase": boolString(c.Value)}, nil
	case *microflows.InheritanceCase:
		return map[string]any{"inheritanceCase": c.EntityQualifiedName}, nil
	case microflows.InheritanceCase:
		return map[string]any{"inheritanceCase": c.EntityQualifiedName}, nil
	case *microflows.NoCase, microflows.NoCase:
		return nil, nil
	default:
		return nil, fmt.Errorf("unsupported flow case value %T", cv)
	}
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// mapMemberChanges maps a list of attribute/association member changes onto PED
// MemberChange elements ({attribute|association by-name, type, value}).
func mapMemberChanges(changes []*microflows.MemberChange) []any {
	items := make([]any, 0, len(changes))
	for _, c := range changes {
		m := map[string]any{
			"$Type": "Microflows$MemberChange",
			"type":  memberChangeType(c.Type),
			"value": c.Value,
		}
		if c.AttributeQualifiedName != "" {
			m["attribute"] = c.AttributeQualifiedName
		}
		if c.AssociationQualifiedName != "" {
			m["association"] = c.AssociationQualifiedName
		}
		items = append(items, m)
	}
	return items
}

func memberChangeType(t microflows.MemberChangeType) string {
	if t == "" {
		return "Set"
	}
	return string(t)
}

// mfCommitType maps a CommitType onto the PED commit enum (Yes / YesWithoutEvents / No).
func mfCommitType(c microflows.CommitType) string {
	switch c {
	case microflows.CommitTypeYes:
		return "Yes"
	case microflows.CommitTypeYesWithoutEvents:
		return "YesWithoutEvents"
	default:
		return "No"
	}
}

// mfStringTemplate builds a PED StringTemplate ({text, arguments}) from a
// localized text and its placeholder argument expressions. Shared by
// ShowMessage (template) and LogMessage (messageTemplate).
func mfStringTemplate(elementType string, text *model.Text, args []string) map[string]any {
	tmpl := map[string]any{"text": ""}
	if elementType != "" {
		tmpl["$Type"] = elementType
	}
	if text != nil {
		tmpl["text"] = text.Translations["en_US"]
	}
	if len(args) > 0 {
		tmpl["arguments"] = args
	}
	return tmpl
}

// mfVariableType maps a variable's DataType onto the PED CreateVariableAction
// variableType enum (primitives only).
func mfVariableType(dt microflows.DataType) (string, error) {
	if dt == nil {
		return "", fmt.Errorf("missing variable type")
	}
	switch dt.GetTypeName() {
	case "Boolean", "Decimal", "Integer", "String", "DateTime":
		return dt.GetTypeName(), nil
	case "Date":
		return "DateTime", nil
	default:
		return "", fmt.Errorf("variable type %q is not supported by the MCP backend (primitives only)", dt.GetTypeName())
	}
}

// mfDataType maps a microflow DataType onto the PED parameter/return type enum,
// returning (typeName, entityQualifiedName, enumerationQualifiedName). A nil
// DataType is Void (a microflow with no return value).
func mfDataType(dt microflows.DataType) (typeName, entity, enumeration string, err error) {
	if dt == nil {
		return "Void", "", "", nil
	}
	switch dt.GetTypeName() {
	case "Void":
		return "Void", "", "", nil
	case "Boolean", "Integer", "Decimal", "String", "DateTime":
		return dt.GetTypeName(), "", "", nil
	case "Date":
		return "DateTime", "", "", nil
	case "Object":
		return "Object", mfEntityName(dt), "", nil
	case "List":
		return "List", mfEntityName(dt), "", nil
	case "Enumeration":
		return "Enumeration", "", mfEnumName(dt), nil
	default:
		return "", "", "", fmt.Errorf("data type %q is not yet supported by the MCP backend", dt.GetTypeName())
	}
}

func mfEntityName(dt microflows.DataType) string {
	switch t := dt.(type) {
	case *microflows.ObjectType:
		return t.EntityQualifiedName
	case microflows.ObjectType:
		return t.EntityQualifiedName
	case *microflows.ListType:
		return t.EntityQualifiedName
	case microflows.ListType:
		return t.EntityQualifiedName
	}
	return ""
}

func mfEnumName(dt microflows.DataType) string {
	switch t := dt.(type) {
	case *microflows.EnumerationType:
		return t.EnumerationQualifiedName
	case microflows.EnumerationType:
		return t.EnumerationQualifiedName
	}
	return ""
}

// carryErrorHandlingType writes an action's error-handling type onto its PED
// map. mapMicroflowAction built each action without it, so `on error rollback`
// or `on error continue` authored over --mcp landed with PED's default — the
// clause silently gone (mendixlabs/mxcli#698). PED declares errorHandlingType on
// every action element ('Rollback' | 'Custom' | 'CustomWithoutRollBack' |
// 'Continue' | 'Abort', ped_get_schema on Studio Pro 11.14).
//
// The two custom forms are refused: they need an error-handler flow, which
// PED's SequenceFlow cannot express.
func carryErrorHandlingType(a microflows.MicroflowAction, m map[string]any) error {
	eh := actionErrorHandlingType(a)
	switch eh {
	case "":
		return nil
	case microflows.ErrorHandlingTypeCustom, microflows.ErrorHandlingTypeCustomWithoutRollback:
		return fmt.Errorf("a custom error handler (`on error … begin … end error`) cannot be authored over MCP: Studio Pro's PED API has no error-handler flow — run without --mcp")
	}
	m["errorHandlingType"] = string(eh)
	return nil
}

// actionErrorHandlingType reads the ErrorHandlingType field every action that
// has one carries; "" for one that has none.
func actionErrorHandlingType(a microflows.MicroflowAction) microflows.ErrorHandlingType {
	return microflows.ActionErrorHandlingType(a)
}
