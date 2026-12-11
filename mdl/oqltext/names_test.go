// SPDX-License-Identifier: Apache-2.0

package oqltext

import (
	"reflect"
	"testing"
)

func TestOutputNames(t *testing.T) {
	cases := []struct {
		query string
		want  []string
		ok    bool
	}{
		{"SELECT T.Name AS N, T.Status AS S FROM M.Thing T", []string{"N", "S"}, true},
		{"select distinct T.Name N, T/Status from M.Thing T", []string{"N", "Status"}, true},
		{"FROM M.Thing T SELECT T.Name AS N ORDER BY N", []string{"N"}, true},
		{"SELECT M.Thing.Name, Status FROM M.Thing", []string{"Name", "Status"}, true},
		{"SELECT 'a,b' AS Lit, coalesce(T.A, T.B) AS C FROM M.Thing T", []string{"Lit", "C"}, true},
		{"SELECT (SELECT count(*) FROM M.Thing X WHERE X.A = T.A) AS Cnt, T.ID FROM M.Thing T", []string{"Cnt", ""}, true},
		{"SELECT T/M.Thing_Other AS O, T/M.Thing_Other FROM M.Thing T", []string{"O", ""}, true},
		{"SELECT CASE WHEN T.A = 1 THEN 'x' ELSE 'y' END Flag FROM M.Thing T", []string{"Flag"}, true},
		{"SELECT T.A AS A FROM M.Thing T UNION SELECT T.B AS A FROM M.Thing T", []string{"A"}, true},
		{"SELECT * FROM M.Thing", nil, false},
		{"SELECT T.* FROM M.Thing T", nil, false},
		{"FROM M.Thing", nil, false},
	}
	for _, tc := range cases {
		got, ok := OutputNames(tc.query)
		if ok != tc.ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("OutputNames(%q) = %q, %v; want %q, %v", tc.query, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSplitSelectColumnsSkipsQuotedCommas(t *testing.T) {
	got := SplitSelectColumns(`'a,b' AS L, f(x, y) AS F, "x,y" AS Q`)
	want := []string{`'a,b' AS L`, `f(x, y) AS F`, `"x,y" AS Q`}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
