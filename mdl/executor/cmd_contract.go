// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/dmlayout"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// listContractEntities handles SHOW CONTRACT ENTITIES FROM Module.Service.
func listContractEntities(ctx *ExecContext, name *ast.QualifiedName) error {
	if name == nil {
		return mdlerrors.NewValidation("service name required: show contract entities from Module.Service")
	}

	doc, svcQN, err := parseServiceContract(ctx, *name)
	if err != nil {
		return err
	}

	type row struct {
		entitySet  string
		entityType string
		key        string
		props      int
		navs       int
		summary    string
	}

	// Build entity set lookup
	esMap := make(map[string]string) // entity type qualified name → entity set name
	for _, es := range doc.EntitySets {
		esMap[es.EntityType] = es.Name
	}

	var rows []row

	for _, s := range doc.Schemas {
		for _, et := range s.EntityTypes {
			entitySetName := esMap[s.Namespace+"."+et.Name]
			key := strings.Join(et.KeyProperties, ", ")
			summary := et.Summary
			if len(summary) > 60 {
				summary = summary[:57] + "..."
			}

			rows = append(rows, row{entitySetName, et.Name, key, len(et.Properties), len(et.NavigationProperties), summary})
		}
	}

	if len(rows) == 0 && ctx.Format != FormatJSON {
		fmt.Fprintf(ctx.Output, "No entity types found in contract for %s.\n", svcQN)
		return nil
	}

	sort.Slice(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].entityType) < strings.ToLower(rows[j].entityType)
	})

	result := &TableResult{
		Columns: []string{"EntitySet", "EntityType", "Key", "Props", "Navs", "Summary"},
		Summary: fmt.Sprintf("(%d entity types in %s contract)", len(rows), svcQN),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.entitySet, r.entityType, r.key, r.props, r.navs, r.summary})
	}
	return writeResult(ctx, result)
}

// listContractActions handles SHOW CONTRACT ACTIONS FROM Module.Service.
func listContractActions(ctx *ExecContext, name *ast.QualifiedName) error {
	if name == nil {
		return mdlerrors.NewValidation("service name required: show contract actions from Module.Service")
	}

	doc, svcQN, err := parseServiceContract(ctx, *name)
	if err != nil {
		return err
	}

	if len(doc.Actions) == 0 && ctx.Format != FormatJSON {
		fmt.Fprintf(ctx.Output, "No actions/functions found in contract for %s.\n", svcQN)
		return nil
	}

	type row struct {
		name       string
		params     int
		returnType string
		bound      string
	}

	var rows []row

	for _, a := range doc.Actions {
		ret := a.ReturnType
		if ret == "" {
			ret = "(void)"
		}
		// Shorten namespace prefix
		if idx := strings.LastIndex(ret, "."); idx >= 0 {
			ret = ret[idx+1:]
		}
		if strings.HasPrefix(ret, "Collection(") {
			inner := ret[len("Collection(") : len(ret)-1]
			if idx := strings.LastIndex(inner, "."); idx >= 0 {
				inner = inner[idx+1:]
			}
			ret = "Collection(" + inner + ")"
		}

		bound := "No"
		if a.IsBound {
			bound = "Yes"
		}

		rows = append(rows, row{a.Name, len(a.Parameters), ret, bound})
	}

	sort.Slice(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].name) < strings.ToLower(rows[j].name)
	})

	result := &TableResult{
		Columns: []string{"Action", "Params", "ReturnType", "Bound"},
		Summary: fmt.Sprintf("(%d actions/functions in %s contract)", len(rows), svcQN),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.name, r.params, r.returnType, r.bound})
	}
	return writeResult(ctx, result)
}

// describeContractEntity handles DESCRIBE CONTRACT ENTITY Service.EntityName [FORMAT mdl].
func describeContractEntity(ctx *ExecContext, name ast.QualifiedName, format string) error {
	// Name is Module.Service.EntityName — split into service ref and entity name
	// or Module.Service (list all) — but DESCRIBE should have a specific entity
	svcName, entityName, err := splitContractRef(name)
	if err != nil {
		return err
	}

	doc, svcQN, err := parseServiceContract(ctx, svcName)
	if err != nil {
		return err
	}

	et := doc.FindEntityType(entityName)
	if et == nil {
		return mdlerrors.NewNotFoundMsg("entity type", entityName, fmt.Sprintf("entity type %q not found in contract for %s", entityName, svcQN))
	}

	if strings.EqualFold(format, "mdl") {
		return outputContractEntityMDL(ctx, et, svcQN, doc)
	}

	// Default: human-readable format
	fmt.Fprintf(ctx.Output, "%s (Key: %s)\n", et.Name, strings.Join(et.KeyProperties, ", "))
	if et.Summary != "" {
		fmt.Fprintf(ctx.Output, "  Summary: %s\n", et.Summary)
	}
	if et.Description != "" {
		fmt.Fprintf(ctx.Output, "  Description: %s\n", et.Description)
	}
	fmt.Fprintln(ctx.Output)

	// Properties, with complex types expanded the way an import would expand
	// them. Reporting `MaxQty  Shared.Uom.Quantity` — or, in the MDL form,
	// `MaxQty: String(200)` from edmToMendixType's catch-all — describes an
	// attribute that cannot exist and hides the ones that will
	// (mendixlabs/mxcli#1118).
	props, unsupported := doc.FlattenProperties(et.Properties)

	nameWidth := len("Property")
	typeWidth := len("Type")
	for _, p := range props {
		if len(p.Name) > nameWidth {
			nameWidth = len(p.Name)
		}
		typeStr := formatEdmType(p)
		if len(typeStr) > typeWidth {
			typeWidth = len(typeStr)
		}
	}

	fmt.Fprintf(ctx.Output, "  %-*s  %-*s  %s\n", nameWidth, "Property", typeWidth, "Type", "Nullable")
	fmt.Fprintf(ctx.Output, "  %s  %s  %s\n", strings.Repeat("-", nameWidth), strings.Repeat("-", typeWidth), "--------")
	for _, p := range props {
		nullable := "Yes"
		if p.Nullable != nil && !*p.Nullable {
			nullable = "No"
		}
		fmt.Fprintf(ctx.Output, "  %-*s  %-*s  %s\n", nameWidth, p.Name, typeWidth, formatEdmType(p), nullable)
	}
	if len(unsupported) > 0 {
		fmt.Fprintln(ctx.Output)
		fmt.Fprintln(ctx.Output, "  Not importable as attributes:")
		for _, u := range unsupported {
			fmt.Fprintf(ctx.Output, "    %s\n", u)
		}
	}

	// Navigation properties
	if len(et.NavigationProperties) > 0 {
		fmt.Fprintln(ctx.Output)
		fmt.Fprintln(ctx.Output, "  Navigation Properties:")
		for _, nav := range et.NavigationProperties {
			multiplicity := "0..1"
			if nav.IsMany {
				multiplicity = "*"
			}
			target := nav.TargetType
			if target == "" && nav.ToRole != "" {
				target = nav.ToRole
			}
			fmt.Fprintf(ctx.Output, "    → %-20s  (%s %s)\n", nav.Name, target, multiplicity)
		}
	}

	return nil
}

// describeContractAction handles DESCRIBE CONTRACT ACTION Service.ActionName [FORMAT mdl].
func describeContractAction(ctx *ExecContext, name ast.QualifiedName, format string) error {
	svcName, actionName, err := splitContractRef(name)
	if err != nil {
		return err
	}

	doc, svcQN, err := parseServiceContract(ctx, svcName)
	if err != nil {
		return err
	}

	var action *types.EdmAction
	for _, a := range doc.Actions {
		if strings.EqualFold(a.Name, actionName) {
			action = a
			break
		}
	}
	if action == nil {
		return mdlerrors.NewNotFoundMsg("action", actionName, fmt.Sprintf("action %q not found in contract for %s", actionName, svcQN))
	}

	fmt.Fprintf(ctx.Output, "%s\n", action.Name)
	if action.IsBound {
		fmt.Fprintln(ctx.Output, "  Bound: Yes")
	}

	if len(action.Parameters) > 0 {
		fmt.Fprintln(ctx.Output, "  Parameters:")
		for _, p := range action.Parameters {
			nullable := ""
			if p.Nullable != nil && !*p.Nullable {
				nullable = " not null"
			}
			fmt.Fprintf(ctx.Output, "    %-20s  %s%s\n", p.Name, shortenEdmType(p.Type), nullable)
		}
	}

	if action.ReturnType != "" {
		fmt.Fprintf(ctx.Output, "  Returns: %s\n", shortenEdmType(action.ReturnType))
	} else {
		fmt.Fprintln(ctx.Output, "  Returns: (void)")
	}

	return nil
}

// outputContractEntityMDL outputs a CREATE EXTERNAL ENTITY statement from contract metadata.
func outputContractEntityMDL(ctx *ExecContext, et *types.EdmEntityType, svcQN string, doc *types.EdmxDocument) error {
	// Find entity set name
	entitySetName := et.Name + "s" // fallback
	for _, es := range doc.EntitySets {
		if strings.HasSuffix(es.EntityType, "."+et.Name) || es.EntityType == et.Name {
			entitySetName = es.Name
			break
		}
	}

	// Extract module from service qualified name
	module := svcQN
	if idx := strings.Index(svcQN, "."); idx >= 0 {
		module = svcQN[:idx]
	}

	fmt.Fprintf(ctx.Output, "create external entity %s.%s\n", module, et.Name)
	fmt.Fprintf(ctx.Output, "from consumed odata service %s (\n", svcQN)
	fmt.Fprintf(ctx.Output, "    EntitySet: '%s',\n", entitySetName)
	fmt.Fprintf(ctx.Output, "    RemoteName: '%s',\n", et.Name)
	fmt.Fprintf(ctx.Output, "    Countable: Yes\n")
	fmt.Fprintln(ctx.Output, ")")
	fmt.Fprintln(ctx.Output, "(")

	props, _ := doc.FlattenProperties(et.Properties)
	for i, p := range props {
		// Skip ID properties that are not real attributes
		isKey := false
		for _, k := range et.KeyProperties {
			if p.Name == k {
				isKey = true
				break
			}
		}
		// Key-only virtual ID properties (e.g. Salesforce "ID") have no
		// corresponding external attribute — skip them.
		if isKey && strings.EqualFold(p.Name, "ID") && len(et.KeyProperties) == 1 {
			continue
		}

		attrName := attrNameForOData(p.Name, et.Name)
		mendixType := edmToMendixType(p)
		comma := ","
		if i == len(props)-1 {
			comma = ""
		}
		// When the OData property name was renamed (reserved word), show the
		// original OData name as a comment so the user knows the mapping.
		if attrName != p.Path() {
			fmt.Fprintf(ctx.Output, "    -- OData property: %s\n", p.Path())
		}
		fmt.Fprintf(ctx.Output, "    %s: %s%s\n", attrName, mendixType, comma)
	}

	fmt.Fprintln(ctx.Output, ");")

	return nil
}

