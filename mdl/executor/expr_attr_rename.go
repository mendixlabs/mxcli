// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// Renaming an attribute in flow expressions (ako/mxcli#3146).
//
// An expression names an attribute as the last step of a member path —
// `$Note/Sticky`, `$Tag/M.Tag_Note/M.Note/Sticky`, `$currentObject/Sticky` in a
// list operation — and the bare name means an attribute only of the entity the
// path has reached there. So a step is rewritten only when the path provably
// ends on the renamed entity (or a specialization of it): the root variable is
// typed by the resolver ALTER MICROFLOW uses (storedVariables), and every hop
// is an entity or association named in the path itself. Anything that cannot
// be shown is reported, never guessed: a wrong rewrite breaks an expression
// that worked.
//
// The edit is textual, one identifier token at a time, outside string
// literals, in the same raw-unit pass style as xpathrefs.RenameQualifiedName;
// free text (a caption, documentation) is left alone, as Studio Pro leaves it.

// exprRenameResult reports what the expression pass did.
type exprRenameResult struct {
	Rewritten int      // expression strings changed
	Units     int      // documents written
	Skipped   []string // "<flow>: <expression>" naming the attribute but not resolvable
}

// listVariableKeys are the properties that name the list a `$currentObject`
// in the same object iterates: a list operation's ListName, an aggregate's
// input list.
var listVariableKeys = []string{"ListName", "InputListVariableName", "ListVariableName"}

func renameAttributeInExpressions(ctx *ExecContext, entityQN, oldAttr, newAttr string) (exprRenameResult, error) {
	var res exprRenameResult
	if oldAttr == "" || oldAttr == newAttr {
		return res, nil
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return res, err
	}
	xm, err := buildXPathModel(ctx)
	if err != nil {
		return res, err
	}
	entityNames := getEntityNames(ctx, h)
	flowNames := map[model.ID]string{}
	for id, n := range getMicroflowNames(ctx, h) {
		flowNames[id] = n
	}

	type flow struct {
		id   model.ID
		name string
		mf   *microflows.Microflow
	}
	var flows []flow
	mfs, err := ctx.Backend.ListMicroflows()
	if err != nil {
		return res, err
	}
	for _, mf := range mfs {
		flows = append(flows, flow{mf.ID, h.GetQualifiedName(mf.ContainerID, mf.Name), mf})
	}
	nfs, err := ctx.Backend.ListNanoflows()
	if err != nil {
		return res, err
	}
	for _, nf := range nfs {
		flowNames[nf.ID] = h.GetQualifiedName(nf.ContainerID, nf.Name)
		flows = append(flows, flow{nf.ID, h.GetQualifiedName(nf.ContainerID, nf.Name), &microflows.Microflow{
			BaseElement: nf.BaseElement, ContainerID: nf.ContainerID, Name: nf.Name,
			Parameters: nf.Parameters, ReturnType: nf.ReturnType,
			ReturnVariableName: nf.ReturnVariableName, ObjectCollection: nf.ObjectCollection,
		}})
	}

	r := &exprRenamer{entityQN: entityQN, oldAttr: oldAttr, newAttr: newAttr, xm: xm,
		chains: map[string][]string{}, ctx: ctx}
	needle := []byte("/" + oldAttr)
	for _, f := range flows {
		raw, err := ctx.Backend.GetRawUnitBytes(f.id)
		if err != nil || !bytes.Contains(raw, needle) {
			continue
		}
		var doc bson.D
		if err := bson.Unmarshal(raw, &doc); err != nil {
			continue
		}
		a := &alterFlowContext{mf: f.mf, entityNames: entityNames, microflowNames: flowNames}
		a.cands, _, _, _ = microflowTargets(ctx, f.mf, entityNames, flowNames)
		varTypes, _ := a.storedVariables(ctx)
		r.vars = varTypes
		r.flow = f.name
		r.changed = map[string]string{}
		n := r.walkDoc(doc, "")
		if n == 0 {
			continue
		}
		contents, err := bson.Marshal(doc)
		if err != nil {
			return res, fmt.Errorf("re-encoding %s: %w", f.name, err)
		}
		if err := ctx.Backend.UpdateRawUnit(string(f.id), contents); err != nil {
			return res, fmt.Errorf("writing %s: %w", f.name, err)
		}
		res.Rewritten += n
		res.Units++
	}
	res.Skipped = r.skipped
	return res, nil
}

