package plan

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// TestPlanSettings covers ALTER SETTINGS and ALTER PROJECT SECURITY. Each
// statement is one "set" touch on a settings unit; two scripts collide only
// when they set the same property of the same element of the same section.
func TestPlanSettings(t *testing.T) {
	const (
		secProd     = `alter project security level production;`
		secDev      = `alter project security level prototype;`
		rtStartup   = `alter settings runtime (AfterStartupMicroflow: 'M.MF_A');`
		rtStartup2  = `alter settings runtime (AfterStartupMicroflow: 'M.MF_B');`
		rtShutdown  = `alter settings runtime (BeforeShutdownMicroflow: 'M.MF_B');`
		cfgDb       = `alter settings configuration 'Default' (DatabaseName: 'a');`
		cfgDb2      = `alter settings configuration 'Default' (DatabaseName: 'b');`
		cfgPort     = `alter settings configuration 'Default' (HttpPortNumber: 8080);`
		cfgOtherDb  = `alter settings configuration 'Other' (DatabaseName: 'b');`
		constA      = `alter settings constant @M.C1 value 'a' in configuration 'Default';`
		constA2     = `alter settings constant @M.C1 value 'b' in configuration 'Default';`
		constDropA  = `alter settings drop constant @M.C1 in configuration 'Default';`
		constB      = `alter settings constant @M.C2 value 'a' in configuration 'Default';`
		constOtherA = `alter settings constant @M.C1 value 'a' in configuration 'Other';`
		langAdd     = `alter settings language add 'de_DE';`
		langDrop    = `alter settings language drop 'de_DE';`
		langAddFr   = `alter settings language add 'fr_FR';`
		langDefault = `alter settings language (DefaultLanguageCode: 'en_US');`
	)
	runPlanCases(t, []planCase{
		{"project security set twice", []string{secProd, secDev}, []string{"CONFLICT"}, "same property of the same element"},
		{"runtime: same setting set twice", []string{rtStartup, rtStartup2}, []string{"CONFLICT"}, ""},
		{"runtime: different settings", []string{rtStartup, rtShutdown}, nil, ""},
		{"configuration: same setting set twice", []string{cfgDb, cfgDb2}, []string{"CONFLICT"}, ""},
		{"configuration: different settings", []string{cfgDb, cfgPort}, nil, ""},
		{"configuration: same setting of another configuration", []string{cfgDb, cfgOtherDb}, nil, ""},
		{"constant: same constant set twice", []string{constA, constA2}, []string{"CONFLICT"}, ""},
		{"constant: set then dropped", []string{constA, constDropA}, []string{"CONFLICT"}, ""},
		{"constant: different constants", []string{constA, constB}, nil, ""},
		{"constant: same constant in another configuration", []string{constA, constOtherA}, nil, ""},
		{"language: add then drop of one code", []string{langAdd, langDrop}, []string{"CONFLICT"}, ""},
		{"language: different codes", []string{langAdd, langAddFr}, nil, ""},
		{"language: an added code and the default language", []string{langAdd, langDefault}, nil, ""},
	})
}

// TestPlanMoveFragmentAndBulkStatements covers statements the planner reads
// through the generic path: MOVE (a move of one document), CREATE FRAGMENT
// (a statement type it does not model, so a guess), and statements whose
// document is not named Name (ALTER PAGES ... SET LAYOUT, ALTER MESSAGE
// DEFINITION).
func TestPlanMoveFragmentAndBulkStatements(t *testing.T) {
	const (
		movePage         = `move page M.P to folder 'F1';`
		movePage2        = `move page M.P to folder 'F2';`
		moveOther        = `move page M.Q to folder 'F1';`
		moveFolder       = `move folder M.F to folder 'G1';`
		moveFolder2      = `move folder M.F to folder 'G2';`
		fragF            = `create fragment F as { container c1 { } };`
		fragF2           = `create fragment F as { container c2 { } };`
		fragG            = `create fragment G as { container c1 { } };`
		layoutA          = `alter pages set layout = M.LayoutA;`
		layoutB          = `alter pages set layout = M.LayoutB;`
		layoutModA       = `alter pages in M set layout = M.LayoutA;`
		layoutModB       = `alter pages in M set layout = M.LayoutB;`
		layoutOtherMod   = `alter pages in N set layout = M.LayoutA;`
		layoutWhereA     = `alter pages set layout = M.LayoutA where layout = M.Old1;`
		layoutWhereB     = `alter pages set layout = M.LayoutB where layout = M.Old1;`
		layoutWhereOther = `alter pages set layout = M.LayoutB where layout = M.Old2;`
		msgDropX         = `alter message definition M.D drop member X;`
		msgDropY         = `alter message definition M.D drop member Y;`
		msgOtherDrop     = `alter message definition M.E drop member X;`
		alterPage        = `alter page M.P { set (Class: 'x') on w1; };`
		dropPage         = `drop page M.P;`
	)
	runPlanCases(t, []planCase{
		{"move: one page moved twice", []string{movePage, movePage2}, []string{"CONFLICT"}, "whole document"},
		{"move: different pages", []string{movePage, moveOther}, nil, ""},
		{"move: one folder moved twice", []string{moveFolder, moveFolder2}, []string{"CONFLICT"}, "whole document"},
		// A move within the module (to a folder) keeps the document's name, so it
		// composes with an alter or a drop of it (TestPlanMoveToFolder has the rest).
		{"move: a page moved to a folder and altered by another script", []string{movePage, alterPage}, nil, ""},
		{"move: a page moved to a folder and dropped by another script", []string{movePage, dropPage}, nil, ""}, // A fragment lives as long as the process that defined it. Run as separate
		// `exec` processes two scripts defining one of the same name compose, but in
		// a batch (one process) the second fails with "fragment already exists" and
		// the whole batch is rolled back, so reporting a conflict is right where the
		// planner matters.
		{"fragment: the same name defined by two scripts", []string{fragF, fragF2}, []string{"CONFLICT"}, "whole document"},
		{"fragment: different names", []string{fragF, fragG}, nil, ""},
		{"bulk layout: the same layout set twice", []string{layoutA, layoutA}, []string{"CONFLICT"}, ""},
		// Two bulk repoints of the same pages overwrite each other whatever their
		// target layouts are (the last one wins), so the touch is keyed by the pages
		// it covers: the module and the WHERE LAYOUT filter, not the target.
		{"bulk layout: different target layouts for the same pages", []string{layoutA, layoutB}, []string{"CONFLICT"}, "both change the layout"},
		{"bulk layout: the same module in both", []string{layoutModA, layoutModB}, []string{"CONFLICT"}, "both change the layout"},
		{"bulk layout: different modules", []string{layoutModA, layoutOtherMod}, nil, ""},
		{"bulk layout: the same filter in both", []string{layoutWhereA, layoutWhereB}, []string{"CONFLICT"}, "both change the layout"},
		{"bulk layout: different filters", []string{layoutWhereA, layoutWhereOther}, nil, ""},
		{"message definition: one definition altered twice", []string{msgDropX, msgDropY}, []string{"CONFLICT"}, ""},
		{"message definition: different definitions", []string{msgDropX, msgOtherDrop}, nil, ""},
	})
}