// parseServiceContract finds a consumed OData service by name and parses its cached $metadata.
func parseServiceContract(ctx *ExecContext, name ast.QualifiedName) (*types.EdmxDocument, string, error) {
	services, err := ctx.Backend.ListConsumedODataServices()
	if err != nil {
		return nil, "", mdlerrors.NewBackend("list consumed OData services", err)
	}

	h, err := getHierarchy(ctx)
	if err != nil {
		return nil, "", mdlerrors.NewBackend("build hierarchy", err)
	}

	for _, svc := range services {
		modID := h.FindModuleID(svc.ContainerID)
		modName := h.GetModuleName(modID)

		if !strings.EqualFold(modName, name.Module) || !strings.EqualFold(svc.Name, name.Name) {
			continue
		}

		svcQN := modName + "." + svc.Name

		if svc.Metadata == "" {
			return nil, svcQN, mdlerrors.NewValidationf("no cached contract metadata for %s (MetadataUrl: %s). The service metadata has not been downloaded yet", svcQN, svc.MetadataUrl)
		}

		doc, err := types.ParseEdmx(svc.Metadata)
		if err != nil {
			return nil, svcQN, mdlerrors.NewBackend(fmt.Sprintf("parse contract metadata for %s", svcQN), err)
		}

		return doc, svcQN, nil
	}

	return nil, "", mdlerrors.NewNotFound("consumed OData service", name.Module+"."+name.Name)
}

// splitContractRef splits Module.Service.EntityName into (Module.Service, EntityName).
// For a 3-part name like Module.Service.Entity, it returns (Module.Service, Entity).
// For a 2-part name, it returns the name as-is and empty entity name.
func splitContractRef(name ast.QualifiedName) (ast.QualifiedName, string, error) {
	// The qualified name from the parser has Module and Name parts.
	// For "Module.Service.Entity", the parser gives Module="Module", Name="Service.Entity"
	// We need to split Name into service name and entity name.
	parts := strings.SplitN(name.Name, ".", 2)
	if len(parts) != 2 {
		return name, "", mdlerrors.NewValidationf("expected Module.Service.EntityName, got %s.%s", name.Module, name.Name)
	}

	svcName := ast.QualifiedName{
		Module: name.Module,
		Name:   parts[0],
	}
	return svcName, parts[1], nil
}

// formatEdmType returns a human-readable type string for a property.
func formatEdmType(p *types.EdmProperty) string {
	t := p.Type
	if p.MaxLength != "" {
		t += "(" + p.MaxLength + ")"
	}
	if p.Scale != "" {
		t += " Scale=" + p.Scale
	}
	return t
}

// shortenEdmType removes namespace prefix from a type name.
func shortenEdmType(t string) string {
	if strings.HasPrefix(t, "Collection(") {
		inner := t[len("Collection(") : len(t)-1]
		if idx := strings.LastIndex(inner, "."); idx >= 0 {
			inner = inner[idx+1:]
		}
		return "Collection(" + inner + ")"
	}
	if idx := strings.LastIndex(t, "."); idx >= 0 {
		return t[idx+1:]
	}
	return t
}

// edmToMendixType maps an Edm type to a Mendix attribute type string for MDL output.
func edmToMendixType(p *types.EdmProperty) string {
	switch p.Type {
	case "Edm.String":
		if p.MaxLength != "" && p.MaxLength != "max" {
			return "String(" + p.MaxLength + ")"
		}
		return "String(200)"
	case "Edm.Int32":
		return "Integer"
	case "Edm.Int64":
		return "Long"
	case "Edm.Decimal":
		return "Decimal"
	case "Edm.Boolean":
		return "Boolean"
	case "Edm.DateTime", "Edm.DateTimeOffset":
		return "DateTime"
	case "Edm.Date":
		return "DateTime"
	case "Edm.Binary":
		return "String(200)"
	case "Edm.Guid":
		return "String(36)"
	case "Edm.Double", "Edm.Single":
		return "Decimal"
	case "Edm.Byte", "Edm.SByte", "Edm.Int16":
		return "Integer"
	default:
		return "String(200)"
	}
}

// ============================================================================
// CREATE EXTERNAL ENTITIES (bulk)
// ============================================================================

// reservedEntityAttrNames are Mendix-reserved attribute names that must be
// renamed when imported from an OData property of the same name.
// The check is case-insensitive (see attrNameForOData).
//
// Every entry is one Mendix rejects with CE7247 "The name 'x' is a reserved
// word." Verified on 11.12.1 by importing a contract with a property for each
// name and prefixing disabled: seven errors, one per name below. `name` was on
// this list and is NOT among them — an external entity with an attribute
// literally named `name` builds clean, and prefixing it mangled the commonest
// property in any contract (mxcli-formula1 #28). Do not add a name here without
// a CE7247 to point at.
var reservedEntityAttrNames = map[string]bool{
	// Mendix internal identifier
	"id": true,
	// System ownership association (HasOwner / System.owner)
	"owner": true,
	// System audit associations (HasChangedBy / System.changedBy)
	"changedby": true,
	// System audit attributes (HasChangedDate / HasCreatedDate)
	"changeddate": true,
	"createddate": true,
	// Runtime type discriminator — conflicts with Mendix's internal type system
	"type": true,
	// Runtime context identifier — conflicts with Mendix OData connector internals
	"context": true,
}

// createExternalEntities handles CREATE [OR MODIFY] EXTERNAL ENTITIES FROM Module.Service [INTO Module] [ENTITIES (...)].
// It reads entity types from the cached $metadata and creates external entities in the domain model,
// populating Source, Key, and per-attribute RemoteName/RemoteType fields so the resulting BSON matches
// what Studio Pro produces.
func createExternalEntities(ctx *ExecContext, s *ast.CreateExternalEntitiesStmt) error {
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}

	doc, svcQN, err := parseServiceContract(ctx, s.ServiceRef)
	if err != nil {
		return err
	}

	// Build entity set lookup: entity type qualified name → entity set name
	esMap := make(map[string]string)
	for _, es := range doc.EntitySets {
		esMap[es.EntityType] = es.Name
	}

	// Determine target module
	targetModule := s.TargetModule
	if targetModule == "" {
		targetModule = s.ServiceRef.Module
	}

	module, err := findModule(ctx, targetModule)
	if err != nil {
		return err
	}
	dm, err := ctx.Backend.GetDomainModel(module.ID)
	if err != nil {
		return mdlerrors.NewBackend("get domain model", err)
	}

	// What new entities are placed against: the module as read, plus every
	// entity this import creates, so they clear each other as well.
	placed := &domainmodel.DomainModel{
		Entities:    append([]*domainmodel.Entity(nil), dm.Entities...),
		Annotations: dm.Annotations,
	}

	// Build a global type lookup so we can resolve BaseType references across schemas.
	typeByQualified := make(map[string]*types.EdmEntityType)
	for _, schema := range doc.Schemas {
		for _, et := range schema.EntityTypes {
			typeByQualified[schema.Namespace+"."+et.Name] = et
		}
	}

	serviceRef := s.ServiceRef.String()
	odataEnums := &odataEnumerations{byRemote: map[string]string{}}
	var created, updated, skipped, failed int
	// Attribute names the import had to change because Mendix reserves them.
	// Reported at the end so the local name never silently diverges from the
	// contract; the mapping still points at the remote property either way.
	var renamed []string
	// Contract properties that could not become attributes, with the reason.
	// Reported at the end: an import that drops a property and reports success
	// is indistinguishable from one that had nothing to drop, which is how a
	// whole set of ComplexType properties went missing unnoticed until a page
	// referencing them failed to build (mendixlabs/mxcli#1118).
	var dropped []string

	for _, sel := range bulkImportSelection(doc, s.EntityNames) {
		et, entitySet, entitySetName := sel.et, sel.entitySet, sel.entitySetName
		isTopLevel := entitySetName != ""
		existingEntity, mendixName := sel.mendixName(dm, serviceRef)

		parts := contractEntityAttributes(ctx, doc, et, typeByQualified, entitySet, isTopLevel, mendixName, module.ID, targetModule, serviceRef, odataEnums)
		dropped = append(dropped, parts.dropped...)
		renamed = append(renamed, parts.renamed...)
		attrs, keyParts := parts.attrs, parts.keyParts
		if existingEntity != nil {
			if !s.CreateOrModify {
				fmt.Fprintf(ctx.Output, "  SKIPPED: %s.%s (already exists; use create or modify to update)\n", targetModule, mendixName)
				skipped++
				continue
			}
			applyExternalEntityFields(existingEntity, et, isTopLevel, serviceRef, entitySet, keyParts, attrs)
			if err := ctx.Backend.UpdateEntity(dm.ID, existingEntity); err != nil {
				fmt.Fprintf(ctx.Output, "  FAILED: %s.%s — %v\n", targetModule, mendixName, err)
				failed++
				continue
			}
			updated++
			continue
		}

		newEntity := &domainmodel.Entity{Name: mendixName}
		newEntity.ID = model.ID(types.GenerateID())
		applyExternalEntityFields(newEntity, et, isTopLevel, serviceRef, entitySet, keyParts, attrs)
		// Placed against everything already in the module, including the
		// entities this import has just created. The old formula counted only
		// this run's entities, so an import into a populated module stacked
		// its first entity on whatever sat at (100, 100) (#1479).
		newEntity.Location = dmlayout.Place(placed, newEntity)
		if err := ctx.Backend.CreateEntity(dm.ID, newEntity); err != nil {
			fmt.Fprintf(ctx.Output, "  FAILED: %s.%s — %v\n", targetModule, mendixName, err)
			failed++
			continue
		}
		placed.Entities = append(placed.Entities, newEntity)
		created++
	}

	// Second pass: create primitive-collection NPEs (e.g. TripTag for
	// Trip.Tags = Collection(Edm.String)) and the association from the
	// parent entity to each NPE.
	//
	// OData primitive collections are a Mendix 11.0 feature: the backing
	// Rest$ODataMappedPrimitiveCollectionValue / Rest$ODataPrimitiveCollection*
	// storage types do not exist in the 10.x type cache, so writing them makes
	// `mx check` on Mendix 10.x abort the whole load with
	// TypeCacheUnknownTypeException. Pre-11 Studio Pro simply omits these
	// properties when importing an external entity, so mirror that: skip the NPEs
	// on < 11.0 (the rest of the entity imports normally).
	if pv := ctx.Backend.ProjectVersion(); pv != nil && !pv.IsAtLeast(11, 0) {
		fmt.Fprintf(ctx.Output, "Skipped primitive-collection NPEs (OData primitive collections require Mendix 11.0+; project is %s)\n", pv.ProductVersion)
	} else {
		dm, err = ctx.Backend.GetDomainModel(module.ID)
		if err == nil {
			npesCreated := createPrimitiveCollectionNPEs(ctx, dm, doc, typeByQualified, esMap, serviceRef)
			if npesCreated > 0 {
				fmt.Fprintf(ctx.Output, "Created %d primitive-collection NPEs\n", npesCreated)
			}
		}
	}

	// Third pass: walk navigation properties and create associations between
	// the entities we just created. Re-read the domain model so the NPEs
	// from the previous pass are visible.
	dm, err = ctx.Backend.GetDomainModel(module.ID)
	if err == nil {
		assocsCreated := createNavigationAssociations(ctx, dm, doc, typeByQualified, esMap, serviceRef)
		if assocsCreated > 0 {
			fmt.Fprintf(ctx.Output, "Created %d navigation associations\n", assocsCreated)
		}
	}

	fmt.Fprintf(ctx.Output, "\nFrom %s into %s: %d created, %d updated, %d skipped, %d failed\n",
		svcQN, targetModule, created, updated, skipped, failed)

	if len(dropped) > 0 {
		sort.Strings(dropped)
		fmt.Fprintf(ctx.Output, "\n  %d contract propert(y/ies) could not be imported as attributes:\n", len(dropped))
		for _, d := range dropped {
			fmt.Fprintf(ctx.Output, "    %s\n", d)
		}
	}

	if len(renamed) > 0 {
		sort.Strings(renamed)
		fmt.Fprintf(ctx.Output, "\n  %d attribute name(s) changed — Mendix reserves the contract's spelling (CE7247),\n", len(renamed))
		fmt.Fprintf(ctx.Output, "  so a page or expression must use the local name, not the one in $metadata:\n")
		for _, r := range renamed {
			fmt.Fprintf(ctx.Output, "    %s\n", r)
		}
	}

	return nil
}

