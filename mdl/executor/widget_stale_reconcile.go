// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/modelsdk/widgets/mpk"
)

// staleWidgetReconciler brings a stored pluggable widget up to its installed
// package: the reconciliation `widget sync` performs (applyToWidget), when
// planInstance finds the stored Type out of date — a property the package
// added or dropped, or changed metadata.
//
// A widget stored before its package gained a property is CE0463. A rewrite
// that keeps the stored Type — the CREATE OR MODIFY patch, the ALTER PAGE
// REPLACE merge — wrote that CE0463 back on every change, while a freshly
// built widget was clean (ako/mxcli#2759). Those writes reconcile first.
//
// Only a widget the statement CHANGES is reconciled. A restatement says
// nothing new about the widget and stays Unchanged; reconciling it would
// rewrite widgets nobody touched (TestApp's excluded pages hold stale Image
// widgets `mx check` never reads). `widget sync` is the command for all of
// them.
type staleWidgetReconciler struct {
	projectPath string
	defs        map[string]*mpk.WidgetDefinition
	read        bool
}

func newStaleWidgetReconciler(projectPath string) *staleWidgetReconciler {
	return &staleWidgetReconciler{projectPath: projectPath}
}

// reconcile returns the widget's Type and Object brought up to its installed
// package; ok is false when there is nothing to do — no package, an up-to-date
// Type — or the reconciliation fails, and the stored pair stands.
func (r *staleWidgetReconciler) reconcile(widgetID string, typ, obj bson.D) (bson.D, bson.D, bool) {
	if r == nil || r.projectPath == "" || typ == nil || obj == nil {
		return nil, nil, false
	}
	if !r.read {
		r.defs, _ = installedWidgetDefs(r.projectPath)
		r.read = true
	}
	def := r.defs[widgetID]
	if def == nil {
		return nil, nil, false
	}
	inst := &types.CustomWidgetInstance{WidgetID: widgetID, RawType: typ, RawObject: obj}
	if len(planInstance(inst, def).Changes) == 0 {
		return nil, nil, false
	}
	synced, ok := applyToWidget(bson.D{{Key: "Type", Value: cloneBsonD(typ)}, {Key: "Object", Value: cloneBsonD(obj)}}, def)
	if !ok {
		return nil, nil, false
	}
	t, ok1 := docField(synced, "Type")
	o, ok2 := docField(synced, "Object")
	if !ok1 || !ok2 {
		return nil, nil, false
	}
	return t, o, true
}

// widget is reconcile for a whole stored CustomWidget node, the shape the
// page mutator holds.
func (r *staleWidgetReconciler) widget(w bson.D) (bson.D, bool) {
	typ, ok1 := docField(w, "Type")
	obj, ok2 := docField(w, "Object")
	if !ok1 || !ok2 {
		return nil, false
	}
	t, o, ok := r.reconcile(bsonString(typ, "WidgetId"), typ, obj)
	if !ok {
		return nil, false
	}
	out := setField(cloneBsonD(w), "Type", t)
	return setField(out, "Object", o), true
}
