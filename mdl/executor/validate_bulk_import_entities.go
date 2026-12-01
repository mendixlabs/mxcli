// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"os"
	"strings"

	"github.com/mendixlabs/mxcli/internal/pathutil"
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// collectBulkImportEntities registers the entities each `create external
// entities from …` in the script will create, read from the service's
// contract with the executor's own selection and naming (bulkImportSelection).
// Without it a script that imports and then uses an entity was refused as
// "entity not found" by the check exec runs first (ako/mxcli#2674).
//
// The contract is the one exec will import from: a client the script creates
// before the import is read from its MetadataUrl, resolved against the
// project directory as exec resolves it; otherwise the stored client's cached
// $metadata. Only a local contract file is read here — exec fetches an HTTP
// one, the check does not go to the network. A contract the check cannot read
// registers nothing, so the reference stays an error, and the reason is kept
// to explain it (unreadableImports): the check cannot vouch for an entity it
// has not seen, and exec would report the same failure to import.
func (sc *scriptContext) collectBulkImportEntities(ctx *ExecContext, prog *ast.Program) {
	clients := map[string]string{} // lower-cased Module.Client -> MetadataUrl, as the script declares it
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateODataClientStmt:
			clients[strings.ToLower(s.Name.String())] = s.MetadataUrl
		case *ast.CreateExternalEntitiesStmt:
			target := s.TargetModule
			if target == "" {
				target = s.ServiceRef.Module
			}
			if target == "" {
				continue
			}
			doc, err := bulkImportContract(ctx, s.ServiceRef, clients)
			if err != nil {
				if sc.unreadableImports[target] == "" {
					sc.unreadableImports[target] = fmt.Sprintf("create external entities from %s: %v", s.ServiceRef.String(), err)
				}
				continue
			}
			dm := storedDomainModel(ctx, target)
			for _, sel := range bulkImportSelection(doc, s.EntityNames) {
				_, name := sel.mendixName(dm, s.ServiceRef.String())
				sc.entities[target+"."+name] = true
			}
		}
	}
}

// bulkImportContract is the contract a bulk import reads: from the script's
// own client if it declares one earlier, else from the project.
func bulkImportContract(ctx *ExecContext, ref ast.QualifiedName, clients map[string]string) (*types.EdmxDocument, error) {
	if rawURL, inScript := clients[strings.ToLower(ref.String())]; inScript {
		if rawURL == "" {
			return nil, fmt.Errorf("the client declares no MetadataUrl")
		}
		normalized, err := normalizeMetadataURL(ctx, rawURL)
		if err != nil {
			return nil, err
		}
		path := pathutil.PathFromURL(normalized)
		if path == "" {
			return nil, fmt.Errorf("the contract at %s is fetched by exec; the check does not fetch it", normalized)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read contract: %w", err)
		}
		return types.ParseEdmx(string(body))
	}
	doc, _, err := parseServiceContract(ctx, ref)
	return doc, err
}

// storedDomainModel is the module's stored domain model, or nil when the
// module does not exist yet (the script creates it).
func storedDomainModel(ctx *ExecContext, module string) *domainmodel.DomainModel {
	mod, err := findModule(ctx, module)
	if err != nil || mod == nil {
		return nil
	}
	dm, err := ctx.Backend.GetDomainModel(mod.ID)
	if err != nil {
		return nil
	}
	return dm
}

// unreadableImportHint explains an entity-not-found in a module a bulk import
// targets whose contract the check could not read.
func (sc *scriptContext) unreadableImportHint(entityQN string) string {
	if sc == nil {
		return ""
	}
	if reason := sc.unreadableImports[qualifiedNameModule(entityQN)]; reason != "" {
		return " — the script imports external entities into this module, but the check could not read the contract (" +
			reason + "), so it cannot tell whether the import creates it"
	}
	return ""
}
