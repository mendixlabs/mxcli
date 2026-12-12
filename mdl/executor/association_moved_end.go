// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/model"
)

// associationEndsMoved refuses a `create or modify association` that names
// other ends than the stored association has (ako/mxcli#3045). It used to apply
// the rest of the statement and drop the ends without a word — "already in
// sync" — while describe went on showing the old ones.
//
// The ends are not changed in place: the association's links live in the FROM
// entity's column or in a join table between the two, and the runtime keys the
// association on its GUID, so what an end move does to the stored links is
// unmeasured. Drop + create is the statement that says the links go.
//
// A cross-module association's TO end is moved in place (ako/mxcli#819), so
// only its FROM end is compared. An end the project does not hold (created by
// the script, or misspelled) is left to the endpoint checks.
func associationEndsMoved(ctx *ExecContext, s *ast.CreateAssociationStmt) error {
	if !s.CreateOrModify || s.Name.Module == "" {
		return nil
	}
	module, err := findModule(ctx, s.Name.Module)
	if err != nil {
		return nil
	}
	dm, err := ctx.Backend.GetDomainModel(module.ID)
	if err != nil || dm == nil {
		return nil
	}
	end := func(qn ast.QualifiedName) (model.ID, string, bool) {
		if qn.Module == "" {
			qn.Module = s.Name.Module
		}
		ent, err := findEntity(ctx, qn.Module, qn.Name)
		if err != nil {
			return "", "", false
		}
		return ent.ID, qn.Module + "." + qn.Name, true
	}
	storedName := func(id model.ID) string {
		for _, e := range dm.Entities {
			if e.ID == id {
				return module.Name + "." + e.Name
			}
		}
		return string(id)
	}
	refuse := func(side string, stored model.ID, stated string) error {
		return mdlerrors.NewValidationf("association %s: create or modify cannot move its %s end from %s to %s — "+
			"the ends of a stored association are not changed in place, and its stored links belong to the old end. "+
			"To move it, drop association %s and create it again (the stored links are lost), then grant member "+
			"access on the new entity", s.Name.String(), side, storedName(stored), stated, s.Name.String())
	}
	parentID, parentName, parentOK := end(s.Parent)
	childID, childName, childOK := end(s.Child)
	for _, a := range dm.Associations {
		if a.Name != s.Name.Name {
			continue
		}
		if parentOK && a.ParentID != "" && a.ParentID != parentID {
			return refuse("FROM", a.ParentID, parentName)
		}
		if childOK && a.ChildID != "" && a.ChildID != childID {
			return refuse("TO", a.ChildID, childName)
		}
		return nil
	}
	for _, ca := range dm.CrossAssociations {
		if ca.Name == s.Name.Name && parentOK && ca.ParentID != "" && ca.ParentID != parentID {
			return refuse("FROM", ca.ParentID, parentName)
		}
	}
	return nil
}

// validateMovedAssociationEnds is check's side of associationEndsMoved. It
// walks the script in order, as exec does: an association the script dropped
// or created before the statement is not the stored one, and is left alone.
func validateMovedAssociationEnds(ctx *ExecContext, prog *ast.Program) []error {
	var errs []error
	seen := map[string]bool{}
	for i, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.DropAssociationStmt:
			seen[strings.ToLower(s.Name.String())] = true
		case *ast.CreateAssociationStmt:
			key := strings.ToLower(s.Name.String())
			if !seen[key] {
				if err := associationEndsMoved(ctx, s); err != nil {
					errs = append(errs, fmt.Errorf("statement %d: %w", i+1, err))
				}
			}
			seen[key] = true
		}
	}
	return errs
}
