// SPDX-License-Identifier: Apache-2.0

// Package executor - CREATE / DROP / LIST / DESCRIBE TESTFLOW
package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/doccomment"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// testflowAsMicroflow is the microflow a testflow's body is checked as: the
// same body under a header with no parameters and no return value. A testflow
// IS a microflow body to every body rule (variables, references, templates),
// so check runs the microflow validation on this rather than a copy of it.
func testflowAsMicroflow(s *ast.CreateTestflowStmt) *ast.CreateMicroflowStmt {
	return &ast.CreateMicroflowStmt{
		CreateGuard:       s.CreateGuard,
		Name:              s.Name,
		Body:              s.Body,
		Documentation:     s.Documentation,
		DocumentationSet:  s.DocumentationSet,
		Folder:            s.Folder,
		CreateOrModify:    s.CreateOrModify,
		Excluded:          s.Excluded,
		ApplyEntityAccess: s.ApplyEntityAccess,
	}
}

// execCreateTestflow handles CREATE [OR MODIFY] TESTFLOW. It mirrors
// execCreateRule without parameters or a return type: a Microflows$Testflow
// stores neither (the dialog's return type is "Nothing"), and no module-role
// security, so there is nothing to grant.
func execCreateTestflow(ctx *ExecContext, s *ast.CreateTestflowStmt) error {
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	if strings.TrimSpace(s.Name.Name) == "" {
		return mdlerrors.NewValidation("testflow name must not be empty")
	}

	module, err := findOrCreateModule(ctx, s.Name.Module)
	if err != nil {
		return err
	}
	containerID := module.ID
	if s.Folder != "" {
		folderID, err := resolveFolder(ctx, module.ID, s.Folder)
		if err != nil {
			return mdlerrors.NewBackend("resolve folder "+s.Folder, err)
		}
		containerID = folderID
	}

	qualifiedName := s.Name.Module + "." + s.Name.Name
	existing, err := findTestflow(ctx, module.ID, s.Name.Name)
	if err != nil {
		return err
	}
	if existing != nil && !s.CreateOrModify {
		return mdlerrors.NewAlreadyExistsMsg("testflow", qualifiedName,
			"testflow '"+qualifiedName+"' already exists (use create or modify to overwrite)")
	}

	tf := &microflows.Testflow{
		BaseElement:   model.BaseElement{ID: model.ID(types.GenerateID())},
		ContainerID:   containerID,
		Name:          s.Name.Name,
		Documentation: s.Documentation,
		Excluded:      s.Excluded,
	}
	var existingContainerID model.ID
	if existing != nil {
		// Model state the script does not spell is carried: the export level and
		// return-variable name (no MDL surface), mark-as-used, the exclusion
		// (#914), apply entity access (a security setting) and the doc comment
		// when the statement carries none (#1018).
		tf.ID = existing.ID
		existingContainerID = existing.ContainerID
		if s.Folder == "" {
			tf.ContainerID = existing.ContainerID
		}
		tf.ExportLevel = existing.ExportLevel
		tf.ReturnVariableName = existing.ReturnVariableName
		tf.MarkAsUsed = existing.MarkAsUsed
		tf.Excluded = s.Excluded || existing.Excluded
		tf.ApplyEntityAccess = carriedApplyEntityAccess(s.ApplyEntityAccess, existing.ApplyEntityAccess)
		tf.Documentation = carriedDocumentation(s.DocumentationSet, s.Documentation, existing.Documentation)
	} else {
		tf.ApplyEntityAccess = carriedApplyEntityAccess(s.ApplyEntityAccess, false)
	}

	hierarchy, _ := getHierarchy(ctx)        // best-effort: builder works without hierarchy
	restServices, _ := loadRestServices(ctx) // best-effort: builder works without REST services
	varTypes := make(map[string]string)
	builder := &flowBuilder{
		posX:         200,
		posY:         200,
		baseY:        200,
		spacing:      HorizontalSpacing,
		varTypes:     varTypes,
		declaredVars: make(map[string]string),
		measurer:     &layoutMeasurer{varTypes: varTypes},
		backend:      ctx.Backend,
		hierarchy:    hierarchy,
		restServices: restServices,
		isTestflow:   true,
	}
	tf.ObjectCollection = builder.buildFlowGraph(s.Body, nil)
	if errs := builder.GetErrors(); len(errs) > 0 {
		var msg strings.Builder
		fmt.Fprintf(&msg, "testflow '%s' has validation errors:\n", qualifiedName)
		for _, e := range errs {
			fmt.Fprintf(&msg, "  - %s\n", e)
		}
		return fmt.Errorf("%s", msg.String())
	}

	if existing != nil {
		if err := ctx.Backend.UpdateTestflow(tf); err != nil {
			return mdlerrors.NewBackend("update testflow", err)
		}
		if _, err := applyDocumentFolder(ctx, tf.ID, existingContainerID, containerID); err != nil {
			return err
		}
		ctx.ReportMutation("Replaced", "testflow: %s", qualifiedName)
	} else {
		if err := ctx.Backend.CreateTestflow(tf); err != nil {
			return mdlerrors.NewBackend("create testflow", err)
		}
		fmt.Fprintf(ctx.Output, "Created testflow: %s\n", qualifiedName)
	}
	invalidateHierarchy(ctx)
	return nil
}

