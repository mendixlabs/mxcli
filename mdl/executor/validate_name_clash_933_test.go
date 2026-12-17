// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#933: the duplicate-name gaps left after #806/#557.
//
// Item 2 — measured with mx check 11.17.0 on a blank project holding one of
// each kind (Dup.Js_Pet, Dup.Img_Icons, …), each case exec'd on its own copy
// by the unfixed mxcli, which reported "Created …" for all but one:
//
//	create json structure Dup.js_pet              → CE0122
//	create image collection Dup.img_icons         → CE0122
//	create import mapping Dup.imm_pet             → CE0122
//	create export mapping Dup.emm_pet             → CE0122
//	create ai model Dup.ai_model                  → CE0122
//	create knowledge base Dup.kb_docs             → CE0122
//	create consumed mcp service Dup.mcp_web       → CE0122
//	create published mcp service Dup.pub_svc      → CE0122
//	create agent Dup.ag_sum                       → CE0122
//	create data transformer Dup.dt_flat           → refused by the handler,
//	                                                "already exists"; 0 errors
//
// `or modify` behaved the same for each: "Created" (a second document) for
// the nine, "Modified" for the data transformer, whose handler folds names.
//
// The same run found the five agent-editor kinds share ONE name space — they
// are all CustomBlobDocuments — case-insensitively:
//
//	ai model Dup.Kb_Docs beside knowledge base Dup.Kb_Docs        → CE0122
//	ai model / consumed MCP, ai model / agent, ai model / published
//	MCP, knowledge base / consumed MCP, knowledge base / agent,
//	consumed MCP / agent                                          → CE0122 each
//	knowledge base Dup.p4 beside ai model Dup.P4                  → CE0122
//
// and, the control, an import mapping Dup.Js_Pet beside json structure
// Dup.Js_Pet is clean: those kinds do not share a name space.
//
// Item 3 — a rename onto a name an earlier statement of the same script
// created: `check` passed, exec refused at the rename and rolled back.
package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/agenteditor"
)

// setupDocKindsCtx is setupCaseClashCtx plus one document of each kind #933
// measured, in module M.
func setupDocKindsCtx(t *testing.T) *ExecContext {
	t.Helper()
	ctx := setupCaseClashCtx(t)
	mb := ctx.Backend.(*mock.MockBackend)
	var mID model.ID
	for id, name := range ctx.Cache.hierarchy.moduleNames {
		if name == "M" {
			mID = id
		}
	}
	mb.ListJsonStructuresFunc = func() ([]*types.JsonStructure, error) {
		return []*types.JsonStructure{{ContainerID: mID, Name: "Js_Pet"}}, nil
	}
	mb.ListImageCollectionsFunc = func() ([]*types.ImageCollection, error) {
		return []*types.ImageCollection{{ContainerID: mID, Name: "Img_Icons"}}, nil
	}
	mb.ListImportMappingsFunc = func() ([]*model.ImportMapping, error) {
		return []*model.ImportMapping{{ContainerID: mID, Name: "Imm_Pet"}}, nil
	}
	mb.ListExportMappingsFunc = func() ([]*model.ExportMapping, error) {
		return []*model.ExportMapping{{ContainerID: mID, Name: "Emm_Pet"}}, nil
	}
	mb.ListDataTransformersFunc = func() ([]*model.DataTransformer, error) {
		return []*model.DataTransformer{{ContainerID: mID, Name: "Dt_Flat"}}, nil
	}
	mb.ListAgentEditorModelsFunc = func() ([]*agenteditor.Model, error) {
		return []*agenteditor.Model{{ContainerID: mID, Name: "Ai_Model"}}, nil
	}
	mb.ListAgentEditorKnowledgeBasesFunc = func() ([]*agenteditor.KnowledgeBase, error) {
		return []*agenteditor.KnowledgeBase{{ContainerID: mID, Name: "Kb_Docs"}}, nil
	}
	mb.ListAgentEditorConsumedMCPServicesFunc = func() ([]*agenteditor.ConsumedMCPService, error) {
		return []*agenteditor.ConsumedMCPService{{ContainerID: mID, Name: "Mcp_Web"}}, nil
	}
	mb.ListAgentEditorPublishedMCPServicesFunc = func() ([]*agenteditor.PublishedMCPService, error) {
		return []*agenteditor.PublishedMCPService{{ContainerID: mID, Name: "Pub_Svc"}}, nil
	}
	mb.ListAgentEditorAgentsFunc = func() ([]*agenteditor.Agent, error) {
		return []*agenteditor.Agent{{ContainerID: mID, Name: "Ag_Sum"}}, nil
	}
	return ctx
}