// assocKey is a (parentEntityName, associationName) pair used to detect
// duplicate associations across passes.
type assocKey struct {
	parent, name string
}

// createPrimitiveCollectionNPEs walks each entity type's properties and, for
// each Collection(Edm.X) property, creates a non-persistent entity to hold
// the values plus an association from the parent entity. This mirrors how
// Studio Pro handles e.g. Trip.Tags = Collection(Edm.String) by creating a
// TripTag NPE and a Trip_TripTag ReferenceSet.
func createPrimitiveCollectionNPEs(
	ctx *ExecContext,
	dm *domainmodel.DomainModel,
	doc *types.EdmxDocument,
	typeByQualified map[string]*types.EdmEntityType,
	esMap map[string]string,
	serviceRef string,
) int {
	// Lookup parent Mendix entity by EDMX type qualified name.
	parentByQN := make(map[string]*domainmodel.Entity)
	for qn, et := range typeByQualified {
		if ent := importedEntityFor(dm, serviceRef, esMap[qn], et.Name); ent != nil {
			parentByQN[qn] = ent
		}
	}

	// Placement obstacles: the module as re-read, plus each NPE created here.
	placed := &domainmodel.DomainModel{
		Entities:    append([]*domainmodel.Entity(nil), dm.Entities...),
		Annotations: dm.Annotations,
	}

	count := 0
	for _, schema := range doc.Schemas {
		for _, et := range schema.EntityTypes {
			parentEnt := parentByQN[schema.Namespace+"."+et.Name]
			if parentEnt == nil {
				continue
			}

			// Studio Pro only creates primitive collection NPEs when the
			// parent entity is non-persistable (Rest$ODataEntityTypeSource).
			// Mendix forbids associations from a persistable to a non-
			// persistable entity (CE0001), so a top-level entity-set entity
			// can't own an NPE child.
			if parentEnt.Persistable {
				continue
			}

			// Collect inherited properties from BaseType chain (only for the
			// derived type itself — base types iterate independently).
			merged, _ := mergedPropertiesWithKey(et, typeByQualified)
			for _, p := range merged {
				if !strings.HasPrefix(p.Type, "Collection(Edm.") {
					continue
				}

				// Skip if a property of the same name was inherited from a
				// base type (the base type's iteration already created the NPE).
				if isInheritedProperty(et, p.Name, typeByQualified) {
					continue
				}

				npeName := parentEnt.Name + singular(p.Name)

				// Skip if NPE already exists (idempotent re-runs)
				if findEntityByName(dm, npeName) != nil {
					continue
				}

				// Build the inner attribute type from the element type
				innerType := p.Type[len("Collection(") : len(p.Type)-1]
				innerProp := &types.EdmProperty{
					Name:      singular(p.Name),
					Type:      innerType,
					MaxLength: p.MaxLength,
					Scale:     p.Scale,
				}

				attr := &domainmodel.Attribute{
					Name:                  singular(p.Name),
					Type:                  edmToDomainModelAttrType(innerProp, false),
					RemoteName:            p.Name,
					RemoteType:            primitiveCollectionRemoteType(innerType, p.Nullable),
					IsPrimitiveCollection: true,
				}
				attr.ID = model.ID(types.GenerateID())

				npe := &domainmodel.Entity{
					Name:              npeName,
					Persistable:       false,
					Attributes:        []*domainmodel.Attribute{attr},
					Source:            "Rest$ODataPrimitiveCollectionEntitySource",
					RemoteServiceName: serviceRef,
				}
				npe.ID = model.ID(types.GenerateID())
				// Beside its parent, but clear of it: the fixed +200/+100 offset
				// this replaces drew the helper on top of any parent wider than
				// 200px or taller than 100px, which is most of them (#1479).
				npe.Location = dmlayout.PlaceNear(placed, npe,
					model.Point{X: parentEnt.Location.X + 200, Y: parentEnt.Location.Y + 100})

				if err := ctx.Backend.CreateEntity(dm.ID, npe); err != nil {
					fmt.Fprintf(ctx.Output, "  NPE FAILED: %s — %v\n", npeName, err)
					continue
				}
				placed.Entities = append(placed.Entities, npe)
				count++

				// Create the association from the parent entity to the NPE.
				// Studio Pro names this <ParentEntityName>_<NPEName> and uses
				// Rest$ODataPrimitiveCollectionAssociationSource (a marker
				// type with no fields, paired with the NPE's source type).
				assocName := parentEnt.Name + "_" + npeName
				assoc := &domainmodel.Association{
					Name:          assocName,
					ParentID:      parentEnt.ID,
					ChildID:       npe.ID,
					Type:          domainmodel.AssociationTypeReferenceSet,
					Owner:         domainmodel.AssociationOwnerDefault,
					StorageFormat: domainmodel.StorageFormatColumn,
					Source:        "Rest$ODataPrimitiveCollectionAssociationSource",
				}
				assoc.ID = model.ID(types.GenerateID())
				if err := ctx.Backend.CreateAssociation(dm.ID, assoc); err != nil {
					fmt.Fprintf(ctx.Output, "  NPE ASSOC FAILED: %s — %v\n", assocName, err)
				}
			}
		}
	}
	return count
}

// isInheritedProperty reports whether a property name comes from one of the
// entity type's base types (rather than being defined on the type itself).
func isInheritedProperty(et *types.EdmEntityType, propName string, byQN map[string]*types.EdmEntityType) bool {
	for _, p := range et.Properties {
		if p.Name == propName {
			return false
		}
	}
	return true
}

// importedEntityFor returns the entity an import of this OData entity type
// writes to: the one already mapped to the same entity set of the same service,
// else the one carrying the type's name.
//
// The remote identity comes first because mxcli once named a top-level entity
// after its entity SET (mendixlabs/mxcli#1432). Matching on the name alone would
// make a re-import of such a module create a type-named twin mapping the same
// set, and renaming the old one would break everything written against it.
func importedEntityFor(dm *domainmodel.DomainModel, serviceRef, entitySetName, typeName string) *domainmodel.Entity {
	if entitySetName != "" {
		for _, ent := range dm.Entities {
			if ent.Source == "Rest$ODataRemoteEntitySource" &&
				ent.RemoteServiceName == serviceRef && ent.RemoteEntitySet == entitySetName {
				return ent
			}
		}
	}
	return findEntityByName(dm, typeName)
}

// bulkImportType is one entity type a `create external entities` imports:
// the type, and its entity set (nil for a type with none).
type bulkImportType struct {
	et            *types.EdmEntityType
	entitySet     *types.EdmEntitySet
	entitySetName string
}

// bulkImportSelection lists, in contract order, the entity types a
// `create external entities … [entities (…)]` imports: every type in the
// contract, or those whose type or entity set name the filter lists. The
// executor imports exactly these, and the reference check registers exactly
// these (ako/mxcli#2674), so the two cannot disagree on what the import makes.
func bulkImportSelection(doc *types.EdmxDocument, names []string) []bulkImportType {
	esByType := make(map[string]*types.EdmEntitySet)
	for _, es := range doc.EntitySets {
		esByType[es.EntityType] = es
	}
	filterSet := make(map[string]bool)
	for _, name := range names {
		filterSet[strings.ToLower(name)] = true
	}
	var out []bulkImportType
	for _, schema := range doc.Schemas {
		for _, et := range schema.EntityTypes {
			sel := bulkImportType{et: et, entitySet: esByType[schema.Namespace+"."+et.Name]}
			if sel.entitySet != nil {
				sel.entitySetName = sel.entitySet.Name
			}
			// The filter matches the type name OR the entity set name.
			if len(filterSet) > 0 && !filterSet[strings.ToLower(et.Name)] && !filterSet[strings.ToLower(sel.entitySetName)] {
				continue
			}
			out = append(out, sel)
		}
	}
	return out
}

