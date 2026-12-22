// SPDX-License-Identifier: Apache-2.0

package ast

// ============================================================================
// Page Statements
// ============================================================================

// PageParameter represents a page parameter: $Name: Type
// Type can be an entity (Module.Entity) or a primitive (String, Integer, etc.).
type PageParameter struct {
	Name       string        // Parameter name (without $ prefix)
	EntityType QualifiedName // Entity type (for backward compatibility; empty for primitives)
	Type       DataType      // Full data type (primitives + entities)
	// Optional is `$Name: Type optional`: Forms$PageParameter.IsRequired
	// false, a Mendix 11.5+ page parameter the page can be opened without
	// (mendixlabs/mxcli#1640). Snippet parameters have no such flag.
	Optional bool
}

// PageVariable represents a page variable: $Name: DataType = 'defaultExpression'
type PageVariable struct {
	Name         string // Variable name (without $ prefix)
	DataType     string // MDL type name: Boolean, String, Integer, Decimal, DateTime, or entity type
	DefaultValue string // Mendix expression string
}

// SortColumnDef represents a sort column: attribute ASC/DESC
type SortColumnDef struct {
	Attribute string // Qualified name or simple identifier — the FINAL segment
	// Associations holds one qualified association name per `/` hop, in order,
	// for a sort that navigates to another entity
	// (`Sales.Order_BillTo/Sales.Address.City`). Empty for a sort on the
	// retrieved entity's own (or inherited) attribute. Consumers must resolve
	// these into the AttributeRef's EntityRef — dropping them stores a sort
	// Mendix cannot resolve (CE7247), and guessing them picks the wrong
	// association wherever two reach the same entity (mendixlabs/mxcli#1152).
	Associations []string
	Order        string // "ASC" or "DESC"
}

// DataGridColumnDef represents a DataGrid2 column definition.
type DataGridColumnDef struct {
	Attribute  string         // Attribute name (empty for action columns)
	Caption    string         // Column header caption
	ChildrenV3 []*WidgetV3    // Child widgets (V3 syntax)
	Properties map[string]any // Column properties (Alignment, WrapText, etc.)
}

// DropPageStmt represents: DROP PAGE Module.Name
type DropPageStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropPageStmt) isStatement() {}

// DropLayoutStmt represents: DROP LAYOUT Module.Name
//
// Layouts were the only document mxcli could create and alter but not delete, so
// a layout written by mistake — the CE0848 shape in mendixlabs/mxcli#1063 was
// exactly that — had no headless remedy at all.
type DropLayoutStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropLayoutStmt) isStatement() {}

// DropSnippetStmt represents: DROP SNIPPET Module.Name
type DropSnippetStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropSnippetStmt) isStatement() {}

// DropBuildingBlockStmt is `drop building block Module.Name` (ako/mxcli#2579).
type DropBuildingBlockStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropBuildingBlockStmt) isStatement() {}

// DropPageTemplateStmt is `drop page template Module.Name` (ako/mxcli#2579).
type DropPageTemplateStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropPageTemplateStmt) isStatement() {}
