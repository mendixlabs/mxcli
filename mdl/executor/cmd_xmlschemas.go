// SPDX-License-Identifier: Apache-2.0

// Package executor — XML schema commands (CREATE/DROP/SHOW/DESCRIBE XML SCHEMA,
// mendixlabs/mxcli#1537).
//
// An XML schema document holds an imported .xsd and nothing derived from it, so
// creating one is reading the file and storing its text; Studio Pro reads the
// schema itself when a mapping is built over it.
package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/xmlschemas"
	"github.com/mendixlabs/mxcli/model"
)

// findXmlSchema returns the XML schema with the given module-qualified name.
func findXmlSchema(ctx *ExecContext, moduleName, name string) (*types.XmlSchema, error) {
	all, err := ctx.Backend.ListXmlSchemas()
	if err != nil {
		return nil, mdlerrors.NewBackend("list xml schemas", err)
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return nil, mdlerrors.NewBackend("build hierarchy", err)
	}
	for _, xs := range all {
		if !strings.EqualFold(xs.Name, name) {
			continue
		}
		if strings.EqualFold(h.GetModuleName(h.FindModuleID(xs.ContainerID)), moduleName) {
			return xs, nil
		}
	}
	return nil, nil
}

// xmlSchemaText returns the schema text a statement names and the FilePath to
// record: the CONTENT as written with the path as written, or the file read
// from disk with its resolved absolute path, which is what Studio Pro records.
func xmlSchemaText(ctx *ExecContext, s *ast.CreateXmlSchemaStmt) (contents, filePath string, err error) {
	if strings.TrimSpace(s.FilePath) == "" {
		return "", "", mdlerrors.NewValidation(fmt.Sprintf(
			"xml schema %s names no file — write `from file '<schema>.xsd'`", s.Name))
	}
	if s.ContentSet {
		return s.Content, s.FilePath, nil
	}
	resolved, err := ctx.ResolveScriptRelative(s.FilePath)
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return "", "", mdlerrors.NewBackend(fmt.Sprintf("read xml schema file %q", s.FilePath), err)
	}
	if abs, err := filepath.Abs(resolved); err == nil {
		resolved = abs
	}
	return string(data), resolved, nil
}

// execCreateXmlSchema handles CREATE [OR MODIFY] XML SCHEMA.
func execCreateXmlSchema(ctx *ExecContext, s *ast.CreateXmlSchemaStmt) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}

	contents, filePath, err := xmlSchemaText(ctx, s)
	if err != nil {
		return err
	}
	entry, err := xmlschemas.NewEntry(contents)
	if err != nil {
		return mdlerrors.NewValidation(fmt.Sprintf("xml schema %s: %s: %v", s.Name, s.FilePath, err))
	}

	module, err := findOrCreateModule(ctx, s.Name.Module)
	if err != nil {
		return err
	}
	existing, err := findXmlSchema(ctx, s.Name.Module, s.Name.Name)
	if err != nil {
		return err
	}
	if existing != nil && !s.CreateOrModify {
		return mdlerrors.NewAlreadyExists("xml schema", s.Name.String())
	}

	var existingContainer model.ID
	if existing != nil {
		existingContainer = existing.ContainerID
	}
	containerID, err := containerForDocument(ctx, module.ID, s.Folder, existingContainer)
	if err != nil {
		return err
	}

	xs := &types.XmlSchema{
		ContainerID:   containerID,
		Name:          s.Name.Name,
		Documentation: s.Documentation,
		FilePath:      filePath,
	}
	if existing == nil {
		xs.Entries = []types.XmlSchemaEntry{entry}
		if err := ctx.Backend.CreateXmlSchema(xs); err != nil {
			return mdlerrors.NewBackend("create xml schema", err)
		}
		ctx.ReportMutation("Created", "xml schema: %s", s.Name.String())
		return nil
	}

	xs.ID = existing.ID
	xs.Excluded = existing.Excluded // model state, not script state (#914)
	xs.ExportLevel = existing.ExportLevel
	// A rewrite that carried no doc comment keeps the stored one (#1018).
	xs.Documentation = carriedDocumentation(s.DocumentationSet, s.Documentation, existing.Documentation)
	// The file keeps its element $ID when it stays the schema's one file, so
	// re-running a description writes nothing.
	if len(existing.Entries) == 1 {
		entry.ID = existing.Entries[0].ID
		entry.LocalizedContentsFormat = existing.Entries[0].LocalizedContentsFormat
		entry.LocalizedLocationFormat = existing.Entries[0].LocalizedLocationFormat
	}
	xs.Entries = []types.XmlSchemaEntry{entry}
	if err := ctx.Backend.UpdateXmlSchema(xs); err != nil {
		return mdlerrors.NewBackend("update xml schema", err)
	}
	if _, err := applyDocumentFolder(ctx, xs.ID, existingContainer, containerID); err != nil {
		return err
	}
	ctx.ReportMutation("Modified", "xml schema: %s", s.Name.String())
	return nil
}