// findTestflow returns the live testflow of that name in the module: a module
// may hold several of a name as long as all but one are excluded.
func findTestflow(ctx *ExecContext, moduleID model.ID, name string) (*microflows.Testflow, error) {
	all, err := ctx.Backend.ListTestflows()
	if err != nil {
		return nil, mdlerrors.NewBackend("check existing testflows", err)
	}
	tf, ok := pickLive(all,
		func(t *microflows.Testflow) bool {
			return t.Name == name && getModuleID(ctx, t.ContainerID) == moduleID
		},
		func(t *microflows.Testflow) bool { return t.Excluded },
	)
	if !ok {
		return nil, nil
	}
	return tf, nil
}

// execDropTestflow handles DROP TESTFLOW.
func execDropTestflow(ctx *ExecContext, s *ast.DropTestflowStmt) error {
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}
	all, err := ctx.Backend.ListTestflows()
	if err != nil {
		return mdlerrors.NewBackend("list testflows", err)
	}
	for _, tf := range all {
		if h.GetModuleName(h.FindModuleID(tf.ContainerID)) != s.Name.Module || tf.Name != s.Name.Name {
			continue
		}
		if err := ctx.Backend.DeleteTestflow(tf.ID); err != nil {
			return mdlerrors.NewBackend("delete testflow", err)
		}
		invalidateHierarchy(ctx)
		fmt.Fprintf(ctx.Output, "Dropped testflow: %s\n", s.Name.String())
		return nil
	}
	return mdlerrors.NewNotFound("testflow", s.Name.String())
}

// listTestflows handles LIST TESTFLOWS [IN module].
func listTestflows(ctx *ExecContext, moduleName string) error {
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}
	if moduleName != "" {
		if _, err := findModule(ctx, moduleName); err != nil {
			return err
		}
	}
	all, err := ctx.Backend.ListTestflows()
	if err != nil {
		return mdlerrors.NewBackend("list testflows", err)
	}
	type row struct {
		qualifiedName, module, name, folder string
		excluded                            bool
		activities, asserts                 int
	}
	var rows []row
	for _, tf := range all {
		modName := h.GetModuleName(h.FindModuleID(tf.ContainerID))
		if moduleName != "" && modName != moduleName {
			continue
		}
		activities, asserts := countTestflowActivities(tf)
		rows = append(rows, row{modName + "." + tf.Name, modName, tf.Name, h.BuildFolderPath(tf.ContainerID),
			tf.Excluded, activities, asserts})
	}
	sort.Slice(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].qualifiedName) < strings.ToLower(rows[j].qualifiedName)
	})
	result := &TableResult{
		Columns: []string{"Qualified Name", "Module", "Name", "Excluded", "Folder", "Actions", "Asserts"},
		Summary: fmt.Sprintf("(%d testflows)", len(rows)),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.qualifiedName, r.module, r.name, r.excluded, r.folder, r.activities, r.asserts})
	}
	return writeResult(ctx, result)
}

