// SPDX-License-Identifier: Apache-2.0

package ast

// CreateXmlSchemaStmt represents:
//
//	CREATE [OR MODIFY] XML SCHEMA [IF NOT EXISTS] Module.Name [FOLDER 'f']
//	  FROM FILE 'order.xsd' [CONTENT $$…$$];
type CreateXmlSchemaStmt struct {
	CreateGuard      // `create … if not exists` (ako/mxcli#731)
	Name             QualifiedName
	Folder           string // Folder path within module (empty = leave placement alone)
	Documentation    string
	DocumentationSet bool // see mendixlabs/mxcli#1018: absent preserves, empty clears
	// FilePath is the .xsd named by FROM FILE, as written. Without Content the
	// executor reads it; with Content it is only recorded on the document.
	FilePath string
	// Content is the schema text from CONTENT; ContentSet says it was given.
	Content    string
	ContentSet bool
	// CreateOrModify is set by the shared CREATE OR REPLACE/MODIFY prefix.
	CreateOrModify bool
}

func (s *CreateXmlSchemaStmt) isStatement() {}

// DropXmlSchemaStmt represents: DROP XML SCHEMA [IF EXISTS] Module.Name;
type DropXmlSchemaStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropXmlSchemaStmt) isStatement() {}

// ShowXmlSchemasStmt represents: SHOW|LIST XML SCHEMAS [IN Module];
type ShowXmlSchemasStmt struct {
	Module string
}

func (s *ShowXmlSchemasStmt) isStatement() {}

// DescribeXmlSchemaStmt represents: DESCRIBE XML SCHEMA Module.Name;
type DescribeXmlSchemaStmt struct {
	Name QualifiedName
}

func (s *DescribeXmlSchemaStmt) isStatement() {}
