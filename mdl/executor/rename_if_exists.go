// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// renameIfExistsSkip decides a `rename <kind> if exists Old to New` before
// anything else looks at it (mendixlabs/mxcli#1691). The guard makes a re-run
// of a script a no-op: once the rename has happened the source is gone, and a
// script that then creates a thin wrapper under the old name has the new name
// taken. Either way the rename is skipped, so the second run neither fails nor
// renames the wrapper. It returns the notice to print, or "" when the rename
// goes ahead (or the statement is not guarded).
//
// Only an element of the same kind counts as taking the new name: one of
// another kind (a nanoflow where a microflow is renamed) is a real clash, and
// the name-clash check still refuses it. Check and exec ask the same question
// of the same listings, so check accepts what exec skips.
func renameIfExistsSkip(ctx *ExecContext, s *ast.RenameStmt) string {
	if s == nil || !s.IfExists || s.DryRun || !ctx.Connected() {
		return ""
	}
	if s.ObjectType == "module" {
		if _, err := findModule(ctx, s.Name.Module); err != nil {
			return fmt.Sprintf("module not found: %s, skipped (if exists)", s.Name.Module)
		}
		if _, err := findModule(ctx, s.NewName); err == nil {
			return fmt.Sprintf("module %s already exists, skipped (if exists)", s.NewName)
		}
		return ""
	}
	names := renameKindNames(ctx, s.ObjectType)
	// An empty listing means the backend could not answer, not that the
	// project has none: the handler decides.
	if len(names) == 0 {
		return ""
	}
	label := renameKindLabel(s.ObjectType)
	oldQN := s.Name.String()
	newQN := s.Name.Module + "." + s.NewName
	if !names[strings.ToLower(oldQN)] {
		return fmt.Sprintf("%s not found: %s, skipped (if exists)", label, oldQN)
	}
	if !strings.EqualFold(oldQN, newQN) && names[strings.ToLower(newQN)] {
		return fmt.Sprintf("%s %s already exists, skipped (if exists)", label, newQN)
	}
	return ""
}

// renameKindNames lists the project's elements of one rename kind by lowercased
// qualified name — Mendix compares element names case-insensitively. nil means
// the kind has no listing here, and the guard then leaves the rename to its
// handler.
func renameKindNames(ctx *ExecContext, kind string) map[string]bool {
	var names map[string]bool
	switch kind {
	case "entity":
		names = buildEntityQualifiedNames(ctx)
	case "microflow":
		names = buildMicroflowQualifiedNames(ctx)
	case "nanoflow":
		names = buildNanoflowQualifiedNames(ctx)
	case "page":
		names = buildPageQualifiedNames(ctx)
	case "snippet":
		names = buildSnippetQualifiedNames(ctx)
	case "enumeration":
		names = buildEnumerationQualifiedNames(ctx)
	case "association":
		names = buildAssociationQualifiedNames(ctx)
	case "constant":
		names, _ = buildConstantQualifiedNames(ctx)
	case "workflow":
		names = buildWorkflowQualifiedNames(ctx)
	case "javaaction":
		names = buildJavaActionQualifiedNames(ctx)
	case "importmapping":
		names = buildImportMappingQualifiedNames(ctx)
	case "exportmapping":
		names = map[string]bool{}
		if h, err := getHierarchy(ctx); err == nil {
			if ems, err := ctx.Backend.ListExportMappings(); err == nil {
				for _, em := range ems {
					names[h.GetQualifiedName(em.ContainerID, em.Name)] = true
				}
			}
		}
	case "jsonstructure":
		names = map[string]bool{}
		if h, err := getHierarchy(ctx); err == nil {
			if jss, err := ctx.Backend.ListJsonStructures(); err == nil {
				for _, js := range jss {
					names[h.GetQualifiedName(js.ContainerID, js.Name)] = true
				}
			}
		}
	default:
		return nil
	}
	lower := make(map[string]bool, len(names))
	for qn := range names {
		lower[strings.ToLower(qn)] = true
	}
	return lower
}

// renameKindLabel is the kind as a message spells it.
func renameKindLabel(kind string) string {
	if kind == "javaaction" {
		return "java action"
	}
	return renameDocLabel(kind)
}