// TestPlanMoveToAnotherModule covers a MOVE into another module: the document
// is known by another name afterwards, so an alter or a drop of the old name
// applied after it fails ("not found"), and it collides with anything else that
// touches the document. A move to a folder or to the module the document is
// already in keeps its name and composes.
func TestPlanMoveToAnotherModule(t *testing.T) {
	const (
		moveOut        = `move page M.P to Other;`
		moveOutFolder  = `move page M.P to folder 'F' in Other;`
		moveSameModule = `move page M.P to M;`
		moveSameFolder = `move page M.P to folder 'F' in m;`
		moveOutOther   = `move page M.Q to Other;`
		moveFolder     = `move page M.P to folder 'F1';`
		moveMicroflow  = `move microflow M.P to Other;`
		moveSnippet    = `move snippet M.P to Other;`
		moveJava       = `move java action M.A to Other;`
		alterPage      = `alter page M.P { set (Class: 'x') on w1; };`
		alterSnippet   = `alter snippet M.P { set (Class: 'x') on w1; };`
		dropPage       = `drop page M.P;`
		dropMicroflow  = `drop microflow M.P;`
		dropJava       = `drop java action M.A;`
		createPage     = `create page M.P (title: 't', layout: 'A.B') { };`
		createPageMod  = `create or replace page M.P (title: 't', layout: 'A.B') { };`
		moveEntity     = `move entity M.E to Other;`
		moveEntityF    = `move entity M.F to Other;`
		alterEntity    = `alter entity M.E add attribute X: String(10);`
		dropEntity     = `drop entity M.E;`
		createEntity   = `create persistent entity M.E ("X": String(10));`
		createEntityF  = `create persistent entity M.F ("X": String(10));`
		// What the move creates, under the name it has afterwards.
		createNew    = `create page Other.P (title: 't', layout: 'A.B') { };`
		createNewOth = `create page Other.Q (title: 't', layout: 'A.B') { };`
		alterNew     = `alter page Other.P { set (Class: 'x') on w1; };`
		dropNew      = `drop page Other.P;`
		moveNew      = `move page Other.P to folder 'F';`
		moveNewOut   = `move page Other.P to Third;`
		useNew       = `alter navigation Responsive { set home page Other.P; };`
		moveClash    = `move page N.P to Other;`
		createNewEnt = `create persistent entity Other.E ("X": String(10));`
		alterNewEnt  = `alter entity Other.E add attribute X: String(10);`
		moveNewEnt   = `move entity Other.E to Third;`
	)
	_, res := run(t, moveOut)
	if len(res.Touches) != 2 || res.Touches[0].Op != "move" || res.Touches[0].Unit != "page:M.P" || strings.Join(res.Touches[0].Props, ",") != "other" || res.Touches[0].Guess {
		t.Fatalf("touches = %+v, want a move of page:M.P into other", res.Touches)
	}
	if got := res.Touches[1]; got.Op != "create" || got.Unit != "page:Other.P" || got.Elem != "" || got.Guess || strings.Join(got.Props, ",") != "moved from M.P" {
		t.Fatalf("touch = %+v, want the creation of page:Other.P", got)
	}
	_, res = run(t, moveEntity)
	if len(res.Touches) != 3 || res.Touches[0].Unit != "domainmodel:M" || res.Touches[0].Elem != "entity:E" || res.Touches[1].Unit != "entity:M.E" {
		t.Fatalf("touches = %+v, want the move of an entity in its domain model and in entity:M.E", res.Touches)
	}
	if got := res.Touches[2]; got.Op != "create" || got.Unit != "domainmodel:Other" || got.Elem != "entity:E" {
		t.Fatalf("touch = %+v, want the creation of entity E in the domain model of Other", got)
	}
	_, res = run(t, moveJava)
	if len(res.Touches) != 2 || res.Touches[0].Unit != "javaaction:M.A" || res.Touches[1].Unit != "javaaction:Other.A" {
		t.Fatalf("touches = %+v, want a move of javaaction:M.A and the creation of javaaction:Other.A (the document type without its space)", res.Touches)
	}
	runPlanCases(t, []planCase{
		{"into another module, then altered", []string{moveOut, alterPage}, []string{"CONFLICT"}, "whole document"},
		{"altered, then moved into another module", []string{alterPage, moveOut}, []string{"CONFLICT"}, "whole document"},
		{"into another module, then dropped", []string{moveOut, dropPage}, []string{"CONFLICT"}, "whole document"},
		{"dropped, then moved into another module", []string{dropPage, moveOut}, []string{"CONFLICT", "CONFLICT"}, "whole document"},
		{"into a folder of another module, then altered", []string{moveOutFolder, alterPage}, []string{"CONFLICT"}, "whole document"},
		{"into another module, then the old name created again", []string{moveOut, createPage}, []string{"CONFLICT"}, "wrong order"},
		{"the old name created, then moved into another module", []string{createPage, moveOut}, []string{"DEPENDS"}, "created by s1"},
		{"into another module, then the old name replaced", []string{moveOut, createPageMod}, nil, ""},
		{"the old name replaced, then moved into another module", []string{createPageMod, moveOut}, nil, ""},
		{"moved into another module twice", []string{moveOut, moveOutFolder}, []string{"CONFLICT", "CONFLICT"}, "whole document"},
		{"to the module it is already in, then altered", []string{moveSameModule, alterPage}, nil, ""},
		{"to a folder of the module it is already in, then dropped", []string{moveSameFolder, dropPage}, nil, ""},
		{"to a folder, then altered", []string{moveFolder, alterPage}, nil, ""},
		{"another page moved into another module", []string{moveOutOther, alterPage}, nil, ""},
		{"a microflow of the same name moved, a page altered", []string{moveMicroflow, alterPage}, nil, ""},
		{"a snippet of the same name moved, a page dropped", []string{moveSnippet, dropPage}, nil, ""},
		{"a snippet of the same name moved, a snippet altered", []string{moveSnippet, alterSnippet}, []string{"CONFLICT"}, "whole document"},
		{"a microflow moved, then dropped", []string{moveMicroflow, dropMicroflow}, []string{"CONFLICT"}, "whole document"},
		{"a java action moved, then dropped", []string{moveJava, dropJava}, []string{"CONFLICT"}, "whole document"},
		{"an entity moved, then altered", []string{moveEntity, alterEntity}, []string{"CONFLICT"}, "whole document"},
		{"an entity altered, then moved", []string{alterEntity, moveEntity}, []string{"CONFLICT"}, "whole document"},
		{"an entity moved, then dropped", []string{moveEntity, dropEntity}, []string{"CONFLICT"}, "same element"},
		{"an entity moved, then the old name created again", []string{moveEntity, createEntity}, []string{"CONFLICT"}, "wrong order"},
		{"an entity moved, another one created", []string{moveEntity, createEntityF}, nil, ""},
		{"an entity moved, another one moved", []string{moveEntity, moveEntityF}, nil, ""},
		// The new name.
		{"the new name created by another script", []string{moveOut, createNew}, []string{"CONFLICT"}, "whole document"},
		{"the new name created first, then the move", []string{createNew, moveOut}, []string{"CONFLICT"}, "whole document"},
		{"another name in the target module created", []string{moveOut, createNewOth}, nil, ""},
		{"the new name altered after the move", []string{moveOut, alterNew}, []string{"DEPENDS", "DEPENDS"}, "create must come first"},
		{"the new name altered before the move", []string{alterNew, moveOut}, []string{"CONFLICT", "DEPENDS"}, "wrong order"},
		{"the new name used after the move", []string{moveOut, useNew}, []string{"DEPENDS"}, "needs Other.P created by s1"},
		{"the new name used before the move", []string{useNew, moveOut}, []string{"CONFLICT"}, "wrong order"},
		{"the new name dropped after the move", []string{moveOut, dropNew}, []string{"CONFLICT", "DEPENDS"}, "whole document"},
		{"the new name moved to a folder after the move", []string{moveOut, moveNew}, []string{"DEPENDS"}, "needs Other.P created by s1"},
		{"the new name moved to a folder before the move", []string{moveNew, moveOut}, []string{"CONFLICT"}, "wrong order"},
		{"the new name moved on after the move", []string{moveOut, moveNewOut}, []string{"DEPENDS"}, "needs Other.P created by s1"},
		{"another page moved into the same name", []string{moveOut, moveClash}, []string{"CONFLICT"}, "whole document"},
		{"an entity moved, the new name created by another script", []string{moveEntity, createNewEnt}, []string{"CONFLICT"}, "same element"},
		{"an entity moved, the new name altered after", []string{moveEntity, alterNewEnt}, []string{"DEPENDS"}, "needs Other.E created by s1"},
		{"an entity moved, the new name altered before", []string{alterNewEnt, moveEntity}, []string{"CONFLICT"}, "wrong order"},
		{"an entity moved on after it was moved in", []string{moveEntity, moveNewEnt}, []string{"DEPENDS"}, "needs Other.E created by s1"},
	})
}

