// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"
)

// validateFlowMappingRefs resolves the mapping every `import from mapping` and
// `export to mapping` in a flow body names (ako/mxcli#3083, mendixlabs/mxcli#2145).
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
		for _, qn := range refs.importMappings {
			if len(stored) == 0 || unjudged(qn, inScript) {
				continue
			}
			module, name, _ := strings.Cut(qn, ".")
			if im, err := ctx.Backend.GetImportMappingByQualifiedName(module, name); err == nil && im != nil {
				continue
			}
			errors = append(errors, fmt.Sprintf(
				"import mapping not found: %s (referenced by import from mapping; exec refuses the script)%s",
				qn, nearNamesIn(stored, module)))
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
		for _, qn := range refs.exportMappings {
			if len(stored) == 0 || unjudged(qn, inScript) {
				continue
			}
			module, name, _ := strings.Cut(qn, ".")
			if em, err := ctx.Backend.GetExportMappingByQualifiedName(module, name); err == nil && em != nil {
				continue
			}
			errors = append(errors, fmt.Sprintf(
				"export mapping not found: %s (referenced by export to mapping; mxbuild CE1613 \"The selected export mapping … no longer exists\")%s",
				qn, nearNamesIn(stored, module)))
		}
	}
	return errors
}
