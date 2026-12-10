// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// oqlDevServer answers the dev OQL endpoint with a fixed body, the way an
// 11.11+ runtime does.
func oqlDevServer(t *testing.T, body string) OQLOptions {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	host, port := parseTestServerAddr(t, srv.URL)
	return OQLOptions{Host: host, Port: port, Token: "t", Direct: true}
}

// The runtime serialises each row from a Java hash map, so its key order is
// the hash order of the column names, not the select order. Measured on
// Mendix 11.17.0: `SELECT T.Name AS N, T.Status AS S` comes back as
// {"S":…,"N":…}, and `Status AS Status, Name AS Name` likewise as Status, Name
// — while `Zz, Aa, Mm` happens to hash into select order, which is why the
// order looked "sorted by alias" from a distance.
func TestExecuteOQL_ColumnsFollowTheSelectList(t *testing.T) {
	opts := oqlDevServer(t, `{"data":[{"S":"Alpha","N":"zed"},{"S":"Beta","N":"abe"}]}`)

	res, err := ExecuteOQL(opts, "SELECT T.Name AS N, T.Status AS S FROM MyFirstModule.Thing T")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"N", "S"}; !reflect.DeepEqual(res.Columns, want) {
		t.Fatalf("columns = %v, want %v", res.Columns, want)
	}
	if want := [][]any{{"zed", "Alpha"}, {"abe", "Beta"}}; !reflect.DeepEqual(res.Rows, want) {
		t.Fatalf("rows = %v, want %v", res.Rows, want)
	}

	var table bytes.Buffer
	FormatOQLTable(&table, res)
	if first := strings.SplitN(table.String(), "\n", 2)[0]; first != "| N   | S     |" {
		t.Errorf("table header = %q, want N before S", first)
	}

	var js bytes.Buffer
	if err := FormatOQLJSON(&js, res); err != nil {
		t.Fatal(err)
	}
	out := js.String()
	if n, s := strings.Index(out, `"N"`), strings.Index(out, `"S"`); n < 0 || s < 0 || n > s {
		t.Errorf("--json keys not in select order:\n%s", out)
	}
}

// --json used to go through a map, which encoding/json writes in sorted key
// order — so even a correctly ordered result came out alphabetical.
func TestFormatOQLJSON_KeepsColumnOrder(t *testing.T) {
	res := &OQLResult{Columns: []string{"Zz", "Aa", "Mm"}, Rows: [][]any{{"1", nil, "a<b"}}}
	var buf bytes.Buffer
	if err := FormatOQLJSON(&buf, res); err != nil {
		t.Fatal(err)
	}
	want := "[\n  {\n    \"Zz\": \"1\",\n    \"Aa\": null,\n    \"Mm\": \"a\\u003cb\"\n  }\n]\n"
	if buf.String() != want {
		t.Errorf("got\n%s\nwant\n%s", buf.String(), want)
	}

	buf.Reset()
	if err := FormatOQLJSON(&buf, &OQLResult{Columns: []string{"A"}}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "[]\n" {
		t.Errorf("empty result = %q, want %q", buf.String(), "[]\n")
	}
}

func TestExecuteOQL_SelectOrderShapes(t *testing.T) {
	cases := []struct {
		name, body, query string
		want              []string
	}{
		{"unaliased paths take the attribute name",
			`{"data":[{"Status":"a","Name":"b"}]}`,
			"SELECT T.Name, T/Status FROM M.Thing T", []string{"Name", "Status"}},
		{"bare alias, DISTINCT",
			`{"data":[{"S":"a","N":"b"}]}`,
			"select distinct T.Name N, T.Status S from M.Thing T", []string{"N", "S"}},
		{"from-first clause order",
			`{"data":[{"S":"a","N":"b"}]}`,
			"FROM M.Thing T SELECT T.Name AS N, T.Status AS S", []string{"N", "S"}},
		{"commas inside a literal, a function and a subquery",
			`{"data":[{"S":"a","Lit":"a,b","C":"2","N":"z"}]}`,
			"SELECT T.Name AS N, 'a,b' AS Lit, coalesce(T.X, T.Y) AS C, (SELECT count(*) FROM M.Thing X) AS S FROM M.Thing T",
			[]string{"N", "Lit", "C", "S"}},
		{"unaliased ID: the one leftover column",
			`{"data":[{"m$thing.ID":"1","Cnt":"2","N":"z"}]}`,
			"SELECT T.Name AS N, (SELECT count(*) FROM M.Thing X) AS Cnt, T.ID FROM M.Thing T",
			[]string{"N", "Cnt", "m$thing.ID"}},
		{"comment in the select list",
			`{"data":[{"S":"a","N":"b"}]}`,
			"SELECT T.Name AS N, -- the name, really\n T.Status AS S FROM M.Thing T", []string{"N", "S"}},
		// Controls: where the select list cannot be matched with confidence,
		// the runtime's order stands.
		{"star keeps response order",
			`{"data":[{"Status":"a","Name":"b"}]}`,
			"SELECT * FROM M.Thing T", []string{"Status", "Name"}},
		{"unmatched name keeps response order",
			`{"data":[{"LanguageCode":"en","Z":"1"}]}`,
			"SELECT l.Code, l.Z AS Z FROM System.Language l", []string{"LanguageCode", "Z"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := ExecuteOQL(oqlDevServer(t, tc.body), tc.query)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.Columns, tc.want) {
				t.Errorf("columns = %v, want %v", res.Columns, tc.want)
			}
		})
	}
}

// The runtime drops a null value from a row's object, so a column that is
// null in EVERY row is absent from the response altogether (measured on
// 11.17.0 with `CAST(NULL AS STRING) AS X`). Once the select list is known
// the column is known too, and it shows as NULLs rather than vanishing.
func TestExecuteOQL_AllNullColumnStillShows(t *testing.T) {
	opts := oqlDevServer(t, `{"data":[{"S":"Alpha","N":"zed"}]}`)
	res, err := ExecuteOQL(opts, "SELECT T.Name AS N, CAST(NULL AS STRING) AS X, T.Status AS S FROM M.Thing T")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"N", "X", "S"}; !reflect.DeepEqual(res.Columns, want) {
		t.Fatalf("columns = %v, want %v", res.Columns, want)
	}
	if want := [][]any{{"zed", nil, "Alpha"}}; !reflect.DeepEqual(res.Rows, want) {
		t.Fatalf("rows = %v, want %v", res.Rows, want)
	}
}