// TestPlanMoveToFolder covers a MOVE within the document's module: it has the
// key of the document (the one a create, a drop or an alter of it has), keeps the
// name and the content, and so composes with an alter or a rewrite of it in either
// order. It collides with another move of the document, and with a move into
// another module that comes before it (the old name is gone). A drop or a rename
// of the document before it is the "uses what another script drops" finding, a
// create is the order-of-scripts finding.
func TestPlanMoveToFolder(t *testing.T) {
	const (
		toF1           = `move page M.P to folder 'F1';`
		toF2           = `move page M.P to folder 'F2';`
		toRoot         = `move page M.P to M;`
		otherPage      = `move page M.Q to folder 'F1';`
		otherModule    = `move page N.P to folder 'F1';`
		otherKind      = `move microflow M.P to folder 'F1';`
		moveOut        = `move page M.P to Other;`
		alterPage      = `alter page M.P { set (Class: 'x') on w1; };`
		dropPage       = `drop page M.P;`
		createPage     = `create page M.P (title: 't', layout: 'A.B') { };`
		replacePage    = `create or replace page M.P (title: 't', layout: 'A.B') { };`
		renamePage     = `rename page M.P to Q;`
		grantPage      = `grant view on page M.P to M.R1;`
		entToF1        = `move entity M.E to M;`
		entOut         = `move entity M.E to Other;`
		entAlter       = `alter entity M.E add attribute X: String(10);`
		entDrop        = `drop entity M.E;`
		entCreate      = `create persistent entity M.E ("X": String(10));`
		entToF1Garbage = `move entity M.E to m;`
	)
	_, res := run(t, toF1)
	if len(res.Touches) != 1 || res.Touches[0].Op != "movefolder" || res.Touches[0].Unit != "page:M.P" || strings.Join(res.Touches[0].Props, ",") != "F1" || res.Touches[0].Guess {
		t.Fatalf("touches = %+v, want one movefolder of page:M.P to F1", res.Touches)
	}
	_, res = run(t, toRoot)
	if len(res.Touches) != 1 || res.Touches[0].Op != "movefolder" || len(res.Touches[0].Props) != 0 {
		t.Fatalf("touches = %+v, want one movefolder with no folder", res.Touches)
	}
	_, res = run(t, entToF1)
	if len(res.Touches) != 1 || res.Touches[0].Op != "movefolder" || res.Touches[0].Unit != "entity:M.E" {
		t.Fatalf("touches = %+v, want one movefolder of entity:M.E", res.Touches)
	}
	runPlanCases(t, []planCase{
		{"folder: the same page moved twice", []string{toF1, toF2}, []string{"CONFLICT"}, "whole document moved to a folder by both"},
		{"folder: a page moved to a folder and to the root", []string{toF1, toRoot}, []string{"CONFLICT"}, "whole document"},
		{"folder: different pages", []string{toF1, otherPage}, nil, ""},
		{"folder: the same name in another module", []string{toF1, otherModule}, nil, ""},
		{"folder: the same name of another kind of document", []string{toF1, otherKind}, nil, ""},
		{"folder: then altered", []string{toF1, alterPage}, nil, ""},
		{"folder: altered, then moved", []string{alterPage, toF1}, nil, ""},
		{"folder: then replaced", []string{toF1, replacePage}, nil, ""},
		{"folder: replaced, then moved", []string{replacePage, toF1}, nil, ""},
		{"folder: then dropped", []string{toF1, dropPage}, nil, ""},
		{"folder: dropped, then moved to a folder", []string{dropPage, toF1}, []string{"CONFLICT"}, "drops or renames before"},
		{"folder: then renamed", []string{toF1, renamePage}, nil, ""},
		{"folder: renamed, then moved to a folder", []string{renamePage, toF1}, []string{"CONFLICT"}, "drops or renames before"},
		{"folder: created, then moved", []string{createPage, toF1}, []string{"DEPENDS"}, "created by s1"},
		{"folder: moved, then created", []string{toF1, createPage}, []string{"CONFLICT"}, "wrong order"},
		{"folder: then a grant", []string{toF1, grantPage}, nil, ""},
		{"folder: a grant, then moved", []string{grantPage, toF1}, nil, ""},
		{"folder: then moved into another module", []string{toF1, moveOut}, nil, ""},
		{"folder: moved into another module, then to a folder", []string{moveOut, toF1}, []string{"CONFLICT"}, "nothing is left under its old name"},
		{"folder: an entity moved twice", []string{entToF1, entToF1Garbage}, []string{"CONFLICT"}, "whole document"},
		{"folder: an entity moved, then altered", []string{entToF1, entAlter}, nil, ""},
		{"folder: an entity altered, then moved", []string{entAlter, entToF1}, nil, ""},
		{"folder: an entity moved, then dropped", []string{entToF1, entDrop}, nil, ""},
		{"folder: an entity dropped, then moved", []string{entDrop, entToF1}, []string{"CONFLICT"}, "drops or renames before"},
		{"folder: an entity moved, then into another module", []string{entToF1, entOut}, nil, ""},
		{"folder: an entity moved into another module, then to a folder", []string{entOut, entToF1}, []string{"CONFLICT"}, "nothing is left"},
		{"folder: an entity created, then moved", []string{entCreate, entToF1}, []string{"DEPENDS"}, "created by s1"},
	})
}

