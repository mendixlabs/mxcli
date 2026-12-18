// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
)

// A mapping built on a message definition stores, per element, the paths and
// the exposed name the definition gave it (messageDefPaths). `alter message
// definition … set member X as 'New'` changed the definition only, so every
// import and export mapping on it no longer aligned with its schema: CE5015
// "There is no child mapping matching schema element …", and writing the
// mapping back from its own describe was refused (ako/mxcli#3148). The
// mappings follow the rename here, as Studio Pro's "update mapping" does.

// messageDefPath is what a mapping element stores for one definition node.
type messageDefPath struct{ json, xml, exposed string }

// messageDefPathTable maps each node of the definition to its paths.
func messageDefPathTable(root *model.MessageDefinitionElement) map[*model.MessageDefinitionElement]messageDefPath {
	out := map[*model.MessageDefinitionElement]messageDefPath{}
	var walk func(n *model.MessageDefinitionElement, jsonParent, xmlParent string, isRoot bool)
	walk = func(n *model.MessageDefinitionElement, jsonParent, xmlParent string, isRoot bool) {
		j, x := messageDefPaths(n, jsonParent, xmlParent, isRoot)
		out[n] = messageDefPath{j, x, n.ExposedName}
		for _, c := range n.Children {
			walk(c, j, x, false)
		}
	}
	if root != nil {
		walk(root, "", "", true)
	}
	return out
}

// messageDefPathMoves keys every node whose paths changed by its old XmlPath
// — unique within one definition, as its JsonPath is — with its new paths.
func messageDefPathMoves(before, after map[*model.MessageDefinitionElement]messageDefPath) map[string]messageDefPath {
	moves := map[string]messageDefPath{}
	for n, old := range before {
		if now, ok := after[n]; ok && now != old {
			moves[old.xml] = now
		}
	}
	return moves
}

// moveMappingPaths rewrites the elements of every import and export mapping
// built on the definition named defQN, and returns the mappings it changed.
func moveMappingPaths(ctx *ExecContext, defQN string, moves map[string]messageDefPath) ([]string, error) {
	var changed []string
	for _, typ := range []string{"ExportMappings$ExportMapping", "ImportMappings$ImportMapping"} {
		units, err := ctx.Backend.ListRawUnitsByType(typ)
		if err != nil {
			return changed, err
		}
		for _, u := range units {
			if !bytes.Contains(u.Contents, []byte(defQN)) {
				continue
			}
			var doc bson.D
			if err := bson.Unmarshal(u.Contents, &doc); err != nil {
				continue
			}
			if !mappingUsesDefinition(doc, defQN) {
				continue
			}
			if moveElementPaths(doc, moves) == 0 {
				continue
			}
			contents, err := bson.Marshal(doc)
			if err != nil {
				return changed, err
			}
			if err := ctx.Backend.UpdateRawUnit(string(u.ID), contents); err != nil {
				return changed, err
			}
			kind := "export mapping"
			if typ == "ImportMappings$ImportMapping" {
				kind = "import mapping"
			}
			name := mappingDocName(doc)
			if h, err := getHierarchy(ctx); err == nil && h != nil {
				name = h.GetQualifiedName(u.ContainerID, name)
			}
			changed = append(changed, fmt.Sprintf("%s %s", kind, name))
		}
	}
	return changed, nil
}

func mappingUsesDefinition(doc bson.D, defQN string) bool {
	for _, e := range doc {
		if (e.Key == "MessageDefinition" || e.Key == "MessageDefinition2") && e.Value == defQN {
			return true
		}
	}
	return false
}

func mappingDocName(doc bson.D) string {
	for _, e := range doc {
		if e.Key == "Name" {
			if s, ok := e.Value.(string); ok {
				return s
			}
		}
	}
	return ""
}

// moveElementPaths sets the new paths on every element whose XmlPath moved.
func moveElementPaths(doc bson.D, moves map[string]messageDefPath) int {
	n := 0
	var to *messageDefPath
	for _, e := range doc {
		if e.Key == "XmlPath" {
			if x, ok := e.Value.(string); ok {
				if m, ok := moves[x]; ok {
					to = &m
				}
			}
		}
	}
	if to != nil {
		for i := range doc {
			switch doc[i].Key {
			case "XmlPath":
				doc[i].Value = to.xml
			case "JsonPath":
				doc[i].Value = to.json
			case "ExposedName":
				doc[i].Value = to.exposed
			}
		}
		n++
	}
	for i := range doc {
		switch v := doc[i].Value.(type) {
		case bson.D:
			n += moveElementPaths(v, moves)
		case bson.A:
			for _, el := range v {
				if d, ok := el.(bson.D); ok {
					n += moveElementPaths(d, moves)
				}
			}
		}
	}
	return n
}
