// SPDX-License-Identifier: Apache-2.0

package ast

// ============================================================================
// Association Statements
// ============================================================================

// AssociationType represents the type of association.
type AssociationType int

const (
	AssocReference AssociationType = iota
	AssocReferenceSet
)

func (t AssociationType) String() string {
	if t == AssocReference {
		return "Reference"
	}
	return "ReferenceSet"
}

// OwnerType represents the ownership of an association.
type OwnerType int

const (
	OwnerDefault OwnerType = iota
	OwnerBoth
	OwnerParent
	OwnerChild
)

func (o OwnerType) String() string {
	switch o {
	case OwnerDefault:
		return "Default"
	case OwnerBoth:
		return "Both"
	case OwnerParent:
		return "Parent"
	case OwnerChild:
		return "Child"
	default:
		return "Default"
	}
}

// DeleteBehavior represents the delete behavior of an association.
type DeleteBehavior int

// Mendix has exactly three, and so does SQL: SET NULL, CASCADE, RESTRICT.
//
// Three further values used to sit here — DeleteBoth, DeleteKeepParentDeleteChild
// and DeleteKeepChildDeleteParent — which no grammar rule could produce and which
// named nothing Mendix has. They were the trap behind upstream #901: String() is a
// DISPLAY helper, and using it as a storage encoding put an out-of-domain enum on
// disk, which mxbuild tolerates and Studio Pro does not.
const (
	DeleteKeepReferences DeleteBehavior = iota // ON DELETE SET NULL
	DeleteCascade                              // ON DELETE CASCADE
	DeleteIfNoReferences                       // ON DELETE RESTRICT
)

// String is for display. The storage encoding is storageDeleteBehavior in the
// executor — do not reintroduce this as one.
func (d DeleteBehavior) String() string {
	switch d {
	case DeleteCascade:
		return "DeleteMeAndReferences"
	case DeleteIfNoReferences:
		return "DeleteMeIfNoReferences"
	default:
		return "DeleteMeButKeepReferences"
	}
}

// StorageType represents how an association is stored in the database.
type StorageType int

const (
	StorageDefault StorageType = iota // Not specified: Column on create, stored value kept on OR MODIFY
	StorageColumn
	StorageTable
)

func (s StorageType) String() string {
	switch s {
	case StorageColumn:
		return "Column"
	case StorageTable:
		return "Table"
	default:
		return "Table"
	}
}

// CreateAssociationStmt represents: CREATE ASSOCIATION Module.Name FROM ... TO ... TYPE ...
type CreateAssociationStmt struct {
	CreateGuard    // `create … if not exists` (ako/mxcli#731)
	Name           QualifiedName
	Parent         QualifiedName
	Child          QualifiedName
	Type           AssociationType
	Owner          OwnerType
	Storage        StorageType
	DeleteBehavior DeleteBehavior
	// DeleteErrorMessage is the text a user sees when a RESTRICT/PREVENT delete
	// is refused — Studio Pro's "Error message if 'X' object cannot be deleted".
	// Stored as a Texts$Text; without one the runtime fails to START, not to
	// build (CapTrackV2 §1).
	DeleteErrorMessage string
	// DeleteBehaviorSet: the statement names a delete behaviour (ON DELETE or
	// DELETE_BEHAVIOR). Absent, CREATE OR MODIFY keeps the stored behaviour and
	// its message — DeleteKeepReferences is the zero value, so DeleteBehavior
	// alone cannot tell "unstated" from "on delete set null" (#2713).
	DeleteBehaviorSet bool
	Documentation     string
	DocumentationSet  bool // see mendixlabs/mxcli#1018: absent preserves, empty clears
	CreateOrModify    bool // true for CREATE OR MODIFY / CREATE OR REPLACE

	// Line anchors from `@anchor(from: (x, y), to: (x, y))` — where the
	// connector attaches to the FROM and TO entity boxes, as a PERCENTAGE of the
	// box (0..100). nil means the statement said nothing, which preserves an
	// existing anchor rather than resetting it. Reuses ast.Position because the
	// shape is the same; the unit is not (an entity's @position is canvas
	// pixels). (issue #872)
	FromAnchor *Position
	ToAnchor   *Position

	// ExportLevel is "API" or "Hidden" from an EXPORT LEVEL clause; nil keeps
	// the stored level (Hidden on a new element). mendixlabs/mxcli#1498.
	ExportLevel *string
}

func (s *CreateAssociationStmt) isStatement() {}

// DropAssociationStmt represents: DROP ASSOCIATION Module.Name
type DropAssociationStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropAssociationStmt) isStatement() {}

// AlterAssociationOperation represents the type of ALTER ASSOCIATION operation.
type AlterAssociationOperation int

const (
	AlterAssociationSetDeleteBehavior AlterAssociationOperation = iota
	AlterAssociationSetOwner
	AlterAssociationSetComment
	AlterAssociationSetStorage
	AlterAssociationSetAnchor
	AlterAssociationSetExportLevel // SET EXPORT LEVEL API | HIDDEN
)

// AlterAssociationStmt represents: ALTER ASSOCIATION Module.Name SET ...
type AlterAssociationStmt struct {
	Name           QualifiedName
	Operation      AlterAssociationOperation
	DeleteBehavior DeleteBehavior
	// DeleteErrorMessage: see CreateAssociationStmt. An ALTER that sets
	// RESTRICT/PREVENT needs it for the same reason a CREATE does.
	DeleteErrorMessage string
	Owner              OwnerType
	Storage            StorageType
	Comment            string
	ExportLevel        string // For SET EXPORT LEVEL: "API" or "Hidden"

	// SET ANCHOR FROM (x, y) TO (x, y) — both ends are always given together,
	// because the pair is one visual decision.
	FromAnchor *Position
	ToAnchor   *Position
}

func (s *AlterAssociationStmt) isStatement() {}