// TestPlanMoveFolderToAnotherModule covers MOVE FOLDER into another module: the
// documents in the folder change module with it. Without a project the planner
// cannot tell which they are, so the statement is not modelled; given the
// folder's contents (Options.FolderDocs) it is one move into another module per
// document. A move of a folder within its module is the generic move of the
// folder and needs no project.
func TestPlanMoveFolderToAnotherModule(t *testing.T) {
	const (
		folderOut    = `move folder M.F to Other;`
		folderOutIn  = `move folder M.F to folder 'G' in Other;`
		folderIn     = `move folder M.F to folder 'G';`
		folderSame   = `move folder M.F to M;`
		folderOther  = `move folder M.H to Other;`
		alterPage    = `alter page M.P { set (Class: 'x') on w1; };`
		alterOutside = `alter page M.Z { set (Class: 'x') on w1; };`
		alterFlow    = `alter microflow M.F { insert after $x { log info 'a'; } };`
		dropPage     = `drop page M.P;`
		createNew    = `create page Other.P (title: 't', layout: 'A.B') { };`
		createNewQ   = `create queue Other.Q;`
		moveDoc      = `move page M.P to Third;`
		useNew       = `alter navigation Responsive { set home page Other.P; };`
	)
	var asked []string
	docs := []FolderDoc{{"page", "P"}, {"microflow", "F"}, {"task queue", "Q"}}
	withDocs := Options{FolderDocs: func(module, folder string) ([]FolderDoc, error) {
		asked = append(asked, module+"/"+folder)
		if folder == "H" {
			return []FolderDoc{{"page", "H1"}}, nil
		}
		return docs, nil
	}}

	// No project: not modelled, and said so.
	_, res := run(t, folderOut)
	if len(res.Touches) != 1 || res.Touches[0].Unit != "module:*" || !res.Touches[0].Guess || len(res.Unmodelled) != 1 {
		t.Fatalf("touches = %+v, unmodelled = %+v, want one statement not modelled", res.Touches, res.Unmodelled)
	}
	if p := strings.Join(res.Touches[0].Props, ""); !strings.Contains(p, "move folder M.F to Other") || !strings.Contains(p, "does not know which they are") {
		t.Fatalf("props = %q, want the statement and why it is not modelled", p)
	}
	var out bytes.Buffer
	res.WriteFindings(&out)
	if !strings.Contains(out.String(), "not modelled: 1 statement(s)") || !strings.Contains(out.String(), "move folder M.F to Other") {
		t.Fatalf("findings output = %s, want the statement listed as not modelled", out.String())
	}
	for _, src := range []string{folderIn, folderSame} {
		_, res = run(t, src)
		if len(res.Unmodelled) != 0 || len(res.Touches) != 1 || res.Touches[0].Unit != "folder:M.F" || res.Touches[0].Op != "move" {
			t.Fatalf("%s: touches = %+v, want one move of folder:M.F that is modelled", src, res.Touches)
		}
	}

	// With the contents of the folder.
	_, res = runWith(t, withDocs, folderOutIn)
	if len(asked) != 1 || asked[0] != "M/F" {
		t.Fatalf("asked %v, want the folder M/F", asked)
	}
	var units []string
	for _, tc := range res.Touches {
		units = append(units, tc.Op+" "+tc.Unit)
	}
	want := "move folder:M.F,move page:M.P,create page:Other.P,move microflow:M.F,create microflow:Other.F,move queue:M.Q,create queue:Other.Q"
	if strings.Join(units, ",") != want || len(res.Unmodelled) != 0 {
		t.Fatalf("touches = %v, want %s", units, want)
	}
	cases := []struct {
		name    string
		scripts []string
		want    []string
		why     string
	}{
		{"a document of the folder altered after", []string{folderOut, alterPage}, []string{"CONFLICT"}, "whole document"},
		{"a document of the folder altered before", []string{alterPage, folderOut}, []string{"CONFLICT"}, "whole document"},
		{"a document of the folder dropped after", []string{folderOut, dropPage}, []string{"CONFLICT"}, "whole document"},
		{"a document of the folder moved elsewhere", []string{folderOut, moveDoc}, []string{"CONFLICT"}, "whole document"},
		{"a microflow of the folder altered", []string{folderOut, alterFlow}, []string{"CONFLICT"}, "whole document"},
		{"a document outside the folder altered", []string{folderOut, alterOutside}, nil, ""},
		{"another folder moved", []string{folderOut, folderOther}, nil, ""},
		{"the folder moved twice", []string{folderOut, folderOutIn}, []string{"CONFLICT", "CONFLICT", "CONFLICT", "CONFLICT", "CONFLICT", "CONFLICT", "CONFLICT"}, "whole document"},
		{"the folder moved to a folder after", []string{folderOut, folderIn}, []string{"CONFLICT"}, "whole document"},
		{"a new name created by another script", []string{folderOut, createNew}, []string{"CONFLICT"}, "whole document"},
		{"a new queue created by another script", []string{createNewQ, folderOut}, []string{"CONFLICT"}, "whole document"},
		{"a new name used after", []string{folderOut, useNew}, []string{"DEPENDS"}, "needs Other.P created by s1"},
		{"a new name used before", []string{useNew, folderOut}, []string{"CONFLICT"}, "wrong order"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, res := runWith(t, withDocs, c.scripts...)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("findings = %v, want %v\n%s", got, c.want, flowFindings(res))
			}
			if c.why != "" && !strings.Contains(flowFindings(res), c.why) {
				t.Fatalf("no finding says %q\n%s", c.why, flowFindings(res))
			}
		})
	}

	// A folder the project could not list, or holding what MOVE does not know,
	// stays a statement not modelled.
	failing := Options{FolderDocs: func(string, string) ([]FolderDoc, error) { return nil, fmt.Errorf("no such folder") }}
	_, res = runWith(t, failing, folderOut)
	if len(res.Unmodelled) != 1 || !strings.Contains(strings.Join(res.Unmodelled[0].Props, ""), "could not list the folder: no such folder") {
		t.Fatalf("unmodelled = %+v, want the folder that could not be listed", res.Unmodelled)
	}
	strange := Options{FolderDocs: func(string, string) ([]FolderDoc, error) {
		return []FolderDoc{{"page", "P"}, {"message definition", "D"}}, nil
	}}
	_, res = runWith(t, strange, folderOut)
	if len(res.Unmodelled) != 1 || len(res.Touches) != 1 || !strings.Contains(strings.Join(res.Unmodelled[0].Props, ""), "D, a message definition, which MOVE does not know") {
		t.Fatalf("touches = %+v, unmodelled = %+v, want the whole statement not modelled", res.Touches, res.Unmodelled)
	}
	empty := Options{FolderDocs: func(string, string) ([]FolderDoc, error) { return nil, nil }}
	_, res = runWith(t, empty, folderOut)
	if len(res.Unmodelled) != 0 || len(res.Touches) != 1 || res.Touches[0].Unit != "folder:M.F" {
		t.Fatalf("touches = %+v, want only the folder for an empty folder", res.Touches)
	}
	// Analyze is AnalyzeWith with no options.
	prog, errs := visitor.Build("mdl 1;\n" + folderOut)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	if got := Analyze([]string{"s1"}, []*ast.Program{prog}); len(got.Unmodelled) != 1 {
		t.Fatalf("unmodelled = %+v, want the folder move not modelled", got.Unmodelled)
	}
}

