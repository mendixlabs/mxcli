// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"sort"
	"strings"
)

// MapCommitScope is what one entry point stores of one entity: the
// microflows of its call tree that commit it, how, and the validation
// microflows the use case calls (ako/mxcli#2786). A reviewer reads it to
// answer "does this use case store an order and its lines together, after
// validating both?" — the question the commit-scope lint rules (CONV022–
// CONV025) each answer only in part.
type MapCommitScope struct {
	Entry  string `json:"entry"`
	Kinds  string `json:"kinds"` // how the entry point is started: "page button, menu", or "ACT_ name"
	Entity string `json:"entity"`
	// In is "<microflow>" per commit place, with notes: "without events",
	// "error handling: custom without rollback", "via event handler X".
	In        []string `json:"in"`
	Validates []string `json:"validates,omitempty"` // VAL_ flows in the call tree, and "validation feedback in <flow>"
}

// commitScopeEntryKinds are the triggers that start a use case.
var commitScopeEntryKinds = map[string]bool{
	"page button": true, "menu": true, "REST / service": true, "schedule": true,
	"startup": true, "workflow": true, "task queue": true, "constant": true,
}

const commitScopeDepth = 10

func collectMapCommitScopes(q Querier, d *MapData, flowIdx map[string]int) error {
	type place struct{ flow, note string }
	commits := map[string][]struct{ entity, note string }{} // microflow -> commits
	feedback := map[string]bool{}
	acts, err := rows(q, `SELECT MicroflowQualifiedName AS F, ActionType AS A, COALESCE(EntityRef, '') AS E,
		COALESCE(CommitType, '') AS C, COALESCE(WithEvents, 0) AS W, COALESCE(ErrorHandlingType, '') AS H
		FROM activities WHERE ActionType IN ('CommitObjectsAction', 'CreateObjectAction', 'ChangeObjectAction', 'ValidationFeedbackAction')`)
	if err != nil {
		return err
	}
	for _, a := range acts {
		if a["A"] == "ValidationFeedbackAction" {
			feedback[a["F"]] = true
			continue
		}
		committing := a["A"] == "CommitObjectsAction" || a["C"] == "Yes" || a["C"] == "YesWithoutEvents"
		if !committing || a["E"] == "" {
			continue
		}
		var notes []string
		if (a["A"] == "CommitObjectsAction" && a["W"] == "0") || a["C"] == "YesWithoutEvents" {
			notes = append(notes, "without events")
		}
		switch a["H"] {
		case "CustomWithoutRollBack":
			notes = append(notes, "error handling: custom without rollback")
		case "Continue":
			notes = append(notes, "error handling: continue")
		}
		commits[a["F"]] = append(commits[a["F"]], struct{ entity, note string }{a["E"], strings.Join(notes, ", ")})
	}

	// What an entity's commit handlers commit besides it.
	handlerCommits := map[string][]place{} // entity -> (other entity in note)
	hs, err := rows(q, `SELECT EntityQualifiedName AS E, Microflow AS M FROM entity_event_handlers WHERE Event = 'Commit'`)
	if err != nil {
		return err
	}
	for _, h := range hs {
		for _, c := range commits[h["M"]] {
			if c.entity != h["E"] {
				handlerCommits[h["E"]] = append(handlerCommits[h["E"]], place{h["M"], c.entity})
			}
		}
	}

	for _, f := range d.Flows {
		if f.Nanoflow {
			continue
		}
		var kinds []string
		for _, t := range f.Triggers {
			if commitScopeEntryKinds[t.Kind] {
				kinds = appendUnique(kinds, t.Kind)
			}
		}
		if len(kinds) == 0 && strings.HasPrefix(shortName(f.Name), "ACT_") {
			kinds = []string{"ACT_ name"}
		}
		if len(kinds) == 0 {
			continue
		}
		where := map[string][]string{}
		var validates []string
		seen := map[string]bool{}
		frontier := []string{f.Name}
		for depth := 0; depth <= commitScopeDepth && len(frontier) > 0; depth++ {
			var next []string
			for _, cur := range frontier {
				if seen[cur] {
					continue
				}
				seen[cur] = true
				if strings.HasPrefix(shortName(cur), "VAL_") {
					validates = appendUnique(validates, cur)
				}
				if feedback[cur] {
					validates = appendUnique(validates, "validation feedback in "+cur)
				}
				for _, c := range commits[cur] {
					p := cur
					if c.note != "" {
						p += " (" + c.note + ")"
					}
					where[c.entity] = appendUnique(where[c.entity], p)
					for _, h := range handlerCommits[c.entity] {
						where[h.note] = appendUnique(where[h.note], "via "+c.entity+" event handler "+h.flow)
					}
				}
				if i, ok := flowIdx[cur]; ok {
					next = append(next, d.Flows[i].Calls...)
				}
			}
			frontier = next
		}
		var entities []string
		for e := range where {
			entities = append(entities, e)
		}
		sort.Strings(entities)
		for _, e := range entities {
			d.CommitScopes = append(d.CommitScopes, MapCommitScope{
				Entry: f.Name, Kinds: strings.Join(kinds, ", "), Entity: e, In: where[e], Validates: validates,
			})
		}
	}
	return nil
}
