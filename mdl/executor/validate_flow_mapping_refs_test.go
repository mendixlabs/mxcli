// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3083 (mendixlabs/mxcli#2145): the mapping an `import from mapping`
// or `export to mapping` names was never resolved by check. A misspelt import
// mapping passed check and exec refused the script; a misspelt export mapping
// passed both and failed the build with CE1613 "The selected export mapping
// … no longer exists" (measured on mxbuild 11.14.0).
func TestFlowBodyReferences_MappingNames_3083(t *testing.T) {
	mod := &model.Module{BaseElement: model.BaseElement{ID: "m"}, Name: "M"}
	im := &model.ImportMapping{BaseElement: model.BaseElement{ID: "im"}, ContainerID: "m", Name: "IMM_Known"}
	em := &model.ExportMapping{BaseElement: model.BaseElement{ID: "em"}, ContainerID: "m", Name: "EXM_Known"}
	mb := &mock.MockBackend{
		IsConnectedFunc:        func() bool { return true },
		ListModulesFunc:        func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		GetModuleByNameFunc:    func(string) (*model.Module, error) { return mod, nil },
		ListImportMappingsFunc: func() ([]*model.ImportMapping, error) { return []*model.ImportMapping{im}, nil },
		GetImportMappingByQualifiedNameFunc: func(m, n string) (*model.ImportMapping, error) {
			if m == "M" && n == "IMM_Known" {
				return im, nil
			}
			return nil, nil
		},
		ListExportMappingsFunc: func() ([]*model.ExportMapping, error) { return []*model.ExportMapping{em}, nil },
		GetExportMappingByQualifiedNameFunc: func(m, n string) (*model.ExportMapping, error) {
			if m == "M" && n == "EXM_Known" {
				return em, nil
			}
			return nil, nil
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	errs := func(call string, sc *scriptContext) string {
		body := parsedFlowBody(t, "create microflow M.MF ($Json: String, $Obj: M.E)\nbegin\n  "+call+"\nend;")
		return strings.Join(validateFlowBodyReferences(ctx, body, sc), "\n")
	}

	// Controls: the stored mappings resolve.
	if got := errs(`$R = import from mapping M.IMM_Known ($Json);`, newScriptContext()); got != "" {
		t.Errorf("existing import mapping: unexpected errors: %s", got)
	}
	if got := errs(`$S = export to mapping M.EXM_Known ($Obj);`, newScriptContext()); got != "" {
		t.Errorf("existing export mapping: unexpected errors: %s", got)
	}

	got := errs(`$R = import from mapping M.IMM_Knwon ($Json);`, newScriptContext())
	if !strings.Contains(got, "import mapping not found: M.IMM_Knwon") || !strings.Contains(got, "IMM_Known") {
		t.Errorf("misspelt import mapping: want a not-found naming the stored one, got %q", got)
	}
	got = errs(`$S = export to mapping M.EXM_Knwon ($Obj);`, newScriptContext())
	if !strings.Contains(got, "export mapping not found: M.EXM_Knwon") || !strings.Contains(got, "CE1613") {
		t.Errorf("misspelt export mapping: want a not-found with CE1613, got %q", got)
	}
	// Inside a nested body too.
	got = errs("if true then\n    $R = import from mapping M.IMM_Knwon ($Json);\n  end if;", newScriptContext())
	if !strings.Contains(got, "import mapping not found: M.IMM_Knwon") {
		t.Errorf("nested import: want a not-found, got %q", got)
	}

	// A mapping the script itself creates is not in the project yet.
	sc := newScriptContext()
	sc.collectSingle(&ast.CreateImportMappingStmt{Name: ast.QualifiedName{Module: "M", Name: "IMM_New"}})
	sc.collectSingle(&ast.CreateExportMappingStmt{Name: ast.QualifiedName{Module: "M", Name: "EXM_New"}})
	if got := errs(`$R = import from mapping M.IMM_New ($Json);`, sc); got != "" {
		t.Errorf("script-defined import mapping: unexpected errors: %s", got)
	}
	if got := errs(`$S = export to mapping M.EXM_New ($Obj);`, sc); got != "" {
		t.Errorf("script-defined export mapping: unexpected errors: %s", got)
	}
}

// Follow-up to ako/mxcli#3083 (mendixlabs/mxcli#2145): a REST call's
// `returns mapping` / `Body: mapping` and a published REST operation's
// `import mapping` / `export mapping` named mappings check never resolved. Exec
// writes each as given; mx check 11.13.0 reports CE1613 "The selected import
// mapping … no longer exists" (and export) at the activity or operation.
func TestMappingNamesOutsideMappingStatements_3083FollowUp(t *testing.T) {
	mod := &model.Module{BaseElement: model.BaseElement{ID: "m"}, Name: "M"}
	im := &model.ImportMapping{BaseElement: model.BaseElement{ID: "im"}, ContainerID: "m", Name: "IMM_Known"}
	em := &model.ExportMapping{BaseElement: model.BaseElement{ID: "em"}, ContainerID: "m", Name: "EXM_Known"}
	mb := &mock.MockBackend{
		IsConnectedFunc:        func() bool { return true },
		ListModulesFunc:        func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		GetModuleByNameFunc:    func(string) (*model.Module, error) { return mod, nil },
		ListImportMappingsFunc: func() ([]*model.ImportMapping, error) { return []*model.ImportMapping{im}, nil },
		GetImportMappingByQualifiedNameFunc: func(m, n string) (*model.ImportMapping, error) {
			if m == "M" && n == "IMM_Known" {
				return im, nil
			}
			return nil, nil
		},
		ListExportMappingsFunc: func() ([]*model.ExportMapping, error) { return []*model.ExportMapping{em}, nil },
		GetExportMappingByQualifiedNameFunc: func(m, n string) (*model.ExportMapping, error) {
			if m == "M" && n == "EXM_Known" {
				return em, nil
			}
			return nil, nil
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	flowErrs := func(call string, sc *scriptContext) string {
		body := parsedFlowBody(t, "create microflow M.MF ($Obj: M.E)\nbegin\n  "+call+"\nend;")
		return strings.Join(validateFlowBodyReferences(ctx, body, sc), "\n")
	}
	rest := func(body, result string) string {
		return `$R = call rest service post 'https://example.com' (Body: mapping ` + body +
			` from $Obj) returns mapping ` + result + ` as M.E;`
	}

	// Control: the stored mappings resolve.
	if got := flowErrs(rest("M.EXM_Known", "M.IMM_Known"), newScriptContext()); got != "" {
		t.Errorf("existing mappings in a REST call: unexpected errors: %s", got)
	}
	got := flowErrs(rest("M.EXM_Knwon", "M.IMM_Knwon"), newScriptContext())
	for _, want := range []string{"import mapping not found: M.IMM_Knwon", "export mapping not found: M.EXM_Knwon", "call rest service", "CE1613", "IMM_Known", "EXM_Known"} {
		if !strings.Contains(got, want) {
			t.Errorf("misspelt REST call mappings: want %q in %q", want, got)
		}
	}
	// A mapping the script creates is not in the project yet.
	sc := newScriptContext()
	sc.collectSingle(&ast.CreateImportMappingStmt{Name: ast.QualifiedName{Module: "M", Name: "IMM_New"}})
	sc.collectSingle(&ast.CreateExportMappingStmt{Name: ast.QualifiedName{Module: "M", Name: "EXM_New"}})
	if got := flowErrs(rest("M.EXM_New", "M.IMM_New"), sc); got != "" {
		t.Errorf("script-defined mappings in a REST call: unexpected errors: %s", got)
	}

	prs := func(imm, exm string) *ast.CreatePublishedRestServiceStmt {
		return &ast.CreatePublishedRestServiceStmt{
			Name: ast.QualifiedName{Module: "M", Name: "Api"},
			Path: "rest/x/v1",
			Resources: []*ast.PublishedRestResourceDef{{Name: "fb", Operations: []*ast.PublishedRestOperationDef{{
				HTTPMethod: "POST", Microflow: ast.QualifiedName{Module: "M", Name: "MF"},
				ImportMapping: imm, ExportMapping: exm,
			}}}},
		}
	}
	prsErr := func(s *ast.CreatePublishedRestServiceStmt, sc *scriptContext) string {
		if err := validateWithContext(ctx, s, sc); err != nil {
			return err.Error()
		}
		return ""
	}
	if got := prsErr(prs("M.IMM_Known", "M.EXM_Known"), newScriptContext()); strings.Contains(got, "mapping not found") {
		t.Errorf("existing mappings in a published REST operation: unexpected errors: %s", got)
	}
	got = prsErr(prs("M.IMM_Knwon", "M.EXM_Knwon"), newScriptContext())
	for _, want := range []string{"import mapping not found: M.IMM_Knwon", "export mapping not found: M.EXM_Knwon", "published rest operation", "CE1613"} {
		if !strings.Contains(got, want) {
			t.Errorf("misspelt published REST mappings: want %q in %q", want, got)
		}
	}
	if got := prsErr(prs("M.IMM_New", "M.EXM_New"), sc); strings.Contains(got, "mapping not found") {
		t.Errorf("script-defined mappings in a published REST operation: unexpected errors: %s", got)
	}
}
