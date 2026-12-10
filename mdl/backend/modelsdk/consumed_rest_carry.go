// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// carryStoredConsumedRestService keeps, on a rewritten consumed REST service,
// what Studio Pro stores and MDL has no spelling for (ADR-0012: carry or
// refuse). `create or modify rest client` rebuilds the document from MDL, so
// every rewrite of a Studio Pro-authored client — re-executing its own
// describe output included — dropped (ako/mxcli#2992):
//
//   - the attached OpenAPI document (OpenApiFile);
//   - each operation's Tags;
//   - each path or query parameter's TestValue;
//   - the response mapping's ExposedName and OriginalValue on each element.
//
// Operations are paired by Name, parameters by Name, and mapping elements by
// JsonPath; an element the statement adds has nothing stored to keep. A value
// the fresh document sets wins, except ExposedName and OriginalValue, which the
// writer derives from the JSON path and which Studio Pro owns.
func carryStoredConsumedRestService(stored, fresh []byte) ([]byte, error) {
	var s, f bson.D
	if err := bson.Unmarshal(stored, &s); err != nil {
		return nil, fmt.Errorf("decode stored: %w", err)
	}
	if err := bson.Unmarshal(fresh, &f); err != nil {
		return nil, fmt.Errorf("decode fresh: %w", err)
	}
	if sv, ok := docValue(s, "OpenApiFile").(bson.D); ok {
		if fv, _ := docValue(f, "OpenApiFile").(bson.D); fv == nil {
			f = setDocValue(f, "OpenApiFile", sv)
		}
	}
	storedOps := byName(listElements(docValue(s, "Operations")))
	eachListDoc(docValue(f, "Operations"), func(op bson.D) bson.D {
		if so, ok := storedOps[docString(op, "Name")]; ok {
			return carryRestOperation(so, op)
		}
		return op
	})
	return bson.Marshal(f)
}

// carryRestOperation is fresh with the stored operation's Tags, its
// parameters' test values and its response mapping's names laid on.
func carryRestOperation(stored, fresh bson.D) bson.D {
	if listLen(docValue(fresh, "Tags")) == 0 && listLen(docValue(stored, "Tags")) > 0 {
		fresh = setDocValue(fresh, "Tags", docValue(stored, "Tags"))
	}
	for _, key := range []string{"Parameters", "QueryParameters"} {
		storedParams := byName(listElements(docValue(stored, key)))
		eachListDoc(docValue(fresh, key), func(p bson.D) bson.D {
			sp, ok := storedParams[docString(p, "Name")]
			if !ok {
				return p
			}
			st, _ := docValue(sp, "TestValue").(bson.D)
			if ft, _ := docValue(p, "TestValue").(bson.D); st != nil && (ft == nil || docString(ft, "Value") == "") {
				return setDocValue(p, "TestValue", st)
			}
			return p
		})
	}
	sr, _ := docValue(stored, "ResponseHandling").(bson.D)
	fr, _ := docValue(fresh, "ResponseHandling").(bson.D)
	sRoot, _ := docValue(sr, "RootMappingElement").(bson.D)
	fRoot, _ := docValue(fr, "RootMappingElement").(bson.D)
	if sRoot != nil && fRoot != nil && docString(sRoot, "JsonPath") == docString(fRoot, "JsonPath") {
		carryMappingElement(sRoot, fRoot)
	}
	return fresh
}

// eachListDoc replaces each document of a stored list (its marker kept) with
// what fn returns; the list shares its backing array with the document that
// holds it, so the replacement is seen there.
func eachListDoc(v any, fn func(bson.D) bson.D) {
	a, _ := v.(bson.A)
	for i, el := range a {
		if d, ok := el.(bson.D); ok {
			a[i] = fn(d)
		}
	}
}

// carryMappingElement keeps the stored ExposedName and OriginalValue on a
// mapping element and on its children, paired by JsonPath.
func carryMappingElement(stored, fresh bson.D) {
	for _, key := range []string{"ExposedName", "OriginalValue"} {
		if v, ok := docValue(stored, key).(string); ok && docHasKey(fresh, key) {
			setDocValueInPlace(fresh, key, v)
		}
	}
	storedChildren := map[string]bson.D{}
	for _, c := range listElements(docValue(stored, "Children")) {
		if p := docString(c, "JsonPath"); p != "" {
			if _, dup := storedChildren[p]; !dup {
				storedChildren[p] = c
			}
		}
	}
	for _, c := range listElements(docValue(fresh, "Children")) {
		if sc, ok := storedChildren[docString(c, "JsonPath")]; ok {
			carryMappingElement(sc, c)
		}
	}
}

// listLen is the number of elements of a stored list, its marker not
// counted (Tags is a list of strings, not of documents).
func listLen(v any) int {
	a, _ := v.(bson.A)
	n := 0
	for i, el := range a {
		if _, marker := el.(int32); marker && i == 0 {
			continue
		}
		n++
	}
	return n
}

// listElements is a stored list's documents, without its marker.
func listElements(v any) []bson.D {
	a, _ := v.(bson.A)
	var out []bson.D
	for _, el := range a {
		if d, ok := el.(bson.D); ok {
			out = append(out, d)
		}
	}
	return out
}

func byName(docs []bson.D) map[string]bson.D {
	out := make(map[string]bson.D, len(docs))
	for _, d := range docs {
		if n := docString(d, "Name"); n != "" {
			if _, dup := out[n]; !dup {
				out[n] = d
			}
		}
	}
	return out
}

func docString(d bson.D, key string) string {
	s, _ := docValue(d, key).(string)
	return s
}

// setDocValueInPlace sets an existing key of d; d shares its backing array
// with the document it is part of, so the change is seen there.
func setDocValueInPlace(d bson.D, key string, v any) {
	for i := range d {
		if d[i].Key == key {
			d[i].Value = v
			return
		}
	}
}

// setDocValue sets key on d; an absent key is inserted where Studio Pro's
// alphabetical key order puts it, before the first later key ($-keys first).
func setDocValue(d bson.D, key string, v any) bson.D {
	for i := range d {
		if d[i].Key == key {
			d[i].Value = v
			return d
		}
	}
	at := len(d)
	for i := range d {
		if !strings.HasPrefix(d[i].Key, "$") && d[i].Key > key {
			at = i
			break
		}
	}
	out := make(bson.D, 0, len(d)+1)
	out = append(out, d[:at]...)
	out = append(out, bson.E{Key: key, Value: v})
	return append(out, d[at:]...)
}
