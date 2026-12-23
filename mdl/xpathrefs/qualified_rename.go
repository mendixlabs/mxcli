// SPDX-License-Identifier: Apache-2.0

package xpathrefs

import (
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// freeTextKeys are the properties that hold prose, never an XPath or an
// expression. A name spelled in them is the author's text, which Studio Pro does
// not rewrite on a rename either.
var freeTextKeys = map[string]bool{
	"Documentation": true, "Description": true, "Text": true, "Caption": true,
	"Title": true, "Name": true, "Summary": true,
}

// QualifiedRenameResult counts the strings RenameQualifiedName rewrote.
type QualifiedRenameResult struct {
	// Strings is how many stored strings changed, Units how many documents.
	Strings, Units int
}

// RenameQualifiedName rewrites oldQN to newQN where it is one token inside a
// longer stored string — an XPath constraint (`[M.Order_Customer = $C]`) or an
// expression (`$Order/M.Order_Customer != empty`), ako/mxcli#3056. A string that
// IS the name is the project-wide reference sweep's (RenameReferences), which
// replaces whole strings only and so never reached these.
//
// The match is a whole qualified token outside single-quoted literals: a longer
// name that starts with oldQN (`M.Order_CustomerExtra`), a member reached through
// it (`M.Old.Attr` is the sweep's prefix case), a string literal and free text
// (freeTextKeys) are left as they are. With dryRun nothing is written.
func RenameQualifiedName(s Store, oldQN, newQN string, dryRun bool) (QualifiedRenameResult, error) {
	return rewriteExpressionStrings(s, oldQN, newQN, dryRun, false, func(str string) (string, int) {
		// A string that IS the name is the reference sweep's.
		if str == oldQN {
			return str, 0
		}
		return replaceQualifiedToken(str, oldQN, newQN)
	})
}

// RenameQualifiedLiteral rewrites a single-quoted string literal whose whole
// content is oldQN — `'Shop.SUB_Tick'`, the name a Java action is given to
// invoke a flow dynamically — to newQN. It is the rename half of the by_name
// edge the catalog draws from such a literal (ako/mxcli#3259), and uses the
// same rule: only a literal that is exactly the qualified name, compared
// case-insensitively as the edge is, so `rename` rewrites every literal `refs`
// lists. An assembled
// name (`'Shop.SUB_' + $x`), a longer name, prose that mentions the name and
// free text (freeTextKeys) are left as they are.
//
// For flows only: a literal spelling an entity or association is not a
// reference to it, and RenameQualifiedName deliberately leaves those alone.
func RenameQualifiedLiteral(s Store, oldQN, newQN string, dryRun bool) (QualifiedRenameResult, error) {
	return rewriteExpressionStrings(s, oldQN, newQN, dryRun, true, func(str string) (string, int) {
		return replaceQualifiedLiteral(str, oldQN, newQN)
	})
}

// rewriteExpressionStrings applies replace to every stored string outside
// freeTextKeys in every unit that mentions oldQN (in any case with foldCase),
// and writes the units it changed unless dryRun.
func rewriteExpressionStrings(s Store, oldQN, newQN string, dryRun, foldCase bool, replace func(string) (string, int)) (QualifiedRenameResult, error) {
	var res QualifiedRenameResult
	if oldQN == "" || oldQN == newQN {
		return res, nil
	}
	units, err := s.ListRawUnitsByType("")
	if err != nil {
		return res, fmt.Errorf("listing units: %w", err)
	}
	mentions := func(b []byte) bool { return strings.Contains(string(b), oldQN) }
	if foldCase {
		lower := strings.ToLower(oldQN)
		mentions = func(b []byte) bool { return strings.Contains(strings.ToLower(string(b)), lower) }
	}
	for _, u := range units {
		if len(u.Contents) == 0 || !mentions(u.Contents) {
			continue
		}
		var doc bson.D
		if err := bson.Unmarshal(u.Contents, &doc); err != nil {
			continue
		}
		n := rewriteStringsInDoc(doc, replace)
		if n == 0 {
			continue
		}
		res.Strings += n
		res.Units++
		if dryRun {
			continue
		}
		contents, err := bson.Marshal(doc)
		if err != nil {
			return res, fmt.Errorf("re-encoding %s: %w", u.ID, err)
		}
		if err := s.UpdateRawUnit(string(u.ID), contents); err != nil {
			return res, fmt.Errorf("writing %s: %w", u.ID, err)
		}
	}
	return res, nil
}

func rewriteStringsInDoc(doc bson.D, replace func(string) (string, int)) int {
	n := 0
	for i := range doc {
		if str, ok := doc[i].Value.(string); ok {
			if freeTextKeys[doc[i].Key] {
				continue
			}
			if out, c := replace(str); c > 0 {
				doc[i].Value = out
				n++
			}
			continue
		}
		n += rewriteStringsInValue(doc[i].Value, replace)
	}
	return n
}

func rewriteStringsInValue(v any, replace func(string) (string, int)) int {
	switch val := v.(type) {
	case bson.D:
		return rewriteStringsInDoc(val, replace)
	case bson.A:
		n := 0
		for _, item := range val {
			n += rewriteStringsInValue(item, replace)
		}
		return n
	case []any:
		n := 0
		for _, item := range val {
			n += rewriteStringsInValue(item, replace)
		}
		return n
	}
	return 0
}

// replaceQualifiedLiteral replaces every single-quoted literal in s whose whole
// content is qn. A literal is read with Mendix's escaping, where a doubled
// quote stands for one quote inside it, so a doubled quote right after the name
// makes a longer literal rather than closing this one.
func replaceQualifiedLiteral(s, qn, repl string) (string, int) {
	if !strings.Contains(strings.ToLower(s), strings.ToLower(qn)) {
		return s, 0
	}
	var b strings.Builder
	count := 0
	for i := 0; i < len(s); {
		if s[i] != '\'' {
			b.WriteByte(s[i])
			i++
			continue
		}
		// s[i] opens a literal; find its closing quote, skipping '' escapes.
		j := i + 1
		for j < len(s) {
			if s[j] == '\'' {
				if j+1 < len(s) && s[j+1] == '\'' {
					j += 2
					continue
				}
				break
			}
			j++
		}
		if j >= len(s) { // unterminated: copy the rest as it is
			b.WriteString(s[i:])
			break
		}
		if strings.EqualFold(s[i+1:j], qn) {
			b.WriteString("'" + repl + "'")
			count++
		} else {
			b.WriteString(s[i : j+1])
		}
		i = j + 1
	}
	return b.String(), count
}

// replaceQualifiedToken replaces every occurrence of qn in s that stands as a
// whole token — not glued to an identifier character or a dot on either side —
// outside a single-quoted literal (” is an escaped quote inside one, which the
// toggle handles: it closes and reopens).
func replaceQualifiedToken(s, qn, repl string) (string, int) {
	if !strings.Contains(s, qn) {
		return s, 0
	}
	var b strings.Builder
	count := 0
	inString := false
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\'' {
			inString = !inString
			b.WriteByte(c)
			i++
			continue
		}
		if !inString && strings.HasPrefix(s[i:], qn) && !gluedBefore(s, i) && !gluedAfter(s, i+len(qn)) {
			b.WriteString(repl)
			count++
			i += len(qn)
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String(), count
}

// gluedBefore also counts '@': `@M.Name` is a constant reference, a different
// document from an entity or association that shares the qualified name
// (ako/mxcli#3187).
func gluedBefore(s string, i int) bool {
	return i > 0 && (isIdentChar(s[i-1]) || s[i-1] == '.' || s[i-1] == '@')
}

func gluedAfter(s string, j int) bool {
	return j < len(s) && (isIdentChar(s[j]) || s[j] == '.')
}
