// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"

	"github.com/mendixlabs/mxcli/sdk/widgets/mpk"
)

// mergePackageStructureIntoBuiltins gives each built-in definition the object
// lists and widget slots its installed package declares and the definition
// does not.
//
// # Why
//
// A generated definition gets its `objectLists` and `childSlots` from the
// project's .mpk (GenerateDefJSON). The nine hand-written built-ins in
// sdk/widgets/definitions/ never do: they take precedence over a generated
// skeleton and `widget init` does not extract them, so a structural property
// their author did not type in has no way in from MDL. The barcode scanner's
// `barcodeFormats` (type="object" isList="true") was the case that surfaced
// it: the block form was refused as "not a container of barcodescanner"
// (MDL-WIDGET26), the property form is refused by design (MDL-WIDGET27), and
// check still demanded the list be set (MDL-WIDGET56, CE0642) — so the
// scanner could not be limited to the formats it should read.
//
// # What it adds, and what it never touches
//
// Only entries keyed by a property the definition does not already address —
// in an object list, a child slot, or a property mapping, at the top level or
// in any mode — are added, derived exactly as GenerateDefJSON derives them.
// A built-in's explicit entry always wins: a filter's `attributes` list is
// written by an `attributeObjects` mapping and stays that way, and a combo
// box's mode-scoped slot is not duplicated at the top level.
//
// Applied per registry, after the user definitions are loaded, to the
// definitions that are still the embedded ones; NewWidgetRegistry unmarshals
// a fresh copy each time, so nothing leaks between projects.
func (r *WidgetRegistry) mergePackageStructureIntoBuiltins(projectDir string) {
	if r == nil || projectDir == "" {
		return
	}
	for upper, widgetID := range r.embeddedIDs {
		def, ok := r.byMDLName[upper]
		if !ok || def.WidgetID != widgetID {
			continue // overridden by a user definition for another widget
		}
		path, err := mpk.FindMPK(projectDir, widgetID)
		if err != nil || path == "" {
			continue
		}
		pkg, err := mpk.ParseMPKWidget(path, widgetID)
		if err != nil || pkg == nil {
			continue
		}
		mergePackageStructure(def, pkg)
	}
}

// mergePackageStructure appends to def the object lists and widget slots of
// pkg that def does not already address.
func mergePackageStructure(def *WidgetDefinition, pkg *mpk.WidgetDefinition) {
	addressed := addressedPropertyKeys(def)
	for _, p := range pkg.Properties {
		if addressed[p.Key] {
			continue
		}
		switch {
		case p.Type == "object" && p.IsList:
			def.ObjectLists = append(def.ObjectLists, makeObjectListMapping(pkg.ID, p))
		case p.Type == "widgets":
			slot := ChildSlotMapping{
				PropertyKey:  p.Key,
				MDLContainer: strings.ToLower(mdlContainerForWidgetSlot(pkg.ID, p.Key)),
				Operation:    "widgets",
			}
			// A definition with modes builds from the selected mode's slots
			// alone (selectMappings), so a top-level slot would be accepted
			// by check and dropped by exec. The package slot belongs to no
			// mode, so every mode gets it.
			if len(def.Modes) == 0 {
				def.ChildSlots = append(def.ChildSlots, slot)
			}
			for i := range def.Modes {
				def.Modes[i].ChildSlots = append(def.Modes[i].ChildSlots, slot)
			}
		default:
			continue
		}
		addressed[p.Key] = true
	}
}

// addressedPropertyKeys is every property key def writes by some route.
func addressedPropertyKeys(def *WidgetDefinition) map[string]bool {
	out := map[string]bool{}
	for _, ol := range def.ObjectLists {
		out[ol.PropertyKey] = true
	}
	add := func(ms []PropertyMapping, ss []ChildSlotMapping) {
		for _, m := range ms {
			out[m.PropertyKey] = true
		}
		for _, s := range ss {
			out[s.PropertyKey] = true
		}
	}
	add(def.PropertyMappings, def.ChildSlots)
	for _, m := range def.Modes {
		add(m.PropertyMappings, m.ChildSlots)
	}
	return out
}