// mendixName is the name the import gives the entity, and the stored entity
// it updates, if any. The entity TYPE name, as Studio Pro names it ("Part" for
// entity set "Parts", "Person" for "People"); naming it after the set broke
// every script written against Studio Pro's name (mendixlabs/mxcli#1432). An
// entity an older mxcli imported under the set name is still found, by its
// remote identity, and keeps the name pages and microflows already use. dm may
// be nil: a module the script has yet to create holds nothing to find.
func (sel bulkImportType) mendixName(dm *domainmodel.DomainModel, serviceRef string) (*domainmodel.Entity, string) {
	if dm == nil {
		return nil, sel.et.Name
	}
	if existing := importedEntityFor(dm, serviceRef, sel.entitySetName, sel.et.Name); existing != nil {
		return existing, existing.Name
	}
	return nil, sel.et.Name
}

// findEntityByName returns a domain model entity by name, or nil if not found.
func findEntityByName(dm *domainmodel.DomainModel, name string) *domainmodel.Entity {
	for _, ent := range dm.Entities {
		if ent.Name == name {
			return ent
		}
	}
	return nil
}

// primitiveCollectionRemoteType formats the OData remote type string the way
// Studio Pro stores it for a Collection(Edm.X) — bracketed with the Nullable
// and Unicode attributes spelled out, e.g.
//
//	Collection([Edm.String Nullable=False Unicode=True])
//	Collection([Edm.Int32 Nullable=False])
func primitiveCollectionRemoteType(innerType string, nullable *bool) string {
	nullableStr := "True"
	if nullable != nil && !*nullable {
		nullableStr = "False"
	}
	if innerType == "Edm.String" {
		return fmt.Sprintf("Collection([%s Nullable=%s Unicode=True])", innerType, nullableStr)
	}
	return fmt.Sprintf("Collection([%s Nullable=%s])", innerType, nullableStr)
}

// singular returns a naive singular form of an English plural by stripping a
// trailing "s". Good enough for OData property names like "Tags" → "Tag".
// Doesn't handle irregular plurals.
func singular(name string) string {
	if strings.HasSuffix(name, "ies") {
		return name[:len(name)-3] + "y"
	}
	if strings.HasSuffix(name, "es") && !strings.HasSuffix(name, "ses") {
		return name[:len(name)-2]
	}
	if strings.HasSuffix(name, "s") {
		return name[:len(name)-1]
	}
	return name
}

