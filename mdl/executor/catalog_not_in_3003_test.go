// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// mendixlabs/mxcli#2103 (ako/mxcli#3003): catalog SQL refused `NOT IN` (with a
// list or a subquery) and `NOT EXISTS (subquery)` before the query reached
// SQLite, so "which X is not used by Y" took two queries compared by hand.
// The parse error was reported at a table alias (`no viable alternative at
// input 'm'`), which read as if aliases were unsupported; they are not, the
// failure was the negated predicate after them.
func TestCatalogQueryNegatedMembership_Issue3003(t *testing.T) {
	cat := catalogModuleFixture(t) // modules Catalog, ProductCatalog, MyCatalog; one entity in each
	cases := []struct {
		name, src string
		want      []map[string]string
	}{
		{"not in a list",
			`SELECT Name FROM CATALOG.MODULES WHERE Name NOT IN ('Catalog', 'MyCatalog')`,
			[]map[string]string{{"Name": "ProductCatalog"}}},
		{"not in a subquery",
			`SELECT Name FROM CATALOG.MODULES WHERE Name NOT IN (SELECT ModuleName FROM CATALOG.ENTITIES WHERE Name = 'Product') ORDER BY Name`,
			[]map[string]string{{"Name": "MyCatalog"}, {"Name": "ProductCatalog"}}},
		{"not exists, correlated through aliases",
			`SELECT m.Name AS Name FROM CATALOG.MODULES m WHERE NOT EXISTS (SELECT 1 FROM CATALOG.ENTITIES e WHERE e.ModuleName = m.Name AND e.Name <> 'Thing') ORDER BY m.Name`,
			[]map[string]string{{"Name": "MyCatalog"}}},
		{"control: in a subquery",
			`SELECT Name FROM CATALOG.MODULES WHERE Name IN (SELECT ModuleName FROM CATALOG.ENTITIES WHERE Name = 'Product')`,
			[]map[string]string{{"Name": "Catalog"}}},
		{"control: exists",
			`SELECT m.Name AS Name FROM CATALOG.MODULES m WHERE EXISTS (SELECT 1 FROM CATALOG.ENTITIES e WHERE e.ModuleName = m.Name AND e.Name = 'Thing')`,
			[]map[string]string{{"Name": "MyCatalog"}}},
		{"count distinct",
			`SELECT count(distinct ModuleName) AS n FROM CATALOG.ENTITIES`,
			[]map[string]string{{"n": "3"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var diag bytes.Buffer
			ctx, out := newMockCtx(t, withFormat(FormatJSON))
			ctx.Catalog = cat
			ctx.Diagnostics = &diag
			runCatalogSelect(t, ctx, tc.src)
			var got []map[string]string
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("output is not a JSON array of rows: %v\n%s", err, out.String())
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(tc.want)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("%s\n got: %s\nwant: %s", tc.src, gotJSON, wantJSON)
			}
		})
	}
}

// `not in` is now in the shared expression grammar, so a microflow expression
// can spell it. A Mendix expression has no `in` either way; it must be refused
// as the OQL comparison it is (MDL091), like `in`, and not stored.
func TestValidateMicroflow_NotInIsOQL_3003(t *testing.T) {
	const src = `create microflow M.Member ($Q: Integer) returns Boolean
begin
  if $Q %s then return true; end if;
  return false;
end;`
	for expr, want := range map[string]int{"not in (1, 2)": 1, "in (1, 2)": 1, "!= 1": 0} {
		prog := parseMDL(t, strings.Replace(src, "%s", expr, 1))
		if got := alterFlowRuleCounts(t, prog)["MDL091"]; got != want {
			t.Errorf("`$Q %s`: MDL091 = %d, want %d", expr, got, want)
		}
	}
}
