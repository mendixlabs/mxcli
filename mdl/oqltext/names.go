// SPDX-License-Identifier: Apache-2.0

package oqltext

import (
	"regexp"
	"strings"
)

// identRe is one OQL identifier, bare or quoted.
const identRe = `(?:"[^"\r\n]*"|` + "`[^`\r\n]*`" + `|[A-Za-z_][A-Za-z0-9_]*)`

// aliasSuffixRe matches a trailing alias on a select column, with or without
// AS: `T.Name AS N` and `T.Name N` both name the column N (measured on Mendix
// 11.17.0 — the runtime accepts the bare form and reports the alias).
var aliasSuffixRe = regexp.MustCompile(`(?is)^(.*\S)\s+(?:as\s+)?(` + identRe + `)$`)

// pathRe is an unaliased attribute path: `Name`, `T.Name`, `Mod.Entity.Name`,
// `T/Name`, `T/Mod.Assoc/Mod.Other/Name`.
var pathRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:[./][A-Za-z_][A-Za-z0-9_]*)*$`)

// OutputNames returns the name the runtime gives each column of the query's
// top-level select list, in select order. A name is "" where it cannot be
// read from the text — an unaliased `T.ID`, which the runtime names after the
// entity's table (`myfirstmodule$thing.ID`), or an unaliased association path.
//
// ok is false when the list cannot be read, or holds `*` / `T.*`, whose
// columns only the runtime knows. Measured on Mendix 11.17.0: an alias keeps
// its spelling (`AS sTaT` → `sTaT`), an unaliased attribute path is named by
// its last segment (`T.Name`, `T/Name`, `Mod.Entity.Name` → `Name`), and any
// other unaliased expression is refused ("All OQL select columns must have a
// name"), so those three cases are all a successful query can contain.
func OutputNames(query string) (names []string, ok bool) {
	clause, found := SelectClause(StripComments(query))
	if !found || clause == "" {
		return nil, false
	}
	if up := strings.ToUpper(clause); strings.HasPrefix(up, "DISTINCT") &&
		(len(clause) == len("DISTINCT") || IsSpace(clause[len("DISTINCT")])) {
		clause = strings.TrimSpace(clause[len("DISTINCT"):])
	}
	for _, col := range SplitSelectColumns(clause) {
		if col == "" || col == "*" || strings.HasSuffix(col, ".*") {
			return nil, false
		}
		names = append(names, columnName(col))
	}
	return names, true
}

// columnName is the output name of one select column, or "" when unknown.
func columnName(col string) string {
	if pathRe.MatchString(col) {
		segs := strings.Split(col, "/")
		last := segs[len(segs)-1]
		if len(segs) > 1 && strings.Contains(last, ".") {
			return "" // an association or entity at the end of a path
		}
		if i := strings.LastIndexByte(last, '.'); i >= 0 {
			last = last[i+1:]
		}
		if strings.EqualFold(last, "ID") {
			return "" // named after the table, not the attribute
		}
		return last
	}
	if m := aliasSuffixRe.FindStringSubmatch(col); m != nil {
		return unquote(m[2])
	}
	return ""
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '`') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