// createNavigationAssociations walks the navigation properties of every entity
// type in the schema and creates a corresponding Mendix association for each
// one whose target also exists as an entity in this domain model. Inherited
// navigation properties from BaseType chains are walked too.
//
// Each association uses Rest$ODataRemoteAssociationSource so Studio Pro can
// map it back to the OData navigation property. Per-association
// CreatableFromParent / UpdatableFromParent come from the entity set's
// Org.OData.Capabilities.V1.{Insert,Update}Restrictions/Non*NavigationProperties
// annotations.
func createNavigationAssociations(
	ctx *ExecContext,
	dm *domainmodel.DomainModel,
	doc *types.EdmxDocument,
	typeByQualified map[string]*types.EdmEntityType,
	esMap map[string]string,
	serviceRef string,
) int {
	// Build per-entity-type lookup of nav property name → restricted flags,
	// plus a direct entity-set lookup so we can read the base Insertable /
	// Updatable defaults for the FROM entity.
	type navRestrictions struct {
		nonInsertable map[string]bool
		nonUpdatable  map[string]bool
	}
	restrictionsByType := make(map[string]navRestrictions)
	esByType := make(map[string]*types.EdmEntitySet)
	for _, es := range doc.EntitySets {
		r := navRestrictions{
			nonInsertable: make(map[string]bool),
			nonUpdatable:  make(map[string]bool),
		}
		for _, name := range es.NonInsertableNavigationProperties {
			r.nonInsertable[name] = true
		}
		for _, name := range es.NonUpdatableNavigationProperties {
			r.nonUpdatable[name] = true
		}
		restrictionsByType[es.EntityType] = r
		esByType[es.EntityType] = es
	}
	// Build a lookup from EDMX type qualified name → existing Mendix entity.
	mendixByType := make(map[string]*domainmodel.Entity)
	for qn, et := range typeByQualified {
		if ent := importedEntityFor(dm, serviceRef, esMap[qn], et.Name); ent != nil {
			mendixByType[qn] = ent
		}
	}

	// Track associations we've already created to avoid duplicates from
	// inherited nav properties. existingAssocs is keyed by association name (for
	// uniqueness/renaming); existingNav is keyed by the OData nav-property name
	// so a re-import skips a nav property that already has an association instead
	// of creating a numerically-suffixed duplicate (Friends, Friends2, …). The
	// nav-property key relies on RemoteParentNavigationProperty, which the
	// legacy read preserves; the modelsdk read does not, so the natural
	// association name (== nav-property name) is the fallback skip signal.
	existingAssocs, existingNav := indexExistingAssociations(dm)

	// The association an earlier import made for a navigation property, keyed
	// like existingNav, so a partnered end imported the old way can be named.
	navAssoc := make(map[assocKey]*domainmodel.Association)
	entityName := make(map[model.ID]string, len(dm.Entities))
	for _, ent := range dm.Entities {
		entityName[ent.ID] = ent.Name
	}
	for _, a := range dm.Associations {
		if p, ok := entityName[a.ParentID]; ok && a.RemoteParentNavigationProperty != "" {
			navAssoc[assocKey{p, a.RemoteParentNavigationProperty}] = a
		}
	}
	// Partnered navigations Mendix does not offer, and associations from an
	// earlier import that map a partnered end the way that is CE6618.
	var unavailable, stale []string

	// How many navigation properties lead from one entity type to another: an
	// unmapped association is only taken for a navigation when it cannot be
	// meant for a different one between the same two entities.
	navTargets := make(map[assocKey]int)
	for _, schema := range doc.Schemas {
		for _, et := range schema.EntityTypes {
			for _, np := range et.NavigationProperties {
				if np.ContainsTarget {
					continue
				}
				target := strings.TrimSuffix(strings.TrimPrefix(np.Type, "Collection("), ")")
				navTargets[assocKey{schema.Namespace + "." + et.Name, target}]++
			}
		}
	}
	claimed := make(map[model.ID]bool)
	var adopted []*domainmodel.Association
	var adoptedFor []string

	count := 0
	for _, schema := range doc.Schemas {
		for _, et := range schema.EntityTypes {
			parentQN := schema.Namespace + "." + et.Name
			parentEnt := mendixByType[parentQN]
			if parentEnt == nil {
				continue
			}

			for _, np := range et.NavigationProperties {
				// ContainsTarget=true navigation properties refer to OData
				// contained entities (e.g. Person.Trips). Studio Pro doesn't
				// create an association for these — the contained entities
				// are reached via the parent entity, not by association.
				if np.ContainsTarget {
					continue
				}

				// Resolve target type qualified name
				targetTypeName := np.Type
				isMany := false
				if strings.HasPrefix(targetTypeName, "Collection(") && strings.HasSuffix(targetTypeName, ")") {
					targetTypeName = targetTypeName[len("Collection(") : len(targetTypeName)-1]
					isMany = true
				}
				childEnt := mendixByType[targetTypeName]
				if childEnt == nil {
					continue // target type isn't in our project
				}

				// Mendix forbids associations from a persistable entity to a
				// non-persistable entity (CE0001). Skip these for now —
				// Studio Pro doesn't create them either when the target is
				// stored as Rest$ODataEntityTypeSource (Persistable=false).
				if parentEnt.Persistable && !childEnt.Persistable {
					continue
				}

				// A navigation property with a Partner is one END of a
				// bidirectional relationship, and Mendix does not treat the ends
				// separately (mendixlabs/mxcli#1231). Measured on 11.12.1, with
				// importing each end as its own association as the baseline —
				// CE6618 "Navigation 'Lines' from external entity 'Buffer' to
				// 'Line' is not available in the OData service" on every end:
				//
				//	one-to-many    ONE association, from the single-valued end,
				//	               naming both properties          0 errors
				//	many-to-many   no form builds — one association, two, or
				//	one-to-one     Owner Both: CE6618 on both ends
				//
				// So a one-to-many pair is created once, by its single-valued end
				// (it holds the reference, so it is the FROM entity), and the
				// other two are not created at all and are reported instead.
				// The unpartnered collection navigations beside them in the same
				// contract build clean, which is what makes Partner the line.
				partner := partnerNavigation(np, parentQN, typeByQualified[targetTypeName])
				if partner != nil {
					partnerMany := strings.HasPrefix(partner.Type, "Collection(")
					if isMany == partnerMany {
						if prior := navAssoc[assocKey{parentEnt.Name, np.Name}]; prior != nil {
							stale = append(stale, prior.Name)
						}
						// Once per pair: from the end that sorts first.
						if parentQN+"/"+np.Name <= targetTypeName+"/"+partner.Name {
							kind := "many-to-many"
							if !isMany {
								kind = "one-to-one"
							}
							unavailable = append(unavailable, fmt.Sprintf("%s.%s / %s.%s (%s)",
								parentEnt.Name, np.Name, childEnt.Name, partner.Name, kind))
						}
						continue
					}
					if isMany {
						// The single-valued end creates the association; one
						// an earlier import made from this end is CE6618.
						if prior := navAssoc[assocKey{parentEnt.Name, np.Name}]; prior != nil {
							stale = append(stale, prior.Name)
						}
						continue
					}
					if prior := navAssoc[assocKey{parentEnt.Name, np.Name}]; prior != nil &&
						prior.RemoteChildNavigationProperty == "" {
						stale = append(stale, prior.Name)
					}
				}

				// Re-import dedup: if this nav property already has an
				// association on the parent, skip it — otherwise a second import
				// creates a numerically-suffixed duplicate (Friends, Friends2,
				// Friends3 …). Match by the OData nav-property name when the read
				// preserves it (legacy), else by the natural association name
				// (== nav-property name; the modelsdk read drops the nav prop).
				if existingNav[assocKey{parentEnt.Name, np.Name}] ||
					existingAssocs[assocKey{parentEnt.Name, np.Name}] {
					continue
				}

				assocType := domainmodel.AssociationTypeReference
				if isMany {
					assocType = domainmodel.AssociationTypeReferenceSet
				}

				// Per-association capability defaults. For a top-level FROM
				// entity (has its own entity set), CreatableFromParent /
				// UpdatableFromParent follow the entity set's Insertable /
				// Updatable annotations — silent metadata means the service
				// doesn't advertise write support, so default to false.
				// For contained/derived FROM entities (no entity set), both
				// default to true because the relationship is mutated via
				// the parent's write flow. Per-nav overrides from
				// Non{Insertable,Updatable}NavigationProperties still apply.
				creatable := true
				updatable := true
				if es, ok := esByType[parentQN]; ok {
					creatable = es.Insertable != nil && *es.Insertable
					updatable = es.Updatable != nil && *es.Updatable
				}
				if r, ok := restrictionsByType[parentQN]; ok {
					if r.nonInsertable[np.Name] {
						creatable = false
					}
					if r.nonUpdatable[np.Name] {
						updatable = false
					}
				}

				assoc := &domainmodel.Association{
					ParentID:                       parentEnt.ID,
					ChildID:                        childEnt.ID,
					Type:                           assocType,
					Owner:                          domainmodel.AssociationOwnerDefault,
					StorageFormat:                  domainmodel.StorageFormatColumn,
					Source:                         "Rest$ODataRemoteAssociationSource",
					RemoteParentNavigationProperty: np.Name,
					Navigability2:                  "ParentToChild",
					CreatableFromParent:            creatable,
					UpdatableFromParent:            updatable,
				}
				if partner != nil {
					// The child end's capabilities come from the TARGET's entity
					// set, exactly as the parent end's come from the source's.
					creatableFromChild := true
					updatableFromChild := true
					if es, ok := esByType[targetTypeName]; ok {
						creatableFromChild = es.Insertable != nil && *es.Insertable
						updatableFromChild = es.Updatable != nil && *es.Updatable
					}
					if r, ok := restrictionsByType[targetTypeName]; ok {
						if r.nonInsertable[partner.Name] {
							creatableFromChild = false
						}
						if r.nonUpdatable[partner.Name] {
							updatableFromChild = false
						}
					}
					assoc.RemoteChildNavigationProperty = partner.Name
					assoc.Navigability2 = "BothDirections"
					assoc.CreatableFromChild = creatableFromChild
					assoc.UpdatableFromChild = updatableFromChild
				}
				// An association between the two entities that has no OData
				// mapping takes this navigation property, under the name it has.
				// It was made in place of the generated one (or rebuilt from
				// describe output, which does not print the mapping), is CE6597
				// "A local association between two external entities is not
				// allowed" as it stands, and a second association beside it
				// was what the re-import added (ako/mxcli#2675).
				if local := unmappedAssociation(dm, assoc, claimed, navTargets[assocKey{parentQN, targetTypeName}]); local != nil {
					mapNavAssociation(local, assoc)
					claimed[local.ID] = true
					adopted = append(adopted, local)
					adoptedFor = append(adoptedFor, fmt.Sprintf("%s (%s.%s)", local.Name, parentEnt.Name, np.Name))
					existingNav[assocKey{parentEnt.Name, np.Name}] = true
					if partner != nil {
						existingNav[assocKey{childEnt.Name, partner.Name}] = true
					}
					continue
				}

				// An association name must be unique within a module and may
				// not collide with any entity name (CE0065). When the OData
				// nav property name collides with an existing entity, append
				// a numeric suffix.
				assocName := uniqueAssocName(np.Name, parentEnt.Name, dm, existingAssocs)
				assoc.Name = assocName
				assoc.ID = model.ID(types.GenerateID())

				if err := ctx.Backend.CreateAssociation(dm.ID, assoc); err != nil {
					fmt.Fprintf(ctx.Output, "  ASSOC FAILED: %s.%s — %v\n", parentEnt.Name, assocName, err)
					continue
				}
				existingAssocs[assocKey{parentEnt.Name, assocName}] = true
				existingNav[assocKey{parentEnt.Name, np.Name}] = true
				if partner != nil {
					existingNav[assocKey{childEnt.Name, partner.Name}] = true
				}
				count++
			}
		}
	}

	if len(adopted) > 0 {
		writeAdoptedNavAssociations(ctx, dm, adopted, adoptedFor)
	}

	if len(unavailable) > 0 {
		sort.Strings(unavailable)
		fmt.Fprintf(ctx.Output, "\n  %d partnered navigation pair(s) not imported — Mendix does not offer a\n", len(unavailable))
		fmt.Fprintf(ctx.Output, "  bidirectional many-to-many or one-to-one navigation, and an association\n")
		fmt.Fprintf(ctx.Output, "  for either end fails the build with CE6618:\n")
		for _, u := range unavailable {
			fmt.Fprintf(ctx.Output, "    %s\n", u)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		fmt.Fprintf(ctx.Output, "\n  %d association(s) from an earlier import map one end of a partnered\n", len(stale))
		fmt.Fprintf(ctx.Output, "  navigation separately, which fails the build with CE6618. Drop them and\n")
		fmt.Fprintf(ctx.Output, "  re-run this import:\n")
		prefix := ""
		if mod := moduleNameOfDomainModel(ctx, dm); mod != "" {
			prefix = mod + "."
		}
		for _, name := range stale {
			fmt.Fprintf(ctx.Output, "    drop association %s%s;\n", prefix, name)
		}
	}
	return count
}

// unmappedAssociation returns the association in dm that links want's two
// entities with want's type and carries no OData navigation mapping, when it
// can only be meant for want's navigation property: it is not taken yet, and
// navs (the navigation properties between the two entity types) is one.
func unmappedAssociation(dm *domainmodel.DomainModel, want *domainmodel.Association, claimed map[model.ID]bool, navs int) *domainmodel.Association {
	if navs != 1 {
		return nil
	}
	for _, a := range dm.Associations {
		if a.ParentID == want.ParentID && a.ChildID == want.ChildID && a.Type == want.Type &&
			a.RemoteParentNavigationProperty == "" && !claimed[a.ID] {
			return a
		}
	}
	return nil
}

// mapNavAssociation copies the OData mapping of the association the import
// would create (from) onto an existing one (to), keeping to's name, identity,
// owner, storage and documentation.
func mapNavAssociation(to, from *domainmodel.Association) {
	to.Source = from.Source
	to.RemoteParentNavigationProperty = from.RemoteParentNavigationProperty
	to.RemoteChildNavigationProperty = from.RemoteChildNavigationProperty
	to.Navigability2 = from.Navigability2
	to.CreatableFromParent = from.CreatableFromParent
	to.UpdatableFromParent = from.UpdatableFromParent
	to.CreatableFromChild = from.CreatableFromChild
	to.UpdatableFromChild = from.UpdatableFromChild
}

// writeAdoptedNavAssociations stores the mapping put on existing associations.
// UpdateDomainModel writes the association list as it is given, so it is
// applied to a fresh read, which holds the associations this import created
// meanwhile.
func writeAdoptedNavAssociations(ctx *ExecContext, dm *domainmodel.DomainModel, adopted []*domainmodel.Association, names []string) {
	fresh, err := ctx.Backend.GetDomainModel(dm.ContainerID)
	if err != nil || fresh == nil {
		fmt.Fprintf(ctx.Output, "  ASSOC FAILED: could not re-read the domain model to map %s: %v\n", strings.Join(names, ", "), err)
		return
	}
	byID := make(map[model.ID]*domainmodel.Association, len(fresh.Associations))
	for _, a := range fresh.Associations {
		byID[a.ID] = a
	}
	for _, a := range adopted {
		if f := byID[a.ID]; f != nil && f != a {
			mapNavAssociation(f, a)
		}
	}
	if err := ctx.Backend.UpdateDomainModel(fresh); err != nil {
		fmt.Fprintf(ctx.Output, "  ASSOC FAILED: mapping %s — %v\n", strings.Join(names, ", "), err)
		return
	}
	invalidateDomainModelsCache(ctx)
	sort.Strings(names)
	fmt.Fprintf(ctx.Output, "Mapped %d existing association(s) to their navigation property, keeping the name:\n", len(names))
	for _, n := range names {
		fmt.Fprintf(ctx.Output, "    %s\n", n)
	}
}

// partnerNavigation returns the navigation property on the target type that np
// names as its Partner, provided it points back at np's own type — or nil when
// np is one-directional. A Partner that does not lead back is malformed
// metadata, and treating it as one-directional is what Mendix can still map.
func partnerNavigation(np *types.EdmNavigationProperty, ownerQN string, target *types.EdmEntityType) *types.EdmNavigationProperty {
	if np.Partner == "" || target == nil {
		return nil
	}
	for _, other := range target.NavigationProperties {
		if other.Name != np.Partner || other.ContainsTarget {
			continue
		}
		back := strings.TrimSuffix(strings.TrimPrefix(other.Type, "Collection("), ")")
		if back == ownerQN {
			return other
		}
	}
	return nil
}

// indexExistingAssociations builds the two lookup tables the re-import dedup
// needs, both keyed by (parent entity name, name):
//
//   - byName — the association's own name.
//   - byNav  — the OData navigation property it was generated from.
//
// byNav is the one that matters, and it is not a convenience. Association names
// are unique per MODULE, so the second entity with a `season` nav property gets
// `season_2`. Such an association can never match itself by name, so without
// byNav a re-import recreates it — computing a fresh suffix each time, two more
// per run, unbounded and invisible to `mx check` (mxcli-formula1 §50).
//
// byNav is only populated for associations that carry
// RemoteParentNavigationProperty, which is why the modelsdk reader must read the
// OData source back; dropping it there silently reduced this to the name match.
func indexExistingAssociations(dm *domainmodel.DomainModel) (byName, byNav map[assocKey]bool) {
	byName = make(map[assocKey]bool)
	byNav = make(map[assocKey]bool)
	parentName := make(map[model.ID]string, len(dm.Entities))
	for _, ent := range dm.Entities {
		parentName[ent.ID] = ent.Name
	}
	for _, a := range dm.Associations {
		p, ok := parentName[a.ParentID]
		if !ok {
			continue
		}
		byName[assocKey{p, a.Name}] = true
		if a.RemoteParentNavigationProperty != "" {
			byNav[assocKey{p, a.RemoteParentNavigationProperty}] = true
		}
		// A partnered pair is one association; its other end is reached from
		// the child entity under the child navigation property.
		if c, ok := parentName[a.ChildID]; ok && a.RemoteChildNavigationProperty != "" {
			byNav[assocKey{c, a.RemoteChildNavigationProperty}] = true
		}
	}
	return byName, byNav
}

// uniqueAssocName returns a Mendix-safe association name for an OData nav
// property: the nav property's own name, unless it collides with an entity or
// an association already in the module (CE0065) — then `<Parent>_<NavProperty>`,
// the Mendix convention, and a numeric suffix only if that is taken as well.
// The suffix used to come first, so Product's nav `Category` became
// `Category_2` beside the entity Category (ako/mxcli#2354).
func uniqueAssocName(base, parent string, dm *domainmodel.DomainModel, existingAssocs map[assocKey]bool) string {
	collides := func(name string) bool {
		// Mendix compares the names in a module without regard to case: the
		// nav `season` beside the entity `Season` is CE0065 (ako/mxcli#2675).
		for _, ent := range dm.Entities {
			if strings.EqualFold(ent.Name, name) {
				return true
			}
		}
		for k := range existingAssocs {
			if strings.EqualFold(k.name, name) {
				return true
			}
		}
		return false
	}
	if !collides(base) {
		return base
	}
	if parent != "" {
		qualified := parent + "_" + base
		if !collides(qualified) {
			return qualified
		}
		base = qualified
	}
	for i := 2; i < 100; i++ {
		candidate := fmt.Sprintf("%s_%d", base, i)
		if !collides(candidate) {
			return candidate
		}
	}
	return base
}

// applyExternalEntityFields stamps the Source/RemoteServiceName/Key/Attributes
// fields on a domain model entity, choosing the right BSON source type based on
// whether the entity has its own entity set.
//
// Top-level entities (have an entity set) → Rest$ODataRemoteEntitySource.
// Derived/abstract/contained types → Rest$ODataEntityTypeSource.
//
// When entitySet is non-nil, its parsed capability annotations
// (InsertRestrictions/UpdateRestrictions/DeleteRestrictions) override the
// optimistic defaults.
func applyExternalEntityFields(
	ent *domainmodel.Entity,
	et *types.EdmEntityType,
	isTopLevel bool,
	serviceRef string,
	entitySet *types.EdmEntitySet,
	keyParts []*domainmodel.RemoteKeyPart,
	attrs []*domainmodel.Attribute,
) {
	ent.RemoteServiceName = serviceRef
	ent.RemoteEntityName = et.Name
	ent.RemoteKeyParts = keyParts
	ent.Attributes = attrs

	if isTopLevel {
		ent.Source = "Rest$ODataRemoteEntitySource"
		ent.Persistable = true
		ent.RemoteEntitySet = entitySet.Name
		// Countable follows the contract when it says so. OData's own default is
		// countable, so an unannotated set stays true — but a service that
		// declares CountRestrictions/Countable=false and an app that says true is
		// CE6630 ("marked Countable=False in the OData service, but True in the
		// app"), which is the whole point of generating from $metadata.
		ent.Countable = entitySet.Countable == nil || *entitySet.Countable
		// Capabilities default to false (Mendix's conservative read-only default)
		// when the entity set has no Insert/Delete restriction annotation — an
		// unannotated service is treated as read-only, and the app must match or
		// mx check reports CE6630 (verified against the TripPin RESTier service,
		// whose metadata has zero capability annotations). Only an explicit
		// annotation turns a capability on.
		// Rest$ODataRemoteEntitySource has no Updatable field; updatability
		// is expressed per attribute via Rest$ODataMappedValue.
		ent.Creatable = entitySet.Insertable != nil && *entitySet.Insertable
		ent.Deletable = entitySet.Deletable != nil && *entitySet.Deletable
		ent.Updatable = false
		// Skip/Top follow the contract for the same reason Countable does. They
		// were stamped true regardless, which made `TopSupported: No` on the
		// PUBLISHING side unusable: the contract correctly said Bool="false", the
		// consuming app said true, and the consumer failed to build with CE6630
		// "'Seasons' is marked supports $top=False in the OData service, but True
		// in the app". OData's own default is supported, so an unannotated set
		// stays true (mxcli-formula1 §42).
		ent.SkipSupported = entitySet.SkipSupported == nil || *entitySet.SkipSupported
		ent.TopSupported = entitySet.TopSupported == nil || *entitySet.TopSupported
		// CreateChangeLocally is deliberately NOT set. Unlike the capability flags
		// above it cannot be derived from the service contract — it is a local
		// modelling choice ("Allow creating and changing objects locally"), so
		// stamping it here reset the user's setting on every re-import (#782). A
		// newly-created entity arrives zero-valued, which is Mendix's default.
		return
	}

	// Derived / abstract / contained-target entity (no entity set)
	ent.Source = "Rest$ODataEntityTypeSource"
	ent.Persistable = false
	ent.IsOpen = et.IsOpen
	ent.RemoteEntitySet = ""
	// CRUD/skip/top fields are not used for entity-type sources; clear them
	// in case we're updating an existing entity that previously had them.
	ent.Countable = false
	ent.Creatable = false
	ent.Deletable = false
	ent.Updatable = false
	ent.SkipSupported = false
	ent.TopSupported = false
	// An entity-type source has no CreateChangeLocally in storage (the writer does
	// not emit one), so clear it when an entity is re-imported as a derived type.
	ent.CreateChangeLocally = false
}

// mergedPropertiesWithKey walks the BaseType chain of an entity type and
// returns the merged property list (base properties first, then derived) along
// with the key property names from the root of the chain.
func mergedPropertiesWithKey(et *types.EdmEntityType, byQualified map[string]*types.EdmEntityType) ([]*types.EdmProperty, []string) {
	// Walk to the root, collecting types in order from base → derived.
	chain := []*types.EdmEntityType{et}
	current := et
	for current.BaseType != "" {
		parent := byQualified[current.BaseType]
		if parent == nil {
			break
		}
		chain = append([]*types.EdmEntityType{parent}, chain...)
		current = parent
	}

	var merged []*types.EdmProperty
	seen := make(map[string]bool)
	for _, t := range chain {
		for _, p := range t.Properties {
			if seen[p.Name] {
				continue
			}
			seen[p.Name] = true
			merged = append(merged, p)
		}
	}

	// The key always comes from the root of the chain.
	keyProps := chain[0].KeyProperties
	return merged, keyProps
}

// attrNameForOData returns a Mendix-safe attribute name for an OData property.
// Reserved names like Id and Name collide with Mendix's built-in entity members,
// so they get prefixed with the entity name (e.g. "Id" → "PhotoId").
func attrNameForOData(propName, entityName string) string {
	if reservedEntityAttrNames[strings.ToLower(propName)] {
		return entityName + propName
	}
	return propName
}

// edmToDomainModelAttrType converts an EDM property to a domainmodel attribute type.
// isKey forces a non-zero length for string keys: Mendix forbids unlimited
// strings as part of an external entity key (CE6121).
func edmToDomainModelAttrType(p *types.EdmProperty, isKey bool) domainmodel.AttributeType {
	switch p.Type {
	case "Edm.String":
		// Studio Pro stores Length=0 (unlimited) for OData strings without MaxLength.
		length := 0
		if p.MaxLength != "" && p.MaxLength != "max" {
			fmt.Sscanf(p.MaxLength, "%d", &length)
		}
		if isKey && length == 0 {
			length = 100 // Mendix requires bounded length for key attributes
		}
		return &domainmodel.StringAttributeType{Length: length}
	case "Edm.Int32", "Edm.Int16", "Edm.Byte", "Edm.SByte":
		return &domainmodel.IntegerAttributeType{}
	case "Edm.Int64":
		return &domainmodel.LongAttributeType{}
	case "Edm.Decimal", "Edm.Double", "Edm.Single":
		return &domainmodel.DecimalAttributeType{}
	case "Edm.Boolean":
		return &domainmodel.BooleanAttributeType{}
	case "Edm.DateTime", "Edm.DateTimeOffset":
		// LocalizeDate true is what the writer emitted before it wrote the
		// property at all (#743), and what Studio Pro stores for an imported
		// Edm.DateTimeOffset.
		return &domainmodel.DateTimeAttributeType{LocalizeDate: true}
	case "Edm.Date":
		// A date has no time of day to shift: Mendix refuses it localized, CE4598
		// "Cannot localize this attribute. The remote type of this attribute is
		// 'Edm.Date', which does not support Localize" (ako/mxcli#2676). Studio
		// Pro's import sets Localize off.
		return &domainmodel.DateTimeAttributeType{LocalizeDate: false}
	case "Edm.Guid":
		return &domainmodel.StringAttributeType{Length: 36}
	case "Edm.Binary":
		return &domainmodel.BinaryAttributeType{}
	default:
		return &domainmodel.StringAttributeType{Length: 0}
	}
}

// unlocalizeEdmDates turns Localize off on each attribute mapped to an Edm.Date.
// Mendix accepts no other value there (CE4598, ako/mxcli#2676), so it overrides
// a stored LocalizeDate the rewrite carried, which an import by an earlier build
// left true; without this, re-running the import could not repair it.
func unlocalizeEdmDates(attrs []*domainmodel.Attribute) {
	for _, a := range attrs {
		if a == nil || a.RemoteType != "Edm.Date" {
			continue
		}
		if dt, ok := a.Type.(*domainmodel.DateTimeAttributeType); ok {
			dt.LocalizeDate = false
		}
	}
}

// edmToAstDataType converts an Edm property to an AST data type.
func edmToAstDataType(p *types.EdmProperty) ast.DataType {
	switch p.Type {
	case "Edm.String":
		length := 200
		if p.MaxLength != "" && p.MaxLength != "max" {
			if n, err := fmt.Sscanf(p.MaxLength, "%d", &length); n == 0 || err != nil {
				length = 200
			}
		}
		return ast.DataType{Kind: ast.TypeString, Length: length}
	case "Edm.Int32":
		return ast.DataType{Kind: ast.TypeInteger}
	case "Edm.Int64":
		return ast.DataType{Kind: ast.TypeLong}
	case "Edm.Decimal":
		return ast.DataType{Kind: ast.TypeDecimal}
	case "Edm.Boolean":
		return ast.DataType{Kind: ast.TypeBoolean}
	case "Edm.DateTime", "Edm.DateTimeOffset", "Edm.Date":
		return ast.DataType{Kind: ast.TypeDateTime}
	case "Edm.Double", "Edm.Single":
		return ast.DataType{Kind: ast.TypeDecimal}
	case "Edm.Byte", "Edm.SByte", "Edm.Int16":
		return ast.DataType{Kind: ast.TypeInteger}
	case "Edm.Guid":
		return ast.DataType{Kind: ast.TypeString, Length: 36}
	case "Edm.Binary":
		return ast.DataType{Kind: ast.TypeString, Length: 200}
	default:
		return ast.DataType{Kind: ast.TypeString, Length: 200}
	}
}

// ============================================================================
// AsyncAPI Contract Commands
// ============================================================================

// listContractChannels handles SHOW CONTRACT CHANNELS FROM Module.Service.
func listContractChannels(ctx *ExecContext, name *ast.QualifiedName) error {
	if name == nil {
		return mdlerrors.NewValidation("service name required: show contract channels from Module.Service")
	}

	doc, svcQN, err := parseAsyncAPIContract(ctx, *name)
	if err != nil {
		return err
	}

	if len(doc.Channels) == 0 && ctx.Format != FormatJSON {
		fmt.Fprintf(ctx.Output, "No channels found in contract for %s.\n", svcQN)
		return nil
	}

	type row struct {
		channel   string
		operation string
		opID      string
		message   string
	}

	var rows []row

	for _, ch := range doc.Channels {
		rows = append(rows, row{ch.Name, ch.OperationType, ch.OperationID, ch.MessageRef})
	}

	result := &TableResult{
		Columns: []string{"Channel", "Operation", "OperationID", "Message"},
		Summary: fmt.Sprintf("(%d channels in %s contract)", len(rows), svcQN),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.channel, r.operation, r.opID, r.message})
	}
	return writeResult(ctx, result)
}