// countTestflowActivities counts a testflow's activities and, of those, its
// asserts.
func countTestflowActivities(tf *microflows.Testflow) (activities, asserts int) {
	if tf.ObjectCollection == nil {
		return 0, 0
	}
	for _, obj := range tf.ObjectCollection.Objects {
		switch o := obj.(type) {
		case *microflows.StartEvent, *microflows.EndEvent, *microflows.ExclusiveMerge:
		case *microflows.ActionActivity:
			activities++
			if _, ok := o.Action.(*microflows.AssertAction); ok {
				asserts++
			}
		default:
			activities++
		}
	}
	return activities, asserts
}

// describeTestflow renders DESCRIBE TESTFLOW as re-executable MDL, rendering
// the body as describeRule does: wrapped in a void Microflow.
func describeTestflow(ctx *ExecContext, name ast.QualifiedName) error {
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}
	entityNames := make(map[model.ID]string)
	domainModels, err := ctx.Backend.ListDomainModels()
	if err != nil {
		return mdlerrors.NewBackend("list domain models", err)
	}
	for _, dm := range domainModels {
		modName := h.GetModuleName(dm.ContainerID)
		for _, entity := range dm.Entities {
			entityNames[entity.ID] = modName + "." + entity.Name
		}
	}
	microflowNames, err := flowNames(ctx, h, false)
	if err != nil {
		return mdlerrors.NewBackend("list microflows", err)
	}
	all, err := ctx.Backend.ListTestflows()
	if err != nil {
		return mdlerrors.NewBackend("list testflows", err)
	}
	target, _ := pickDescribed(ctx, all,
		func(t *microflows.Testflow) model.ID { return t.ID },
		func(t *microflows.Testflow) bool {
			return h.GetModuleName(h.FindModuleID(t.ContainerID)) == name.Module && t.Name == name.Name
		},
		func(t *microflows.Testflow) bool { return t.Excluded },
	)
	if target == nil {
		return mdlerrors.NewNotFound("testflow", name.String())
	}

	var lines []string
	if target.Documentation != "" {
		lines = append(lines, "/**")
		for docLine := range strings.SplitSeq(doccomment.Escape(target.Documentation), "\n") {
			lines = append(lines, " * "+docLine)
		}
		lines = append(lines, " */")
	}
	if target.Excluded {
		lines = append(lines, "@excluded")
	}
	if target.ApplyEntityAccess {
		lines = append(lines, "@applyentityaccess")
	}
	lines = append(lines, fmt.Sprintf("create or modify testflow %s.%s", name.Module, name.Name))
	if folderPath := h.BuildFolderPath(target.ContainerID); folderPath != "" {
		lines = append(lines, fmt.Sprintf("folder %s", mdlQuote(ctx, folderPath)))
	}
	lines = append(lines, "begin")

	wrapperMf := &microflows.Microflow{ObjectCollection: target.ObjectCollection}
	prev := ctx.DescribingMicroflowHasReturnValue
	ctx.DescribingMicroflowHasReturnValue = false
	defer func() { ctx.DescribingMicroflowHasReturnValue = prev }()

	if target.ObjectCollection != nil && len(target.ObjectCollection.Objects) > 0 {
		activityLines := formatMicroflowActivities(ctx, wrapperMf, entityNames, microflowNames)
		activityLines = prependFreeAnnotationLines(ctx, target.ObjectCollection, activityLines)
		for _, line := range activityLines {
			lines = append(lines, "  "+line)
		}
	} else {
		lines = append(lines, "  -- No activities")
	}
	lines = append(lines, "end;")
	fmt.Fprintln(ctx.Output, strings.Join(lines, "\n"))
	return nil
}