// TestPlanGuessedOperations covers an operation the planner has no model of:
// it records it as a guess ("other") on the whole page, which no other touch
// collides with. Every operation the parser produces is modelled, so a nil one
// (the only other value that satisfies the interface) stands in for it.
func TestPlanGuessedOperations(t *testing.T) {
	st := &ast.AlterPageStmt{ContainerType: "PAGE", PageName: ast.QualifiedName{Module: "M", Name: "P"}, Operations: []ast.AlterPageOperation{nil}}
	got := touches("s", 1, st)
	if len(got) != 1 {
		t.Fatalf("touches = %v, want one", got)
	}
	if got[0].Op != "other" || got[0].Unit != "page:M.P" || got[0].Elem != "(page)" || !got[0].Guess {
		t.Fatalf("touch = %+v, want a guessed whole-page \"other\" on page:M.P", got[0])
	}
}

// TestPlanDropListViewTemplate covers `drop template for X in lv`: a change of
// the list view widget. Applied after another script has dropped, replaced,
// moved or wrapped that list view it fails ("widget not found"), so it
// collides with those; it composes with changes to anything else.
func TestPlanDropListViewTemplate(t *testing.T) {
	const (
		dropTpl      = `alter page M.P { drop template for M.E in lv; };`
		dropTplOther = `alter page M.P { drop template for M.F in lv; };`
		dropTplLv2   = `alter page M.P { drop template for M.E in lv2; };`
		dropTplSnip  = `alter snippet M.P { drop template for M.E in lv; };`
		dropLv       = `alter page M.P { drop widget lv; };`
		dropLv2      = `alter page M.P { drop widget lv2; };`
		replaceLv    = `alter page M.P { replace lv with { dynamictext t (Content: 'x') } };`
		wrapLv       = `alter page M.P { wrap lv in { container c9 { } }; };`
		moveLv       = `alter page M.P { move lv after w1; };`
		setLv        = `alter page M.P { set (Class: 'x') on lv; };`
		insertInLv   = `alter page M.P { insert after dt { dynamictext t (Content: 'x') } };`
	)
	_, res := run(t, dropTpl)
	if len(res.Touches) != 1 {
		t.Fatalf("touches = %v, want one", res.Touches)
	}
	got := res.Touches[0]
	if got.Op != "set" || got.Unit != "page:M.P" || got.Elem != "lv" || strings.Join(got.Props, ",") != "template:m.e" || got.Guess {
		t.Fatalf("touch = %+v, want a modelled set of template:m.e on lv", got)
	}
	runPlanCases(t, []planCase{
		{"template: the list view dropped by the other script", []string{dropTpl, dropLv}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"template: the list view dropped first", []string{dropLv, dropTpl}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"template: the list view replaced", []string{dropTpl, replaceLv}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"template: the list view wrapped", []string{wrapLv, dropTpl}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"template: the list view moved", []string{moveLv, dropTpl}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"template: the same template dropped twice", []string{dropTpl, dropTpl}, []string{"CONFLICT"}, "same property"},
		{"template: different templates of one list view", []string{dropTpl, dropTplOther}, nil, ""},
		{"template: the same entity in another list view", []string{dropTpl, dropTplLv2}, nil, ""},
		{"template: another list view dropped", []string{dropTpl, dropLv2}, nil, ""},
		{"template: another property of the list view set", []string{dropTpl, setLv}, nil, ""},
		{"template: an insert beside a widget of the list view", []string{dropTpl, insertInLv}, nil, ""},
		{"template: the same list view name on a snippet", []string{dropTpl, dropTplSnip}, nil, ""},
	})
}