type exprRenamer struct {
	ctx                        *ExecContext
	entityQN, oldAttr, newAttr string
	xm                         *xpathModel
	chains                     map[string][]string
	vars                       map[string]string // variable → "M.E" or "List of M.E"
	// changed maps each rewritten expression to what it became, so a caption
	// that is exactly an expression's old text — derived from it, as mxcli
	// and Studio Pro write a decision's caption — follows it.
	changed map[string]string
	flow    string
	skipped []string
}

// walkDoc rewrites the expressions of doc and its children; list is the
// entity a `$currentObject` in doc's own strings stands for.
func (r *exprRenamer) walkDoc(doc bson.D, list string) int {
	for _, k := range listVariableKeys {
		for _, e := range doc {
			if e.Key == k {
				if v, ok := e.Value.(string); ok && v != "" {
					list = strings.TrimPrefix(r.vars[v], "List of ")
				}
			}
		}
	}
	n := 0
	for i := range doc {
		switch v := doc[i].Value.(type) {
		case string:
			if freeTextKeys[doc[i].Key] {
				continue
			}
			if out, c := r.rewrite(v, list); c > 0 {
				doc[i].Value = out
				r.changed[v] = out
				n += c
			}
		case bson.D:
			n += r.walkDoc(v, list)
		case bson.A:
			for _, el := range v {
				if d, ok := el.(bson.D); ok {
					n += r.walkDoc(d, list)
				}
			}
		}
	}
	for i := range doc {
		if doc[i].Key != "Caption" {
			continue
		}
		if v, ok := doc[i].Value.(string); ok {
			if out, ok := r.changed[v]; ok {
				doc[i].Value = out
			}
		}
	}
	return n
}

// rewrite replaces, outside string literals, every `$var/…/oldAttr` path that
// resolves to the renamed entity. A path naming oldAttr that does not resolve
// is recorded in r.skipped.
func (r *exprRenamer) rewrite(s, list string) (string, int) {
	if !strings.Contains(s, "/"+r.oldAttr) || !strings.Contains(s, "$") {
		return s, 0
	}
	var b strings.Builder
	n := 0
	inQuote := false
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\'' {
			inQuote = !inQuote
			b.WriteByte(c)
			i++
			continue
		}
		if inQuote || c != '$' || (i > 0 && exprIdentByte(s[i-1])) {
			b.WriteByte(c)
			i++
			continue
		}
		// A member path: $var followed by /step pieces.
		j := i + 1
		for j < len(s) && exprIdentByte(s[j]) {
			j++
		}
		varName := s[i+1 : j]
		steps := []string{}
		k := j
		for k < len(s) && s[k] == '/' {
			e := k + 1
			for e < len(s) && (exprIdentByte(s[e]) || s[e] == '.') {
				e++
			}
			if e == k+1 {
				break
			}
			steps = append(steps, s[k+1:e])
			k = e
		}
		path := s[i:k]
		if len(steps) > 0 && steps[len(steps)-1] == r.oldAttr {
			if r.resolvesToRenamed(varName, steps[:len(steps)-1], list) {
				b.WriteString(path[:len(path)-len(r.oldAttr)])
				b.WriteString(r.newAttr)
				n++
			} else {
				r.skipped = append(r.skipped, r.flow+": "+s)
				b.WriteString(path)
			}
		} else {
			b.WriteString(path)
		}
		i = k
	}
	return b.String(), n
}

