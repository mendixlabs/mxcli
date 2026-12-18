// SPDX-License-Identifier: Apache-2.0

package mfmutator

import (
	"fmt"

	"github.com/mendixlabs/mxcli/model"
)

// # Unwrapping a decision (ako/mxcli#3173)
//
// "This check is no longer needed": a decision taken out with one of its paths
// kept. The splice took a decision out only of the shape `alter … insert` puts
// in — two paths that rejoin at a merge (#1694) — and a hand-drawn decision
// whose paths each end in a return was refused, leaving a rebuild that gives
// every activity a new $ID as the only way.
//
// Unwrapping keeps the path whose case value is keep, as stored: its
// activities, their positions and their flows. The flows that entered the
// split enter the kept path's first node instead, at the side the split's flow
// entered it; the split, the flow to the kept path and everything on the other
// path go — the other path must end on its own (a return, a raise error),
// reachable from nothing else. Nothing moves: the gap the split leaves stays,
// as it does for a drop.

// UnwrapDecision takes the decision target out and keeps its keep path
// ("true", "false"), returning the $IDs of the objects removed with it.
func (m *Mutator) UnwrapDecision(target model.ID, keep string) ([]model.ID, error) {
	g := m.graph()
	x, err := g.node(target)
	if err != nil {
		return nil, err
	}
	refuse := func(format string, args ...any) ([]model.ID, error) {
		return nil, fmt.Errorf("cannot take out %s keeping its %s path: %s", describeNode(x), keep, fmt.Sprintf(format, args...))
	}
	if x.typ != "Microflows$ExclusiveSplit" {
		return refuse("it is not a decision on a condition")
	}
	normal, errs := g.outgoing(x.id)
	if len(errs) > 0 {
		return refuse("it has an error handler")
	}
	if len(normal) != 2 {
		return refuse("it has %d paths, not two", len(normal))
	}
	var kept, other *flowRef
	for i := range normal {
		if caseLabel(normal[i]) == keep {
			kept = &normal[i]
		} else {
			other = &normal[i]
		}
	}
	if kept == nil || other == nil {
		return refuse("it has no single %s path", keep)
	}
	first := g.nodes[kept.dest]
	if first == nil {
		return refuse("its %s path leads to an object that is not in the flow", keep)
	}
	in := g.incoming(x.id)
	if len(in) == 0 {
		return refuse("no flow enters it")
	}
	for _, f := range in {
		if f.origin == first.id {
			return refuse("it would leave a flow from %s to itself", describeNode(first))
		}
	}

	// The other path: everything reachable from it, which nothing else may
	// reach — a path that rejoins the flow is a change of where paths meet.
	gone := map[string]bool{}
	var order []*node
	queue := []string{other.dest}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if gone[id] {
			continue
		}
		n := g.nodes[id]
		if n == nil {
			return refuse("its %s path leads to an object that is not in the flow", caseLabel(*other))
		}
		if n.loop != "" || n.typ == "Microflows$LoopedActivity" {
			return refuse("its %s path holds a loop (%s)", caseLabel(*other), describeNode(n))
		}
		if n.typ == "Microflows$StartEvent" || n == x || n == first {
			return refuse("its %s path leads back to %s", caseLabel(*other), describeNode(n))
		}
		gone[id] = true
		order = append(order, n)
		outs, errOuts := g.outgoing(id)
		for _, f := range append(outs, errOuts...) {
			queue = append(queue, f.dest)
		}
	}
	for _, n := range order {
		for _, f := range g.incoming(n.id) {
			if f.id != other.id && !gone[f.origin] {
				return refuse("its %s path meets the flow again at %s, which %s reaches too; only a path that ends "+
					"on its own (in a return or a raise error) can go with the decision", caseLabel(*other), describeNode(n),
					describeNode(g.nodes[f.origin]))
			}
		}
	}

	// The flows into the split enter the kept path's first node, at the side
	// and with the end the split's flow entered it by.
	destIdx, destVec := flowEnd(kept.doc, "Destination")
	for _, f := range in {
		setPointer(f.doc, "DestinationPointer", model.ID(first.id))
		setInt(f.doc, "DestinationConnectionIndex", destIdx)
		setVector(f.doc, "DestinationControlVector", destVec)
	}

	drop := map[string]bool{kept.id: true, other.id: true}
	for _, af := range g.annotationFlows(x.id) {
		drop[af.id] = true
	}
	for _, f := range g.flows {
		if f.isSequence() && (gone[f.origin] || gone[f.dest]) {
			drop[f.id] = true
		}
	}
	notes := notesOnlyOn(g, gone, drop)
	m.removeFlows(drop)
	removed := []model.ID{}
	for _, n := range append(append([]*node{x}, order...), notes...) {
		if err := m.removeObject(n); err != nil {
			return nil, err
		}
		if n != x {
			removed = append(removed, model.ID(n.id))
		}
	}
	return removed, nil
}

// notesOnlyOn adds to drop the lines of the notes attached to the nodes in
// gone and returns the notes attached to nothing else, which go with them, as
// pathNotes does for a decision's paths.
func notesOnlyOn(g *graph, gone map[string]bool, drop map[string]bool) []*node {
	var notes []*node
	seen := map[string]bool{}
	for id := range gone {
		for _, af := range g.annotationFlows(id) {
			drop[af.id] = true
			other := af.origin
			if other == id {
				other = af.dest
			}
			note := g.nodes[other]
			if note == nil || note.typ != "Microflows$Annotation" || seen[note.id] {
				continue
			}
			seen[note.id] = true
			alone := true
			for _, f := range g.annotationFlows(note.id) {
				end := f.origin
				if end == note.id {
					end = f.dest
				}
				if !gone[end] {
					alone = false
				}
			}
			if alone {
				notes = append(notes, note)
			}
		}
	}
	return notes
}
