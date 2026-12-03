// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
	_ "modernc.org/sqlite"
)

// ako/mxcli#2779: CONV017 reported every calculated attribute alike — "can
// cause performance issues", info — and suggested only a stored attribute.
// Mendix runs the calculation for every object retrieved
// (docs.mendix.com/refguide/attributes), so a calculation that queries the
// database is a query per object; one that derives a value from the object's
// own attributes is not. The rule now grades them, names the pages showing
// the attribute, and suggests a view entity where the project has them.

func conv017DB(t *testing.T, version string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`CREATE TABLE modules (Id TEXT, Name TEXT, Source TEXT)`,
		`INSERT INTO modules VALUES ('m1', 'Calc', '')`,
		`CREATE TABLE projects (ProjectId TEXT, ProjectName TEXT, MendixVersion TEXT)`,
		`INSERT INTO projects VALUES ('p', 'P', '` + version + `')`,
		`CREATE TABLE entities (
			Id TEXT, Name TEXT, QualifiedName TEXT, ModuleName TEXT, Folder TEXT,
			EntityType TEXT, Description TEXT, Generalization TEXT,
			AttributeCount INTEGER, AccessRuleCount INTEGER, ValidationRuleCount INTEGER,
			HasEventHandlers INTEGER, IsExternal INTEGER,
			HasCreatedDate INTEGER, HasChangedDate INTEGER,
			HasOwner INTEGER, HasChangedBy INTEGER)`,
		`INSERT INTO entities VALUES ('e1','Customer','Calc.Customer','Calc','','PERSISTENT','','',4,0,0,0,0, 0,0,0,0)`,
		`CREATE TABLE attributes (Id TEXT, Name TEXT, EntityId TEXT, EntityQualifiedName TEXT, ModuleName TEXT,
			DataType TEXT, Length INTEGER, IsUnique INTEGER, IsRequired INTEGER, DefaultValue TEXT,
			IsCalculated INTEGER, CalculatedMicroflow TEXT, Description TEXT)`,
		`INSERT INTO attributes VALUES
			('a1','FullName','e1','Calc.Customer','Calc','String',200,0,0,'',1,'Calc.CAL_FullName',''),
			('a2','InvoiceTotal','e1','Calc.Customer','Calc','Decimal',0,0,0,'',1,'Calc.CAL_InvoiceTotal',''),
			('a3','OpenCount','e1','Calc.Customer','Calc','Integer',0,0,0,'',1,'Calc.CAL_OpenCount',''),
			('a4','Name','e1','Calc.Customer','Calc','String',200,0,0,'',0,'','')`,
		`CREATE TABLE refs (SourceType TEXT, SourceId TEXT, SourceName TEXT, TargetType TEXT, TargetId TEXT,
			TargetName TEXT, RefKind TEXT, ModuleName TEXT)`,
		`INSERT INTO refs VALUES
			('MICROFLOW','','Calc.CAL_FullName','ATTRIBUTE','','Calc.Customer.FirstName','member','Calc'),
			('MICROFLOW','','Calc.CAL_InvoiceTotal','ASSOCIATION','','Calc.Invoice_Customer','retrieve','Calc'),
			('MICROFLOW','','Calc.CAL_OpenCount','MICROFLOW','','Calc.SUB_CountOpen','call','Calc'),
			('MICROFLOW','','Calc.SUB_CountOpen','ENTITY','','Calc.Ticket','retrieve','Calc'),
			('PAGE','','Calc.Customer_Overview','ATTRIBUTE','','Calc.Customer.InvoiceTotal','member','Calc')`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("fixture %q: %v", s, err)
		}
	}
	return db
}

func conv017Findings(t *testing.T, dir, version string) map[string]linter.Violation {
	t.Helper()
	r, err := linter.LoadStarlarkRule(filepath.Join("..", "..", dir, "conv017_no_calculated_attributes.star"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]linter.Violation{}
	for _, v := range r.Check(linter.NewLintContextFromDB(catalog.WrapSqlDB(conv017DB(t, version)))) {
		for _, a := range []string{"FullName", "InvoiceTotal", "OpenCount", "'Calc.Customer.Name'"} {
			if strings.Contains(v.Message, a) {
				out[a] = v
			}
		}
	}
	return out
}

func TestCONV017GradesCalculatedAttributes_2779(t *testing.T) {
	for _, dir := range []string{".claude/lint-rules", "cmd/mxcli/lint-rules"} {
		t.Run(dir, func(t *testing.T) {
			got := conv017Findings(t, dir, "11.12.6")
			if len(got) != 3 {
				t.Fatalf("got %d findings, want 3 (the stored Name is not one): %v", len(got), got)
			}
			inv := got["InvoiceTotal"]
			if inv.Severity != linter.SeverityWarning ||
				!strings.Contains(inv.Message, "over Calc.Invoice_Customer") ||
				!strings.Contains(inv.Message, "Calc.Customer_Overview") ||
				!strings.Contains(inv.Suggestion, "view entity") {
				t.Errorf("a calculation retrieving over an association: %+v", inv)
			}
			oc := got["OpenCount"]
			if oc.Severity != linter.SeverityWarning || !strings.Contains(oc.Message, "in Calc.SUB_CountOpen, which it calls") {
				t.Errorf("a retrieve in a called microflow: %+v", oc)
			}
			fn := got["FullName"]
			if fn.Severity != linter.SeverityInfo || strings.Contains(fn.Message, "query") {
				t.Errorf("a derivation from the object's own attributes is info and runs no query: %+v", fn)
			}
		})
	}
}

// Before 10.18 there are no view entities to suggest.
func TestCONV017SuggestsViewEntitiesOnlyFrom1018_2779(t *testing.T) {
	for _, v := range []string{"10.17.0", "9.24.3"} {
		got := conv017Findings(t, ".claude/lint-rules", v)
		for name, f := range got {
			if strings.Contains(f.Suggestion, "view entity") {
				t.Errorf("%s on %s suggests a view entity: %s", name, v, f.Suggestion)
			}
		}
	}
}
