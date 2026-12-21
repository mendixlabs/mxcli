// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"bytes"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// From Mendix 11.18 an app module holds only API elements (ako/mxcli#3222).
//
// Measured with mx convert 11.18.0 on an 11.17 project: every element of an app
// module (its Projects$ModuleSettings ExportLevel is "Source") became "API",
// those stored "Hidden" included, while an add-on module ("Protected") kept
// Hidden and API as they were. ako/TestApp, saved by Studio Pro 11.18, holds
// 1,293 elements in 28 app modules and not one Hidden. An export level only
// means something in an add-on module — it says what the module exposes — so
// 11.18 stops storing a distinction the app module never used.
//
// The ~100 encoders that write an element's level each default it to
// "Hidden", and an omitted clause carries the stored value. Rather than teach
// each of them the module type, the writer stores what Studio Pro would: on an
// 11.18+ project every "Hidden" in a unit of an app module is written "API".
// Applied in normalizeForStorage, before the comparison with the stored unit,
// so a rewrite of an 11.18 unit that is already all API is still elided.

// appModuleExportLevelsFrom is the first version that stores only API in an
// app module.
var appModuleExportLevelsFrom = [2]int{11, 18}

// hiddenLevel is the raw value the rewrite looks for before parsing a unit.
var hiddenLevel = []byte("Hidden")

// appModuleExportLevels rewrites every element's ExportLevel "Hidden" to "API".
// The module settings' own ExportLevel ("Source"/"Protected") is the module
// type, not an element's level, and is left alone. Returns contents unchanged
// when there is nothing to rewrite.
func appModuleExportLevels(contents []byte) []byte {
	if !bytes.Contains(contents, hiddenLevel) {
		return contents
	}
	var doc bson.D
	if err := bson.Unmarshal(contents, &doc); err != nil {
		return contents
	}
	changed := false
	var walk func(v any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case bson.D:
			settings := false
			for _, e := range x {
				if e.Key == "$Type" && e.Value == "Projects$ModuleSettings" {
					settings = true
				}
			}
			for i, e := range x {
				if e.Key == "ExportLevel" && !settings && e.Value == "Hidden" {
					x[i].Value = "API"
					changed = true
					continue
				}
				x[i].Value = walk(e.Value)
			}
			return x
		case bson.A:
			for i, e := range x {
				x[i] = walk(e)
			}
			return x
		}
		return v
	}
	walk(doc)
	if !changed {
		return contents
	}
	out, err := bson.Marshal(doc)
	if err != nil {
		return contents
	}
	return out
}

// inAppModuleFrom1118 reports whether a unit stores only API elements: the
// project is 11.18+ and the unit lies in an app module. start is the unit's
// container for a unit not stored yet, or nil to look the unit up. q is the
// connection to read through — a write transaction's own, since the pool has
// one connection and a read through the reader's would wait for it forever.
//
// Any lookup that fails answers false: the unit is then written as encoded,
// which is what every version before this one did.
func (w *Writer) inAppModuleFrom1118(q rowQuerier, unitID string, start []byte) bool {
	pv := w.reader.ProjectVersion()
	if pv == nil || pv.MajorVersion < appModuleExportLevelsFrom[0] ||
		(pv.MajorVersion == appModuleExportLevelsFrom[0] && pv.MinorVersion < appModuleExportLevelsFrom[1]) {
		return false
	}
	cur := start
	if cur == nil {
		cur = uuidToBlob(unitID)
	}
	module := []byte(nil)
	for range 64 {
		var container []byte
		var containment string
		if err := q.QueryRow(`SELECT ContainerID, ContainmentName FROM Unit WHERE UnitID = ?`, cur).Scan(&container, &containment); err != nil {
			return false
		}
		if containment == "Modules" {
			module = cur
			break
		}
		cur = container
	}
	if module == nil {
		return false
	}
	var settingsID []byte
	if err := q.QueryRow(`SELECT UnitID FROM Unit WHERE ContainerID = ? AND ContainmentName = 'ModuleSettings'`, module).Scan(&settingsID); err != nil {
		return false
	}
	raw, err := w.reader.rawUnitBytes(q, blobToUUID(settingsID))
	if err != nil {
		return false
	}
	level, ok := bson.Raw(raw).Lookup("ExportLevel").StringValueOK()
	return ok && level != "Protected"
}
