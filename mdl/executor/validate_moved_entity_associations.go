// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// collectMovedEntityAssociations records, for each `move entity` to another
// module, the associations of the moved entity under the names and ends they
// have after the move, as a script's CREATE ASSOCIATION is recorded.
//
// Mendix stores an association in its FROM entity's module, so moving the FROM
// entity takes the association to the target module: `move entity
// M.Child to Other` makes M.Child_Parent Other.Child_Parent. The check knew the
// moved entity (indirectEntities) but not the association that moves with it,
// and refused a later `retrieve … from $Child/Other.Child_Parent` as naming no
// association, while exec --no-check wrote it and mx check reported 0 errors
// (ako/mxcli#3355, a regression of the ako/mxcli#3079 refusal). Moving the TO
// entity leaves the name and changes the TO end. The mapping is the one
// Backend.MoveEntity applies.
func (sc *scriptContext) collectMovedEntityAssociations(ctx *ExecContext, prog *ast.Program) {
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.MoveStmt)
		if !ok || s.DocumentType != ast.DocumentTypeEntity || s.TargetModule == "" ||
			s.Name.Module == "" || s.TargetModule == s.Name.Module {
			continue
		}
		dm := storedDomainModel(ctx, s.Name.Module)
		if dm == nil {
			continue
		}
		var entityID string
		for _, e := range dm.Entities {
			if e != nil && e.Name == s.Name.Name {
				entityID = string(e.ID)
				break
			}
		}
		if entityID == "" {
			continue
		}
		newQN := parseQN(s.TargetModule + "." + s.Name.Name)
		record := func(module, name, from, to string, refSet bool) {
			assocType := ast.AssocReference
			if refSet {
				assocType = ast.AssocReferenceSet
			}
			sc.recordAssociation(&ast.CreateAssociationStmt{
				Name: ast.QualifiedName{Module: module, Name: name}, Parent: parseQN(from), Child: parseQN(to),
				Type: assocType, Owner: ast.OwnerDefault,
			})
		}
		for _, a := range dm.Associations {
			if a == nil {
				continue
			}
			from, to := associationEnds(ctx, a)
			refSet := a.Type == domainmodel.AssociationTypeReferenceSet
			switch {
			case string(a.ParentID) == entityID && string(a.ChildID) == entityID:
				record(s.TargetModule, a.Name, newQN.String(), newQN.String(), refSet)
			case string(a.ParentID) == entityID:
				record(s.TargetModule, a.Name, newQN.String(), to, refSet)
			case string(a.ChildID) == entityID:
				record(s.Name.Module, a.Name, from, newQN.String(), refSet)
			}
		}
		for _, a := range dm.CrossAssociations {
			if a != nil && string(a.ParentID) == entityID {
				record(s.TargetModule, a.Name, newQN.String(), a.ChildRef, a.Type == domainmodel.AssociationTypeReferenceSet)
			}
		}
	}
}
