// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2795 (upstream mendixlabs/mxcli#2044): a page condition comparing
// an enumeration attribute to a quoted string — `visible: $I/C = 'Red'` —
// passed check -p, and mxbuild rejected it with CE0117 "Error(s) in
// expression." at 'Condition for visibility'. A microflow expression of the
// same shape is E001; a page condition was never type-checked that way.

func TestPageEnumComparedToString_Issue2795(t *testing.T) {
	cases := map[string]string{
		"page parameter":      pagePage(itemParam, "container c (visible: $I/C = 'Red') { dynamictext t (content: 'x') }"),
		"reversed, !=":        pagePage(itemParam, "container c (visible: 'Red' != $I/C) { dynamictext t (content: 'x') }"),
		"current object":      itemDataview("textbox t (attribute: Name, visible: $currentObject/C = 'Red')"),
		"editable, in an and": itemDataview("textbox t (attribute: Name, editable: [$currentObject/B and $currentObject/C = 'Blue'])"),
	}
	for name, page := range cases {
		t.Run(name, func(t *testing.T) {
			got := pagesCheck(t, pagesHead+page)
			for _, want := range []string{"enumeration", "PG.Color", "CE0117"} {
				if !strings.Contains(got, want) {
					t.Errorf("check -p must report %q, reported:\n%s", want, got)
				}
			}
		})
	}
}

// CONTROLS: the qualified enumeration value, an enumeration compared to empty,
// and a String attribute compared to a quoted string are what mxbuild accepts.
func TestPageEnumComparedToString_Controls_Issue2795(t *testing.T) {
	for name, page := range map[string]string{
		"qualified value": pagePage(itemParam, "container c (visible: $I/C = PG.Color.Red) { dynamictext t (content: 'x') }"),
		"empty":           pagePage(itemParam, "container c (visible: $I/C != empty) { dynamictext t (content: 'x') }"),
		"string attr":     itemDataview("textbox t (attribute: Name, visible: $currentObject/Name = 'Red')"),
	} {
		t.Run(name, func(t *testing.T) {
			if got := pagesCheck(t, pagesHead+page); strings.Contains(got, "CE0117") {
				t.Errorf("must not be reported, got:\n%s", got)
			}
		})
	}
}
