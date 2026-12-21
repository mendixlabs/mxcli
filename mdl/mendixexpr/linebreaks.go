// SPDX-License-Identifier: Apache-2.0

package mendixexpr

import "strings"

// SameLineBreaks reports whether a declared expression keeps the line breaks
// of a stored one, for deciding — beside Canonical — whether a rewrite that
// only re-lays out an expression is a change.
//
// Canonical drops line breaks, so a condition reformatted over several lines
// for review compared equal to its one-line stored form, was reported
// Unchanged and written nowhere (mendixlabs/mxcli#2107, ako/mxcli#3007). A
// line break the script writes is authored: the writer stores it and describe
// prints it back. So where the declared expression breaks a line, the breaks
// must sit at the same places in the stored one. A declared expression on one
// line states no layout and keeps whatever the stored one has, as before.
//
// A break's place is the number of non-whitespace characters before it, so
// the spacing within a line, a continuation line's indentation (a describe
// re-indents it) and surrounding whitespace (the trailing line break before
// `)` a member list leaves in its last value, ako/mxcli#886) do not count.
func SameLineBreaks(declared, stored string) bool {
	d := lineBreaks(declared)
	if len(d) == 0 {
		return true
	}
	s := lineBreaks(stored)
	if len(d) != len(s) {
		return false
	}
	for i := range d {
		if d[i] != s[i] {
			return false
		}
	}
	return true
}

// lineBreaks returns, for each run of whitespace holding a line break between
// two tokens of src (outside string literals), how many non-whitespace
// characters precede it.
func lineBreaks(src string) []int {
	src = strings.TrimSpace(src)
	var out []int
	n := 0
	pending := false
	for i := 0; i < len(src); {
		c := src[i]
		switch c {
		case '\n':
			pending = true
			i++
			continue
		case ' ', '\t', '\r', '\f', '\v':
			i++
			continue
		}
		if pending {
			out = append(out, n)
			pending = false
		}
		if c == '\'' {
			end := literalEnd(src, i)
			n += end - i
			i = end
			continue
		}
		n++
		i++
	}
	return out
}