// listContractMessages handles SHOW CONTRACT MESSAGES FROM Module.Service.
func listContractMessages(ctx *ExecContext, name *ast.QualifiedName) error {
	if name == nil {
		return mdlerrors.NewValidation("service name required: show contract messages from Module.Service")
	}

	doc, svcQN, err := parseAsyncAPIContract(ctx, *name)
	if err != nil {
		return err
	}

	if len(doc.Messages) == 0 && ctx.Format != FormatJSON {
		fmt.Fprintf(ctx.Output, "No messages found in contract for %s.\n", svcQN)
		return nil
	}

	type row struct {
		name        string
		title       string
		contentType string
		props       int
	}

	var rows []row

	for _, msg := range doc.Messages {
		rows = append(rows, row{msg.Name, msg.Title, msg.ContentType, len(msg.Properties)})
	}

	sort.Slice(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].name) < strings.ToLower(rows[j].name)
	})

	result := &TableResult{
		Columns: []string{"Message", "Title", "ContentType", "Props"},
		Summary: fmt.Sprintf("(%d messages in %s contract)", len(rows), svcQN),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.name, r.title, r.contentType, r.props})
	}
	return writeResult(ctx, result)
}

// describeContractMessage handles DESCRIBE CONTRACT MESSAGE Module.Service.MessageName.
func describeContractMessage(ctx *ExecContext, name ast.QualifiedName) error {
	svcName, msgName, err := splitContractRef(name)
	if err != nil {
		return err
	}

	doc, svcQN, err := parseAsyncAPIContract(ctx, svcName)
	if err != nil {
		return err
	}

	msg := doc.FindMessage(msgName)
	if msg == nil {
		return mdlerrors.NewNotFoundMsg("message", msgName, fmt.Sprintf("message %q not found in contract for %s", msgName, svcQN))
	}

	fmt.Fprintf(ctx.Output, "%s\n", msg.Name)
	if msg.Title != "" {
		fmt.Fprintf(ctx.Output, "  Title: %s\n", msg.Title)
	}
	if msg.Description != "" {
		fmt.Fprintf(ctx.Output, "  Description: %s\n", msg.Description)
	}
	if msg.ContentType != "" {
		fmt.Fprintf(ctx.Output, "  ContentType: %s\n", msg.ContentType)
	}

	if len(msg.Properties) > 0 {
		fmt.Fprintln(ctx.Output)
		nameWidth := len("Property")
		typeWidth := len("Type")
		for _, p := range msg.Properties {
			if len(p.Name) > nameWidth {
				nameWidth = len(p.Name)
			}
			t := asyncTypeString(p)
			if len(t) > typeWidth {
				typeWidth = len(t)
			}
		}

		fmt.Fprintf(ctx.Output, "  %-*s  %-*s\n", nameWidth, "Property", typeWidth, "Type")
		fmt.Fprintf(ctx.Output, "  %s  %s\n", strings.Repeat("-", nameWidth), strings.Repeat("-", typeWidth))
		for _, p := range msg.Properties {
			fmt.Fprintf(ctx.Output, "  %-*s  %-*s\n", nameWidth, p.Name, typeWidth, asyncTypeString(p))
		}
	}

	return nil
}

