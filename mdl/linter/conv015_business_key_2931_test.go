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

// ako/mxcli#2931: CONV015 flagged every entity validation rule, unique and
// required included — the rules ARCH003's business key consists of. An entity
// that satisfied ARCH003 always raised CONV015, so no entity could satisfy both.
// Unique and required are the data-quality guarantee (they hold on every commit
// path, and unique is the only check that survives two concurrent saves), so
// CONV015 leaves them alone and speaks only to the other rule kinds.
func TestConv015LeavesTheBusinessKeyAlone(t *testing.T) {
	db := conv015FixtureDB(t)
	conv015 := runShippedRule(t, db, "conv015_no_validation_rules.star")
	arch003 := runShippedRule(t, db, "entity_business_key.star")

	if v := conv015["Sales.Order"]; v != "" {
		t.Errorf("an entity whose only rules are its unique, required business key is flagged: %s", v)
	}
	if v := arch003["Sales.Order"]; v != "" {
		t.Errorf("control: ARCH003 must accept the business key: %s", v)
	}
	// The other rule kinds are still reported, and the count is theirs alone.
	if v := conv015["Sales.Invoice"]; !strings.Contains(v, "1 validation rule") {
		t.Errorf("Sales.Invoice has a regex rule next to its business key; want it reported as 1 rule, got %q", v)
	}
	if v := conv015["Sales.Note"]; !strings.Contains(v, "1 validation rule") {
		t.Errorf("Sales.Note has a regex rule; want it reported as 1 rule, got %q", v)
	}
}

// runShippedRule runs one of the .claude/lint-rules files and returns its
// messages by the entity they are about.
func runShippedRule(t *testing.T, db catalog.CatalogDB, file string) map[string]string {
	t.Helper()
	r, err := linter.LoadStarlarkRule(filepath.Join("..", "..", ".claude", "lint-rules", file))
	if err != nil {
		t.Fatalf("LoadStarlarkRule(%s): %v", file, err)
	}
	out := map[string]string{}
	for _, v := range r.Check(linter.NewLintContextFromDB(db)) {
		out[v.Location.DocumentName] = v.Message
	}
	return out
}

// Sales.Order: Code is unique and required (2 rules). Sales.Invoice: the same
// plus a regex rule on Email (3). Sales.Note: a regex rule only (1).
func conv015FixtureDB(t *testing.T) catalog.CatalogDB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE modules (Id TEXT, Name TEXT, Source TEXT)`,
		`INSERT INTO modules VALUES ('m1', 'Sales', '')`,
		`CREATE TABLE entities (
			Id TEXT, Name TEXT, QualifiedName TEXT, ModuleName TEXT, Folder TEXT,
			EntityType TEXT, Description TEXT, Generalization TEXT,
			AttributeCount INTEGER, AccessRuleCount INTEGER, ValidationRuleCount INTEGER,
			HasEventHandlers INTEGER, IsExternal INTEGER,
			HasCreatedDate INTEGER, HasChangedDate INTEGER,
			HasOwner INTEGER, HasChangedBy INTEGER)`,
		`INSERT INTO entities VALUES
			('e1','Order','Sales.Order','Sales','','PERSISTENT','','',1,1,2,0,0, 0,0,0,0),
			('e2','Invoice','Sales.Invoice','Sales','','PERSISTENT','','',2,1,3,0,0, 0,0,0,0),
			('e3','Note','Sales.Note','Sales','','PERSISTENT','','',1,1,1,0,0, 0,0,0,0)`,
		`CREATE TABLE attributes (
			Id TEXT, Name TEXT, EntityId TEXT, EntityQualifiedName TEXT, ModuleName TEXT,
			DataType TEXT, Length INTEGER, IsUnique INTEGER, IsRequired INTEGER, DefaultValue TEXT,
			IsCalculated INTEGER, CalculatedMicroflow TEXT, Description TEXT)`,
		`INSERT INTO attributes VALUES
			('a1','Code','e1','Sales.Order','Sales','String',20,1,1,'',0,'',''),
			('a2','Code','e2','Sales.Invoice','Sales','String',20,1,1,'',0,'',''),
			('a3','Email','e2','Sales.Invoice','Sales','String',200,0,0,'',0,'',''),
			('a4','Email','e3','Sales.Note','Sales','String',200,0,0,'',0,'','')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("fixture %q: %v", s, err)
		}
	}
	return catalog.WrapSqlDB(db)
}
