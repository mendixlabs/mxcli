package plan

import (
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// The planner keys a document as "<kind>:<Module>.<Name>" whatever statement
// names it, so a move meets the create, the drop and the alter of the same
// document. For a create or a drop the kind is spelled from the statement
// (CreateRestClientStmt is "restclient"); for a MOVE it is spelled from the
// document type it names. The two agree only if every type the MOVE accepts is
// checked against the statements of the same type, which is what the test below
// does, walking the registry the parser reads so a type added to MOVE is checked
// without anyone remembering to.

// createStmtOf builds the CREATE statement of each document type the MOVE
// accepts, with the document named q. A type that is not in the map has no
// CREATE statement in MDL (see noCreateOf). The statements are built from the
// AST because most of them have no one-line spelling: a REST client needs its
// base URL and operations. createScripts below spells the ones that do.
var createStmtOf = map[ast.DocumentType]func(q ast.QualifiedName) ast.Statement{
	ast.DocumentTypeAgent:                func(q ast.QualifiedName) ast.Statement { return &ast.CreateAgentStmt{Name: q} },
	ast.DocumentTypeBusinessEventService: func(q ast.QualifiedName) ast.Statement { return &ast.CreateBusinessEventServiceStmt{Name: q} },
	ast.DocumentTypeConstant:             func(q ast.QualifiedName) ast.Statement { return &ast.CreateConstantStmt{Name: q} },
	ast.DocumentTypeConsumedMCPService:   func(q ast.QualifiedName) ast.Statement { return &ast.CreateConsumedMCPServiceStmt{Name: q} },
	ast.DocumentTypeDataTransformer:      func(q ast.QualifiedName) ast.Statement { return &ast.CreateDataTransformerStmt{Name: q} },
	ast.DocumentTypeDatabaseConnection:   func(q ast.QualifiedName) ast.Statement { return &ast.CreateDatabaseConnectionStmt{Name: q} },
	ast.DocumentTypeEnumeration:          func(q ast.QualifiedName) ast.Statement { return &ast.CreateEnumerationStmt{Name: q} },
	ast.DocumentTypeExportMapping:        func(q ast.QualifiedName) ast.Statement { return &ast.CreateExportMappingStmt{Name: q} },
	ast.DocumentTypeImageCollection:      func(q ast.QualifiedName) ast.Statement { return &ast.CreateImageCollectionStmt{Name: q} },
	ast.DocumentTypeImportMapping:        func(q ast.QualifiedName) ast.Statement { return &ast.CreateImportMappingStmt{Name: q} },
	ast.DocumentTypeJavaAction:           func(q ast.QualifiedName) ast.Statement { return &ast.CreateJavaActionStmt{Name: q} },
	ast.DocumentTypeJavaScriptAction:     func(q ast.QualifiedName) ast.Statement { return &ast.CreateJavaScriptActionStmt{Name: q} },
	ast.DocumentTypeJsonStructure:        func(q ast.QualifiedName) ast.Statement { return &ast.CreateJsonStructureStmt{Name: q} },
	ast.DocumentTypeKnowledgeBase:        func(q ast.QualifiedName) ast.Statement { return &ast.CreateKnowledgeBaseStmt{Name: q} },
	ast.DocumentTypeLayout:               func(q ast.QualifiedName) ast.Statement { return &ast.CreateLayoutStmt{Name: q} },
	ast.DocumentTypeMenu:                 func(q ast.QualifiedName) ast.Statement { return &ast.CreateMenuStmt{Name: q} },
	ast.DocumentTypeMicroflow:            func(q ast.QualifiedName) ast.Statement { return &ast.CreateMicroflowStmt{Name: q} },
	ast.DocumentTypeModel:                func(q ast.QualifiedName) ast.Statement { return &ast.CreateModelStmt{Name: q} },
	ast.DocumentTypeNanoflow:             func(q ast.QualifiedName) ast.Statement { return &ast.CreateNanoflowStmt{Name: q} },
	ast.DocumentTypeODataClient:          func(q ast.QualifiedName) ast.Statement { return &ast.CreateODataClientStmt{Name: q} },
	ast.DocumentTypeODataService:         func(q ast.QualifiedName) ast.Statement { return &ast.CreateODataServiceStmt{Name: q} },
	ast.DocumentTypePage:                 func(q ast.QualifiedName) ast.Statement { return &ast.CreatePageStmtV3{Name: q} },
	ast.DocumentTypePublishedRestService: func(q ast.QualifiedName) ast.Statement { return &ast.CreatePublishedRestServiceStmt{Name: q} },
	ast.DocumentTypeQueue:                func(q ast.QualifiedName) ast.Statement { return &ast.CreateQueueStmt{Name: q} },
	ast.DocumentTypeRegularExpression:    func(q ast.QualifiedName) ast.Statement { return &ast.CreateRegularExpressionStmt{Name: q} },
	ast.DocumentTypeRestClient:           func(q ast.QualifiedName) ast.Statement { return &ast.CreateRestClientStmt{Name: q} },
	ast.DocumentTypeRule:                 func(q ast.QualifiedName) ast.Statement { return &ast.CreateRuleStmt{Name: q} },
	ast.DocumentTypeScheduledEvent:       func(q ast.QualifiedName) ast.Statement { return &ast.CreateScheduledEventStmt{Name: q} },
	ast.DocumentTypeSnippet:              func(q ast.QualifiedName) ast.Statement { return &ast.CreateSnippetStmtV3{Name: q} },
	ast.DocumentTypeWorkflow:             func(q ast.QualifiedName) ast.Statement { return &ast.CreateWorkflowStmt{Name: q} },
}

// noCreateOf and noDropOf list the document types MOVE accepts that MDL has no
// CREATE or no DROP statement for. They can only be moved, so the planner has no
// other statement of the same type to meet the move on its key.
var (
	noCreateOf = map[ast.DocumentType]bool{ast.DocumentTypeBuildingBlock: true, ast.DocumentTypeIconCollection: true, ast.DocumentTypeEntity: true}
	noDropOf   = map[ast.DocumentType]bool{ast.DocumentTypeBuildingBlock: true, ast.DocumentTypeIconCollection: true, ast.DocumentTypeEntity: true}
)

// createScripts spell the CREATE of the types that have a short one, to check
// the statement as the parser builds it and not only as the table above does.
var createScripts = map[ast.DocumentType]string{
	ast.DocumentTypeConstant:        `create constant M.X type String default 'a';`,
	ast.DocumentTypeEnumeration:     `create enumeration M.X (A 'A');`,
	ast.DocumentTypeImageCollection: `create image collection M.X;`,
	ast.DocumentTypeJsonStructure:   `create json structure M.X snippet '{}';`,
	ast.DocumentTypeLayout:          `create layout M.X { };`,
	ast.DocumentTypeMenu:            `create menu M.X { };`,
	ast.DocumentTypeMicroflow:       `create microflow M.X () begin end;`,
	ast.DocumentTypeNanoflow:        `create nanoflow M.X () begin end;`,
	ast.DocumentTypePage:            `create page M.X (title: 't', layout: 'A.B') { };`,
	ast.DocumentTypeQueue:           `create queue M.X;`,
	ast.DocumentTypeRule:            `create rule M.X ($e: M.E) returns boolean begin return true; end;`,
	ast.DocumentTypeScheduledEvent:  `create scheduled event M.X;`,
	ast.DocumentTypeSnippet:         `create snippet M.X { };`,
	ast.DocumentTypeWorkflow:        `create workflow M.X parameter $C: M.E begin end workflow;`,
}

// moveAliases are the spellings of MOVE that name a type another way (the old
// names R10 renamed, and the AI model one); each reads as its canonical type.
var moveAliases = map[string]ast.DocumentType{
	"task queue":              ast.DocumentTypeQueue,
	"consumed rest service":   ast.DocumentTypeRestClient,
	"consumed odata service":  ast.DocumentTypeODataClient,
	"published odata service": ast.DocumentTypeODataService,
	"ai model":                ast.DocumentTypeModel,
}

func touchesOf(t *testing.T, src string) []touch {
	t.Helper()
	prog, errs := visitor.Build("mdl 1;\n" + src)
	if len(errs) > 0 {
		t.Fatalf("does not parse: %v\n%s", errs[0], src)
	}
	var out []touch
	for i, s := range prog.Statements {
		out = append(out, touches("s", i+1, s)...)
	}
	return out
}

// TestPlanMoveKeyMatchesCreateAndDropOfEveryType checks, for every document
// type the MOVE accepts, that a move of M.X into another module is keyed
// "<kind>:M.X" (and creates "<kind>:Other.X") with the very <kind> the create
// and the drop of the same type use. Types with no create or no drop in MDL are
// in noCreateOf and noDropOf.
func TestPlanMoveKeyMatchesCreateAndDropOfEveryType(t *testing.T) {
	var types []string
	seen := map[ast.DocumentType]bool{}
	for _, d := range ast.MoveDocumentTypeByKeyword {
		if !seen[d] {
			seen[d] = true
			types = append(types, string(d))
		}
	}
	sort.Strings(types)
	if len(types) < 30 {
		t.Fatalf("only %d document types: the table is not walking the registry", len(types))
	}
	for _, name := range types {
		d := ast.DocumentType(name)
		spelling := strings.ToLower(name)
		t.Run(spelling, func(t *testing.T) {
			mv := touchesOf(t, "move "+spelling+" M.X to Other;")
			if d == ast.DocumentTypeEntity {
				// An entity lives in its domain model: the element is the one the
				// create and the drop of an entity name.
				if len(mv) != 3 || mv[0].Unit != "domainmodel:M" || mv[0].Elem != "entity:X" || mv[2].Unit != "domainmodel:Other" || mv[2].Elem != "entity:X" {
					t.Fatalf("touches = %+v, want the entity moved out of M and created in Other", mv)
				}
				for _, src := range []string{`create persistent entity M.X ("A": String(10));`, `drop entity M.X;`} {
					got := touchesOf(t, src)
					if len(got) != 1 || got[0].Unit != mv[0].Unit || got[0].Elem != mv[0].Elem {
						t.Errorf("%s: touches = %+v, want the element %s/%s of the move", src, got, mv[0].Unit, mv[0].Elem)
					}
				}
				if got := touchesOf(t, `alter entity M.X add attribute Y: String(10);`); len(got) != 1 || got[0].Unit != mv[1].Unit {
					t.Errorf("alter entity: touches = %+v, want the unit %s of the move", got, mv[1].Unit)
				}
				return
			}
			kind := strings.ToLower(strings.ReplaceAll(name, " ", ""))
			if len(mv) != 2 || mv[0].Op != "move" || mv[0].Unit != kind+":M.X" || mv[1].Op != "create" || mv[1].Unit != kind+":Other.X" || mv[0].Guess || mv[1].Guess {
				t.Fatalf("touches = %+v, want a move of %s:M.X and the creation of %s:Other.X", mv, kind, kind)
			}
			from := mv[0].Unit
			if !noDropOf[d] {
				dr := touchesOf(t, "drop "+spelling+" M.X;")
				if len(dr) != 1 || dr[0].Op != "drop" || dr[0].Unit != from || dr[0].Elem != "" {
					t.Errorf("drop touches = %+v, want one drop of %s", dr, from)
				}
			}
			if mk, ok := createStmtOf[d]; ok {
				cr := touches("s", 1, mk(ast.QualifiedName{Module: "M", Name: "X"}))
				if len(cr) != 1 || cr[0].Op != "create" || cr[0].Unit != from || cr[0].Elem != "" {
					t.Errorf("create touches = %+v, want one create of %s", cr, from)
				}
			} else if !noCreateOf[d] {
				t.Errorf("%s has no CREATE statement in createStmtOf: add it, or list the type in noCreateOf", spelling)
			}
			if src, ok := createScripts[d]; ok {
				cr := touchesOf(t, src)
				if len(cr) != 1 || cr[0].Op != "create" || cr[0].Unit != from || cr[0].Elem != "" {
					t.Errorf("parsed create touches = %+v, want one create of %s", cr, from)
				}
			}
		})
	}
	for alias, want := range moveAliases {
		t.Run("alias "+alias, func(t *testing.T) {
			mv := touchesOf(t, "move "+alias+" M.X to Other;")
			canonical := touchesOf(t, "move "+strings.ToLower(string(want))+" M.X to Other;")
			if len(mv) != 2 || len(canonical) != 2 || mv[0].Unit != canonical[0].Unit || mv[1].Unit != canonical[1].Unit {
				t.Fatalf("touches = %+v, want those of %q: %+v", mv, string(want), canonical)
			}
		})
	}
}