// parseAsyncAPIContract finds a business event service by name and parses its cached AsyncAPI document.
func parseAsyncAPIContract(ctx *ExecContext, name ast.QualifiedName) (*types.AsyncAPIDocument, string, error) {
	services, err := ctx.Backend.ListBusinessEventServices()
	if err != nil {
		return nil, "", mdlerrors.NewBackend("list business event services", err)
	}

	h, err := getHierarchy(ctx)
	if err != nil {
		return nil, "", mdlerrors.NewBackend("build hierarchy", err)
	}

	for _, svc := range services {
		modID := h.FindModuleID(svc.ContainerID)
		modName := h.GetModuleName(modID)

		if !strings.EqualFold(modName, name.Module) || !strings.EqualFold(svc.Name, name.Name) {
			continue
		}

		svcQN := modName + "." + svc.Name

		if svc.Document == "" {
			// A publisher caches no contract — Studio Pro renders one on export
			// and stores nothing. Its channels and messages are in the stored
			// Definition, though, and the channel id there is the topic other
			// apps bind to, so project the definition rather than refusing the
			// read (ako/mxcli#2381, #2384 §5.4).
			if doc := contractFromDefinition(svc); doc != nil {
				return doc, svcQN, nil
			}
			return nil, svcQN, mdlerrors.NewValidationf("no AsyncAPI contract for %s: it has neither a cached contract (a consumed service) nor a definition (a published one)", svcQN)
		}

		doc, err := types.ParseAsyncAPI(svc.Document)
		if err != nil {
			return nil, svcQN, mdlerrors.NewBackend(fmt.Sprintf("parse AsyncAPI contract for %s", svcQN), err)
		}

		return doc, svcQN, nil
	}

	return nil, "", mdlerrors.NewNotFound("business event service", name.Module+"."+name.Name)
}

// contractFromDefinition projects a published business event service's stored
// definition into the shape the contract readers expect. It is a view of what is
// stored, not a rendering of the AsyncAPI document Studio Pro exports: only the
// values the model actually holds are filled in, and OperationID is left empty
// because a publisher stores none (Studio Pro mints `receive<Message>Events` at
// export time, which is the renderer's business — #2384 part E).
//
// OperationType follows AsyncAPI 2's direction, which is the *other* app's point
// of view: a message this service publishes is one others `subscribe` to, which
// is what Studio Pro writes and what CanSubscribe records.
func contractFromDefinition(svc *model.BusinessEventService) *types.AsyncAPIDocument {
	if svc == nil || svc.Definition == nil {
		return nil
	}
	doc := &types.AsyncAPIDocument{
		Title:      svc.Definition.ServiceName,
		DocVersion: "1.0.0",
	}
	for _, ch := range svc.Definition.Channels {
		for _, msg := range ch.Messages {
			op := "publish"
			if msg.CanSubscribe {
				op = "subscribe"
			}
			doc.Channels = append(doc.Channels, &types.AsyncAPIChannel{
				Name:          ch.ChannelName,
				OperationType: op,
				MessageRef:    msg.MessageName,
			})
			m := &types.AsyncAPIMessage{
				Name:        msg.MessageName,
				Description: msg.Description,
				ContentType: "application/json",
			}
			for _, a := range msg.Attributes {
				m.Properties = append(m.Properties, &types.AsyncAPIProperty{
					Name: a.AttributeName,
					Type: a.AttributeType,
				})
			}
			doc.Messages = append(doc.Messages, m)
		}
	}
	return doc
}

// asyncTypeString formats an AsyncAPI property type for display.
func asyncTypeString(p *types.AsyncAPIProperty) string {
	if p.Format != "" {
		return p.Type + " (" + p.Format + ")"
	}
	return p.Type
}

// --- Executor method wrappers for backward compatibility ---

// contractEntityParts is what one contract entity type becomes: its
// attributes (each mapped to its property), its key, and the properties that
// could not be imported or had to be renamed, with the reason.
type contractEntityParts struct {
	attrs    []*domainmodel.Attribute
	keyParts []*domainmodel.RemoteKeyPart
	dropped  []string
	renamed  []string
}