// TestPlanDropCondition covers the legacy `drop condition 'x' on <activity>`
// of ALTER WORKFLOW, a branch drop that collides only with a drop of the same
// branch.
func TestPlanDropCondition(t *testing.T) {
	const (
		dropX  = `alter workflow M.WF drop condition 'x' on p2;`
		dropY  = `alter workflow M.WF drop condition 'y' on p2;`
		dropZ  = `alter workflow M.WF drop condition 'x' on p3;`
		dropP2 = `alter workflow M.WF { drop p2; };`
		replP2 = `alter workflow M.WF { replace p2 with { call microflow M.F as c1 caption 'x'; } };`
		setP2  = `alter workflow M.WF { set (Description: 'd') on p2; };`
	)
	_, res := run(t, dropX)
	if len(res.Touches) != 1 || res.Touches[0].Op != "dropwidget" || res.Touches[0].Elem != "act:p2/branch:x" {
		t.Fatalf("touches = %+v, want one dropwidget on act:p2/branch:x", res.Touches)
	}
	runPlanCases(t, []planCase{
		{"drop condition: the same branch twice", []string{dropX, dropX}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"drop condition: different branches of one activity", []string{dropX, dropY}, nil, ""},
		{"drop condition: same branch name on another activity", []string{dropX, dropZ}, nil, ""},
		{"drop condition: the activity dropped by the other script", []string{dropX, dropP2}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"drop condition: the activity dropped first", []string{dropP2, dropX}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"drop condition: the activity replaced by the other script", []string{dropX, replP2}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"drop condition: another activity dropped", []string{dropZ, dropP2}, nil, ""},
		{"drop condition: a property of its activity set", []string{dropX, setP2}, nil, ""},
	})
}

