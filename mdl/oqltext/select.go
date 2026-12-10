// SPDX-License-Identifier: Apache-2.0

// Package oqltext reads the text of an OQL query without a grammar: comments,
// the top-level select list and its columns, and the output name of each
// column. It is shared by the view-entity checks in mdl/executor and by
// `mxcli oql`, which needs the select order to present a result the runtime
// returns in hash order.
package oqltext

import "strings"

// StripComments blanks out the comments in an OQL query so the text-level
// checks below never read one as query text.
//
// Every static OQL check here — the select-list split, the alias rules, type
// inference, the association columns — works on the raw query string, which
// keeps the author's comments because the query is stored verbatim. A `--`
// comment in the select list was therefore split out as a column of its own,
// and each comma inside it made another (mendixlabs/mxcli#1175):
//
//	select column 1 has no as alias: '-- the customer's running total'
//
// Each comment character is replaced by a space and newlines are kept, so the
// result is the same length and every byte offset still points at the same
// place in the original. String literals ('…', with ” as the escape) and
// quoted identifiers ("…") are skipped, since `--` inside either is data.
func StripComments(oql string) string {
	if !strings.Contains(oql, "--") && !strings.Contains(oql, "/*") {
		return oql
	}
	b := []byte(oql)
	blank := func(from, to int) {
		for k := from; k < to; k++ {
			if b[k] != '\n' && b[k] != '\r' {
				b[k] = ' '
			}
		}
	}
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '\'' || c == '"':
			// Skip to the closing quote. A doubled quote ('it''s') reads as two
			// adjacent runs, which lands in the same place.
			for i++; i < len(b) && b[i] != c; i++ {
			}
		case c == '-' && i+1 < len(b) && b[i+1] == '-':
			end := i
			for end < len(b) && b[end] != '\n' {
				end++
			}
			blank(i, end)
			i = end
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := len(b)
			if k := strings.Index(oql[i+2:], "*/"); k >= 0 {
				end = i + 2 + k + 2
			}
			blank(i, end)
			i = end - 1
		}
	}
	return string(b)
}

// Mendix OQL has TWO clause orders and the MDL grammar accepts both
// (`oqlQueryTerm`, MDLCatalog.g4):
//
//	SELECT … FROM … GROUP BY …        -- select first; FROM ends the list
//	FROM … GROUP BY … SELECT …        -- Mendix's own canonical spelling
//
// The second is not exotic: it is what Studio Pro stores, so it is what
// `DESCRIBE ENTITY` hands back, and describe → check → exec goes through it
// every time.
//
// The two take DIFFERENT terminator sets, and deliberately so. In the
// select-first order FROM ends the list and ORDER/LIMIT cannot — they sit past
// the FROM — so admitting them there would cut `select o.Limit as Limit from …`
// in half and report the remaining columns against the wrong attributes. Only
// the from-first order needs the wider set, because there the list runs to the
// end of the query.
var (
	selectFirstTerminators = []string{"FROM", "UNION"}
	fromFirstTerminators   = []string{"UNION", "ORDER BY", "LIMIT", "OFFSET"}
)

// SelectClause extracts the top-level select list of an OQL query, in either
// clause order, and whether a top-level SELECT was found at all. An empty list
// means the query has no readable select list — callers MUST treat that as
// "could not read", never as "nothing to check": every column-level rule hangs
// off this one string, so a silent "" turns the whole view-entity checker off.
//
// The boolean is separate because the two outcomes call for different things:
// no SELECT is a query the grammar would already have rejected, while a SELECT
// whose list could not be read is a checker that has quietly stopped checking.
func SelectClause(oql string) (string, bool) {
	// Normalize whitespace
	oql = strings.TrimSpace(oql)
	upperOql := strings.ToUpper(oql)

	// Find the top-level SELECT. Depth- and quote-aware, so a subquery's SELECT
	// in a from-first query (`from (select …) as t select …`) is not mistaken
	// for the outer one.
	selectIdx := TopLevelKeywordIndex(oql, upperOql, 0, "SELECT")
	if selectIdx < 0 {
		return "", false
	}
	startIdx := selectIdx + len("SELECT")

	// Which clause order this is, is decided by what comes FIRST, not by what
	// is present: a select-first query has a FROM too.
	terminators := selectFirstTerminators
	if fromIdx := TopLevelKeywordIndex(oql, upperOql, 0, "FROM"); fromIdx >= 0 && fromIdx < selectIdx {
		terminators = fromFirstTerminators
	}

	endIdx := TopLevelKeywordIndex(oql, upperOql, startIdx, terminators...)
	if endIdx < 0 {
		// No terminator: the list runs to the end of the query. That is the
		// ordinary shape of a from-first query (`from … select a as A`), and
		// for a select-first one it means a FROM-less query, whose column list
		// is likewise the rest — either way there is something to check, and
		// reporting "unreadable" here would be a checker refusing its own input.
		endIdx = len(oql)
	}
	return strings.TrimSpace(oql[startIdx:endIdx]), true
}