const (
	createAiModel    = `create ai model M.%s ( Provider: MxCloudGenAI, key: @M.Key );`
	createKB         = `create knowledge base M.%s ( Provider: MxCloudGenAI, key: @M.Key );`
	createConsumed   = `create consumed mcp service M.%s ( ProtocolVersion: v2025_03_26, Endpoint: @M.Url, version: '1.0' );`
	createPublished  = `create published mcp service M.%s ( EndpointPath: 'svc', Version: '1.0.0', ProtocolVersion: v2025_03_26 );`
	createAgent      = `create agent M.%s ( UsageType: task, model: M.Ai_Model, SelectedModel: 'x', SystemPrompt: 'S.', UserPrompt: 'T.' );`
	createJSON       = `create json structure M.%s sample '{"id": 1}';`
	createImages     = `create image collection M.%s;`
	createImport     = `create import mapping M.%s with json structure M.Js_Pet { create M.A { Name = id } };`
	createExport     = `create export mapping M.%s with json structure M.Js_Pet { M.A { id = Name } };`
	createDataTransf = `create data transformer M.%s source json '{"a": 1}' { jslt '{"v": .a}'; };`
)

func named(format, name string) string { return strings.Replace(format, "%s", name, 1) }

// Item 2: a case-only create of each measured kind is refused by exec before
// the handler runs, and reported by check.
func TestCaseOnlyCreate_DocumentKinds933(t *testing.T) {
	cases := map[string]struct{ src, want string }{
		"json structure":         {named(createJSON, "js_pet"), "JSON structure M.Js_Pet"},
		"image collection":       {named(createImages, "img_icons"), "image collection M.Img_Icons"},
		"import mapping":         {named(createImport, "imm_pet"), "import mapping M.Imm_Pet"},
		"export mapping":         {named(createExport, "emm_pet"), "export mapping M.Emm_Pet"},
		"ai model":               {named(createAiModel, "ai_model"), "model M.Ai_Model"},
		"knowledge base":         {named(createKB, "kb_docs"), "knowledge base M.Kb_Docs"},
		"consumed mcp service":   {named(createConsumed, "mcp_web"), "consumed MCP service M.Mcp_Web"},
		"published mcp service":  {named(createPublished, "pub_svc"), "published MCP service M.Pub_Svc"},
		"agent":                  {named(createAgent, "ag_sum"), "agent M.Ag_Sum"},
		"json structure, modify": {"create or modify " + strings.TrimPrefix(named(createJSON, "JS_PET"), "create "), "JSON structure M.Js_Pet"},
	}
	for name, c := range cases {
		t.Run(name+"/exec", func(t *testing.T) {
			ran, err := dispatchRecorded(t, setupDocKindsCtx(t), c.src)
			if err == nil {
				t.Fatal("a case-only duplicate was not refused")
			}
			if ran {
				t.Error("the handler ran: the refusal must come before anything is written")
			}
			for _, want := range []string{c.want, "CE0122"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
		t.Run(name+"/check", func(t *testing.T) {
			got := projectNameClashes(t, setupDocKindsCtx(t), c.src)
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Fatalf("want one clash naming %q, got %v", c.want, got)
			}
		})
	}
}

// Item 2, the measured name space: an agent-editor document over another
// agent-editor kind's name, in any casing.
func TestNameClash_AgentEditorKindsShareANameSpace933(t *testing.T) {
	cases := map[string]struct{ src, want string }{
		"ai model over knowledge base":           {named(createAiModel, "Kb_Docs"), "knowledge base M.Kb_Docs"},
		"knowledge base over ai model, case":     {named(createKB, "ai_model"), "model M.Ai_Model"},
		"consumed mcp over agent":                {named(createConsumed, "Ag_Sum"), "agent M.Ag_Sum"},
		"agent over published mcp":               {named(createAgent, "Pub_Svc"), "published MCP service M.Pub_Svc"},
		"published mcp over consumed mcp":        {named(createPublished, "Mcp_Web"), "consumed MCP service M.Mcp_Web"},
		"or modify of another agent-editor kind": {"create or modify " + strings.TrimPrefix(named(createKB, "Ag_Sum"), "create "), "agent M.Ag_Sum"},
	}
	for name, c := range cases {
		t.Run(name+"/exec", func(t *testing.T) {
			ran, err := dispatchRecorded(t, setupDocKindsCtx(t), c.src)
			if err == nil {
				t.Fatal("not refused")
			}
			if ran {
				t.Error("the handler ran: the refusal must come before anything is written")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
		})
		t.Run(name+"/check", func(t *testing.T) {
			got := projectNameClashes(t, setupDocKindsCtx(t), c.src)
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Fatalf("want one clash naming %q, got %v", c.want, got)
			}
		})
	}
}

// CONTROL: the measured clean cases. The exact spelling of the own kind is the
// handler's (modify or "already exists"); the data transformer handler folds
// names, so a case-only create of one is its to answer; a json structure and
// an import mapping of the same name check clean.
func TestNameClash_DocumentKindsNotRefused933(t *testing.T) {
	for name, src := range map[string]string{
		"json structure, exact, or modify": "create or modify " + strings.TrimPrefix(named(createJSON, "Js_Pet"), "create "),
		"agent, exact, or modify":          "create or modify " + strings.TrimPrefix(named(createAgent, "Ag_Sum"), "create "),
		"data transformer, other case":     named(createDataTransf, "dt_flat"),
		"import mapping beside json":       named(createImport, "Js_Pet"),
		"json beside image collection":     named(createJSON, "Img_Icons"),
		"ai model, new name":               named(createAiModel, "Fresh"),
		"ai model beside a microflow":      named(createAiModel, "Same"),
	} {
		t.Run(name, func(t *testing.T) {
			ran, err := dispatchRecorded(t, setupDocKindsCtx(t), src)
			if err != nil || !ran {
				t.Fatalf("refused: ran=%v err=%v", ran, err)
			}
			if got := projectNameClashes(t, setupDocKindsCtx(t), src); len(got) != 0 {
				t.Fatalf("check reported %v", got)
			}
		})
	}
}

// Item 2 at the script level (plain `check`, no project).
func TestScriptNameClash_DocumentKinds933(t *testing.T) {
	for name, src := range map[string]string{
		"json structure, case only": named(createJSON, "Pet") + "\n" + named(createJSON, "pet"),
		"agent over ai model":       named(createAiModel, "X") + "\n" + named(createAgent, "X"),
		"kb over consumed, case":    named(createConsumed, "Web") + "\n" + named(createKB, "WEB"),
	} {
		t.Run(name, func(t *testing.T) {
			if got := nameClashViolations(t, src); len(got) != 1 {
				t.Fatalf("want one MDL-DUPNAME, got %v", got)
			}
		})
	}
	for name, src := range map[string]string{
		"data transformer, case only": named(createDataTransf, "Flat") + "\n" + named(createDataTransf, "flat"),
		"json beside import mapping":  named(createJSON, "Pet") + "\n" + named(createImport, "Pet"),
	} {
		t.Run("control/"+name, func(t *testing.T) {
			if got := nameClashViolations(t, src); len(got) != 0 {
				t.Fatalf("want no MDL-DUPNAME, got %v", got)
			}
		})
	}
}

// Item 3: a rename (or cross-module move) onto a name an earlier statement of
// the same script created is reported by check, the way exec refuses it when
// it reaches the rename.
func TestScriptRenameClash933(t *testing.T) {
	cases := map[string]struct{ src, want string }{
		"rename entity onto a script enumeration": {
			"create persistent entity M.Order (Code: String(20));\ncreate enumeration M.Status (A 'A');\nrename entity M.Order to Status;",
			"enumeration M.Status"},
		"rename microflow onto a script microflow, case only": {
			"create microflow M.ACT_A () begin end;\ncreate microflow M.ACT_B () begin end;\nrename microflow M.ACT_A to act_b;",
			"microflow M.ACT_B"},
		"rename microflow onto a script microflow, exact": {
			"create microflow M.ACT_A () begin end;\ncreate microflow M.ACT_B () begin end;\nrename microflow M.ACT_A to ACT_B;",
			"microflow M.ACT_B"},
		"rename project microflow onto a script nanoflow": {
			"create nanoflow M.NF () begin end;\nrename microflow M.Other to NF;",
			"nanoflow M.NF"},
		"move microflow onto a script nanoflow": {
			"create microflow M.Same () begin end;\ncreate nanoflow N.Same () begin end;\nmove microflow M.Same to N;",
			"nanoflow N.Same"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := nameClashViolations(t, c.src)
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Fatalf("want one MDL-DUPNAME naming %q, got %v", c.want, got)
			}
		})
	}
	// CONTROL: a case-only rename of the element itself, a name the script
	// frees first, a kind outside the name space, and a dry run.
	for name, src := range map[string]string{
		"rename itself, case only": "create microflow M.ACT_A () begin end;\nrename microflow M.ACT_A to act_a;",
		"freed by a drop":          "create microflow M.ACT_A () begin end;\ncreate microflow M.ACT_B () begin end;\ndrop microflow M.ACT_B;\nrename microflow M.ACT_A to ACT_B;",
		"beside a page":            "create page M.P (Title: 'x', Layout: Atlas_Core.Atlas_Default) { };\ncreate microflow M.ACT_A () begin end;\nrename microflow M.ACT_A to P;",
		"dry run":                  "create microflow M.ACT_A () begin end;\ncreate microflow M.ACT_B () begin end;\nrename microflow M.ACT_A to ACT_B dry run;",
		"freed by a rename":        "create microflow M.ACT_A () begin end;\ncreate microflow M.ACT_B () begin end;\nrename microflow M.ACT_B to ACT_C;\nrename microflow M.ACT_A to ACT_B;",
		// The organize-project skill shows two alternative moves of one page;
		// the second target holds the element the first move put there.
		"the same element moved twice": "move page Old.CustomerPage to New;\nmove page Old.CustomerPage to folder 'Pages' in New;",
	} {
		t.Run("control/"+name, func(t *testing.T) {
			if got := nameClashViolations(t, src); len(got) != 0 {
				t.Fatalf("want no MDL-DUPNAME, got %v", got)
			}
		})
	}
}