// TestPlanSetMenuItemOnClick covers `set (OnClick: ...)` on a menu item: the
// property is "onclick", distinct from caption and icon.
func TestPlanSetMenuItemOnClick(t *testing.T) {
	const (
		onClick = `alter navigation Responsive { set (OnClick: nothing) on 'Users'; };`
		caption = `alter navigation Responsive { set (Caption: 'People') on 'Users'; };`
		menuOn  = `alter menu M.Menu { set (OnClick: nothing) on 'Users'; };`
	)
	_, res := run(t, onClick)
	if len(res.Touches) != 1 || strings.Join(res.Touches[0].Props, ",") != "onclick" {
		t.Fatalf("touches = %+v, want one set touch with property onclick", res.Touches)
	}
	runPlanCases(t, []planCase{
		{"navigation: onclick set twice on one item", []string{onClick, onClick}, []string{"CONFLICT"}, "same property"},
		{"navigation: onclick and caption of one item", []string{onClick, caption}, nil, ""},
		{"menu: onclick set twice on one item", []string{menuOn, menuOn}, []string{"CONFLICT"}, "same property"},
	})
}

// TestPlanReferencesDeepInAnExpression covers refsOf's depth limit: a
// reference found in a shallow expression turns up, one buried under many
// parentheses does not.
func TestPlanReferencesDeepInAnExpression(t *testing.T) {
	mf := func(n int) string {
		return fmt.Sprintf("create microflow M.F ()\nbegin\n  declare $x string = %s'M.A'%s;\nend;", strings.Repeat("(", n), strings.Repeat(")", n))
	}
	lv, _ := run(t, `drop entity M.A;`, mf(1))
	if strings.Join(lv, ",") != "CONFLICT" {
		t.Fatalf("shallow reference: findings = %v, want CONFLICT (the script uses an entity the other drops)", lv)
	}
	// A reference nested many levels down is still seen: the walk's depth limit
	// is only a backstop (a pointer already visited stops a cycle), so the use of
	// a dropped entity is reported however deep the expression nests.
	for _, depth := range []int{14, 30, 200} {
		lv, _ = run(t, `drop entity M.A;`, mf(depth))
		if strings.Join(lv, ",") != "CONFLICT" {
			t.Fatalf("reference under %d parentheses: findings = %v, want CONFLICT", depth, lv)
		}
	}
}

// hiddenFieldStmt is not a statement the parser produces: it wraps one and
// adds an unexported field holding a qualified name. The planner must skip an
// unexported field (reading it by reflection would panic).
type hiddenFieldStmt struct {
	*ast.ExecuteScriptStmt
	hidden ast.QualifiedName
}

// TestPlanUnexportedFieldIsSkipped is a defensive check on the reflective
// fallback: no AST statement has an unexported field today.
func TestPlanUnexportedFieldIsSkipped(t *testing.T) {
	st := &hiddenFieldStmt{ExecuteScriptStmt: &ast.ExecuteScriptStmt{Path: "x.mdl"}, hidden: ast.QualifiedName{Module: "M", Name: "X"}}
	got := touches("s", 1, st)
	if len(got) != 1 || got[0].Unit != "module:*" || got[0].Op != "other" || !got[0].Guess {
		t.Fatalf("touches = %+v, want one guessed module:* touch (the hidden name is not a target)", got)
	}
}

// TestPlanNilMenuOperation is a defensive check: an operation the planner does
// not know (here a nil one, the only value outside the parser's output that
// still satisfies the interface) is a guessed touch of the navigation.
func TestPlanNilMenuOperation(t *testing.T) {
	got := menuTouches(touch{Script: "s", Line: 1}, "navigation:Responsive", []ast.MenuAlterOp{nil})
	if len(got) != 1 || got[0].Op != "other" || got[0].Elem != "(navigation)" || !got[0].Guess || got[0].Unit != "navigation:Responsive" {
		t.Fatalf("touches = %+v, want one guessed \"other\" touch on navigation:Responsive", got)
	}
}

