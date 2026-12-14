// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"errors"
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// schemaPathError is a mapping's JSON side not resolving against its JSON
// structure — the refusals exec makes in buildImportMappingElementModel,
// buildExportMappingElementModel and resolveSchemaRoot. Typed so check can run
// those same builders and report exactly these, and none of the refusals that
// depend on what else the script creates (a converter or handler microflow).
type schemaPathError struct{ msg string }

func (e *schemaPathError) Error() string { return e.msg }

func schemaPathErrorf(format string, args ...any) error {
	return &schemaPathError{msg: fmt.Sprintf(format, args...)}
}

// ValidateMappingSchemaPaths refuses an import or export mapping whose `root`
// path or JSON member names something the JSON structure does not have
// (ako/mxcli#3084, #3085; mendixlabs/mxcli#2146, #2147). Exec refused both,
// naming what would have worked, while check passed: check judged only the
// attribute side of a mapping line (MDL127), and memberPrimitiveType reads an
// unknown member as "not judged".
//
// It does not model the resolution: it runs exec's own — resolveJsonStructureSource,
// resolveSchemaRoot and the element builders — so check and exec cannot drift
// (docs-wiki/bug-patterns/check-mxbuild-drift.md). Only a structure the project
// holds is judged; one the script creates or replaces is written by exec before
// the mapping, from a snippet this does not re-derive.
func ValidateMappingSchemaPaths(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil || open == nil {
		return nil
	}
	scriptStructures := map[string]bool{}
	for _, stmt := range prog.Statements {
		if s, ok := stmt.(*ast.CreateJsonStructureStmt); ok {
			scriptStructures[s.Name.String()] = true
		}
	}
	var out []linter.Violation
	report := func(kind string, name ast.QualifiedName, err error) {
		var pe *schemaPathError
		if !errors.As(err, &pe) {
			return
		}
		out = append(out, linter.Violation{
			RuleID:   mappingValueRule, // the JSON side of the line MDL127 judges
			Severity: linter.SeverityError,
			Location: linter.Location{Module: name.Module, DocumentType: kind, DocumentName: name.Name},
			Message:  fmt.Sprintf("%s %s: %s — exec refuses the statement", kind, name, pe.msg),
			Suggestion: "Name a member the JSON structure has (DESCRIBE JSON STRUCTURE lists them); " +
				"the raw JSON key and the exposed name both resolve.",
		})
	}
	// resolve indexes the mapping's structure and its root as exec does, or
	// says (ok false) the mapping is not judged here.
	resolve := func(schemaKind string, ref ast.QualifiedName, schemaRoot string) (b backend.FullBackend, idx *jsonSchemaIndex, rootPath string, err error, ok bool) {
		if schemaKind != "JSON_STRUCTURE" || ref.Module == "" || scriptStructures[ref.String()] {
			return nil, nil, "", nil, false
		}
		b = open()
		if b == nil {
			return nil, nil, "", nil, false
		}
		// A structure that does not resolve is its own refusal, not this rule's.
		idx, rerr := resolveJsonStructureSource(b, ref)
		if rerr != nil || idx == nil || !idx.resolvable() {
			return nil, nil, "", nil, false
		}
		if schemaRoot != "" {
			je, rerr := resolveSchemaRoot(idx, schemaRoot)
			if rerr != nil {
				return b, idx, "", rerr, true
			}
			rootPath = je.Path
		}
		return b, idx, rootPath, nil, true
	}
	for _, stmt := range prog.Statements {
		switch m := stmt.(type) {
		case *ast.CreateImportMappingStmt:
			b, idx, rootPath, err, ok := resolve(m.SchemaKind, m.SchemaRef, m.SchemaRoot)
			if !ok {
				continue
			}
			if err == nil && m.RootElement != nil {
				_, err = buildImportMappingElementModel(m.Name.Module, m.RootElement, "", rootPath, b, idx, true)
			}
			report("import mapping", m.Name, err)
		case *ast.CreateExportMappingStmt:
			b, idx, rootPath, err, ok := resolve(m.SchemaKind, m.SchemaRef, m.SchemaRoot)
			if !ok {
				continue
			}
			if err == nil && m.RootElement != nil {
				_, err = buildExportMappingElementModel(m.Name.Module, m.RootElement, "", rootPath, idx, b, true)
			}
			report("export mapping", m.Name, err)
		}
	}
	return out
}
