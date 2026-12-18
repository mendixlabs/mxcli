// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// ako/mxcli#3152. A view entity whose two separate subqueries both alias their
// source `t` was refused: check resolved `t.Title` in the FIRST subquery against
// the SECOND's entity (MyModule.Line) and reported CE0174, while mxbuild builds
// the view at 0 errors. One flat alias map lets the last declaration win; an
// alias is scoped to the subquery that declares it.
func TestOQLAliasScope3152(t *testing.T) {
	q := `select
    (select count(t.ID) from MyModule."Order" as t where t.Title is not null) as A,
    (select count(t.ID) from MyModule.Line as t where t.Amount > o.Total) as B
  from MyModule."Order" as o
  limit 1`
	scopes := newOQLAliasScopes(q)
	at := func(needle string, nth int) int {
		pos := -1
		for i := 0; i <= nth; i++ {
			off := pos + 1
			j := indexFrom(q, needle, off)
			if j < 0 {
				t.Fatalf("%q #%d not in query", needle, nth)
			}
			pos = j
		}
		return pos
	}
	cases := []struct {
		needle string
		nth    int
		alias  string
		want   string
	}{
		{"t.Title", 0, "t", "MyModule.Order"},
		{"t.Amount", 0, "t", "MyModule.Line"},
		// A correlated reference reaches the outer query's alias.
		{"o.Total", 0, "o", "MyModule.Order"},
	}
	for _, c := range cases {
		got, ok := scopes.entity(c.alias, at(c.needle, c.nth))
		if !ok || got != c.want {
			t.Errorf("%s: alias %s = %q (ok=%v), want %s", c.needle, c.alias, got, ok, c.want)
		}
	}
}

func indexFrom(s, sub string, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