// TestAnalyzeSkipsNilStatements: a nil statement in a program contributes
// nothing and does not stop the statements after it.
func TestAnalyzeSkipsNilStatements(t *testing.T) {
	drop := func(n string) *ast.DropEntityStmt {
		return &ast.DropEntityStmt{Name: ast.QualifiedName{Module: "M", Name: n}}
	}
	progs := []*ast.Program{
		{Statements: []ast.Statement{nil, drop("A")}},
		{Statements: []ast.Statement{drop("A"), nil}},
	}
	res := Analyze([]string{"s1", "s2"}, progs)
	if len(res.Touches) != 2 || res.Touches[0].Line != 2 || res.Touches[1].Line != 1 {
		t.Fatalf("touches = %v, want the two drops (statement 2 of s1 and statement 1 of s2)", res.Touches)
	}
	if res.Conflicts() != 1 {
		t.Fatalf("findings = %s, want one CONFLICT (both drop M.A)", flowFindings(res))
	}
}

// TestRefsOfSharedAndCyclicNodes: a node reached twice, or through a cycle, is
// walked once, so the walk ends and each reference is collected.
func TestRefsOfSharedAndCyclicNodes(t *testing.T) {
	w := &ast.WidgetV3{Name: "w", Properties: map[string]any{"DataSource": "M.Source"}}
	w.Children = []*ast.WidgetV3{w, w}
	got := refsOf(&ast.DefineFragmentStmt{Name: "F", Widgets: []*ast.WidgetV3{w, w}})
	if len(got) != 1 || !got["M.Source"] {
		t.Fatalf("refs = %v, want exactly M.Source", got)
	}
	if got := refsOf(nil); len(got) != 0 {
		t.Fatalf("refsOf(nil) = %v, want none", got)
	}
}

// TestCreatedAndRemovedNameContracts pins the two helpers on touches Analyze
// never hands them: createdName is only called for create/replace, and every
// touch Analyze builds on a non-domain-model unit has no element when it is a
// whole-document operation. A touch outside those has no name.
func TestCreatedAndRemovedNameContracts(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"createdName: not a create", createdName(touch{Op: "drop", Unit: "page:M.P"}), ""},
		{"createdName: set", createdName(touch{Op: "set", Unit: "page:M.P", Elem: "w"}), ""},
		{"createdName: an element of a document", createdName(touch{Op: "create", Unit: "page:M.P", Elem: "w"}), ""},
		{"createdName: a unit with no kind", createdName(touch{Op: "create", Unit: "MP"}), ""},
		{"createdName: a document", createdName(touch{Op: "create", Unit: "page:M.P"}), "M.P"},
		{"createdName: an entity", createdName(touch{Op: "replace", Unit: "domainmodel:M", Elem: "entity:E"}), "M.E"},
		{"createdName: an association is not a document", createdName(touch{Op: "create", Unit: "domainmodel:M", Elem: "assoc:A"}), ""},
		{"removedName: not a drop", removedName(touch{Op: "create", Unit: "page:M.P"}), ""},
		{"removedName: an element of a document", removedName(touch{Op: "drop", Unit: "page:M.P", Elem: "w"}), ""},
		{"removedName: a unit with no kind", removedName(touch{Op: "drop", Unit: "MP"}), ""},
		{"removedName: a document", removedName(touch{Op: "drop", Unit: "page:M.P"}), "M.P"},
		{"removedName: a renamed entity", removedName(touch{Op: "rename", Unit: "domainmodel:M", Elem: "entity:E"}), "M.E"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

// TestWriteListsFindings: Write and WriteFindings print one line per finding
// with its level, the two touches and the reason.
func TestWriteListsFindings(t *testing.T) {
	_, res := run(t,
		`alter page M.P { set (Class: 'x') on w1; };`,
		`alter page M.P { set (Class: 'z') on w1; };`)
	want := "  CONFLICT s1#1 set page:M.P/w1  <>  s2#1 set page:M.P/w1 :: same property of the same element set by both\n"
	var all, only bytes.Buffer
	res.Write(&all)
	res.WriteFindings(&only)
	if !strings.Contains(all.String(), want) {
		t.Errorf("Write output lacks the finding line:\n%s", all.String())
	}
	if !strings.Contains(only.String(), want) || !strings.HasPrefix(only.String(), "== findings\n") {
		t.Errorf("WriteFindings output = %q, want the header and the finding line", only.String())
	}
	if strings.Contains(only.String(), "none: the scripts compose") {
		t.Errorf("WriteFindings said the scripts compose although there is a CONFLICT:\n%s", only.String())
	}
}

// TestPlanCreateOrModifyEntity: `create or modify entity` is a "replace" of
// the entity. It may create the entity or only rewrite one the project has, so
// it is a dependency for a script applied after it and never makes a script
// applied before it wrong (a plain create does).
func TestPlanCreateOrModifyEntity(t *testing.T) {
	const (
		modA  = `create or modify persistent entity M.A ("X": String(10));`
		makeA = `create persistent entity M.A ("X": String(10));`
		useA  = "create persistent entity M.C (\"R\": String(10));\ncreate association M.C_A from M.C to M.A;"
	)
	_, res := run(t, modA)
	if len(res.Touches) != 1 || res.Touches[0].Op != "replace" || res.Touches[0].Elem != "entity:A" {
		t.Fatalf("touches = %+v, want one replace of entity:A", res.Touches)
	}
	runPlanCases(t, []planCase{
		{"or modify then a script that uses the entity", []string{modA, useA}, []string{"DEPENDS"}, ""},
		{"a script that uses the entity, then or modify", []string{useA, modA}, nil, ""},
		{"create then a script that uses the entity", []string{makeA, useA}, []string{"DEPENDS"}, ""},
		{"a script that uses the entity, then create", []string{useA, makeA}, []string{"CONFLICT"}, ""},
		{"or modify twice", []string{modA, modA}, []string{"CONFLICT"}, ""},
	})
}