// TopLevelKeywordIndex returns the byte offset of the first of words appearing
// at parenthesis depth 0, on a word boundary, at or after start — or -1.
//
// upperOql must be strings.ToUpper(oql) and words must already be upper-case:
// the comparison is uppercase-to-uppercase, because a lowercase needle against
// an upper-cased haystack never matches and made this whole family return ""
// for every query once already (bug 9b).
//
// Quoted runs are skipped. OQL takes double-quoted identifiers exactly as SQL
// does, and mxcli passes them through so a reserved word survives MxBuild —
// so `select s."Order" as OrderValue` is a query a user really writes, and
// matching the ORDER inside those quotes would cut the select list in half.
//
// A word containing a space is a PHRASE, and the space matches any run of
// whitespace: "ORDER BY" must be spelled that way rather than as "ORDER",
// because a bare ORDER also occurs as an ordinary name.
func TopLevelKeywordIndex(oql, upperOql string, start int, words ...string) int {
	depth := 0
	for i := start; i < len(oql); i++ {
		switch c := oql[i]; c {
		case '(':
			depth++
			continue
		case ')':
			depth--
			continue
		case '\'', '"', '`':
			// Skip to the closing quote. A doubled quote (OQL's own escape,
			// 'it''s') reads as two adjacent runs, which lands in the same place.
			for i++; i < len(oql) && oql[i] != c; i++ {
			}
			continue
		}
		if depth != 0 {
			continue
		}
		for _, w := range words {
			end, ok := MatchPhraseAt(oql, upperOql, i, w)
			if !ok {
				continue
			}
			prevOk := i == 0 || !isIdentChar(oql[i-1])
			nextOk := end >= len(oql) || !isIdentChar(oql[end])
			if prevOk && nextOk {
				return i
			}
		}
	}
	return -1
}

// MatchPhraseAt reports whether phrase matches oql at offset i, and the offset
// just past the match. A space in phrase matches one or more whitespace
// characters; every other character is compared upper-case against upperOql.
func MatchPhraseAt(oql, upperOql string, i int, phrase string) (int, bool) {
	for p := 0; p < len(phrase); p++ {
		if phrase[p] == ' ' {
			start := i
			for i < len(oql) && IsSpace(oql[i]) {
				i++
			}
			if i == start {
				return 0, false
			}
			continue
		}
		if i >= len(oql) || upperOql[i] != phrase[p] {
			return 0, false
		}
		i++
	}
	return i, true
}

func IsSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r'
}

// isIdentChar returns true if ch is a valid identifier character.
func isIdentChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
		(ch >= '0' && ch <= '9') || ch == '_'
}

// SplitSelectColumns splits the SELECT clause into individual column
// expressions, at commas outside parentheses and outside quoted runs — a
// literal such as 'a,b' is one column, not two.
func SplitSelectColumns(selectClause string) []string {
	var columns []string
	depth, from := 0, 0
	for i := 0; i < len(selectClause); i++ {
		switch c := selectClause[i]; c {
		case '(':
			depth++
		case ')':
			depth--
		case '\'', '"', '`':
			// A doubled quote ('it''s') reads as two adjacent runs.
			for i++; i < len(selectClause) && selectClause[i] != c; i++ {
			}
		case ',':
			if depth == 0 {
				columns = append(columns, strings.TrimSpace(selectClause[from:i]))
				from = i + 1
			}
		}
	}
	if last := strings.TrimSpace(selectClause[from:]); last != "" || len(columns) > 0 {
		columns = append(columns, last)
	}
	return columns
}
