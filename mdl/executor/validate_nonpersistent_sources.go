// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// A non-persistent entity has no table, so nothing can read it from the database
// (check-gap f91 f92 f93). Measured on MxBuild 11.16.1, one project per case:
//
//	data grid / list view / gallery with `datasource: database NP`
//	    CE8812 "The entity 'Sp.NP' cannot be used here, because it is not persistable."
//	retrieve $L from NP  — plain, `first` or `where`, in a microflow or a nanoflow
//	    CE0056 "Entity 'Sp.NP' cannot be retrieved from the database because it is non-persistable."
//	the same over a persistent entity                                    clean
//
// Only an entity that is established to be non-persistent is judged: one the
// script declares `non-persistent`, or a stored one whose Persistable flag is
// off. An external (OData) or view entity is not judged — its data does not come
// from a table either, but a database source over it is how it is read.

// nonPersistentEntity reports whether entityQN is established to be
// non-persistent.
func nonPersistentEntity(ctx *ExecContext, sc *scriptContext, entityQN string) bool {
	if entityQN == "" || !strings.Contains(entityQN, ".") {
		return false
	}
	if sc != nil {
		if decl := sc.entityDecls[entityQN]; decl != nil {
			// A specialization whose kind the statement does not state takes
			// its generalization's; only a stated kind (or a root) is known.
			return decl.Kind == ast.EntityNonPersistent && (decl.KindStated || decl.Generalization == nil)
		}
		if sc.entities[entityQN] || sc.viewEntities[entityQN] {
			return false // made by a statement that is not a plain entity
		}
	}
	if ctx == nil {
		return false
	}
	b, ok := ctx.Backend.(entityLookupBackend)
	if !ok {
		return false
	}
	e, found := findEntityByQN(b, entityQN)
	if !found || e == nil {
		return false
	}
	if e.RemoteServiceName != "" || isViewEntity(e) {
		return false
	}
	return !e.Persistable
}

// checkDatabaseSourcePersistable reports a list widget whose database source is
// a non-persistent entity (CE8812).
func (v *attributeScopeValidator) checkDatabaseSourcePersistable(w *ast.WidgetV3) {
	ds := w.GetDataSource()
	if ds == nil || ds.Type != "database" || ds.Reference == "" {
		return
	}
	switch strings.ToLower(w.Type) {
	case "datagrid", "listview", "gallery":
	default:
		return
	}
	entity := unquoteQualifiedName(ds.Reference)
	if !nonPersistentEntity(v.pb.ctx, v.sc, entity) {
		return
	}
	v.errs = append(v.errs, fmt.Sprintf(
		"%s `%s`: its database source %s is non-persistent, so it has no table to read — mxbuild reports CE8812 "+
			"\"The entity '%s' cannot be used here, because it is not persistable.\" Use a microflow or nanoflow data source "+
			"that builds the objects", w.Type, w.Name, entity, entity))
}

// retrieveNonPersistent reports a database retrieve of a non-persistent entity
// (CE0056).
func (r *flowMemberRefs) retrieveNonPersistent(s *ast.RetrieveStmt) string {
	if s.StartVariable != "" || s.Source.Module == "" || s.Source.Name == "" {
		return ""
	}
	entity := s.Source.String()
	if !nonPersistentEntity(r.ctx, r.sc, entity) {
		return ""
	}
	return fmt.Sprintf("retrieve $%s from %s: %s is non-persistent, so it cannot be retrieved from the database — "+
		"mxbuild reports CE0056 \"Entity '%s' cannot be retrieved from the database because it is non-persistable.\" "+
		"Keep the objects in a list variable, or reach them over an association",
		s.Variable, entity, entity, entity)
}
