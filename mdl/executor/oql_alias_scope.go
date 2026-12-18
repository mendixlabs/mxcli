// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
)

// oqlAliasScopes resolves a source alias in the scope it is read in. Each
// parenthesised `(select …)` is a scope of its own, and the whole query is the
// outermost one. An alias is looked up in the innermost scope around the read
// that declares it, then outward — so a correlated subquery still reaches the
// outer query's aliases, and two separate subqueries may both call their
// source `t` (ako/mxcli#3152). One flat map let the last declaration win, and a
// valid view was refused with a CE0174 mxbuild does not report.
type oqlAliasScopes struct {
	scopes []oqlAliasScope // outermost first
}

type oqlAliasScope struct {
	start, end int // [start, end) in the masked query
	aliases    map[string]string
}

// newOQLAliasScopes takes the raw query. Scopes are found on its masked form
// (maskOQLQuotedText), so a parenthesis inside a literal is not one; aliases are
// read from the raw text, because a quoted entity name (`MyModule."Order"`) is
// masked away.
func newOQLAliasScopes(oql string) *oqlAliasScopes {
	masked := maskOQLQuotedText(oql)
	type span struct{ start, end int }
	var subs []span
	var stack []int
	for i := 0; i < len(masked); i++ {
		switch masked[i] {
		case '(':
			stack = append(stack, i)
		case ')':
			if len(stack) == 0 {
				continue
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if strings.HasPrefix(strings.ToLower(strings.TrimLeft(masked[open+1:i], " \t\r\n")), "select") {
				subs = append(subs, span{open, i + 1})
			}
		}
	}
	all := append([]span{{0, len(masked)}}, subs...)
	out := &oqlAliasScopes{}
	for _, sc := range all {
		// The scope's OWN text: its nested subqueries blanked, so their
		// declarations do not leak out.
		own := []byte(oql[sc.start:sc.end])
		for _, inner := range subs {
			if inner.start > sc.start && inner.end <= sc.end && inner != sc {
				for k := inner.start - sc.start; k < inner.end-sc.start; k++ {
					own[k] = ' '
				}
			}
		}
		out.scopes = append(out.scopes, oqlAliasScope{sc.start, sc.end, extractAliasMap(string(own))})
	}
	return out
}

// entity returns the entity alias names when read at offset pos: the
// innermost scope around pos that declares it.
func (s *oqlAliasScopes) entity(alias string, pos int) (string, bool) {
	pick := -1
	for i, sc := range s.scopes {
		if pos < sc.start || pos >= sc.end {
			continue
		}
		if _, ok := sc.aliases[alias]; !ok {
			continue
		}
		if pick < 0 || sc.start > s.scopes[pick].start {
			pick = i
		}
	}
	if pick < 0 {
		return "", false
	}
	return s.scopes[pick].aliases[alias], true
}