// resolvesToRenamed reports whether the path $varName/hops… reaches an object
// of the renamed entity or a specialization of it.
func (r *exprRenamer) resolvesToRenamed(varName string, hops []string, list string) bool {
	cur := ""
	if varName == "currentObject" {
		cur = list
	} else if t := r.vars[varName]; t != "" && !strings.HasPrefix(t, "List of ") {
		cur = t
	}
	if cur == "" {
		return false
	}
	for _, hop := range hops {
		switch {
		case r.xm.IsEntity(hop):
			cur = hop
		default:
			next := ""
			for _, from := range r.chain(cur) {
				if t, ok := r.xm.AssociationTarget(hop, from); ok {
					next = t
					break
				}
			}
			if next == "" {
				return false
			}
			cur = next
		}
	}
	for _, e := range r.chain(cur) {
		if e == r.entityQN {
			return true
		}
	}
	return false
}

func (r *exprRenamer) chain(qn string) []string {
	if c, ok := r.chains[qn]; ok {
		return c
	}
	c, _ := generalizationChain(r.ctx, qn)
	if len(c) == 0 {
		c = []string{qn}
	}
	r.chains[qn] = c
	return c
}

// freeTextKeys are the properties that hold prose, never an expression; a
// rename leaves the author's text alone, as Studio Pro does.
var freeTextKeys = map[string]bool{
	"Documentation": true, "Description": true, "Text": true, "Caption": true,
	"Title": true, "Name": true, "Summary": true,
}

// reportExpressionRename prints what the expression pass did and what it left.
func reportExpressionRename(ctx *ExecContext, res exprRenameResult) {
	if res.Rewritten > 0 {
		fmt.Fprintf(ctx.Output, "Updated %d expression(s) in %d flow(s)\n", res.Rewritten, res.Units)
	}
	if len(res.Skipped) == 0 {
		return
	}
	seen := map[string]bool{}
	fmt.Fprintln(ctx.Output, "Warning: these expressions name the attribute through a path mxcli could not resolve, "+
		"and were left unchanged — check them by hand:")
	for _, s := range res.Skipped {
		if !seen[s] {
			seen[s] = true
			fmt.Fprintf(ctx.Output, "  %s\n", s)
		}
	}
}

func exprIdentByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// renameAttributeInMessageDefinitions updates the OriginalName of every
// message definition member that exposes the renamed attribute. The
// project-wide sweep already repoints its Attribute; OriginalName is the name
// Studio Pro compares it with, and a stale one is CE6524 "The domain model
// has changed and is no longer consistent with the message definition"
// (ako/mxcli#3146). The exposed name — the message's own field name — is left
// as it is, as Studio Pro's refresh leaves it.
func renameAttributeInMessageDefinitions(ctx *ExecContext, newAttrQN, oldAttr, newAttr string) (int, error) {
	units, err := ctx.Backend.ListRawUnitsByType("MessageDefinitions$MessageDefinitionCollection")
	if err != nil {
		return 0, err
	}
	total := 0
	for _, u := range units {
		if !bytes.Contains(u.Contents, []byte(newAttrQN)) {
			continue
		}
		var doc bson.D
		if err := bson.Unmarshal(u.Contents, &doc); err != nil {
			continue
		}
		n := renameOriginalName(doc, newAttrQN, oldAttr, newAttr)
		if n == 0 {
			continue
		}
		contents, err := bson.Marshal(doc)
		if err != nil {
			return total, err
		}
		if err := ctx.Backend.UpdateRawUnit(string(u.ID), contents); err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func renameOriginalName(doc bson.D, attrQN, oldAttr, newAttr string) int {
	n := 0
	isMember := false
	for _, e := range doc {
		if e.Key == "Attribute" && e.Value == attrQN {
			isMember = true
		}
	}
	for i := range doc {
		switch v := doc[i].Value.(type) {
		case string:
			if isMember && doc[i].Key == "OriginalName" && v == oldAttr {
				doc[i].Value = newAttr
				n++
			}
		case bson.D:
			n += renameOriginalName(v, attrQN, oldAttr, newAttr)
		case bson.A:
			for _, el := range v {
				if d, ok := el.(bson.D); ok {
					n += renameOriginalName(d, attrQN, oldAttr, newAttr)
				}
			}
		}
	}
	return n
}
