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
	var res QualifiedRenameResult
	if oldQN == "" || oldQN == newQN {
		return res, nil
	}
	units, err := s.ListRawUnitsByType("")
	if err != nil {
		return res, fmt.Errorf("listing units: %w", err)
	}
	for _, u := range units {
		if len(u.Contents) == 0 || !strings.Contains(string(u.Contents), oldQN) {
			continue
		}
		var doc bson.D
		if err := bson.Unmarshal(u.Contents, &doc); err != nil {
			continue
		}
		n := renameQualifiedInDoc(doc, oldQN, newQN)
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

func renameQualifiedInDoc(doc bson.D, oldQN, newQN string) int {
	n := 0
	for i := range doc {
		if str, ok := doc[i].Value.(string); ok {
			if freeTextKeys[doc[i].Key] || str == oldQN {
				continue
			}
			if out, c := replaceQualifiedToken(str, oldQN, newQN); c > 0 {
				doc[i].Value = out
				n++
			}
			continue
		}
		n += renameQualifiedInValue(doc[i].Value, oldQN, newQN)
	}
	return n
}

func renameQualifiedInValue(v any, oldQN, newQN string) int {
	switch val := v.(type) {
	case bson.D:
		return renameQualifiedInDoc(val, oldQN, newQN)
	case bson.A:
		n := 0
		for _, item := range val {
			n += renameQualifiedInValue(item, oldQN, newQN)
		}
		return n
	case []any:
		n := 0
		for _, item := range val {
			n += renameQualifiedInValue(item, oldQN, newQN)
		}
		return n
	}
	return 0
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