// contractEntityAttributes builds an entity type's attributes and key from
// the contract, as Studio Pro imports them. The bulk import and the single
// `create external entity` both write what this returns, so an attribute is
// mapped the same way whichever statement wrote it (ako/mxcli#2497).
func contractEntityAttributes(ctx *ExecContext, doc *types.EdmxDocument, et *types.EdmEntityType,
	typeByQualified map[string]*types.EdmEntityType, entitySet *types.EdmEntitySet, isTopLevel bool,
	mendixName string, moduleID model.ID, targetModule, serviceRef string, odataEnums *odataEnumerations) contractEntityParts {
	var dropped, renamed []string

	// Resolve the merged property and key set by walking the BaseType chain.
	mergedProps, keyProps := mergedPropertiesWithKey(et, typeByQualified)

	// Expand complex-typed properties into one attribute per leaf, the
	// way Studio Pro imports them (MaxQty -> MaxQty_UoMNId,
	// MaxQty_QuantityValue). Without this every such property fell
	// through the `!strings.HasPrefix(p.Type, "Edm.")` drop below and
	// vanished without a word, and the loss surfaced much later as
	// CE1613 on a page written against the attributes Studio Pro would
	// have made (mendixlabs/mxcli#1118).
	flatProps, nestedComplex := doc.FlattenProperties(mergedProps)
	for _, u := range nestedComplex {
		dropped = append(dropped, fmt.Sprintf("%s.%s", mendixName, u))
	}

	keyPropSet := make(map[string]bool)
	for _, k := range keyProps {
		keyPropSet[k] = true
	}

	// Build key parts from the resolved key (root entity in the chain)
	var keyParts []*domainmodel.RemoteKeyPart
	for _, keyName := range keyProps {
		var keyProp *types.EdmProperty
		for _, p := range mergedProps {
			if p.Name == keyName {
				keyProp = p
				break
			}
		}
		if keyProp == nil {
			continue
		}
		keyParts = append(keyParts, &domainmodel.RemoteKeyPart{
			Name:       attrNameForOData(keyName, et.Name),
			RemoteName: keyName,
			RemoteType: keyProp.Type,
			Type:       edmToDomainModelAttrType(keyProp, true),
			// The key part has its own Filterable, which mxbuild compares with
			// the service's — the same restrictions the attribute follows.
			NotFilterable: !entitySet.AttrFilterable(keyName),
		})
	}

	// Capability defaults follow Mendix's CONSERVATIVE model: an OData
	// entity set with no InsertRestrictions/UpdateRestrictions annotation
	// is treated as read-only (Creatable/Updatable = false). Verified
	// against `mx check` on the TripPin RESTier service — its metadata has
	// zero capability annotations, and Mendix reports the entities as
	// Creatable=False, so the app must match or CE6630 fires. Only an
	// explicit annotation flips a capability on. Non-top-level (contained/
	// derived) types default true — they are mutated via their parent's
	// write flow. (The earlier permissive default regressed this; the
	// service that motivated #729 was a narrower ETag/Concurrency case.)
	defaultCreatable := false
	if !isTopLevel {
		defaultCreatable = true
	}
	if entitySet != nil && entitySet.Insertable != nil {
		defaultCreatable = *entitySet.Insertable
	}

	// Updatable does NOT follow UpdateRestrictions, and that asymmetry
	// with Creatable right above it is the whole of this rule: NO
	// attribute of a top-level entity is updatable, and EVERY attribute
	// of a non-top-level one is, because the latter is written through
	// its parent's flow.
	//
	// Measured on mxbuild 11.12.1 across ten contract shapes, each a
	// top-level set mxbuild reads as updatable and each answering
	// False — inline <Record>, typed <Record Type=…>,
	// UpdateMethod=PATCH, +NonUpdatableProperties +DeleteRestrictions,
	// unannotated, external <Annotations Target=…>,
	// Core.Permissions/ReadWrite, Core.OptimisticConcurrency (ETag),
	// DeepUpdateSupport/Supported=true, and NonUpdatableProperties
	// naming ONLY the key. That last one is what closes it: the service
	// lists `Id` as the sole non-updatable property, i.e. asserts that
	// the others ARE updatable, and mxbuild still says False. Following
	// the annotation is one CE6630 per attribute.
	//
	// It is not "the entity is read-only" — Creatable follows
	// Insertable on the very same attributes. It is not the model's
	// "allow creating and changing objects locally" either: setting
	// AllowCreateChangeLocally=Yes left the expectation at False. An
	// external object can be changed in memory and passed to an
	// external action, which is what that flag governs; this one
	// mirrors what the endpoint itself accepts.
	//
	// entitySet.Updatable and NonUpdatableProperties are therefore read
	// but never consulted here. They are left in place deliberately: if
	// a contract is ever found that mxbuild does treat as updatable,
	// this is where the per-property list becomes load-bearing again —
	// and the key would then need its own guard, since mxbuild computes
	// a top-level key as non-updatable independently (one CE6630 per
	// key part, measured across the same ten shapes).
	defaultUpdatable := !isTopLevel
	nonInsertable := make(map[string]bool)
	nonUpdatable := make(map[string]bool)
	// Filter/Sort restrictions name the properties the service refuses to
	// filter or sort on. Marking them filterable anyway is CE6630
	// ("'latitude' is marked Filterable=False in the OData service, but
	// True in the app") — one per property, on an import whose whole job
	// is to match the contract.
	// Both restrictions have two shapes — a per-property exclusion list and
	// a whole-set boolean — so they are resolved by EdmEntitySet rather
	// than read field by field here; consulting one shape and not the
	// other is what produced 28 × CE6630 on a single service
	// (mxcli-formula1 §48). AttrFilterable/AttrSortable are nil-safe.
	if entitySet != nil {
		for _, name := range entitySet.NonInsertableProperties {
			nonInsertable[name] = true
		}
		for _, name := range entitySet.NonUpdatableProperties {
			nonUpdatable[name] = true
		}
	}

	// Build attributes from the flattened property set
	var attrs []*domainmodel.Attribute
	for _, p := range flatProps {
		// Drop collection-of-primitive — handled separately as primitive
		// collection NPEs below.
		if strings.HasPrefix(p.Type, "Collection(") {
			continue
		}
		// An enum-typed property becomes an enumeration attribute of an
		// enumeration generated from the contract's EnumType, as Studio
		// Pro imports it (ako/mxcli#2477). It was dropped, and the
		// attribute written back by hand was CE6612 (a stored, not a
		// mapped, value) or, with a plain enumeration, CE4597.
		var enumType domainmodel.AttributeType
		if et := doc.FindEnumType(p.Type); et != nil && !strings.HasPrefix(p.Type, "Edm.") {
			qn, why := odataEnums.ensure(ctx, moduleID, targetModule, serviceRef, p.Type, et)
			if why != "" {
				dropped = append(dropped, fmt.Sprintf("%s.%s (%s) — %s", mendixName, p.Path(), p.Type, why))
				continue
			}
			enumType = &domainmodel.EnumerationAttributeType{EnumerationRef: qn}
		}
		// Anything still not an Edm type after the flatten is an entity
		// reference or a complex type this document does not declare.
		// Neither can become an attribute — but say so: silence here is
		// what made mendixlabs/mxcli#1118 cost a build to discover.
		if enumType == nil && !strings.HasPrefix(p.Type, "Edm.") {
			dropped = append(dropped, fmt.Sprintf("%s.%s (%s) — not a supported attribute type", mendixName, p.Path(), p.Type))
			continue
		}
		// Drop Edm.Duration — Mendix has no native duration type and
		// Studio Pro skips these properties.
		if p.Type == "Edm.Duration" {
			dropped = append(dropped, fmt.Sprintf("%s.%s (Edm.Duration) — Mendix has no duration type; Studio Pro skips it too", mendixName, p.Path()))
			continue
		}

		// Contract-side lookups key on the property PATH, which is what
		// the service names in a PropertyPath annotation and what a
		// $filter would address: "MaxQty/QuantityValue", not the local
		// attribute name.
		remoteName := p.Path()

		isKey := keyPropSet[p.Name]

		creatable := defaultCreatable
		updatable := defaultUpdatable
		if nonInsertable[remoteName] || p.Computed {
			creatable = false
		}
		if nonUpdatable[remoteName] || p.Computed || p.Immutable {
			updatable = false
		}
		// The key of a top-level entity is non-updatable for a reason
		// of its own — a key cannot be changed after the object exists,
		// which is the symptom that was reported ("'DefinitionId' is
		// marked Updatable=False in the OData service, but True in the
		// app") — but it needs no guard here, because defaultUpdatable
		// already answers false for every top-level attribute. On a
		// NON-top-level entity the key goes the other way and must stay
		// updatable: clearing it there is CE6630 inverted, measured on
		// the live TripPin contract over Trip, PlanItem, Event, Flight,
		// PublicTransportation, Employee and Manager. `UserName` is the
		// two-sided control inside that one document — False on Person
		// (an entity set), True on Employee and Manager (derived).
		// A property reached through a complex type carries NONE of the
		// four capabilities, whatever the entity set says.
		//
		// Creatable/Updatable follow "External entities that contain
		// attributes of complex types can only be read or deleted. They
		// cannot be created, updated, or used in external actions"
		// (Consumed OData Service Requirements), measured on 11.12.1
		// against a contract annotated Insertable=true AND
		// Updatable=true: Mendix still reports them Creatable=False /
		// Updatable=False, so following the entity set is two CE6630 per
		// attribute.
		//
		// Filterable/Sortable go the same way, but ONLY on an entity
		// with no entity set. A flattened attribute is queryable exactly
		// where its entity is: measured on TripPin (11.12.1), which
		// carries no capability annotations at all, Mendix reports
		//
		//	Person   (entity set People)      HomeAddress_Address  True
		//	Employee (derived, no entity set) HomeAddress_Address  False
		//	Manager  (derived, no entity set) BossOffice_Address   False
		//	Event    (derived, no entity set) OccursAt_BuildingInfo False
		//
		// so CE6630 fires in BOTH directions and a blanket answer cannot
		// be right: stamping false everywhere is "marked Filterable=True
		// in the OData service, but False in the app" on People, and
		// leaving the default true is the same sentence inverted on the
		// other three. Manager.BossOffice is Manager's OWN property, so
		// the split is the entity set, not inheritance.
		//
		// Ordinary attributes of a derived type stay filterable — this
		// is a property of the flattening, not of derived types.
		filterable := entitySet.AttrFilterable(remoteName)
		sortable := entitySet.AttrSortable(remoteName)
		if p.RemotePath != "" {
			creatable = false
			updatable = false
			if !isTopLevel {
				filterable = false
				sortable = false
			}
		}

		attrName := attrNameForOData(p.Name, et.Name)
		if attrName != p.Name {
			// Never let a rename be discovered later, when a page written
			// against the published $metadata fails with "The selected
			// attribute … no longer exists" (mxcli-formula1 #28).
			renamed = append(renamed, fmt.Sprintf("%s.%s: %s -> %s", mendixName, p.Name, p.Name, attrName))
		}
		attrType := enumType
		if attrType == nil {
			attrType = edmToDomainModelAttrType(p, isKey)
		}
		attr := &domainmodel.Attribute{
			Name:       attrName,
			Type:       attrType,
			RemoteName: remoteName,
			RemoteType: p.Type,
			Filterable: filterable,
			Sortable:   sortable,
			Creatable:  creatable,
			Updatable:  updatable,
		}
		attr.ID = model.ID(types.GenerateID())
		attrs = append(attrs, attr)
	}

	return contractEntityParts{attrs: attrs, keyParts: keyParts, dropped: dropped, renamed: renamed}
}
