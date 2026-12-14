// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// mappingRef is one mapping a statement names. site is the statement, for the
// message; execRefuses marks the one site exec itself refuses (an `import from
// mapping` needs the mapping's result entity), where every other site is
// written as given and fails the build with CE1613.
type mappingRef struct {
	name        string
	site        string
	execRefuses bool
}

// publishedRestMappingErrors resolves the import and export mapping each
// published REST operation names (follow-up to ako/mxcli#3083). Exec writes a
// missing one as given; mx check 11.13.0 reports CE1613 at the operation.
func publishedRestMappingErrors(ctx *ExecContext, sc *scriptContext, s *ast.CreatePublishedRestServiceStmt) []string {
	if !ctx.Connected() {
		return nil
	}
	refs := &flowRefCollector{}
	for _, res := range s.Resources {
		if res == nil {
			continue
		}
		for _, op := range res.Operations {
			if op == nil {
				continue
			}
			site := fmt.Sprintf("published rest operation %s %s '%s'", s.Name.String(), strings.ToUpper(op.HTTPMethod), res.Name)
			if op.ImportMapping != "" {
				refs.importMappings = append(refs.importMappings, mappingRef{name: op.ImportMapping, site: site})
			}
			if op.ExportMapping != "" {
				refs.exportMappings = append(refs.exportMappings, mappingRef{name: op.ExportMapping, site: site})
			}
		}
	}
	return validateFlowMappingRefs(ctx, sc, refs)
}

// validateFlowMappingRefs resolves the mapping every `import from mapping`,
// `export to mapping` and REST call in a flow body names, and those a published
// REST operation names (ako/mxcli#3083, mendixlabs/mxcli#2145).
//
// Neither was resolved, so a misspelt name passed check. Exec refuses a
// missing import mapping (addImportFromMappingAction: an activity without its
// result entity makes the project unloadable); it writes a missing export
// mapping as given, and mxbuild fails it with CE1613 "The selected export
// mapping … no longer exists" (measured on 11.14.0). The judgement is the
// backend lookup exec itself makes, so the two cannot drift.
//
// A mapping the script creates is not in the project yet, and a module the
// script creates, renames or fills opaquely cannot be judged from the
// statements. An empty project listing means the backend could not answer,
// not that the project has no mappings, and is not judged either.
func validateFlowMappingRefs(ctx *ExecContext, sc *scriptContext, refs *flowRefCollector) []string {
	if len(refs.importMappings) == 0 && len(refs.exportMappings) == 0 {
		return nil
	}
	unjudged := func(qn string, inScript map[string]bool) bool {
		module, _, ok := strings.Cut(qn, ".")
		if !ok || sc == nil {
			return !ok
		}
		if inScript[qn] || sc.opaqueScript || sc.modules[module] || sc.renamedModules[module] || sc.opaqueModules[module] {
			return true
		}
		for _, kind := range []string{"importmapping", "exportmapping"} {
			if sc.indirectDocs[kind+":"+qn] {
				return true
			}
		}
		return false
	}
	h, _ := getHierarchy(ctx)
	var errors []string

	if len(refs.importMappings) > 0 {
		stored := map[string]bool{}
		if all, err := ctx.Backend.ListImportMappings(); err == nil && h != nil {
			for _, im := range all {
				if im != nil {
					stored[h.GetQualifiedName(im.ContainerID, im.Name)] = true
				}
			}
		}
		var inScript map[string]bool
		if sc != nil {
			inScript = sc.importMappings
		}
		for _, ref := range refs.importMappings {
			qn := ref.name
			if len(stored) == 0 || unjudged(qn, inScript) {
				continue
			}
			module, name, _ := strings.Cut(qn, ".")
			if im, err := ctx.Backend.GetImportMappingByQualifiedName(module, name); err == nil && im != nil {
				continue
			}
			consequence := `mxbuild CE1613 "The selected import mapping … no longer exists"`
			if ref.execRefuses {
				consequence = "exec refuses the script"
			}
			errors = append(errors, fmt.Sprintf(
				"import mapping not found: %s (referenced by %s; %s)%s",
				qn, ref.site, consequence, nearNamesIn(stored, module)))
		}
	}

	if len(refs.exportMappings) > 0 {
		stored := map[string]bool{}
		if all, err := ctx.Backend.ListExportMappings(); err == nil && h != nil {
			for _, em := range all {
				if em != nil {
					stored[h.GetQualifiedName(em.ContainerID, em.Name)] = true
				}
			}
		}
		var inScript map[string]bool
		if sc != nil {
			inScript = sc.exportMappings
		}
		for _, ref := range refs.exportMappings {
			qn := ref.name
			if len(stored) == 0 || unjudged(qn, inScript) {
				continue
			}
			module, name, _ := strings.Cut(qn, ".")
			if em, err := ctx.Backend.GetExportMappingByQualifiedName(module, name); err == nil && em != nil {
				continue
			}
			errors = append(errors, fmt.Sprintf(
				"export mapping not found: %s (referenced by %s; mxbuild CE1613 \"The selected export mapping … no longer exists\")%s",
				qn, ref.site, nearNamesIn(stored, module)))
		}
	}
	return errors
}
