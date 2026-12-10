// SPDX-License-Identifier: Apache-2.0

package canon

import "go.mongodb.org/mongo-driver/v2/bson"

// unorderedLists names, per element $Type, the list properties whose order the
// platform does not interpret. Only for these may a rebuild's order be put
// back to the stored one, because only for these does the reorder change
// nothing.
//
// An entity's AccessRules: Mendix unions an entity's access rules — a
// user holding several module roles gets the union of every matching rule's
// rights — so their sequence has no meaning. mxcli's GRANT appends a role's
// rule, so a script that revokes and re-grants one role moves that rule to the
// end; two such scripts for two roles swapped the rules on every run and the
// domain model was rewritten forever although no rule changed (RoosterV2
// FINDINGS S5).
//
// Adding a row is a claim about the platform's semantics, not a convenience:
// every other list in a document — attributes, widgets, flow objects, enum
// values — is ordered as far as Studio Pro is concerned.
//
// The key is the STORAGE name: an entity is stored as DomainModels$EntityImpl,
// not under its qualified name DomainModels$Entity — a table keyed on the
// latter matches nothing in a real unit (the first version of this fix passed
// its synthetic test and changed nothing on disk).
var unorderedLists = map[string][]string{
	"DomainModels$EntityImpl": {"AccessRules"},
}

// alignUnorderedLists returns contents with each unordered list (see
// unorderedLists) put in the order the stored document holds the same items.
//
// It only acts when the two lists hold exactly the same items — compared by
// each item's canonical digest, so the $IDs a rebuild minted do not count —
// differing only in order. Any added, removed or changed item leaves the list
// as the write built it: that is a real change, and choosing an order for it
// is not this function's business.
//
// It runs before the $ID transplant, so the transplant's positional pairing
// meets the items in the stored order and every rule gets its own stored $ID
// back. The owning element is paired with the stored one by $ID, else by Name;
// one that pairs with nothing is left alone. Anything that cannot be parsed
// returns contents unchanged — the write then lands as it did before.
func alignUnorderedLists(contents []byte, stored parsedStored) []byte {
	if !stored.ok {
		return contents
	}
	// Index the stored owners first; most documents hold none and stop here.
	byID := map[string]bson.D{}
	byName := map[string]bson.D{}
	walkElements(stored.doc, func(d bson.D) {
		t, _ := docLookup(d, "$Type").(string)
		if _, ok := unorderedLists[t]; !ok {
			return
		}
		if id, ok := elementIDOfD(d); ok {
			byID[t+"|"+id] = d
		}
		if n, ok := docLookup(d, "Name").(string); ok && n != "" {
			byName[t+"|"+n] = d
		}
	})
	if len(byID) == 0 && len(byName) == 0 {
		return contents
	}

	var doc bson.D
	if err := bson.Unmarshal(contents, &doc); err != nil {
		return contents
	}
	changed := false
	walkElements(doc, func(d bson.D) {
		t, _ := docLookup(d, "$Type").(string)
		props, ok := unorderedLists[t]
		if !ok {
			return
		}
		var peer bson.D
		if id, ok := elementIDOfD(d); ok {
			peer = byID[t+"|"+id]
		}
		if peer == nil {
			if n, ok := docLookup(d, "Name").(string); ok && n != "" {
				peer = byName[t+"|"+n]
			}
		}
		if peer == nil {
			return
		}
		for _, p := range props {
			cur, ok1 := docLookup(d, p).(bson.A)
			want, ok2 := docLookup(peer, p).(bson.A)
			if ok1 && ok2 && alignList(cur, want) {
				changed = true
			}
		}
	})
	if !changed {
		return contents
	}
	out, err := bson.Marshal(doc)
	if err != nil {
		return contents
	}
	return out
}

// alignList permutes cur in place into want's order when the two hold the same
// items, and reports whether it moved anything. A leading non-document entry
// (the list-kind marker Mendix stores first) stays where it is.
func alignList(cur, want bson.A) bool {
	if len(cur) != len(want) {
		return false
	}
	digests := func(a bson.A) []string {
		out := make([]string, len(a))
		for i, e := range a {
			if d, ok := e.(bson.D); ok {
				out[i] = digestOfDoc(d, nil)
			} else {
				out[i] = "m:" + renderScalar(e, nil)
			}
		}
		return out
	}
	cd, wd := digests(cur), digests(want)

	pool := map[string][]int{}
	for i, dg := range cd {
		pool[dg] = append(pool[dg], i)
	}
	perm := make([]int, len(want))
	for i, dg := range wd {
		q := pool[dg]
		if len(q) == 0 {
			return false // an item one side has and the other has not
		}
		perm[i], pool[dg] = q[0], q[1:]
	}
	moved := false
	for i, j := range perm {
		if i != j {
			moved = true
			break
		}
	}
	if !moved {
		return false
	}
	orig := append(bson.A(nil), cur...)
	for i, j := range perm {
		cur[i] = orig[j]
	}
	return true
}

// elementIDOfD is elementID for a bson.D.
func elementIDOfD(d bson.D) (string, bool) {
	m, _ := asDoc(d)
	return elementID(m)
}