// execDropXmlSchema handles DROP XML SCHEMA Module.Name.
func execDropXmlSchema(ctx *ExecContext, s *ast.DropXmlSchemaStmt) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	existing, err := findXmlSchema(ctx, s.Name.Module, s.Name.Name)
	if err != nil {
		return err
	}
	if existing == nil {
		return mdlerrors.NewNotFound("xml schema", s.Name.String())
	}
	if err := ctx.Backend.DeleteXmlSchema(string(existing.ID)); err != nil {
		return mdlerrors.NewBackend("drop xml schema", err)
	}
	fmt.Fprintf(ctx.Output, "Dropped xml schema: %s\n", s.Name.String())
	return nil
}

// execShowXmlSchemas handles SHOW|LIST XML SCHEMAS [IN Module].
func execShowXmlSchemas(ctx *ExecContext, s *ast.ShowXmlSchemasStmt) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	all, err := ctx.Backend.ListXmlSchemas()
	if err != nil {
		return mdlerrors.NewBackend("list xml schemas", err)
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	type row struct{ qualified, namespace, path string }
	var rows []row
	for _, xs := range all {
		mod := h.GetModuleName(h.FindModuleID(xs.ContainerID))
		if s.Module != "" && !strings.EqualFold(mod, s.Module) {
			continue
		}
		ns := ""
		if len(xs.Entries) > 0 {
			ns = xs.Entries[0].TargetNamespace
		}
		rows = append(rows, row{mod + "." + xs.Name, ns, xs.FilePath})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].qualified < rows[j].qualified })

	result := &TableResult{
		Columns: []string{"XML Schema", "Target Namespace", "File Path"},
		Summary: fmt.Sprintf("(%d xml schema(s))", len(rows)),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.qualified, r.namespace, r.path})
	}
	return writeResult(ctx, result)
}

// execDescribeXmlSchema handles DESCRIBE XML SCHEMA Module.Name, emitting
// re-executable MDL: the schema text inline as CONTENT, so describe → exec
// round-trips without the original file.
func execDescribeXmlSchema(ctx *ExecContext, s *ast.DescribeXmlSchemaStmt) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	xs, err := findXmlSchema(ctx, s.Name.Module, s.Name.Name)
	if err != nil {
		return err
	}
	if xs == nil {
		return mdlerrors.NewNotFound("xml schema", s.Name.String())
	}
	if len(xs.Entries) != 1 {
		// Studio Pro stores a file the schema includes or imports as another
		// entry, with rewritten references; CONTENT holds one file.
		fmt.Fprintf(ctx.Output, "-- xml schema %s is made of %d files (a schema that includes or imports others); "+
			"MDL can state a one-file schema only\n", s.Name, len(xs.Entries))
		return nil
	}

	if xs.Documentation != "" {
		outputJavadocIndented(ctx.Output, xs.Documentation, "")
	}
	fmt.Fprintf(ctx.Output, "create or modify xml schema %s%s\n", s.Name.String(), describeFolderClause(ctx, xs.ContainerID))
	fmt.Fprintf(ctx.Output, "  from file '%s'\n", strings.ReplaceAll(xs.FilePath, "'", "''"))
	fmt.Fprintf(ctx.Output, "  content %s;\n", xmlSchemaContentLiteral(xs.Entries[0].Contents))
	return nil
}

// xmlSchemaContentLiteral quotes schema text for CONTENT: a $$ string, which
// keeps the text verbatim, unless the text itself contains $$.
func xmlSchemaContentLiteral(text string) string {
	if !strings.Contains(text, "$$") {
		return "$$" + text + "$$"
	}
	return "'" + strings.ReplaceAll(text, "'", "''") + "'"
}
